package core

import (
	"fmt"
	"strconv"
	"strings"
)

func nextVolumeTag(existing []Volume) string {
	used := map[string]bool{}
	for _, v := range existing {
		used[v.Tag] = true
	}
	for i := 0; ; i++ {
		tag := fmt.Sprintf("offbox%d", i)
		if !used[tag] {
			return tag
		}
	}
}

// AttachVolume adds a virtiofs volume to a stopped VM and redefines its libvirt
// domain. The volume is mounted automatically on the next start.
func AttachVolume(name, spec string) (Meta, error) {
	meta, err := LoadMeta(name)
	if err != nil {
		return Meta{}, err
	}
	if state := DomainState(name); state != "shut off" && state != "absent" {
		return Meta{}, fmt.Errorf("VM %s must be stopped before attaching a volume (current state: %s)", name, state)
	}
	if !DomainExists(name) {
		return Meta{}, fmt.Errorf("VM %s has no libvirt domain", name)
	}
	if strings.TrimSpace(spec) == "" {
		return Meta{}, fmt.Errorf("volume specification is empty (expected HOST:GUEST[:ro|rw])")
	}
	parsed, err := ParseVolumeSpecs([]string{spec})
	if err != nil {
		return Meta{}, err
	}
	v := parsed[0]
	for _, existing := range meta.Volumes {
		if existing.Target == v.Target {
			return Meta{}, fmt.Errorf("VM %s already has a volume mounted at %s", name, v.Target)
		}
	}
	v.Tag = nextVolumeTag(meta.Volumes)
	old := meta
	old.Volumes = append([]Volume(nil), meta.Volumes...)
	meta.Volumes = append(meta.Volumes, v)
	if err := CreateSeedISO(meta); err != nil {
		return Meta{}, err
	}
	if err := DefineDomain(meta); err != nil {
		_ = DefineDomain(old)
		return Meta{}, err
	}
	if err := SaveMeta(meta); err != nil {
		_ = DefineDomain(old)
		return Meta{}, err
	}
	return meta, nil
}

// DetachVolume removes a volume (by guest mount target) from a stopped VM.
func DetachVolume(name, target string) (Meta, error) {
	meta, err := LoadMeta(name)
	if err != nil {
		return Meta{}, err
	}
	if state := DomainState(name); state != "shut off" && state != "absent" {
		return Meta{}, fmt.Errorf("VM %s must be stopped before detaching a volume (current state: %s)", name, state)
	}
	clean, err := validateGuestTarget(target)
	if err != nil {
		return Meta{}, err
	}
	idx := -1
	for i, v := range meta.Volumes {
		if v.Target == clean {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Meta{}, fmt.Errorf("VM %s has no volume mounted at %s", name, clean)
	}
	old := meta
	old.Volumes = append([]Volume(nil), meta.Volumes...)
	meta.Volumes = append(append([]Volume(nil), meta.Volumes[:idx]...), meta.Volumes[idx+1:]...)
	if err := CreateSeedISO(meta); err != nil {
		return Meta{}, err
	}
	if err := DefineDomain(meta); err != nil {
		_ = DefineDomain(old)
		return Meta{}, err
	}
	if err := SaveMeta(meta); err != nil {
		_ = DefineDomain(old)
		return Meta{}, err
	}
	return meta, nil
}

// VolumeTagIndex returns the numeric suffix of a volume tag, or -1.
func VolumeTagIndex(tag string) int {
	if !strings.HasPrefix(tag, "offbox") {
		return -1
	}
	n, err := strconv.Atoi(strings.TrimPrefix(tag, "offbox"))
	if err != nil {
		return -1
	}
	return n
}
