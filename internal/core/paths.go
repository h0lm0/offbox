package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

const (
	StockImageName    = "Fedora-Cloud-Base-Generic-44-1.7.x86_64.qcow2"
	DefaultUser       = "pwn"
	DefaultKeymap     = "fr"
	DefaultVCPUs      = 2
	DefaultMemoryMiB  = 4096
	DefaultDiskGiB    = 20
	DefaultLibvirtURI = "qemu:///system"
	KnownHosts        = "/dev/null"
)

var (
	Root              string
	CacheDir          string
	StateDir          string
	VMSDir            string
	KeysDir           string
	VolumesDir        string
	BuildDir          string
	StockImage        string
	ProvisionDir      string
	DownloadScript    string
	SetupScript       string
	UninstallScript   string
	KnownHostsDefault = KnownHosts

	NameRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,40}$`)
	DomainRe = regexp.MustCompile(`^(?:[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?\.)+[A-Za-z]{2,63}$`)
	UserRe   = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
	KeymapRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,31}$`)

	initOnce sync.Once
	initErr  error
)

// LibvirtURI returns the libvirt connection URI (OFFBOX_LIBVIRT_URI override).
func LibvirtURI() string {
	if v := os.Getenv("OFFBOX_LIBVIRT_URI"); v != "" {
		return v
	}
	return DefaultLibvirtURI
}

// Init locates the project root and ensures local state directories exist.
func Init() error {
	initOnce.Do(func() {
		root := os.Getenv("OFFBOX_ROOT")
		explicitRoot := root != ""
		installed := false
		if root == "" {
			exe, err := os.Executable()
			if err == nil {
				if resolved, err2 := filepath.EvalSymlinks(exe); err2 == nil {
					exe = resolved
				}
				dir := filepath.Dir(exe)
				candidate := dir
				if filepath.Base(dir) == "bin" {
					candidate = filepath.Dir(dir)
				}
				if _, err := os.Stat(filepath.Join(candidate, "provision")); err == nil {
					root = candidate
				} else if filepath.Base(dir) == "bin" {
					// System install: PREFIX/bin/offbox with data in PREFIX/share/offbox.
					share := filepath.Join(filepath.Dir(dir), "share", "offbox")
					if _, err := os.Stat(filepath.Join(share, "provision")); err == nil {
						root = share
						installed = true
					}
				}
				if root == "" {
					if cwd, err2 := os.Getwd(); err2 == nil {
						if _, err3 := os.Stat(filepath.Join(cwd, "provision")); err3 == nil {
							root = cwd
						}
					}
				}
			}
		}
		if root == "" {
			cwd, err := os.Getwd()
			if err != nil {
				initErr = err
				return
			}
			root = cwd
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			initErr = err
			return
		}
		Root = abs
		installed = installed && !explicitRoot
		if installed {
			StateDir = os.Getenv("OFFBOX_STATE_DIR")
			if StateDir == "" {
				if v := os.Getenv("XDG_STATE_HOME"); v != "" {
					StateDir = filepath.Join(v, "offbox")
				} else if home, err := os.UserHomeDir(); err == nil {
					StateDir = filepath.Join(home, ".local", "state", "offbox")
				}
			}
			CacheDir = os.Getenv("OFFBOX_CACHE_DIR")
			if CacheDir == "" {
				if v := os.Getenv("XDG_CACHE_HOME"); v != "" {
					CacheDir = filepath.Join(v, "offbox")
				} else if home, err := os.UserHomeDir(); err == nil {
					CacheDir = filepath.Join(home, ".cache", "offbox")
				}
			}
		} else {
			StateDir = os.Getenv("OFFBOX_STATE_DIR")
			if StateDir == "" {
				StateDir = filepath.Join(abs, ".state")
			}
			CacheDir = os.Getenv("OFFBOX_CACHE_DIR")
			if CacheDir == "" {
				CacheDir = filepath.Join(abs, ".cache")
			}
		}
		if StateDir == "" || CacheDir == "" {
			initErr = errors.New("cannot determine offbox state/cache directories (set OFFBOX_STATE_DIR/OFFBOX_CACHE_DIR)")
			return
		}
		StateDir, err = filepath.Abs(StateDir)
		if err != nil {
			initErr = err
			return
		}
		CacheDir, err = filepath.Abs(CacheDir)
		if err != nil {
			initErr = err
			return
		}
		VMSDir = filepath.Join(StateDir, "vms")
		KeysDir = filepath.Join(StateDir, "keys")
		VolumesDir = filepath.Join(StateDir, "volumes")
		BuildDir = filepath.Join(StateDir, "build")
		StockImage = filepath.Join(CacheDir, StockImageName)
		ProvisionDir = filepath.Join(Root, "provision")
		DownloadScript = filepath.Join(Root, "scripts", "download-fedora-image.sh")
		SetupScript = filepath.Join(Root, "scripts", "setup-egress.sh")
		UninstallScript = filepath.Join(Root, "scripts", "uninstall-egress.sh")
		for _, d := range []string{CacheDir, StateDir, VMSDir, KeysDir, VolumesDir} {
			if err := os.MkdirAll(d, 0o755); err != nil {
				initErr = err
				return
			}
		}
		if err := os.Chmod(KeysDir, 0o700); err != nil {
			initErr = err
			return
		}
	})
	return initErr
}

func ensureInit() error {
	return Init()
}

func vmDir(name string) string  { return filepath.Join(VMSDir, name) }
func vmDisk(name string) string { return filepath.Join(vmDir(name), "disk.qcow2") }

// VMDiskPath returns the absolute qcow2 overlay path of a VM.
func VMDiskPath(name string) string { return vmDisk(name) }
func vmSeed(name string) string     { return filepath.Join(vmDir(name), "seed.iso") }
func vmXML(name string) string      { return filepath.Join(vmDir(name), "domain.xml") }
func metaPath(name string) string {
	return filepath.Join(VMSDir, name+".json")
}

// ValidateName checks a VM name.
func ValidateName(name string) error {
	if !NameRe.MatchString(name) {
		return errors.New("invalid name (letters/digits/._- only, 1 to 41 chars, starting with a letter or digit)")
	}
	return nil
}

// NormalizeKeymap validates a console/X11 keyboard layout name.
func NormalizeKeymap(keymap string) (string, error) {
	k := strings.ToLower(strings.TrimSpace(keymap))
	if k == "" {
		return DefaultKeymap, nil
	}
	if !KeymapRe.MatchString(k) {
		return "", fmt.Errorf("invalid keymap %q (use a layout name like fr, us, de, gb)", keymap)
	}
	return k, nil
}

// KeymapForMeta returns the keyboard layout of a VM, defaulting to DefaultKeymap.
func KeymapForMeta(meta Meta) string {
	if meta.Keymap == "" {
		return DefaultKeymap
	}
	return meta.Keymap
}

// NormalizeNetMode maps aliases to allow|restricted|none.
func NormalizeNetMode(mode string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(mode))
	switch m {
	case "allow", "host", "nat", "full", "same", "same-as-host":
		return "allow", nil
	case "restricted", "whitelist", "allowlist":
		return "restricted", nil
	case "none", "host-only", "isolated", "isolate", "block", "offline":
		return "none", nil
	default:
		return "", fmt.Errorf("invalid network mode (allow, restricted, none)")
	}
}

// SetupDone reports whether the root egress helper is installed.
func SetupDone() bool {
	_, err := os.Stat("/usr/local/lib/offbox/offbox-net-helper")
	return err == nil
}
