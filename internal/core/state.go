package core

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ncnlvp/offbox/internal/egress"
)

// NowISO returns the current UTC timestamp.
func NowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// ValidateDomains parses comma-separated domain arguments.
func ValidateDomains(values []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, raw := range values {
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			d, err := egress.NormalizeDomain(part)
			if err != nil {
				return nil, fmt.Errorf("invalid domain: %q", part)
			}
			if !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
		}
	}
	return out, nil
}

// ValidateIPs parses comma-separated IP/CIDR arguments.
func ValidateIPs(values []string) ([]string, error) {
	out := []string{}
	seen := map[string]bool{}
	for _, raw := range values {
		for _, part := range strings.Split(raw, ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			ip, err := egress.NormalizeNetwork(part)
			if err != nil {
				return nil, fmt.Errorf("invalid IP/CIDR: %q", part)
			}
			if !seen[ip] {
				seen[ip] = true
				out = append(out, ip)
			}
		}
	}
	return out, nil
}

// LoadMeta loads the state file of one VM.
func LoadMeta(name string) (Meta, error) {
	if err := ensureInit(); err != nil {
		return Meta{}, err
	}
	path := metaPath(name)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Meta{}, fmt.Errorf("unknown VM: %s (see ./offbox list)", name)
		}
		return Meta{}, err
	}
	var m Meta
	if err := json.Unmarshal(data, &m); err != nil {
		return Meta{}, fmt.Errorf("corrupted state for %s: %v", name, err)
	}
	if m.Net.Mode == "" {
		m.Net.Mode = "allow"
	}
	if m.User == "" {
		m.User = DefaultUser
	}
	if m.Keymap == "" {
		m.Keymap = DefaultKeymap
	}
	if m.CPUs == 0 {
		m.CPUs = DefaultVCPUs
	}
	if m.MemoryMiB == 0 {
		m.MemoryMiB = DefaultMemoryMiB
	}
	if m.DiskGiB == 0 {
		m.DiskGiB = DefaultDiskGiB
	}
	return m, nil
}

// SaveMeta writes the VM state file atomically.
func SaveMeta(m Meta) error {
	if err := ensureInit(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	path := metaPath(m.Name)
	tmp := filepath.Join(VMSDir, "."+m.Name+".json.tmp")
	mode := os.FileMode(0o644)
	if m.ConsolePassword != "" {
		// The console password is needed by cloud-init in clear text; keep the
		// state file private when one is configured.
		mode = 0o600
	}
	if err := os.WriteFile(tmp, append(data, '\n'), mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}

// ListMeta returns all VM metadata sorted by name.
func ListMeta() []Meta {
	if err := ensureInit(); err != nil {
		return nil
	}
	entries, err := os.ReadDir(VMSDir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, strings.TrimSuffix(e.Name(), ".json"))
		}
	}
	sort.Strings(names)
	var out []Meta
	for _, n := range names {
		if m, err := LoadMeta(n); err == nil {
			out = append(out, m)
		}
	}
	return out
}

// ProjectKey ensures the project SSH key pair exists and returns key path and public key.
func ProjectKey() (string, string, error) {
	if err := ensureInit(); err != nil {
		return "", "", err
	}
	key := filepath.Join(KeysDir, "id_ed25519")
	pub := key + ".pub"
	if _, err := os.Stat(key); err != nil {
		if _, berr := os.Stat(pub); berr == nil {
			_ = os.Remove(pub)
		}
		res, err := RunCapture("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "offbox", "-f", key)
		if err != nil {
			return "", "", resultError("SSH key generation", res, err)
		}
		_ = os.Chmod(key, 0o600)
	}
	data, err := os.ReadFile(pub)
	if err != nil {
		return "", "", err
	}
	return key, strings.TrimSpace(string(data)), nil
}

var pubKeyRe = regexp.MustCompile(`^(ssh-(ed25519|rsa)|ecdsa-sha2-nistp(256|384|521)|sk-ssh-ed25519@openssh\.com|sk-ecdsa-sha2-nistp256@openssh\.com) `)

// ReadSSHPublicKeys reads one or more authorized_keys-style public key lines.
func ReadSSHPublicKeys(path string) ([]string, error) {
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, fmt.Errorf("public key file not found: %s", path)
	}
	var keys []string
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if !pubKeyRe.MatchString(line) {
			return nil, fmt.Errorf("invalid SSH public key in %s", path)
		}
		keys = append(keys, line)
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("no public key found in %s", path)
	}
	return keys, nil
}

// ReadExtraSSHKeys reads additional public keys from a file.
func ReadExtraSSHKeys(path string) ([]string, error) {
	if path == "" {
		return nil, nil
	}
	return ReadSSHPublicKeys(path)
}

// RandomMAC generates a unique libvirt MAC address.
func RandomMAC() string {
	used := map[string]bool{}
	for _, m := range ListMeta() {
		used[strings.ToLower(m.MAC)] = true
	}
	for {
		buf := make([]byte, 3)
		_, _ = rand.Read(buf)
		mac := fmt.Sprintf("52:54:00:%02x:%02x:%02x", buf[0], buf[1], buf[2])
		if !used[mac] {
			return mac
		}
	}
}

// DomainExists reports whether a libvirt domain exists.
func DomainExists(name string) bool {
	res, err := Virsh("dominfo", name)
	return err == nil && res.ExitCode == 0
}

// DomainState returns the virsh domstate or "absent".
func DomainState(name string) string {
	if !DomainExists(name) {
		return "absent"
	}
	out, err := VirshOut("domstate", name)
	if err != nil {
		return "absent"
	}
	if out == "" {
		return "absent"
	}
	return out
}

func parseInfoField(out, key string) string {
	prefix := strings.ToLower(key) + ":"
	for _, line := range strings.Split(out, "\n") {
		low := strings.ToLower(strings.TrimSpace(line))
		if strings.HasPrefix(low, prefix) {
			return strings.TrimSpace(line[len(key)+1:])
		}
	}
	return ""
}

// EnsureDefaultNetwork makes sure the libvirt default network is active.
func EnsureDefaultNetwork() (bool, error) {
	res, err := Virsh("net-info", "default")
	if err != nil || res.ExitCode != 0 {
		return false, errors.New("libvirt network 'default' not found. Create/start it (virt-host-validate qemu, virsh net-start default).")
	}
	active := strings.EqualFold(parseInfoField(res.Stdout, "Active"), "yes")
	if active {
		return false, nil
	}
	if _, err := Virsh("net-start", "default"); err != nil {
		return false, err
	}
	return true, nil
}

// DefaultBridge returns the bridge name of libvirt network default.
func DefaultBridge() string {
	res, err := Virsh("net-info", "default")
	if err == nil && res.ExitCode == 0 {
		if b := parseInfoField(res.Stdout, "Bridge"); b != "" {
			return b
		}
	}
	return "virbr0"
}

type qemuImgInfo struct {
	VirtualSize int64 `json:"virtual-size"`
}

// QemuVirtualSize returns the virtual size in bytes of a qcow2 image.
func QemuVirtualSize(path string) (int64, error) {
	res, err := RunCapture("qemu-img", "info", "--output=json", path)
	if err != nil {
		return 0, resultError("qemu-img info", res, err)
	}
	var info qemuImgInfo
	if err := json.Unmarshal([]byte(res.Stdout), &info); err != nil {
		return 0, fmt.Errorf("unreadable qemu-img info for %s", path)
	}
	return info.VirtualSize, nil
}

// GetVMIP returns the IPv4 address of a running VM via lease or qemu-ga.
func GetVMIP(name string) string {
	if res, err := Virsh("domifaddr", name, "--source", "lease"); err == nil && res.ExitCode == 0 {
		re := regexp.MustCompile(`\bipv4\s+(\d+\.\d+\.\d+\.\d+)(?:/\d+)?`)
		for _, line := range strings.Split(res.Stdout, "\n") {
			if m := re.FindStringSubmatch(line); len(m) > 1 {
				return m[1]
			}
		}
	}
	if res, err := Virsh("qemu-agent-command", name, `{"execute":"guest-network-get-interfaces"}`); err == nil && res.ExitCode == 0 {
		var parsed struct {
			Return []struct {
				Name        string `json:"name"`
				IPAddresses []struct {
					Type    string `json:"ip-address-type"`
					Address string `json:"ip-address"`
				} `json:"ip-addresses"`
			} `json:"return"`
		}
		if json.Unmarshal([]byte(res.Stdout), &parsed) == nil {
			for _, iface := range parsed.Return {
				if iface.Name == "lo" {
					continue
				}
				for _, addr := range iface.IPAddresses {
					if addr.Type == "ipv4" && addr.Address != "" && !strings.HasPrefix(addr.Address, "127.") {
						return addr.Address
					}
				}
			}
		}
	}
	return ""
}

// SSHArgs builds the ssh argument list (without the binary name) for a VM.
func SSHArgs(meta Meta, ip string, command []string, batch bool) ([]string, error) {
	key, _, err := ProjectKey()
	if err != nil {
		return nil, err
	}
	user := meta.User
	if user == "" {
		user = DefaultUser
	}
	args := []string{
		"-i", key,
		"-o", "IdentitiesOnly=yes",
		"-o", "UserKnownHostsFile=" + KnownHosts,
		"-o", "StrictHostKeyChecking=no",
		"-o", "LogLevel=ERROR",
		"-o", "ConnectTimeout=3",
	}
	if batch {
		args = append(args, "-o", "BatchMode=yes")
	}
	args = append(args, user+"@"+ip)
	args = append(args, command...)
	return args, nil
}
