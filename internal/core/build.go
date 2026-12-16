package core

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func runInherit(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func guestfishEnv() []string {
	env := append([]string{}, os.Environ()...)
	env = append(env, "LIBGUESTFS_BACKEND=direct")
	return env
}

func guestfishRead(disk, path string) (string, error) {
	res, err := RunCmd("guestfish", []string{"--ro", "-a", disk, "-i", "cat", path}, RunOpts{
		Timeout: 120 * time.Second,
		Env:     guestfishEnv(),
	})
	if err != nil {
		return "", err
	}
	return res.Stdout, nil
}

func guestfishRunRW(disk string, commands [][]string) {
	for _, c := range commands {
		args := append([]string{"--rw", "-a", disk, "-i"}, c...)
		_, _ = RunCmd("guestfish", args, RunOpts{Timeout: 180 * time.Second, Env: guestfishEnv()})
	}
}

func humanGiB(bytes int64) float64 {
	return float64(bytes) / (1024 * 1024 * 1024)
}

func qemuImgSize(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}

// BuildBaseImage builds the golden Fedora image with all pentest tools.
//
// It boots a temporary builder VM directly with qemu-system-x86_64 (user-mode
// networking, no libvirt needed), runs provision/install.sh through cloud-init,
// cleans the image with guestfish, and converts the result to a compressed
// golden qcow2. This makes the same build work both on the host and inside the
// Docker build image (see docker/Dockerfile).
func BuildBaseImage(force bool, timeout time.Duration, progress func(string)) error {
	if err := ensureInit(); err != nil {
		return err
	}
	logp := func(msg string) {
		if progress != nil {
			progress(msg)
		}
	}
	if err := EnsureCommands("qemu-img", "qemu-system-x86_64"); err != nil {
		return err
	}
	if _, ok := LookPath("guestfish"); !ok {
		return errors.New("guestfish (guestfs-tools/libguestfs) is required for ./offbox build (disk image inspection/cleanup)")
	}
	if _, err := os.Stat(StockImage); err != nil {
		logp("downloading Fedora Cloud image...")
		if err := runInherit("bash", DownloadScript); err != nil {
			return fmt.Errorf("failed to download Fedora image: %w", err)
		}
	}
	if cur, err := CurrentBaseImage(); err == nil && !force {
		logp(fmt.Sprintf("golden image already present: %s (use --force to rebuild)", cur))
		return nil
	}
	if timeout <= 0 {
		timeout = 40 * time.Minute
	}
	_ = os.RemoveAll(BuildDir)
	if err := os.MkdirAll(BuildDir, 0o755); err != nil {
		return err
	}
	disk := filepath.Join(BuildDir, "disk.qcow2")
	seed := filepath.Join(BuildDir, "seed.iso")
	logp("preparing builder VM (golden image: tools + XFCE, ~5-10 min)...")

	res, err := RunCapture("qemu-img", "create", "-q", "-f", "qcow2", "-F", "qcow2", "-b", StockImage, disk, "20G")
	if err != nil {
		return resultError("builder disk creation", res, err)
	}

	// Optional extra ISO with locally built ARTEX first-party MCP binaries
	// (.cache/artex-mcp, populated by `offbox artex setup` or make artex-mcps).
	extraISO := ""
	if mcpFiles := artexMCPFiles(); len(mcpFiles) > 0 {
		extraISO = filepath.Join(BuildDir, "artex-mcp.iso")
		isoCmd, err := isoCommandWithVolid(extraISO, "offbox_artex", mcpFiles...)
		if err != nil {
			return err
		}
		if res, err := RunCapture(isoCmd[0], isoCmd[1:]...); err != nil {
			return resultError("ARTEX MCP ISO creation", res, err)
		}
		logp(fmt.Sprintf("embedding ARTEX MCP binaries in the builder (%d file(s))", len(mcpFiles)))
	} else {
		logp("no ARTEX MCP binaries in " + ArtexMCPCacheDir() + " (run: offbox artex setup --root /path/to/ARTEX)")
	}

	scripts := []struct {
		target string
		src    string
		mode   string
	}{
		{"/opt/offbox-provision/run.sh", filepath.Join(ProvisionDir, "run.sh"), "0755"},
		{"/opt/offbox-provision/install.sh", filepath.Join(ProvisionDir, "install.sh"), "0755"},
		{"/opt/offbox-provision/install-projectdiscovery.sh", filepath.Join(ProvisionDir, "install-projectdiscovery.sh"), "0755"},
		{"/opt/offbox-provision/finalize.sh", filepath.Join(ProvisionDir, "finalize.sh"), "0755"},
	}
	lines := []string{
		"#cloud-config",
		"hostname: offbox-builder",
		"manage_etc_hosts: true",
		"users:",
		"  - name: builder",
		"    lock_passwd: true",
		"    shell: /bin/bash",
		"    groups: [wheel]",
		`    sudo: ["ALL=(ALL) NOPASSWD:ALL"]`,
		"ssh_pwauth: false",
		"disable_root: true",
		"package_update: false",
		"package_upgrade: false",
		"write_files:",
	}
	for _, s := range scripts {
		content, err := os.ReadFile(s.src)
		if err != nil {
			return fmt.Errorf("provisioning script not found %s: %w", s.src, err)
		}
		lines = append(lines,
			"  - path: "+s.target,
			"    owner: root:root",
			"    permissions: '"+s.mode+"'",
			"    content: |",
		)
		for _, ln := range strings.Split(strings.TrimSuffix(string(content), "\n"), "\n") {
			if ln == "" {
				lines = append(lines, "")
			} else {
				lines = append(lines, "      "+ln)
			}
		}
	}
	if extraISO != "" {
		mountScript := "#!/usr/bin/env bash\n" +
			"set -euo pipefail\n" +
			"src=/dev/disk/by-label/offbox_artex\n" +
			"for _ in $(seq 1 50); do [ -b \"$src\" ] && break; sleep 0.2; done\n" +
			"[ -b \"$src\" ] || { echo 'ARTEX MCP ISO missing' >&2; exit 1; }\n" +
			"mkdir -p /opt/offbox-artex-mcp\n" +
			"mount -o ro \"$src\" /opt/offbox-artex-mcp\n"
		lines = append(lines,
			"  - path: /opt/offbox-provision/mount-extras.sh",
			"    owner: root:root",
			"    permissions: '0755'",
			"    content: |",
		)
		for _, ln := range strings.Split(strings.TrimSuffix(mountScript, "\n"), "\n") {
			if ln == "" {
				lines = append(lines, "")
			} else {
				lines = append(lines, "      "+ln)
			}
		}
	}
	lines = append(lines, "runcmd:")
	if extraISO != "" {
		lines = append(lines, `  - [bash, /opt/offbox-provision/mount-extras.sh]`)
	}
	lines = append(lines, `  - [bash, /opt/offbox-provision/run.sh]`)
	userData := strings.Join(lines, "\n") + "\n"
	instance := fmt.Sprintf("offbox-builder-%d-%d", os.Getpid(), time.Now().Unix())
	metaData := fmt.Sprintf("instance-id: %s\nlocal-hostname: offbox-builder\n", instance)
	if err := os.WriteFile(filepath.Join(BuildDir, "user-data"), []byte(userData), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(BuildDir, "meta-data"), []byte(metaData), 0o644); err != nil {
		return err
	}
	isoCmd, err := isoCommand(seed, filepath.Join(BuildDir, "meta-data"), filepath.Join(BuildDir, "user-data"))
	if err != nil {
		return err
	}
	res, err = RunCapture(isoCmd[0], isoCmd[1:]...)
	if err != nil {
		return resultError("builder ISO creation", res, err)
	}

	diskAbs, err := filepath.Abs(disk)
	if err != nil {
		return err
	}
	seedAbs, err := filepath.Abs(seed)
	if err != nil {
		return err
	}
	qemuArgs := []string{
		"-machine", "q35,accel=kvm",
		"-cpu", "host",
		"-smp", "4",
		"-m", "4096",
		"-drive", fmt.Sprintf("file=%s,if=virtio,format=qcow2,discard=unmap", diskAbs),
		"-drive", fmt.Sprintf("file=%s,media=cdrom,format=raw,readonly=on", seedAbs),
	}
	if extraISO != "" {
		extraAbs, err := filepath.Abs(extraISO)
		if err != nil {
			return err
		}
		qemuArgs = append(qemuArgs, "-drive", fmt.Sprintf("file=%s,media=cdrom,format=raw,readonly=on", extraAbs))
	}
	qemuArgs = append(qemuArgs,
		"-nic", "user,model=virtio-net-pci",
		"-display", "none",
		"-serial", "none",
		"-monitor", "none",
		"-no-reboot",
	)
	cmd := exec.Command("qemu-system-x86_64", qemuArgs...)
	cmd.Stdout = io.Discard
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	logp("builder VM starting; installing tools inside the VM (log inside VM: /var/log/offbox-provision.log)")
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start builder VM (qemu-system-x86_64): %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	start := time.Now()
	lastMsg := time.Duration(0)
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			if err != nil {
				msg := strings.TrimSpace(stderr.String())
				if msg != "" {
					return fmt.Errorf("builder VM failed: %v: %s", err, msg)
				}
				return fmt.Errorf("builder VM failed: %w", err)
			}
			goto built
		case <-ticker.C:
			elapsed := time.Since(start)
			if elapsed > timeout {
				_ = cmd.Process.Kill()
				select {
				case <-done:
				case <-time.After(5 * time.Second):
				}
				return fmt.Errorf("build timed out (%.0fs). Builder disk kept: %s", timeout.Seconds(), disk)
			}
			if elapsed-lastMsg >= 30*time.Second {
				logp(fmt.Sprintf("building... %.0fs (disk %.2f GiB)", elapsed.Seconds(), humanGiB(qemuImgSize(disk))))
				lastMsg = elapsed
			}
		}
	}

built:
	status, err := guestfishRead(disk, "/var/lib/offbox/provision.status")
	if err != nil {
		return fmt.Errorf("cannot read provisioning status (disk kept: %s): %w", disk, err)
	}
	status = strings.TrimSpace(status)
	if status != "0" {
		logText, _ := guestfishRead(disk, "/var/log/offbox-provision.log")
		logLines := strings.Split(logText, "\n")
		if len(logLines) > 60 {
			logLines = logLines[len(logLines)-60:]
		}
		if len(logText) > 0 {
			logp(strings.Join(logLines, "\n"))
		}
		return fmt.Errorf("provisioning failed (status=%s). Builder disk kept for debugging: %s", status, disk)
	}
	logp("provisioning succeeded; cleaning up image and compressing...")
	guestfishRunRW(disk, [][]string{
		{"rm-rf", "/opt/offbox-provision"},
		{"rm-rf", "/var/lib/offbox"},
		{"rm-f", "/var/log/offbox-provision.log"},
	})
	tmpBase := filepath.Join(CacheDir, ".offbox-base.qcow2.tmp")
	_ = os.Remove(tmpBase)
	res, err = RunCmd("qemu-img", []string{"convert", "-O", "qcow2", "-c", disk, tmpBase}, RunOpts{Timeout: 600 * time.Second})
	if err != nil {
		return resultError("golden image conversion", res, err)
	}
	digest, err := FileSHA256(tmpBase)
	if err != nil {
		return fmt.Errorf("hashing golden image: %w", err)
	}
	baseName := VersionedBaseName(digest)
	basePath := filepath.Join(CacheDir, baseName)
	if err := os.Rename(tmpBase, basePath); err != nil {
		return err
	}
	if err := SetCurrentBaseImage(baseName); err != nil {
		return err
	}
	_ = os.RemoveAll(BuildDir)
	logp(fmt.Sprintf("golden image ready: %s (%.2f GiB)", basePath, humanGiB(qemuImgSize(basePath))))
	return nil
}
