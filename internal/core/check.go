package core

import (
	"fmt"
	"os"
	"strings"
)

// CheckHost returns prerequisite check items for `offbox check`.
func CheckHost() []CheckItem {
	_ = Init()
	items := []CheckItem{}
	for _, c := range []string{"virsh", "qemu-img", "qemu-system-x86_64", "ssh", "ssh-keygen", "curl", "nft"} {
		path, ok := LookPath(c)
		item := CheckItem{OK: ok, Label: c, Detail: path}
		if !ok {
			item.Missing = true
			item.Label = "MISSING"
			item.Detail = c
		}
		items = append(items, item)
	}
	isoPath := ""
	for _, n := range []string{"genisoimage", "xorriso", "mkisofs"} {
		if p, ok := LookPath(n); ok {
			isoPath = n + " (" + p + ")"
			break
		}
	}
	if isoPath != "" {
		items = append(items, CheckItem{OK: true, Detail: "ISO builder " + isoPath})
	} else {
		items = append(items, CheckItem{OK: false, Detail: "ISO builder (genisoimage/xorriso/mkisofs)", Missing: true})
	}
	if _, err := os.Stat("/dev/kvm"); err == nil {
		items = append(items, CheckItem{OK: true, Detail: "/dev/kvm"})
	} else {
		items = append(items, CheckItem{OK: false, Detail: "/dev/kvm", Missing: true})
	}
	if res, err := Virsh("version"); err == nil && res.ExitCode == 0 {
		items = append(items, CheckItem{OK: true, Detail: "libvirt " + LibvirtURI()})
	} else {
		items = append(items, CheckItem{OK: false, Detail: "libvirt " + LibvirtURI()})
	}
	if res, err := Virsh("net-info", "default"); err == nil && res.ExitCode == 0 {
		items = append(items, CheckItem{OK: true, Detail: "network default"})
	} else {
		items = append(items, CheckItem{OK: false, Detail: "network default", Missing: true})
	}
	if _, err := os.Stat(StockImage); err == nil {
		items = append(items, CheckItem{OK: true, Detail: "stock image   " + StockImage})
	} else {
		items = append(items, CheckItem{OK: false, Detail: "stock image   " + StockImage, Missing: true})
	}
	if basePath, err := CurrentBaseImage(); err == nil {
		items = append(items, CheckItem{OK: true, Detail: "golden image  " + basePath})
		if stale := staleBasesCount(basePath); stale > 0 {
			items = append(items, CheckItem{OK: true, Detail: fmt.Sprintf("stale bases  %d unreferenced (run ./offbox gc)", stale)})
		}
	} else {
		items = append(items, CheckItem{OK: false, Detail: "golden image  missing (run ./offbox build)", Missing: true})
	}
	if SetupDone() {
		items = append(items, CheckItem{OK: true, Detail: "network helper /usr/local/lib/offbox/offbox-net-helper"})
	} else {
		items = append(items, CheckItem{OK: false, Detail: "network helper /usr/local/lib/offbox/offbox-net-helper", Missing: true})
	}
	return items
}

func staleBasesCount(current string) int {
	n := 0
	for _, b := range ListBaseImages() {
		if b.Current || len(b.InUseBy) > 0 {
			continue
		}
		if b.Path != current {
			n++
		}
	}
	return n
}

// NormalizeUser strips whitespace around a username-like value.
func NormalizeUser(u string) string {
	return strings.TrimSpace(u)
}
