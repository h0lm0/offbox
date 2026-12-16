package core

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var guestTargetRe = regexp.MustCompile(`^/[A-Za-z0-9_./-]+$`)

func validateGuestTarget(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" || !strings.HasPrefix(raw, "/") {
		return "", fmt.Errorf("invalid guest path (must be absolute): %q", raw)
	}
	if !guestTargetRe.MatchString(raw) || strings.Contains(raw, "..") {
		return "", fmt.Errorf("invalid guest path: %q", raw)
	}
	clean := path.Clean(raw)
	if clean == "/" {
		return "", fmt.Errorf("guest mount point cannot be /")
	}
	for _, forbidden := range []string{"/proc", "/sys", "/dev"} {
		if clean == forbidden || strings.HasPrefix(clean, forbidden+"/") {
			return "", fmt.Errorf("forbidden mount point: %s", clean)
		}
	}
	return clean, nil
}

// ParseVolumeSpecs parses Docker-like volume specs: HOST:GUEST[:ro|rw].
// A HOST without '/' (e.g. "loot") is a named volume stored in .state/volumes.
func ParseVolumeSpecs(specs []string) ([]Volume, error) {
	if err := Init(); err != nil {
		return nil, err
	}
	out := []Volume{}
	seenTargets := map[string]bool{}
	for i, spec := range specs {
		parts := strings.Split(spec, ":")
		if len(parts) < 2 || len(parts) > 3 {
			return nil, fmt.Errorf("invalid volume spec: %q (expected HOST:GUEST[:ro|rw])", spec)
		}
		host := strings.TrimSpace(parts[0])
		guestRaw := strings.TrimSpace(parts[1])
		if host == "" || guestRaw == "" {
			return nil, fmt.Errorf("invalid volume spec: %q (expected HOST:GUEST[:ro|rw])", spec)
		}
		readonly := false
		if len(parts) == 3 {
			switch strings.ToLower(strings.TrimSpace(parts[2])) {
			case "ro":
				readonly = true
			case "rw", "":
				readonly = false
			default:
				return nil, fmt.Errorf("invalid volume mode %q (expected ro or rw)", parts[2])
			}
		}
		target, err := validateGuestTarget(guestRaw)
		if err != nil {
			return nil, err
		}
		if seenTargets[target] {
			return nil, fmt.Errorf("duplicate guest mount point: %s", target)
		}
		seenTargets[target] = true

		var source string
		isNamed := !strings.Contains(host, "/") && !strings.HasPrefix(host, ".") && !strings.HasPrefix(host, "~")
		if isNamed {
			if !NameRe.MatchString(host) {
				return nil, fmt.Errorf("invalid named volume name: %q", host)
			}
			source = filepath.Join(VolumesDir, host)
		} else {
			expanded := host
			if strings.HasPrefix(host, "~/") {
				home, err := os.UserHomeDir()
				if err != nil {
					return nil, err
				}
				expanded = filepath.Join(home, host[2:])
			}
			abs, err := filepath.Abs(expanded)
			if err != nil {
				return nil, err
			}
			source = abs
		}
		if err := os.MkdirAll(source, 0o755); err != nil {
			return nil, fmt.Errorf("cannot create shared directory %s: %w", source, err)
		}
		st, err := os.Stat(source)
		if err != nil || !st.IsDir() {
			return nil, fmt.Errorf("host volume is not a directory: %s", source)
		}
		out = append(out, Volume{
			Source:   source,
			Target:   target,
			ReadOnly: readonly,
			Tag:      fmt.Sprintf("offbox%d", i),
		})
	}
	return out, nil
}

// VolumesForMeta returns volumes with tags normalized (useful for legacy state).
func VolumesForMeta(meta Meta) []Volume {
	out := append([]Volume(nil), meta.Volumes...)
	for i := range out {
		if out[i].Tag == "" {
			out[i].Tag = fmt.Sprintf("offbox%d", i)
		}
	}
	return out
}

// NamedVolume describes a named volume directory.
type NamedVolume struct {
	Name   string
	Path   string
	UsedBy []string
}

// ListNamedVolumes returns the named volumes stored in .state/volumes.
func ListNamedVolumes() []NamedVolume {
	if err := Init(); err != nil {
		return nil
	}
	entries, err := os.ReadDir(VolumesDir)
	if err != nil {
		return nil
	}
	var out []NamedVolume
	metas := ListMeta()
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			nv := NamedVolume{Name: e.Name(), Path: filepath.Join(VolumesDir, e.Name())}
			for _, m := range metas {
				for _, v := range m.Volumes {
					if v.Source == nv.Path {
						nv.UsedBy = append(nv.UsedBy, m.Name)
						break
					}
				}
			}
			sort.Strings(nv.UsedBy)
			out = append(out, nv)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// CreateNamedVolume creates an empty named volume in .state/volumes.
func CreateNamedVolume(name string) (NamedVolume, error) {
	if err := Init(); err != nil {
		return NamedVolume{}, err
	}
	if !NameRe.MatchString(name) {
		return NamedVolume{}, fmt.Errorf("invalid named volume name: %q", name)
	}
	path := filepath.Join(VolumesDir, name)
	if _, err := os.Stat(path); err == nil {
		return NamedVolume{}, fmt.Errorf("named volume already exists: %s", name)
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return NamedVolume{}, err
	}
	return NamedVolume{Name: name, Path: path}, nil
}

// RemoveNamedVolume deletes a named volume after checking VM usage.
func RemoveNamedVolume(name string, force bool) (string, error) {
	if err := Init(); err != nil {
		return "", err
	}
	if !NameRe.MatchString(name) {
		return "", fmt.Errorf("invalid volume name: %q", name)
	}
	path := filepath.Join(VolumesDir, name)
	st, err := os.Stat(path)
	if err != nil || !st.IsDir() {
		return "", fmt.Errorf("named volume not found: %s", name)
	}
	var users []string
	for _, m := range ListMeta() {
		for _, v := range m.Volumes {
			if v.Source == path {
				users = append(users, m.Name)
				break
			}
		}
	}
	if len(users) > 0 && !force {
		return "", fmt.Errorf("volume %s is used by VM(s): %s (use --force to delete anyway)", name, strings.Join(users, ", "))
	}
	if err := os.RemoveAll(path); err != nil {
		return "", err
	}
	return path, nil
}
