package core

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	vmArchiveFormat     = "offbox-vm-v1"
	volumeArchiveFormat = "offbox-volume-v1"
)

type vmArchiveManifest struct {
	Format       string   `json:"format"`
	Meta         Meta     `json:"meta"`
	BaseImage    string   `json:"base_image"`
	NamedVolumes []string `json:"named_volumes,omitempty"`
}

type volumeArchiveManifest struct {
	Format string `json:"format"`
	Name   string `json:"name"`
}

func namedVolumeName(src string) (string, bool) {
	clean := filepath.ToSlash(filepath.Clean(src))
	idx := strings.Index(clean, "/.state/volumes/")
	if idx < 0 {
		return "", false
	}
	rest := clean[idx+len("/.state/volumes/"):]
	if rest == "" || strings.Contains(rest, "/") {
		return "", false
	}
	return rest, true
}

// ExportVM writes a compressed archive containing the VM manifest and disk.
// The VM must be stopped. Host bind mounts and named volume contents are not
// included in the archive (named volumes are exported separately).
func ExportVM(name, outPath string) error {
	if err := ensureInit(); err != nil {
		return err
	}
	meta, err := LoadMeta(name)
	if err != nil {
		return err
	}
	st := DomainState(name)
	if st != "shut off" && st != "absent" {
		return fmt.Errorf("VM %s must be stopped to export it (current state: %s)", name, st)
	}
	disk := vmDisk(name)
	if _, err := os.Stat(disk); err != nil {
		return fmt.Errorf("disk missing for VM %s: %s", name, disk)
	}
	basePath, err := BaseImageForMeta(meta)
	if err != nil {
		return err
	}
	if strings.TrimSpace(outPath) == "" {
		return errors.New("output archive path is required")
	}
	if _, err := os.Stat(outPath); err == nil {
		return fmt.Errorf("output archive already exists: %s", outPath)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	manifest := vmArchiveManifest{
		Format:    vmArchiveFormat,
		Meta:      meta,
		BaseImage: filepath.Base(basePath),
	}
	for _, v := range meta.Volumes {
		if n, ok := namedVolumeName(v.Source); ok {
			manifest.NamedVolumes = append(manifest.NamedVolumes, n)
		}
	}
	tmp := outPath + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	cleanup := func() {
		f.Close()
		_ = os.Remove(tmp)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	mb, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		cleanup()
		return err
	}
	mdata := append(append([]byte{}, mb...), '\n')
	if err := tw.WriteHeader(&tar.Header{Name: "manifest.json", Mode: 0o644, Size: int64(len(mdata)), ModTime: time.Now().UTC()}); err != nil {
		cleanup()
		return err
	}
	if _, err := tw.Write(mdata); err != nil {
		cleanup()
		return err
	}
	df, err := os.Open(disk)
	if err != nil {
		cleanup()
		return err
	}
	stInfo, err := df.Stat()
	if err != nil {
		df.Close()
		cleanup()
		return err
	}
	if err := tw.WriteHeader(&tar.Header{Name: "disk.qcow2", Mode: 0o644, Size: stInfo.Size(), ModTime: stInfo.ModTime().UTC()}); err != nil {
		df.Close()
		cleanup()
		return err
	}
	if _, err := io.Copy(tw, df); err != nil {
		df.Close()
		cleanup()
		return err
	}
	df.Close()
	if err := tw.Close(); err != nil {
		cleanup()
		return err
	}
	if err := gz.Close(); err != nil {
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, outPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func safeArchiveName(name string) (string, error) {
	clean := path.Clean(name)
	if clean == "." || strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "../") || clean == ".." || strings.Contains(clean, "\\") {
		return "", fmt.Errorf("unsafe archive entry: %q", name)
	}
	return clean, nil
}

// ImportVM imports a VM archive created by ExportVM under a new name (or the
// archived name if newName is empty). The matching golden image must exist.
func ImportVM(archivePath, newName string) (Meta, error) {
	if err := ensureInit(); err != nil {
		return Meta{}, err
	}
	if _, err := os.Stat(archivePath); err != nil {
		return Meta{}, fmt.Errorf("archive not found: %s", archivePath)
	}
	tmpDir, err := os.MkdirTemp(VMSDir, ".import-*")
	if err != nil {
		return Meta{}, err
	}
	defer os.RemoveAll(tmpDir)

	f, err := os.Open(archivePath)
	if err != nil {
		return Meta{}, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return Meta{}, fmt.Errorf("invalid archive: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	var manifest vmArchiveManifest
	haveManifest := false
	diskExtracted := false
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Meta{}, fmt.Errorf("reading archive: %w", err)
		}
		name, err := safeArchiveName(hdr.Name)
		if err != nil {
			return Meta{}, err
		}
		switch {
		case name == "manifest.json":
			data, err := io.ReadAll(io.LimitReader(tr, 4<<20))
			if err != nil {
				return Meta{}, err
			}
			if err := json.Unmarshal(data, &manifest); err != nil {
				return Meta{}, fmt.Errorf("invalid manifest: %w", err)
			}
			if manifest.Format != vmArchiveFormat {
				return Meta{}, fmt.Errorf("unsupported VM archive format %q", manifest.Format)
			}
			haveManifest = true
		case name == "disk.qcow2":
			if hdr.Typeflag != tar.TypeReg {
				return Meta{}, errors.New("disk.qcow2 is not a regular file")
			}
			out, err := os.OpenFile(filepath.Join(tmpDir, "disk.qcow2"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
			if err != nil {
				return Meta{}, err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return Meta{}, err
			}
			if err := out.Close(); err != nil {
				return Meta{}, err
			}
			diskExtracted = true
		default:
			return Meta{}, fmt.Errorf("unexpected archive entry: %q", hdr.Name)
		}
	}
	if !haveManifest || !diskExtracted {
		return Meta{}, errors.New("incomplete VM archive (manifest.json and disk.qcow2 required)")
	}
	dstName := strings.TrimSpace(newName)
	if dstName == "" {
		dstName = manifest.Meta.Name
	}
	if err := ValidateName(dstName); err != nil {
		return Meta{}, err
	}
	if _, err := os.Stat(metaPath(dstName)); err == nil {
		return Meta{}, fmt.Errorf("a VM named %s already exists", dstName)
	}
	if DomainExists(dstName) {
		return Meta{}, fmt.Errorf("a libvirt domain named %s already exists", dstName)
	}
	baseName := strings.TrimSpace(manifest.BaseImage)
	if baseName == "" || !validBaseName(baseName) {
		return Meta{}, fmt.Errorf("archive references invalid base image %q", manifest.BaseImage)
	}
	basePath := filepath.Join(CacheDir, baseName)
	if _, err := os.Stat(basePath); err != nil {
		return Meta{}, fmt.Errorf("archive requires golden image %s in %s (rebuild or restore it first, or use gc/reset after building)", baseName, CacheDir)
	}
	meta := manifest.Meta
	meta.Name = dstName
	meta.MAC = RandomMAC()
	meta.UUID = newUUID()
	meta.Created = NowISO()
	if baseName == LegacyBaseImageName {
		meta.BaseImage = ""
	} else {
		meta.BaseImage = baseName
	}
	if meta.User == "" {
		meta.User = DefaultUser
	}
	if meta.Keymap == "" {
		meta.Keymap = DefaultKeymap
	}
	if meta.Net.Mode == "" {
		meta.Net.Mode = "allow"
	}
	if meta.CPUs == 0 {
		meta.CPUs = DefaultVCPUs
	}
	if meta.MemoryMiB == 0 {
		meta.MemoryMiB = DefaultMemoryMiB
	}
	if meta.DiskGiB == 0 {
		meta.DiskGiB = DefaultDiskGiB
	}
	// Re-home named volume paths and validate bind mounts.
	for i := range meta.Volumes {
		v := &meta.Volumes[i]
		if n, ok := namedVolumeName(v.Source); ok {
			v.Source = filepath.Join(VolumesDir, n)
			if err := os.MkdirAll(v.Source, 0o755); err != nil {
				return Meta{}, fmt.Errorf("cannot create named volume %s: %w", n, err)
			}
			continue
		}
		if st, err := os.Stat(v.Source); err != nil || !st.IsDir() {
			return Meta{}, fmt.Errorf("bind mount source missing on this host: %s", v.Source)
		}
	}
	dir := vmDir(dstName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Meta{}, err
	}
	defined := false
	cleanup := func() {
		if defined && DomainExists(dstName) {
			_, _ = Virsh("undefine", dstName)
		}
		_ = os.RemoveAll(dir)
	}
	diskPath := vmDisk(dstName)
	if err := os.Rename(filepath.Join(tmpDir, "disk.qcow2"), diskPath); err != nil {
		cleanup()
		return Meta{}, err
	}
	rebase, err := RunCmd("qemu-img", []string{"rebase", "-u", "-f", "qcow2", "-F", "qcow2", "-b", basePath, diskPath}, RunOpts{Timeout: 60 * time.Second})
	if err != nil {
		cleanup()
		return Meta{}, resultError("updating disk backing file", rebase, err)
	}
	if err := CreateSeedISO(meta); err != nil {
		cleanup()
		return Meta{}, err
	}
	if err := DefineDomain(meta); err != nil {
		cleanup()
		return Meta{}, err
	}
	defined = true
	if err := SaveMeta(meta); err != nil {
		cleanup()
		return Meta{}, err
	}
	if err := ApplyEgress(meta); err != nil {
		cleanup()
		return Meta{}, err
	}
	return meta, nil
}

// ExportNamedVolume archives the contents of a named volume.
func ExportNamedVolume(name, outPath string) error {
	if err := ensureInit(); err != nil {
		return err
	}
	if !NameRe.MatchString(name) {
		return fmt.Errorf("invalid named volume name: %q", name)
	}
	src := filepath.Join(VolumesDir, name)
	st, err := os.Stat(src)
	if err != nil || !st.IsDir() {
		return fmt.Errorf("named volume not found: %s", name)
	}
	if strings.TrimSpace(outPath) == "" {
		return errors.New("output archive path is required")
	}
	if _, err := os.Stat(outPath); err == nil {
		return fmt.Errorf("output archive already exists: %s", outPath)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	tmp := outPath + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	cleanup := func() {
		f.Close()
		_ = os.Remove(tmp)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	mb, err := json.MarshalIndent(volumeArchiveManifest{Format: volumeArchiveFormat, Name: name}, "", "  ")
	if err != nil {
		cleanup()
		return err
	}
	mdata := append(append([]byte{}, mb...), '\n')
	if err := tw.WriteHeader(&tar.Header{Name: "manifest.json", Mode: 0o644, Size: int64(len(mdata)), ModTime: time.Now().UTC()}); err != nil {
		cleanup()
		return err
	}
	if _, err := tw.Write(mdata); err != nil {
		cleanup()
		return err
	}
	walkErr := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		fi, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if !fi.Mode().IsRegular() && !fi.IsDir() {
			return fmt.Errorf("unsupported file type in volume %s: %s", name, rel)
		}
		link := ""
		if fi.Mode()&os.ModeSymlink != 0 {
			link, _ = os.Readlink(p)
		}
		hdr, err := tar.FileInfoHeader(fi, link)
		if err != nil {
			return err
		}
		hdr.Name = "data/" + filepath.ToSlash(rel)
		if fi.IsDir() {
			hdr.Size = 0
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if fi.Mode().IsRegular() {
			rf, err := os.Open(p)
			if err != nil {
				return err
			}
			_, cpErr := io.Copy(tw, rf)
			rf.Close()
			if cpErr != nil {
				return cpErr
			}
		}
		return nil
	})
	if walkErr != nil {
		cleanup()
		return walkErr
	}
	if err := tw.Close(); err != nil {
		cleanup()
		return err
	}
	if err := gz.Close(); err != nil {
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, outPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ImportNamedVolume extracts a volume archive into a new named volume.
func ImportNamedVolume(archivePath, name string) error {
	if err := ensureInit(); err != nil {
		return err
	}
	if !NameRe.MatchString(name) {
		return fmt.Errorf("invalid named volume name: %q", name)
	}
	dest := filepath.Join(VolumesDir, name)
	if _, err := os.Stat(dest); err == nil {
		return fmt.Errorf("named volume already exists: %s", name)
	}
	if _, err := os.Stat(archivePath); err != nil {
		return fmt.Errorf("archive not found: %s", archivePath)
	}
	tmpDir, err := os.MkdirTemp(VolumesDir, ".import-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)
	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return fmt.Errorf("invalid archive: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	haveManifest := false
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("reading archive: %w", err)
		}
		clean, err := safeArchiveName(hdr.Name)
		if err != nil {
			return err
		}
		if clean == "manifest.json" {
			data, err := io.ReadAll(io.LimitReader(tr, 1<<20))
			if err != nil {
				return err
			}
			var m volumeArchiveManifest
			if err := json.Unmarshal(data, &m); err != nil {
				return fmt.Errorf("invalid manifest: %w", err)
			}
			if m.Format != volumeArchiveFormat {
				return fmt.Errorf("unsupported volume archive format %q", m.Format)
			}
			haveManifest = true
			continue
		}
		if !strings.HasPrefix(clean, "data/") {
			return fmt.Errorf("unexpected archive entry: %q", hdr.Name)
		}
		rel := strings.TrimPrefix(clean, "data/")
		if rel == "" || rel == "." {
			continue
		}
		target := filepath.Join(tmpDir, filepath.FromSlash(rel))
		if !strings.HasPrefix(target+string(os.PathSeparator), tmpDir+string(os.PathSeparator)) {
			return fmt.Errorf("unsafe archive path: %q", hdr.Name)
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, os.FileMode(hdr.Mode)&0o777); err != nil {
				return err
			}
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, os.FileMode(hdr.Mode)&0o777)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unsupported entry type in archive: %q", hdr.Name)
		}
	}
	if !haveManifest {
		return errors.New("incomplete volume archive (manifest.json required)")
	}
	if err := os.Rename(tmpDir, dest); err != nil {
		return err
	}
	return nil
}
