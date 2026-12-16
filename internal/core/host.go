package core

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// DistroInfo describes the host Linux distribution and package manager.
type DistroInfo struct {
	ID         string   `json:"id"`
	Like       string   `json:"like,omitempty"`
	PrettyName string   `json:"pretty_name"`
	Family     string   `json:"family"`
	Manager    string   `json:"manager"`
	Required   []string `json:"required"`
	Optional   []string `json:"optional"`
}

// DetectDistro reads /etc/os-release and selects host package lists.
func DetectDistro() (DistroInfo, error) {
	info := DistroInfo{}
	file, err := os.Open("/etc/os-release")
	if err != nil {
		return info, err
	}
	defer file.Close()
	vals := map[string]string{}
	sc := bufio.NewScanner(file)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		v = strings.Trim(v, "\"'")
		vals[k] = v
	}
	info.ID = strings.ToLower(vals["ID"])
	info.Like = strings.ToLower(vals["ID_LIKE"])
	info.PrettyName = vals["PRETTY_NAME"]
	ids := info.ID + " " + info.Like
	switch {
	case strings.Contains(ids, "fedora") || strings.Contains(ids, "rhel"):
		info.Family = "fedora"
		info.Manager = "dnf"
		info.Required = []string{
			"libvirt-daemon-driver-qemu", "libvirt-client", "qemu-kvm", "qemu-img",
			"qemu-system-x86-core", "genisoimage", "xorriso", "guestfs-tools",
			"libguestfs-appliance", "supermin", "openssh-clients", "curl",
			"nftables", "iproute2", "virtiofsd",
		}
		info.Optional = []string{"iptables-nft", "spice-gtk-tools", "virt-viewer"}
	case strings.Contains(ids, "debian") || strings.Contains(ids, "ubuntu"):
		info.Family = "debian"
		info.Manager = "apt-get"
		info.Required = []string{
			"libvirt-daemon-system", "libvirt-clients", "qemu-system-x86", "qemu-utils",
			"genisoimage", "xorriso", "libguestfs-tools", "openssh-client", "curl",
			"nftables", "iproute2", "sudo",
		}
		info.Optional = []string{"virtiofsd", "iptables", "spice-client-gtk", "virt-viewer"}
	case strings.Contains(ids, "arch"):
		info.Family = "arch"
		info.Manager = "pacman"
		info.Required = []string{
			"libvirt", "qemu-full", "cdrtools", "xorriso", "libguestfs",
			"nftables", "openssh", "curl", "iproute2", "sudo",
		}
		info.Optional = []string{"virtiofsd", "iptables-nft", "spice-gtk", "virt-viewer"}
	case strings.Contains(ids, "suse") || strings.Contains(ids, "opensuse"):
		info.Family = "suse"
		info.Manager = "zypper"
		info.Required = []string{
			"libvirt", "libvirt-client", "qemu-kvm", "qemu-tools", "genisoimage",
			"xorriso", "guestfs-tools", "nftables", "iproute2", "openssh", "curl", "sudo",
		}
		info.Optional = []string{"virtiofsd", "iptables", "spice-gtk", "virt-viewer"}
	default:
		return info, fmt.Errorf("unsupported distribution %q (families: fedora, debian/ubuntu, arch, suse)", info.PrettyName)
	}
	if _, ok := LookPath(info.Manager); !ok {
		return info, fmt.Errorf("package manager %q not found for %s", info.Manager, info.PrettyName)
	}
	return info, nil
}

// PackageCommand returns the install command for the detected package manager.
func (d DistroInfo) PackageCommand(pkgs []string) []string {
	switch d.Manager {
	case "dnf":
		return append([]string{"dnf", "install", "-y", "--setopt=install_weak_deps=False"}, pkgs...)
	case "apt-get":
		return append([]string{"apt-get", "install", "-y"}, pkgs...)
	case "pacman":
		return append([]string{"pacman", "-S", "--needed", "--noconfirm"}, pkgs...)
	case "zypper":
		return append([]string{"zypper", "--non-interactive", "install"}, pkgs...)
	default:
		return nil
	}
}

// InstallHostDeps runs the distro package manager via sudo to install required
// packages, then attempts optional packages without failing the whole run.
func InstallHostDeps(d DistroInfo) error {
	if len(d.Required) == 0 {
		return errors.New("no package list available")
	}
	var args []string
	switch d.Manager {
	case "dnf":
		args = append([]string{"dnf", "install", "-y", "--setopt=install_weak_deps=False"}, d.Required...)
	case "apt-get":
		update := exec.Command("sudo", "apt-get", "update")
		update.Stdin, update.Stdout, update.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := update.Run(); err != nil {
			return fmt.Errorf("apt-get update failed: %w", err)
		}
		args = append([]string{"apt-get", "install", "-y"}, d.Required...)
	case "pacman":
		args = append([]string{"pacman", "-S", "--needed", "--noconfirm"}, d.Required...)
	case "zypper":
		args = append([]string{"zypper", "--non-interactive", "install"}, d.Required...)
	default:
		return fmt.Errorf("unsupported package manager %s", d.Manager)
	}
	cmd := exec.Command("sudo", args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s install failed: %w", d.Manager, err)
	}
	for _, pkg := range d.Optional {
		var optArgs []string
		switch d.Manager {
		case "dnf":
			optArgs = []string{"dnf", "install", "-y", pkg}
		case "apt-get":
			optArgs = []string{"apt-get", "install", "-y", pkg}
		case "pacman":
			optArgs = []string{"pacman", "-S", "--needed", "--noconfirm", pkg}
		case "zypper":
			optArgs = []string{"zypper", "--non-interactive", "install", pkg}
		}
		oc := exec.Command("sudo", optArgs...)
		oc.Stdin, oc.Stdout, oc.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := oc.Run(); err != nil {
			fmt.Fprintf(os.Stderr, "[!] optional package %s not installed (%s)\n", pkg, d.Manager)
		}
	}
	return nil
}

// UninstallNetwork removes offbox host firewall/helper integration while
// keeping VM state, images and volumes.
func UninstallNetwork() error {
	if _, err := os.Stat(UninstallScript); err != nil {
		return fmt.Errorf("uninstall script not found: %s", UninstallScript)
	}
	user := os.Getenv("SUDO_USER")
	if user == "" {
		user = os.Getenv("USER")
	}
	if user == "" {
		user = os.Getenv("LOGNAME")
	}
	return SudoBash(UninstallScript, user)
}

// CurrentUser returns the invoking user name for sudo/helper operations.
func CurrentUser() string {
	if u := os.Getenv("SUDO_USER"); u != "" {
		return u
	}
	if u := os.Getenv("USER"); u != "" {
		return u
	}
	return os.Getenv("LOGNAME")
}
