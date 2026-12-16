// Package egress implements the offbox per-VM network policy helper.
//
// It is shared by the root helper binary (/usr/local/lib/offbox/offbox-net-helper)
// and the unprivileged CLI (which calls the helper through a narrow sudoers rule).
package egress

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	nameRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,40}$`)
	macRe    = regexp.MustCompile(`^([0-9a-f]{2}:){5}[0-9a-f]{2}$`)
	bridgeRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,15}$`)
	domainRe = regexp.MustCompile(`^(?:[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z]{2,63}$`)
)

const (
	// InstalledHelper is the fixed path allowed by /etc/sudoers.d/offbox-egress.
	InstalledHelper = "/usr/local/lib/offbox/offbox-net-helper"
	// LibvirtSubnet is the default libvirt NAT subnet; offbox always uses the
	// libvirt "default" network.
	LibvirtSubnet = "192.168.122.0/24"
	LibvirtBridge = "virbr0"
)

// Config is the egress policy of one VM.
type Config struct {
	Name    string   `json:"name"`
	Mode    string   `json:"mode"`
	MAC     string   `json:"mac"`
	Bridge  string   `json:"bridge"`
	Domains []string `json:"domains"`
	IPs     []string `json:"ips"`
}

func etcDir() string {
	if v := os.Getenv("OFFBOX_NET_ETC"); v != "" {
		return v
	}
	return "/etc/offbox/egress"
}

func stateDir() string {
	if v := os.Getenv("OFFBOX_NET_STATE"); v != "" {
		return v
	}
	return "/var/lib/offbox"
}

func cacheFile() string {
	if v := os.Getenv("OFFBOX_NET_CACHE"); v != "" {
		return v
	}
	return filepath.Join(stateDir(), "dns-cache.json")
}

// NormalizeDomain validates and normalizes one domain name.
func NormalizeDomain(d string) (string, error) {
	d = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(d), "."))
	if len(d) > 253 || !domainRe.MatchString(d) {
		return "", fmt.Errorf("invalid domain: %q", d)
	}
	return d, nil
}

// NormalizeNetwork validates one IPv4 address or CIDR and returns its
// canonical form (network address for CIDRs, bare IP for single addresses).
func NormalizeNetwork(value string) (string, error) {
	v := strings.TrimSpace(value)
	if strings.Contains(v, "/") {
		p, err := netip.ParsePrefix(v)
		if err != nil {
			return "", fmt.Errorf("invalid IP/CIDR: %q", value)
		}
		if !p.Addr().Is4() {
			return "", fmt.Errorf("only IPv4 is supported: %q", value)
		}
		return p.Masked().String(), nil
	}
	a, err := netip.ParseAddr(v)
	if err != nil {
		return "", fmt.Errorf("invalid IP/CIDR: %q", value)
	}
	if !a.Is4() {
		return "", fmt.Errorf("only IPv4 is supported: %q", value)
	}
	return a.String(), nil
}

// ValidateConfig validates and canonicalizes a Config.
// If expectedName is non-empty the config name must match it.
func ValidateConfig(cfg Config, expectedName string) (Config, error) {
	out := Config{}
	if !nameRe.MatchString(cfg.Name) {
		return out, errors.New("invalid VM name")
	}
	if expectedName != "" && cfg.Name != expectedName {
		return out, errors.New("name in JSON does not match command argument")
	}
	if cfg.Mode != "restricted" && cfg.Mode != "none" {
		return out, errors.New("mode must be 'restricted' or 'none'")
	}
	mac := strings.ToLower(strings.TrimSpace(cfg.MAC))
	if !macRe.MatchString(mac) {
		return out, errors.New("invalid MAC address")
	}
	bridge := cfg.Bridge
	if bridge == "" {
		bridge = LibvirtBridge
	}
	if !bridgeRe.MatchString(bridge) {
		return out, errors.New("invalid bridge name")
	}
	if len(cfg.Domains) > 200 {
		return out, errors.New("too many domains (max 200)")
	}
	if len(cfg.IPs) > 500 {
		return out, errors.New("too many IPs/CIDRs (max 500)")
	}
	domains := make([]string, 0, len(cfg.Domains))
	seenD := map[string]bool{}
	for _, d := range cfg.Domains {
		nd, err := NormalizeDomain(d)
		if err != nil {
			return out, err
		}
		if !seenD[nd] {
			seenD[nd] = true
			domains = append(domains, nd)
		}
	}
	ips := make([]string, 0, len(cfg.IPs))
	seenIP := map[string]bool{}
	for _, ip := range cfg.IPs {
		ni, err := NormalizeNetwork(ip)
		if err != nil {
			return out, err
		}
		if !seenIP[ni] {
			seenIP[ni] = true
			ips = append(ips, ni)
		}
	}
	out.Name = cfg.Name
	out.Mode = cfg.Mode
	out.MAC = mac
	out.Bridge = bridge
	out.Domains = domains
	out.IPs = ips
	return out, nil
}

// ResolveDomain returns the sorted IPv4 addresses currently resolved for domain.
func ResolveDomain(domain string) []string {
	ips, err := net.LookupIP(domain)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	out := []string{}
	for _, ip := range ips {
		v4 := ip.To4()
		if v4 == nil {
			continue
		}
		s := v4.String()
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func loadCache() map[string][]string {
	data, err := os.ReadFile(cacheFile())
	if err != nil {
		return map[string][]string{}
	}
	var raw map[string][]string
	if err := json.Unmarshal(data, &raw); err != nil {
		return map[string][]string{}
	}
	out := map[string][]string{}
	for k, vals := range raw {
		var clean []string
		for _, v := range vals {
			if a, err := netip.ParseAddr(v); err == nil && a.Is4() {
				clean = append(clean, a.String())
			}
		}
		out[k] = clean
	}
	return out
}

func saveCache(cache map[string][]string) error {
	data, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(cacheFile())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp := filepath.Join(dir, ".dns-cache.tmp")
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, cacheFile())
}

// RenderNft builds the atomic nftables ruleset for the given configs.
// If resolve is true, domain names are resolved and the DNS cache updated.
func RenderNft(configs []Config, cache map[string][]string, resolve bool) (string, map[string][]string) {
	newCache := make(map[string][]string, len(cache))
	for k, v := range cache {
		newCache[k] = append([]string(nil), v...)
	}
	if resolve {
		for _, cfg := range configs {
			for _, domain := range cfg.Domains {
				if ips := ResolveDomain(domain); len(ips) > 0 {
					newCache[domain] = ips
				}
			}
		}
	}

	type rendered struct {
		cfg      Config
		setName  string
		elements []string
	}
	items := make([]rendered, 0, len(configs))
	setIdx := 0
	for _, cfg := range configs {
		item := rendered{cfg: cfg}
		if cfg.Mode == "restricted" {
			item.setName = fmt.Sprintf("allow4_%d", setIdx)
			setIdx++
			seen := map[string]bool{}
			add := func(s string) {
				if !seen[s] {
					seen[s] = true
					item.elements = append(item.elements, s)
				}
			}
			for _, ip := range cfg.IPs {
				add(ip)
			}
			for _, d := range cfg.Domains {
				for _, ip := range newCache[d] {
					add(ip)
				}
			}
		}
		items = append(items, item)
	}

	var b strings.Builder
	b.WriteString("table inet offbox\n")
	b.WriteString("delete table inet offbox\n")
	b.WriteString("table inet offbox {\n")
	for _, it := range items {
		if it.setName == "" {
			continue
		}
		b.WriteString(fmt.Sprintf("    set %s {\n", it.setName))
		b.WriteString("        type ipv4_addr\n")
		b.WriteString("        flags interval\n")
		b.WriteString("        auto-merge\n")
		if len(it.elements) > 0 {
			b.WriteString("        elements = { " + strings.Join(it.elements, ", ") + " }\n")
		}
		b.WriteString("    }\n")
	}
	b.WriteString("    chain forward {\n")
	b.WriteString("        type filter hook forward priority -10; policy accept;\n")
	for _, it := range items {
		bridge := it.cfg.Bridge
		if bridge == "" {
			bridge = LibvirtBridge
		}
		if it.setName != "" {
			b.WriteString(fmt.Sprintf("        iifname %q ether saddr %s ip daddr @%s accept\n",
				bridge, it.cfg.MAC, it.setName))
		}
		b.WriteString(fmt.Sprintf("        iifname %q ether saddr %s drop\n", bridge, it.cfg.MAC))
	}
	b.WriteString("    }\n")
	// The allowed/restricted decision is made by firewalld's policy; this NAT
	// chain guarantees that VM traffic is masqueraded independent of firewalld
	// reload/policy quirks.
	b.WriteString("    chain postrouting {\n")
	b.WriteString("        type nat hook postrouting priority srcnat; policy accept;\n")
	b.WriteString(fmt.Sprintf("        ip saddr %s oifname != %q masquerade\n", LibvirtSubnet, LibvirtBridge))
	b.WriteString("    }\n")
	b.WriteString("}\n")
	return b.String(), newCache
}

// LoadConfigs loads all valid JSON configs from etcDir.
func LoadConfigs() []Config {
	dir := etcDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") && !strings.HasPrefix(e.Name(), ".") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)
	configs := []Config{}
	for _, name := range files {
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "offbox-net-helper: cannot read %s: %v\n", path, err)
			continue
		}
		var raw Config
		if err := json.Unmarshal(data, &raw); err != nil {
			fmt.Fprintf(os.Stderr, "offbox-net-helper: ignoring invalid config %s: %v\n", path, err)
			continue
		}
		stem := strings.TrimSuffix(name, ".json")
		cfg, err := ValidateConfig(raw, stem)
		if err != nil {
			fmt.Fprintf(os.Stderr, "offbox-net-helper: ignoring invalid config %s: %v\n", path, err)
			continue
		}
		configs = append(configs, cfg)
	}
	return configs
}

func requireRoot() error {
	if os.Geteuid() != 0 {
		return errors.New("offbox-net-helper: must be run as root")
	}
	return nil
}

// ApplyRules reloads the nftables table from the stored configs.
func ApplyRules(resolve bool) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if err := os.MkdirAll(etcDir(), 0o755); err != nil {
		return err
	}
	configs := LoadConfigs()
	cache := loadCache()
	rules, newCache := RenderNft(configs, cache, resolve)
	if resolve {
		if err := saveCache(newCache); err != nil {
			return err
		}
	}
	// Feed the ruleset on stdin instead of writing a file under /run and
	// passing its path to nft: on SELinux hosts the nft_t domain is not
	// allowed to read arbitrary runtime files and would emit getattr alerts.
	cmd := exec.Command("nft", "-f", "-")
	cmd.Stdin = strings.NewReader(rules)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("nft failed: %s", msg)
	}
	ensureDockerForwardRules()
	ensureLibvirtDockerForwardRules()
	fmt.Printf("offbox-net-helper: synced %d egress rule(s)\n", len(configs))
	return nil
}

// ensureDockerForwardRules allows traffic between the libvirt bridge and the
// outside through Docker's DOCKER-USER chain. Docker sets the IPv4 FORWARD
// policy to DROP (its nft table "ip filter"); without these exceptions every
// forwarded VM packet is dropped even when firewalld/libvirt accept it.
// Docker recreates its chains on restart/reboot, so this is idempotent and
// re-run on every sync (systemd timer every 30s and at boot).
func ensureDockerForwardRules() {
	// Handle both nft and legacy iptables backends (Debian/Docker may expose
	// either through alternatives or separate binaries).
	iptables := ""
	for _, candidate := range []string{"iptables", "iptables-nft", "iptables-legacy"} {
		path, err := exec.LookPath(candidate)
		if err != nil {
			continue
		}
		if exec.Command(path, "-w", "-S", "DOCKER-USER").Run() == nil {
			iptables = path
			break
		}
	}
	if iptables == "" {
		return // Docker is not installed/running
	}
	rules := [][]string{
		{"-i", LibvirtBridge, "-j", "ACCEPT"},
		{"-o", LibvirtBridge, "-m", "conntrack", "--ctstate", "RELATED,ESTABLISHED", "-j", "ACCEPT"},
	}
	for _, rule := range rules {
		check := append([]string{"-w", "-C", "DOCKER-USER"}, rule...)
		if exec.Command(iptables, check...).Run() == nil {
			continue
		}
		add := append([]string{"-w", "-I", "DOCKER-USER"}, rule...)
		_ = exec.Command(iptables, add...).Run()
	}
}

const libvirtDockerRuleComment = "offbox-docker-in"

// libvirtDockerRuleScript is the nft rule inserted into libvirt's guest_input
// chain so local Docker/container networks can reach offbox VMs directly. The
// libvirt nftables backend rejects new forwarded connections into its bridges by
// default; firewalld policies run at a later priority and cannot override that
// reject. The rule is re-added by the systemd timer whenever libvirt recreates
// its network table.
func libvirtDockerRuleScript() string {
	return "insert rule ip libvirt_network guest_input " +
		"oifname \"" + LibvirtBridge + "\" " +
		"ip saddr 172.16.0.0/12 ip daddr " + LibvirtSubnet + " " +
		"accept comment \"" + libvirtDockerRuleComment + "\"\n"
}

func ensureLibvirtDockerForwardRules() {
	if _, err := exec.LookPath("nft"); err != nil {
		return
	}
	list := exec.Command("nft", "-a", "list", "chain", "ip", "libvirt_network", "guest_input")
	out, err := list.Output()
	if err != nil {
		return // libvirt nftables network table is not present
	}
	if strings.Contains(string(out), `"`+libvirtDockerRuleComment+`"`) {
		return
	}
	cmd := exec.Command("nft", "-f", "-")
	cmd.Stdin = strings.NewReader(libvirtDockerRuleScript())
	_ = cmd.Run()
}

// StoreConfig writes one VM config atomically.
func StoreConfig(cfg Config) error {
	dir := etcDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	path := filepath.Join(dir, cfg.Name+".json")
	tmp := filepath.Join(dir, "."+cfg.Name+".json.tmp")
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// CmdSet reads a JSON Config from r, stores it and applies rules.
func CmdSet(name string, r io.Reader) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if !nameRe.MatchString(name) {
		return errors.New("invalid name")
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	var raw Config
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("invalid config JSON: %w", err)
	}
	cfg, err := ValidateConfig(raw, name)
	if err != nil {
		return fmt.Errorf("invalid config: %w", err)
	}
	if err := StoreConfig(cfg); err != nil {
		return err
	}
	return ApplyRules(true)
}

// CmdDel removes a VM config and applies rules.
func CmdDel(name string) error {
	if err := requireRoot(); err != nil {
		return err
	}
	if !nameRe.MatchString(name) {
		return errors.New("invalid name")
	}
	path := filepath.Join(etcDir(), name+".json")
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return ApplyRules(true)
}

// CmdSync resolves domains and reloads rules.
func CmdSync() error {
	return ApplyRules(true)
}

// CmdStatus prints the stored configs and current nft table.
func CmdStatus() error {
	configs := LoadConfigs()
	fmt.Printf("configs: %d\n", len(configs))
	for _, cfg := range configs {
		domains := strings.Join(cfg.Domains, ",")
		if domains == "" {
			domains = "-"
		}
		ips := strings.Join(cfg.IPs, ",")
		if ips == "" {
			ips = "-"
		}
		fmt.Printf("- %s mode=%s mac=%s domains=%s ips=%s\n", cfg.Name, cfg.Mode, cfg.MAC, domains, ips)
	}
	if os.Geteuid() == 0 {
		if _, err := exec.LookPath("nft"); err == nil {
			cmd := exec.Command("nft", "list", "table", "inet", "offbox")
			out, err := cmd.CombinedOutput()
			if err != nil {
				fmt.Println("(no nft table loaded)")
			} else {
				fmt.Print(string(out))
			}
		}
	}
	return nil
}

// HelperAvailable reports whether the installed root helper exists.
func HelperAvailable() bool {
	st, err := os.Stat(InstalledHelper)
	return err == nil && !st.IsDir() && st.Mode()&0o111 != 0
}

func hasTTY() bool {
	st, err := os.Stdin.Stat()
	return err == nil && (st.Mode()&os.ModeCharDevice) != 0
}

func callHelper(args []string, stdin string, quiet bool) (string, error) {
	if !HelperAvailable() {
		return "", errors.New("The network helper is not installed. Run first:\n    ./offbox setup")
	}
	run := func(sudoArgs []string) (string, string, error) {
		full := append([]string{}, sudoArgs...)
		full = append(full, InstalledHelper)
		full = append(full, args...)
		c := exec.Command("sudo", full...)
		var out, errb bytes.Buffer
		c.Stdout = &out
		c.Stderr = &errb
		if stdin != "" {
			c.Stdin = strings.NewReader(stdin)
		}
		err := c.Run()
		return out.String(), errb.String(), err
	}
	out, errStr, err := run([]string{"-n"})
	if err != nil {
		low := strings.ToLower(errStr)
		if strings.Contains(low, "password") || strings.Contains(low, "terminal is required") {
			if hasTTY() {
				out, errStr, err = run(nil)
			} else {
				return "", errors.New("passwordless sudo unavailable for the helper. Run: ./offbox setup")
			}
		}
	}
	if err != nil {
		msg := strings.TrimSpace(errStr)
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("network helper failed: %s", msg)
	}
	if !quiet && strings.TrimSpace(out) != "" {
		return strings.TrimSpace(out), nil
	}
	return out, nil
}

// HelperSet sends a restricted/none config to the root helper.
func HelperSet(cfg Config) (string, error) {
	data, err := json.Marshal(cfg)
	if err != nil {
		return "", err
	}
	return callHelper([]string{"set", cfg.Name}, string(data), true)
}

// HelperDel removes a VM config from the root helper.
func HelperDel(name string) (string, error) {
	return callHelper([]string{"del", name}, "", true)
}

// HelperStatus returns `offbox-net-helper status` output.
func HelperStatus() (string, error) {
	return callHelper([]string{"status"}, "", true)
}
