package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SelfTestOpts configures RunSelfTest.
type SelfTestOpts struct {
	Name     string
	Keep     bool
	Timeout  time.Duration
	Progress func(string)
}

func selftestSSH(meta Meta, ip, script string, timeout time.Duration) (string, error) {
	args, err := SSHArgs(meta, ip, []string{script}, true)
	if err != nil {
		return "", err
	}
	res, err := RunCmd("ssh", args, RunOpts{Timeout: timeout})
	if err != nil {
		msg := strings.TrimSpace(res.Stdout)
		if msg == "" {
			msg = strings.TrimSpace(res.Stderr)
		}
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("selftest command failed: %s", msg)
	}
	return strings.TrimSpace(res.Stdout), nil
}

// RunSelfTest exercises a disposable VM end-to-end: create/start, tools,
// Tor, wordlists, volumes (rw/ro), outbound network and reset.
func RunSelfTest(opts SelfTestOpts) error {
	if err := ensureInit(); err != nil {
		return err
	}
	logp := func(msg string) {
		if opts.Progress != nil {
			opts.Progress(msg)
		}
	}
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 8 * time.Minute
	}
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = fmt.Sprintf("offbox-selftest-%d", time.Now().Unix()%1000000)
	}
	if err := ValidateName(name); err != nil {
		return err
	}
	if _, err := os.Stat(metaPath(name)); err == nil {
		return fmt.Errorf("VM %s already exists; choose another --name", name)
	}
	if DomainExists(name) {
		return fmt.Errorf("libvirt domain %s already exists; choose another --name", name)
	}
	if _, err := CurrentBaseImage(); err != nil {
		return errors.New("golden image missing; run ./offbox build first")
	}
	tmpRoot, err := os.MkdirTemp(StateDir, ".selftest-*")
	if err != nil {
		return err
	}
	rwDir := filepath.Join(tmpRoot, "rw")
	roDir := filepath.Join(tmpRoot, "ro")
	if err := os.MkdirAll(rwDir, 0o755); err != nil {
		_ = os.RemoveAll(tmpRoot)
		return err
	}
	if err := os.MkdirAll(roDir, 0o755); err != nil {
		_ = os.RemoveAll(tmpRoot)
		return err
	}
	defer os.RemoveAll(tmpRoot)

	logp(fmt.Sprintf("creating disposable VM %s (with rw/ro test volumes)", name))
	meta, err := BuildMeta(CreateOpts{
		Name:    name,
		Net:     "allow",
		User:    DefaultUser,
		Volumes: []string{rwDir + ":/mnt/offbox-selftest-rw:rw", roDir + ":/mnt/offbox-selftest-ro:ro"},
	})
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup && (DomainExists(meta.Name) || metaPathExists(meta.Name)) {
			_ = DestroyVM(meta)
		}
	}()
	if err := CreateVM(meta); err != nil {
		return err
	}
	res, err := StartVM(meta)
	if err != nil {
		return fmt.Errorf("start failed: %w", err)
	}
	ip := res.IP
	logp(fmt.Sprintf("VM started in %.1fs at %s; validating toolset, Tor, wordlists, volumes and network", res.Duration.Seconds(), ip))

	baseCheck := `set -e
missing=""
for c in nmap nxc nuclei naabu httpx subfinder searchsploit msfconsole go gcc g++ python3 tor torsocks proxychains4 hashcat docker; do
  if ! command -v "$c" >/dev/null 2>&1; then missing="$missing $c"; fi
done
if [ -n "$missing" ]; then echo "missing commands:$missing"; exit 1; fi
test -s /usr/share/wordlists/rockyou.txt || { echo "rockyou missing"; exit 1; }
test -d /usr/share/seclists/Discovery || { echo "SecLists missing"; exit 1; }
systemctl is-active --quiet tor || { echo "tor service not active"; exit 1; }
systemctl is-active --quiet docker || { echo "docker service not active"; exit 1; }
docker info >/dev/null 2>&1 || { echo "docker daemon not working"; exit 1; }
docker compose version >/dev/null 2>&1 || { echo "docker compose not available"; exit 1; }
grep -qx 'KEYMAP=fr' /etc/vconsole.conf || { echo "default fr console keymap missing"; exit 1; }
grep -q 'XkbLayout.*"fr"' /etc/X11/xorg.conf.d/00-keyboard.conf || { echo "default fr X11 keymap missing"; exit 1; }
hashcat -I >/tmp/offbox-hashcat.txt 2>&1 || true
grep -qi 'CPU' /tmp/offbox-hashcat.txt || { echo "hashcat OpenCL CPU backend not detected"; cat /tmp/offbox-hashcat.txt; exit 1; }
mountpoint -q /mnt/offbox-selftest-rw || { echo "rw volume not mounted"; exit 1; }
mountpoint -q /mnt/offbox-selftest-ro || { echo "ro volume not mounted"; exit 1; }
touch /mnt/offbox-selftest-rw/selftest-marker
if touch /mnt/offbox-selftest-ro/selftest-marker 2>/dev/null; then echo "ro volume is writable"; exit 1; fi
curl -fsS --max-time 25 https://example.com -o /dev/null || { echo "outbound HTTPS failed"; exit 1; }
echo SELFTEST_OK
`
	out, err := selftestSSH(meta, ip, baseCheck, 90*time.Second)
	if err != nil {
		return err
	}
	if !strings.Contains(out, "SELFTEST_OK") {
		return fmt.Errorf("unexpected selftest output: %s", out)
	}
	logp("toolset, Docker, keymap, Tor, wordlists, volumes, hashcat OpenCL and network OK")

	logp("testing reset (fresh disk, volumes preserved)")
	if _, err := selftestSSH(meta, ip, "touch /tmp/offbox-selftest-reset-marker", 20*time.Second); err != nil {
		return err
	}
	if _, err := StopVM(meta, false, 45*time.Second); err != nil {
		return fmt.Errorf("stopping before reset: %w", err)
	}
	newMeta, err := ResetVM(meta)
	if err != nil {
		return fmt.Errorf("reset failed: %w", err)
	}
	meta = newMeta
	res, err = StartVM(meta)
	if err != nil {
		return fmt.Errorf("start after reset failed: %w", err)
	}
	resetCheck := `set -e
if [ -e /tmp/offbox-selftest-reset-marker ]; then echo "disk was not reset"; exit 1; fi
test -f /mnt/offbox-selftest-rw/selftest-marker || { echo "rw volume did not persist across reset"; exit 1; }
echo RESET_OK
`
	out, err = selftestSSH(meta, res.IP, resetCheck, 45*time.Second)
	if err != nil {
		return err
	}
	if !strings.Contains(out, "RESET_OK") {
		return fmt.Errorf("unexpected reset output: %s", out)
	}
	logp("reset OK (fresh overlay, shared volume preserved)")

	if opts.Keep {
		cleanup = false
		logp(fmt.Sprintf("selftest passed; VM %s kept (destroy with ./offbox destroy %s)", meta.Name, meta.Name))
		return nil
	}
	cleanup = false
	if err := DestroyVM(meta); err != nil {
		return fmt.Errorf("selftest passed but cleanup failed for %s: %w", meta.Name, err)
	}
	logp(fmt.Sprintf("selftest passed; temporary VM %s destroyed", meta.Name))
	return nil
}

func metaPathExists(name string) bool {
	_, err := os.Stat(metaPath(name))
	return err == nil
}
