package core

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func copyFileReflink(src, dst string) error {
	if _, ok := LookPath("cp"); ok {
		if res, err := RunCmd("cp", []string{"--reflink=auto", "--", src, dst}, RunOpts{}); err == nil && res.ExitCode == 0 {
			return nil
		}
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}

// CloneOpts controls CloneVM behavior.
type CloneOpts struct {
	Source string
	Dest   string
	Fresh  bool
}

// CloneVM duplicates a VM configuration and either its current disk or a fresh
// disk backed by the source VM's golden image. Copying the disk requires the
// source VM to be stopped so the qcow2 overlay is consistent.
func CloneVM(opts CloneOpts) (Meta, error) {
	if err := ensureInit(); err != nil {
		return Meta{}, err
	}
	if err := ValidateName(opts.Dest); err != nil {
		return Meta{}, err
	}
	if opts.Source == opts.Dest {
		return Meta{}, errors.New("source and destination VM names must differ")
	}
	if _, err := os.Stat(metaPath(opts.Dest)); err == nil {
		return Meta{}, fmt.Errorf("a VM named %s already exists", opts.Dest)
	}
	if DomainExists(opts.Dest) {
		return Meta{}, fmt.Errorf("a libvirt domain named %s already exists", opts.Dest)
	}
	src, err := LoadMeta(opts.Source)
	if err != nil {
		return Meta{}, err
	}
	if !opts.Fresh {
		if st := DomainState(src.Name); st != "shut off" && st != "absent" {
			return Meta{}, fmt.Errorf("source VM %s must be stopped to clone its disk (current state: %s); use --fresh for a clean disk", src.Name, st)
		}
		if _, err := os.Stat(vmDisk(src.Name)); err != nil {
			return Meta{}, fmt.Errorf("source disk missing: %s", vmDisk(src.Name))
		}
	}
	basePath, err := BaseImageForMeta(src)
	if err != nil {
		return Meta{}, err
	}
	baseName := src.BaseImage
	if baseName == "" {
		baseName = filepath.Base(basePath)
	}
	if baseName == LegacyBaseImageName {
		baseName = ""
	}
	meta := Meta{
		Name:            opts.Dest,
		User:            src.User,
		GUI:             src.GUI,
		Net:             NetConfig{Mode: src.Net.Mode, Domains: append([]string{}, src.Net.Domains...), IPs: append([]string{}, src.Net.IPs...)},
		CPUs:            src.CPUs,
		MemoryMiB:       src.MemoryMiB,
		DiskGiB:         src.DiskGiB,
		MAC:             RandomMAC(),
		UUID:            newUUID(),
		ExtraSSHKeys:    append([]string{}, src.ExtraSSHKeys...),
		Volumes:         append([]Volume{}, src.Volumes...),
		BaseImage:       baseName,
		ConsolePassword: src.ConsolePassword,
		Keymap:          src.Keymap,
		Artex:           src.Artex,
		Created:         NowISO(),
	}
	dir := vmDir(meta.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Meta{}, err
	}
	defined := false
	cleanup := func() {
		if defined && DomainExists(meta.Name) {
			_, _ = Virsh("undefine", meta.Name)
		}
		_ = os.RemoveAll(dir)
	}
	if opts.Fresh {
		res, err := RunCapture("qemu-img", "create", "-q", "-f", "qcow2", "-F", "qcow2",
			"-b", basePath, vmDisk(meta.Name), fmt.Sprintf("%dG", meta.DiskGiB))
		if err != nil {
			cleanup()
			return Meta{}, resultError("qcow2 disk creation", res, err)
		}
	} else {
		if err := copyFileReflink(vmDisk(src.Name), vmDisk(meta.Name)); err != nil {
			cleanup()
			return Meta{}, fmt.Errorf("copying disk: %w", err)
		}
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
