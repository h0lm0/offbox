package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// ToolProfile is a named set of packages installed inside a running Fedora VM.
type ToolProfile struct {
	Name        string   `json:"name"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Packages    []string `json:"packages,omitempty"`
	Pipx        []string `json:"pipx,omitempty"`
	RootCmds    []string `json:"root_cmds,omitempty"`
}

var toolPackageRe = regexp.MustCompile(`^[a-z0-9][a-z0-9+_.-]{0,63}$`)

// ToolProfiles returns the built-in tool profiles available via `offbox tools`.
func ToolProfiles() []ToolProfile {
	return []ToolProfile{
		{
			Name:        "ad",
			Title:       "Active Directory",
			Description: "Kerberos/LDAP/SMB clients, Impacket, Certipy and evil-winrm",
			Packages:    []string{"krb5-workstation", "samba-client", "openldap-clients", "ruby", "ruby-devel"},
			Pipx:        []string{"impacket", "certipy-ad"},
			RootCmds:    []string{"gem install --no-document evil-winrm"},
		},
		{
			Name:        "web",
			Title:       "Web application testing",
			Description: "ffuf, gobuster, whatweb and sqlmap",
			Packages:    []string{"ffuf", "gobuster", "whatweb"},
			Pipx:        []string{"sqlmap"},
		},
		{
			Name:        "network",
			Title:       "Network / MITM",
			Description: "Wireshark CLI (tshark), SNMP tools, tcpdump and mitm6",
			Packages:    []string{"wireshark-cli", "net-snmp-utils", "tcpdump"},
			Pipx:        []string{"mitm6"},
		},
		{
			Name:        "cracking",
			Title:       "Password cracking",
			Description: "John the Ripper and Hydra (hashcat is already in the image)",
			Packages:    []string{"john", "hydra"},
		},
	}
}

// ResolveToolSelection turns profile names and raw Fedora package names into
// a deduplicated installation request.
func ResolveToolSelection(items []string) ([]ToolProfile, []string, error) {
	profiles := map[string]ToolProfile{}
	for _, p := range ToolProfiles() {
		profiles[p.Name] = p
	}
	var selected []ToolProfile
	seenProfiles := map[string]bool{}
	var packages []string
	seenPkg := map[string]bool{}
	addPkg := func(pkg string) {
		if !seenPkg[pkg] {
			seenPkg[pkg] = true
			packages = append(packages, pkg)
		}
	}
	if len(items) == 0 {
		return nil, nil, errors.New("no profile or package specified (see: offbox tools list)")
	}
	for _, item := range items {
		name := strings.ToLower(strings.TrimSpace(item))
		if name == "" {
			continue
		}
		if name == "all" {
			for _, p := range ToolProfiles() {
				if !seenProfiles[p.Name] {
					seenProfiles[p.Name] = true
					selected = append(selected, p)
				}
				for _, pkg := range p.Packages {
					addPkg(pkg)
				}
			}
			continue
		}
		if p, ok := profiles[name]; ok {
			if !seenProfiles[name] {
				seenProfiles[name] = true
				selected = append(selected, p)
			}
			for _, pkg := range p.Packages {
				addPkg(pkg)
			}
			continue
		}
		if !toolPackageRe.MatchString(name) {
			return nil, nil, fmt.Errorf("unknown profile or invalid package name: %q", item)
		}
		addPkg(name)
	}
	return selected, packages, nil
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func buildToolScript(selected []ToolProfile, packages []string) string {
	var b strings.Builder
	b.WriteString("set -e\n")
	pkgs := append([]string{}, packages...)
	seen := map[string]bool{}
	for _, p := range pkgs {
		seen[p] = true
	}
	for _, prof := range selected {
		for _, pkg := range prof.Packages {
			if !seen[pkg] {
				seen[pkg] = true
				pkgs = append(pkgs, pkg)
			}
		}
	}
	if len(pkgs) > 0 {
		quoted := make([]string, len(pkgs))
		for i, p := range pkgs {
			quoted[i] = shellSingleQuote(p)
		}
		fmt.Fprintf(&b, "sudo dnf install -y --setopt=install_weak_deps=False %s\n", strings.Join(quoted, " "))
	}
	var pipxPkgs []string
	seenPipx := map[string]bool{}
	seenCmds := map[string]bool{}
	var rootCmds []string
	for _, prof := range selected {
		for _, p := range prof.Pipx {
			if !seenPipx[p] {
				seenPipx[p] = true
				pipxPkgs = append(pipxPkgs, p)
			}
		}
		for _, cmd := range prof.RootCmds {
			if !seenCmds[cmd] {
				seenCmds[cmd] = true
				rootCmds = append(rootCmds, cmd)
			}
		}
	}
	for _, p := range pipxPkgs {
		if !toolPackageRe.MatchString(p) {
			continue
		}
		q := shellSingleQuote(p)
		fmt.Fprintf(&b, "sudo env PIPX_HOME=/opt/pipx PIPX_BIN_DIR=/usr/local/bin pipx install %s >/dev/null 2>&1 || sudo env PIPX_HOME=/opt/pipx PIPX_BIN_DIR=/usr/local/bin pipx upgrade %s\n", q, q)
	}
	for _, cmd := range rootCmds {
		fmt.Fprintf(&b, "sudo bash -c %s\n", shellSingleQuote(cmd))
	}
	return b.String()
}

// StreamVMScript runs a shell script in the VM over SSH and streams output.
func StreamVMScript(meta Meta, ip, script string, timeout time.Duration, out io.Writer) error {
	args, err := SSHArgs(meta, ip, []string{script}, true)
	if err != nil {
		return err
	}
	ctx := context.Background()
	var cancel context.CancelFunc
	if timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, "ssh", args...)
	if out != nil {
		cmd.Stdout = out
		cmd.Stderr = out
	}
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("remote command timed out after %.0fs", timeout.Seconds())
		}
		return err
	}
	return nil
}

// InstallTools installs profiles/packages inside a running VM and streams the
// package-manager output to out.
func InstallTools(meta Meta, items []string, out io.Writer) error {
	if DomainState(meta.Name) != "running" {
		return fmt.Errorf("%s is not running (./offbox up %s)", meta.Name, meta.Name)
	}
	ip := GetVMIP(meta.Name)
	if ip == "" {
		var err error
		ip, _, err = WaitForSSH(meta, 60*time.Second)
		if err != nil {
			return err
		}
	}
	selected, packages, err := ResolveToolSelection(items)
	if err != nil {
		return err
	}
	script := buildToolScript(selected, packages)
	if out != nil {
		var names []string
		for _, p := range selected {
			names = append(names, p.Name)
		}
		if len(packages) > 0 {
			names = append(names, packages...)
		}
		fmt.Fprintf(out, "[+] installing tools in %s (%s)\n", meta.Name, strings.Join(names, ", "))
	}
	if err := StreamVMScript(meta, ip, script, 20*time.Minute, out); err != nil {
		return fmt.Errorf("tool installation failed in %s: %w", meta.Name, err)
	}
	if out != nil {
		fmt.Fprintf(out, "[+] tools installed in %s (reconnect SSH to pick up new PATH entries)\n", meta.Name)
	}
	return nil
}
