package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	BaseImagePointerFile = "offbox-base.current"
	BaseImagePrefix      = "offbox-base-"
	LegacyBaseImageName  = "offbox-base.qcow2"
)

// BaseImageInfo describes one golden image in the cache.
type BaseImageInfo struct {
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	Size     int64    `json:"size"`
	ModTime  string   `json:"mod_time"`
	Current  bool     `json:"current"`
	InUseBy  []string `json:"in_use_by,omitempty"`
	IsLegacy bool     `json:"is_legacy,omitempty"`
	Checksum string   `json:"checksum,omitempty"`
}

func validBaseName(name string) bool {
	if name == "" || filepath.Base(name) != name {
		return false
	}
	return name == LegacyBaseImageName ||
		(strings.HasPrefix(name, BaseImagePrefix) && strings.HasSuffix(name, ".qcow2"))
}

// VersionedBaseName returns the cache filename for an image checksum.
func VersionedBaseName(hexDigest string) string {
	if len(hexDigest) > 12 {
		hexDigest = hexDigest[:12]
	}
	return BaseImagePrefix + hexDigest + ".qcow2"
}

// FileSHA256 returns the hex SHA-256 of a file.
func FileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func writeBasePointer(name string) error {
	if !validBaseName(name) || name == LegacyBaseImageName {
		return fmt.Errorf("invalid base image name: %q", name)
	}
	tmp := filepath.Join(CacheDir, "."+BaseImagePointerFile+".tmp")
	if err := os.WriteFile(tmp, []byte(name+"\n"), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(CacheDir, BaseImagePointerFile))
}

// SetCurrentBaseImage updates the current image pointer atomically.
func SetCurrentBaseImage(name string) error { return writeBasePointer(name) }

// CurrentBaseImageName reads the pointer (or falls back to the legacy name).
func CurrentBaseImageName() (string, error) {
	if err := ensureInit(); err != nil {
		return "", err
	}
	if data, err := os.ReadFile(filepath.Join(CacheDir, BaseImagePointerFile)); err == nil {
		name := strings.TrimSpace(string(data))
		if !validBaseName(name) {
			return "", fmt.Errorf("invalid golden image pointer %q", name)
		}
		if _, err := os.Stat(filepath.Join(CacheDir, name)); err != nil {
			return "", fmt.Errorf("golden image pointer references missing file %s", name)
		}
		return name, nil
	}
	legacy := filepath.Join(CacheDir, LegacyBaseImageName)
	if _, err := os.Stat(legacy); err == nil {
		return LegacyBaseImageName, nil
	}
	return "", errors.New("golden image missing. Build it with: ./offbox build")
}

// CurrentBaseImage returns the absolute path of the current golden image.
func CurrentBaseImage() (string, error) {
	name, err := CurrentBaseImageName()
	if err != nil {
		return "", err
	}
	return filepath.Join(CacheDir, name), nil
}

// BaseImageForMeta resolves the golden image backing a VM.
func BaseImageForMeta(meta Meta) (string, error) {
	name := meta.BaseImage
	if name == "" {
		// Legacy state created before versioned base images.
		legacy := filepath.Join(CacheDir, LegacyBaseImageName)
		if _, err := os.Stat(legacy); err == nil {
			return legacy, nil
		}
		return "", fmt.Errorf("VM %s has no recorded base image and legacy %s is missing; reset it with ./offbox reset %s -y", meta.Name, LegacyBaseImageName, meta.Name)
	}
	if !validBaseName(name) {
		return "", fmt.Errorf("VM %s has invalid base image %q", meta.Name, name)
	}
	path := filepath.Join(CacheDir, name)
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("VM %s requires missing golden image %s; restore it or reset the VM with ./offbox reset %s -y", meta.Name, name, meta.Name)
	}
	return path, nil
}

// ListBaseImages lists all golden images in the cache, newest first.
func ListBaseImages() []BaseImageInfo {
	if err := Init(); err != nil {
		return nil
	}
	current, _ := CurrentBaseImageName()
	metas := ListMeta()
	entries, _ := os.ReadDir(CacheDir)
	var out []BaseImageInfo
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !validBaseName(name) {
			continue
		}
		path := filepath.Join(CacheDir, name)
		st, err := e.Info()
		if err != nil {
			continue
		}
		info := BaseImageInfo{
			Name:     name,
			Path:     path,
			Size:     st.Size(),
			ModTime:  st.ModTime().UTC().Format(time.RFC3339),
			Current:  name == current,
			IsLegacy: name == LegacyBaseImageName,
		}
		for _, m := range metas {
			mb := m.BaseImage
			if mb == "" && info.IsLegacy {
				mb = LegacyBaseImageName
			}
			if mb == name {
				info.InUseBy = append(info.InUseBy, m.Name)
			}
		}
		sort.Strings(info.InUseBy)
		if !info.IsLegacy {
			if rest := strings.TrimSuffix(strings.TrimPrefix(name, BaseImagePrefix), ".qcow2"); rest != "" {
				if len(rest) == 12 {
					info.Checksum = rest
				}
			}
		}
		out = append(out, info)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Current != out[j].Current {
			return out[i].Current
		}
		return out[i].ModTime > out[j].ModTime
	})
	return out
}

// GCResult reports what a garbage collection removed.
type GCResult struct {
	RemovedBases   []string `json:"removed_bases"`
	RemovedBuild   bool     `json:"removed_build"`
	RemovedTemps   []string `json:"removed_temps"`
	ReclaimedBytes int64    `json:"reclaimed_bytes"`
}

// PlanGC computes which files garbage collection would remove without deleting.
func PlanGC() ([]string, []string, bool, int64, error) {
	if err := ensureInit(); err != nil {
		return nil, nil, false, 0, err
	}
	current, _ := CurrentBaseImageName()
	inUse := map[string]bool{}
	for _, m := range ListMeta() {
		if m.BaseImage != "" {
			inUse[m.BaseImage] = true
		} else {
			inUse[LegacyBaseImageName] = true
		}
	}
	var bases []string
	var temps []string
	var bytes int64
	entries, _ := os.ReadDir(CacheDir)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		path := filepath.Join(CacheDir, name)
		if strings.HasPrefix(name, ".") && strings.Contains(name, "offbox-base") && strings.HasSuffix(name, ".tmp") {
			if st, err := e.Info(); err == nil {
				bytes += st.Size()
			}
			temps = append(temps, path)
			continue
		}
		if !validBaseName(name) {
			continue
		}
		if name == current || inUse[name] {
			continue
		}
		if st, err := e.Info(); err == nil {
			bytes += st.Size()
		}
		bases = append(bases, path)
	}
	buildExists := false
	if st, err := os.Stat(BuildDir); err == nil && st.IsDir() {
		buildExists = true
		bytes += dirSize(BuildDir)
	}
	sort.Strings(bases)
	sort.Strings(temps)
	return bases, temps, buildExists, bytes, nil
}

func dirSize(dir string) int64 {
	var total int64
	_ = filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}

// GC removes unreferenced base images, stale build artifacts and temp files.
func GC() (GCResult, error) {
	bases, temps, buildExists, _, err := PlanGC()
	if err != nil {
		return GCResult{}, err
	}
	res := GCResult{}
	for _, path := range bases {
		st, _ := os.Stat(path)
		if err := os.Remove(path); err == nil {
			res.RemovedBases = append(res.RemovedBases, path)
			if st != nil {
				res.ReclaimedBytes += st.Size()
			}
		}
	}
	for _, path := range temps {
		st, _ := os.Stat(path)
		if err := os.Remove(path); err == nil {
			res.RemovedTemps = append(res.RemovedTemps, path)
			if st != nil {
				res.ReclaimedBytes += st.Size()
			}
		}
	}
	if buildExists {
		res.ReclaimedBytes += dirSize(BuildDir)
		if err := os.RemoveAll(BuildDir); err == nil {
			res.RemovedBuild = true
		}
	}
	return res, nil
}

// BaseSummary returns a compact human-readable base image description.
func BaseSummary() string {
	name, err := CurrentBaseImageName()
	if err != nil {
		return "none"
	}
	path := filepath.Join(CacheDir, name)
	st, err := os.Stat(path)
	if err != nil {
		return name
	}
	return fmt.Sprintf("%s (%.2f GiB)", name, humanGiB(st.Size()))
}

// BaseImageSizeLabel returns a human-readable size of the current base image.
func BaseImageSizeLabel() string {
	path, err := CurrentBaseImage()
	if err != nil {
		return ""
	}
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("golden image %s (%.2f GiB)", filepath.Base(path), humanGiB(st.Size()))
}

// MetaHasMissingBase reports whether a VM's recorded base image is absent.
func MetaHasMissingBase(m Meta) bool {
	_, err := BaseImageForMeta(m)
	return err != nil
}

// JSONString returns the base list as JSON.
func BaseImagesJSON() (string, error) {
	b, err := json.MarshalIndent(ListBaseImages(), "", "  ")
	return string(b), err
}
