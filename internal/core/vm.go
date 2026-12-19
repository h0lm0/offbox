package core

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/ncnlvp/offbox/internal/egress"
)

func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// BuildMeta validates CLI options and returns the metadata for a new VM.
func BuildMeta(opts CreateOpts) (Meta, error) {
	if err := ensureInit(); err != nil {
		return Meta{}, err
	}
	if err := ValidateName(opts.Name); err != nil {
		return Meta{}, err
	}
	if _, err := os.Stat(metaPath(opts.Name)); err == nil {
		return Meta{}, fmt.Errorf("a VM named %s already exists", opts.Name)
	}
	if DomainExists(opts.Name) {
		return Meta{}, fmt.Errorf("a libvirt domain named %s already exists", opts.Name)
	}
	gui := opts.GUI
	if opts.ForceCLI {
		gui = false
	}
	mode, err := NormalizeNetMode(opts.Net)
	if err != nil {
		return Meta{}, err
	}
	if mode == "" {
		mode = "allow"
	}
	domains, err := ValidateDomains(opts.Domains)
	if err != nil {
		return Meta{}, err
	}
	ips, err := ValidateIPs(opts.IPs)
	if err != nil {
		return Meta{}, err
	}
	if mode != "restricted" && (len(domains) > 0 || len(ips) > 0) {
		return Meta{}, errors.New("--domain/--ip can only be used with --net restricted")
	}
	if mode != "allow" && !SetupDone() {
		return Meta{}, errors.New("restricted/none network modes require the network helper.\nRun first: ./offbox setup")
	}
	user := opts.User
	if user == "" {
		user = DefaultUser
	}
	if !UserRe.MatchString(user) {
		return Meta{}, fmt.Errorf("invalid user name: %q", user)
	}
	keymap, err := NormalizeKeymap(opts.Keymap)
	if err != nil {
		return Meta{}, err
	}
	cpus := opts.CPUs
	if cpus == 0 {
		cpus = DefaultVCPUs
	}
	mem := opts.MemoryMiB
	if mem == 0 {
		mem = DefaultMemoryMiB
	}
	disk := opts.DiskGiB
	if disk == 0 {
		disk = DefaultDiskGiB
	}
	if cpus < 1 || cpus > 32 {
		return Meta{}, errors.New("--cpus must be between 1 and 32")
	}
	if mem < 1024 {
		return Meta{}, errors.New("--mem must be at least 1024 (MiB)")
	}
	basePath, err := CurrentBaseImage()
	if err != nil {
		return Meta{}, errors.New("base image missing. Build it first with:\n    ./offbox build")
	}
	vsize, err := QemuVirtualSize(basePath)
	if err != nil {
		return Meta{}, err
	}
	baseGiB := int((vsize + (1 << 30) - 1) >> 30)
	if disk < baseGiB {
		return Meta{}, fmt.Errorf("--disk must be >= %d GiB (base image virtual size)", baseGiB)
	}
	if mode == "allow" || mode == "none" {
		domains = []string{}
		ips = []string{}
	}
	volumes, err := ParseVolumeSpecs(opts.Volumes)
	if err != nil {
		return Meta{}, err
	}
	extraKeys, err := ReadExtraSSHKeys(opts.SSHKeyFile)
	if err != nil {
		return Meta{}, err
	}
	seenKeys := map[string]bool{}
	for _, k := range extraKeys {
		seenKeys[k] = true
	}
	for _, raw := range opts.ExtraSSHKeys {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if !pubKeyRe.MatchString(line) {
			return Meta{}, errors.New("invalid extra SSH public key")
		}
		if !seenKeys[line] {
			seenKeys[line] = true
			extraKeys = append(extraKeys, line)
		}
	}
	if extraKeys == nil {
		extraKeys = []string{}
	}
	return Meta{
		Name:            opts.Name,
		User:            user,
		GUI:             gui,
		Net:             NetConfig{Mode: mode, Domains: domains, IPs: ips},
		CPUs:            cpus,
		MemoryMiB:       mem,
		DiskGiB:         disk,
		MAC:             RandomMAC(),
		UUID:            newUUID(),
		ExtraSSHKeys:    extraKeys,
		Volumes:         volumes,
		BaseImage:       filepath.Base(basePath),
		ConsolePassword: opts.ConsolePassword,
		Keymap:          keymap,
		Artex:           opts.Artex,
		Created:         NowISO(),
	}, nil
}

// ApplyEgress sends the VM network policy to the root helper.
func ApplyEgress(meta Meta) error {
	mode := meta.Net.Mode
	if mode == "" {
		mode = "allow"
	}
	if mode == "allow" {
		if egress.HelperAvailable() {
			if _, err := egress.HelperDel(meta.Name); err != nil {
				return fmt.Errorf("cannot clean up old egress rule: %w", err)
			}
		}
		return nil
	}
	if !SetupDone() {
		return errors.New("Restricted/isolated network modes require the network helper.\nRun first: ./offbox setup")
	}
	cfg := egress.Config{
		Name:    meta.Name,
		Mode:    mode,
		MAC:     meta.MAC,
		Bridge:  DefaultBridge(),
		Domains: append([]string{}, meta.Net.Domains...),
		IPs:     append([]string{}, meta.Net.IPs...),
	}
	if mode != "restricted" {
		cfg.Mode = "none"
		cfg.Domains = []string{}
		cfg.IPs = []string{}
	}
	if _, err := egress.HelperSet(cfg); err != nil {
		return err
	}
	return nil
}

// CreateVM creates the overlay disk, cloud-init ISO, libvirt domain and state.
func CreateVM(meta Meta) error {
	if err := ensureInit(); err != nil {
		return err
	}
	if err := EnsureCommands("qemu-img", "virsh", "ssh-keygen"); err != nil {
		return err
	}
	if _, err := EnsureDefaultNetwork(); err != nil {
		return err
	}
	basePath, err := BaseImageForMeta(meta)
	if err != nil {
		return err
	}
	if _, err := os.Stat(basePath); err != nil {
		return errors.New("base image missing: run ./offbox build")
	}
	dir := vmDir(meta.Name)
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("directory %s already exists (orphan VM?)", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	defined := false
	cleanup := func() {
		if defined && DomainExists(meta.Name) {
			_, _ = Virsh("undefine", meta.Name)
		}
		_ = os.Remove(metaPath(meta.Name))
		_ = os.RemoveAll(dir)
	}
	res, err := RunCapture("qemu-img", "create", "-q", "-f", "qcow2", "-F", "qcow2",
		"-b", basePath, vmDisk(meta.Name), fmt.Sprintf("%dG", meta.DiskGiB))
	if err != nil {
		cleanup()
		return resultError("qcow2 disk creation", res, err)
	}
	if err := CreateSeedISO(meta); err != nil {
		cleanup()
		return err
	}
	if err := DefineDomain(meta); err != nil {
		cleanup()
		return err
	}
	defined = true
	if err := SaveMeta(meta); err != nil {
		cleanup()
		return err
	}
	if err := ApplyEgress(meta); err != nil {
		cleanup()
		return err
	}
	return nil
}

// WaitForSSH waits until the VM is running, has an IP and accepts the project SSH key.
func WaitForSSH(meta Meta, timeout time.Duration) (string, time.Duration, error) {
	start := time.Now()
	deadline := start.Add(timeout)
	lastIP := ""
	for time.Now().Before(deadline) {
		state := DomainState(meta.Name)
		if state != "running" {
			return "", 0, fmt.Errorf("VM %s is not running (state: %s)", meta.Name, state)
		}
		ip := GetVMIP(meta.Name)
		if ip != "" {
			lastIP = ip
			args, err := SSHArgs(meta, ip, []string{"true"}, true)
			if err != nil {
				return "", 0, err
			}
			if res, err := RunCmd("ssh", args, RunOpts{Timeout: 8 * time.Second}); err == nil && res.ExitCode == 0 {
				elapsed := time.Since(start)
				if waitArgs, err := SSHArgs(meta, ip, []string{"cloud-init status --wait >/dev/null 2>&1 || true"}, true); err == nil {
					_, _ = RunCmd("ssh", waitArgs, RunOpts{Timeout: 60 * time.Second})
				}
				return ip, elapsed, nil
			}
		}
		time.Sleep(400 * time.Millisecond)
	}
	hint := ""
	if lastIP != "" {
		hint = fmt.Sprintf(" (last IP seen: %s)", lastIP)
	}
	return "", 0, fmt.Errorf("SSH unavailable within %.0fs for %s%s", timeout.Seconds(), meta.Name, hint)
}

func domainShutoff(name string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		st := DomainState(name)
		if st == "absent" || st == "shut off" {
			return true
		}
		time.Sleep(500 * time.Millisecond)
	}
	return DomainState(name) == "shut off" || DomainState(name) == "absent"
}

// StartVM starts the VM if needed and waits until SSH is ready.
func StartVM(meta Meta) (StartResult, error) {
	if _, err := EnsureDefaultNetwork(); err != nil {
		return StartResult{}, err
	}
	if !DomainExists(meta.Name) {
		return StartResult{}, fmt.Errorf("libvirt domain missing for %s; recreate it with ./offbox reset %s", meta.Name, meta.Name)
	}
	state := DomainState(meta.Name)
	switch state {
	case "shut off":
		res, err := Virsh("start", meta.Name)
		if err != nil {
			return StartResult{}, resultError("VM start", res, err)
		}
	case "running", "blocked":
	default:
		return StartResult{}, fmt.Errorf("unexpected state for %s: %s", meta.Name, state)
	}
	ip, elapsed, err := WaitForSSH(meta, 120*time.Second)
	if err != nil {
		return StartResult{}, err
	}
	// Ensure newly attached volumes are in fstab and mounted in the guest.
	if script := volumeSyncScript(meta); script != "" {
		if args, err := SSHArgs(meta, ip, []string{script}, true); err == nil {
			_, _ = RunCmd("ssh", args, RunOpts{Timeout: 60 * time.Second})
		}
	}
	if meta.Artex {
		if err := prepareArtexWorker(meta, ip); err != nil {
			return StartResult{}, fmt.Errorf("ARTEX worker preparation failed: %w", err)
		}
	}
	return StartResult{IP: ip, Duration: elapsed}, nil
}

// StopVM gracefully stops a VM; falls back to destroy after timeout.
func StopVM(meta Meta, force bool, timeout time.Duration) (forced bool, err error) {
	state := DomainState(meta.Name)
	if state == "absent" || state == "shut off" {
		return false, nil
	}
	if force {
		if _, err := Virsh("destroy", meta.Name); err != nil {
			return true, err
		}
		return true, nil
	}
	ip := GetVMIP(meta.Name)
	sent := false
	if ip != "" {
		if args, err := SSHArgs(meta, ip, []string{"sudo", "systemctl", "poweroff"}, true); err == nil {
			if res, err := RunCmd("ssh", args, RunOpts{Timeout: 8 * time.Second}); err == nil && res.ExitCode == 0 {
				sent = true
			}
		}
	}
	if !sent {
		_, _ = Virsh("shutdown", meta.Name)
	}
	if domainShutoff(meta.Name, timeout) {
		return false, nil
	}
	_, _ = Virsh("destroy", meta.Name)
	return true, nil
}

// DestroyVM removes the libvirt domain, disk, seed, state and egress config.
// Host shared folders and named volumes are intentionally preserved.
func DestroyVM(meta Meta) error {
	name := meta.Name
	if DomainExists(name) {
		if DomainState(name) == "running" {
			_, _ = Virsh("destroy", name)
		}
		_, _ = Virsh("undefine", name, "--nvram")
		if DomainExists(name) {
			_, _ = Virsh("undefine", name)
		}
	}
	if egress.HelperAvailable() {
		_, _ = egress.HelperDel(name)
	}
	if err := os.RemoveAll(vmDir(name)); err != nil {
		return err
	}
	if err := os.Remove(metaPath(name)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// ResetVM recreates a fresh disk while preserving the VM configuration and volumes.
func ResetVM(old Meta) (Meta, error) {
	vols := append([]Volume(nil), old.Volumes...)
	extra := append([]string(nil), old.ExtraSSHKeys...)
	if extra == nil {
		extra = []string{}
	}
	if vols == nil {
		vols = []Volume{}
	}
	baseName, err := CurrentBaseImageName()
	if err != nil {
		return Meta{}, err
	}
	newMeta := Meta{
		Name:            old.Name,
		User:            old.User,
		GUI:             old.GUI,
		Net:             NetConfig{Mode: old.Net.Mode, Domains: append([]string{}, old.Net.Domains...), IPs: append([]string{}, old.Net.IPs...)},
		CPUs:            old.CPUs,
		MemoryMiB:       old.MemoryMiB,
		DiskGiB:         old.DiskGiB,
		MAC:             RandomMAC(),
		UUID:            newUUID(),
		ExtraSSHKeys:    extra,
		Volumes:         vols,
		BaseImage:       baseName,
		ConsolePassword: old.ConsolePassword,
		Keymap:          old.Keymap,
		Artex:           old.Artex,
		Created:         NowISO(),
	}
	if newMeta.User == "" {
		newMeta.User = DefaultUser
	}
	if newMeta.Keymap == "" {
		newMeta.Keymap = DefaultKeymap
	}
	if newMeta.Net.Mode == "" {
		newMeta.Net.Mode = "allow"
	}
	if err := DestroyVM(old); err != nil {
		return Meta{}, err
	}
	if err := CreateVM(newMeta); err != nil {
		return Meta{}, err
	}
	return newMeta, nil
}

// SetNet updates and applies the network policy of a VM.
func SetNet(meta Meta, action string, domainArgs, ipArgs []string) (Meta, error) {
	if strings.EqualFold(action, "show") || strings.EqualFold(action, "status") || strings.EqualFold(action, "info") {
		return meta, nil
	}
	mode, err := NormalizeNetMode(action)
	if err != nil {
		return Meta{}, err
	}
	var domains, ips []string
	if mode == "restricted" {
		domains, err = ValidateDomains(domainArgs)
		if err != nil {
			return Meta{}, err
		}
		ips, err = ValidateIPs(ipArgs)
		if err != nil {
			return Meta{}, err
		}
	} else {
		domains = []string{}
		ips = []string{}
	}
	newMeta := meta
	newMeta.Net = NetConfig{Mode: mode, Domains: domains, IPs: ips}
	if err := ApplyEgress(newMeta); err != nil {
		return Meta{}, err
	}
	if err := SaveMeta(newMeta); err != nil {
		return Meta{}, err
	}
	return newMeta, nil
}

// ListVMInfos returns the live view used by list and the TUI.
func ListVMInfos() []VMInfo {
	metas := ListMeta()
	out := make([]VMInfo, 0, len(metas))
	for _, m := range metas {
		st := DomainState(m.Name)
		ip := ""
		if st == "running" {
			ip = GetVMIP(m.Name)
		}
		mode := m.Net.Mode
		if mode == "" {
			mode = "allow"
		}
		out = append(out, VMInfo{
			Name:      m.Name,
			State:     st,
			GUI:       m.GUI,
			NetMode:   mode,
			CPUs:      m.CPUs,
			MemoryMiB: m.MemoryMiB,
			IP:        ip,
		})
	}
	return out
}

// SSHCommand builds an *exec.Cmd for SSH to the VM (used by CLI and TUI).
func SSHCommand(meta Meta, ip string, command []string, batch bool) (*exec.Cmd, error) {
	args, err := SSHArgs(meta, ip, command, batch)
	if err != nil {
		return nil, err
	}
	return exec.Command("ssh", args...), nil
}

// SpiceURI returns the SPICE URI of a running GUI VM.
func SpiceURI(meta Meta) (string, error) {
	if !meta.GUI {
		return "", fmt.Errorf("%s was created in CLI mode (--cli); recreate it with --gui", meta.Name)
	}
	if DomainState(meta.Name) != "running" {
		return "", fmt.Errorf("%s is not running (./offbox up %s)", meta.Name, meta.Name)
	}
	uri, err := VirshOut("domdisplay", meta.Name)
	if err != nil {
		return "", err
	}
	if uri == "" {
		return "", errors.New("no SPICE display available for this VM")
	}
	return uri, nil
}

// SetupNetwork installs the egress helper, timer and firewalld policy.
func SetupNetwork() error {
	user := os.Getenv("SUDO_USER")
	if user == "" {
		user = os.Getenv("USER")
	}
	if user == "" {
		user = os.Getenv("LOGNAME")
	}
	return SudoBash(SetupScript, user)
}

// CleanupRollback is used by TUI/CLI if needed.
func CleanupRollback(name string) {
	_ = os.RemoveAll(filepath.Join(VMSDir, name))
	_ = os.Remove(metaPath(name))
}
