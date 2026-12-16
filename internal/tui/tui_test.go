package tui

import (
	"strings"
	"testing"

	"github.com/ncnlvp/offbox/internal/core"
)

func TestCreateFormDefaultsAndRestrictedFields(t *testing.T) {
	f := newCreateForm(false)
	f.name = "lab-test"
	opts, err := f.buildOpts()
	if err != nil {
		t.Fatalf("buildOpts defaults: %v", err)
	}
	if opts.Name != "lab-test" || opts.GUI || opts.Net != "allow" || opts.CPUs != core.DefaultVCPUs || opts.User != core.DefaultUser {
		t.Fatalf("unexpected opts: %+v", opts)
	}
	f.net = "restricted"
	f.domains = "example.com, api.github.com"
	f.ips = "1.2.3.4/32"
	opts, err = f.buildOpts()
	if err != nil {
		t.Fatalf("buildOpts restricted: %v", err)
	}
	if len(opts.Domains) != 2 || len(opts.IPs) != 1 {
		t.Fatalf("restricted lists not parsed: %+v", opts)
	}
	if !f.isActive(fieldDomains) || !f.isActive(fieldIPs) {
		t.Fatal("restricted fields should be active")
	}
	f.net = "none"
	if f.isActive(fieldDomains) || f.isActive(fieldIPs) {
		t.Fatal("restricted fields should be hidden for none")
	}
	opts, err = f.buildOpts()
	if err != nil {
		t.Fatalf("buildOpts none: %v", err)
	}
	if len(opts.Domains) != 0 || len(opts.IPs) != 0 {
		t.Fatalf("domains/ips should be ignored for none: %+v", opts)
	}
}

func TestCreateFormValidation(t *testing.T) {
	f := newCreateForm(true)
	f.name = "bad name!"
	if _, err := f.buildOpts(); err == nil {
		t.Fatal("expected invalid name error")
	}
	f.name = "ok"
	f.kind = "GUI"
	f.cpus = "abc"
	if _, err := f.buildOpts(); err == nil {
		t.Fatal("expected invalid cpu error")
	}
	opts, err := func() (core.CreateOpts, error) {
		f.cpus = "4"
		return f.buildOpts()
	}()
	if err != nil || !opts.GUI || opts.CPUs != 4 {
		t.Fatalf("unexpected opts: %+v err=%v", opts, err)
	}
}

func TestViewModelRendersAllTabs(t *testing.T) {
	m := model{width: 120, height: 40}
	m.data.vms = []core.VMInfo{{Name: "lab1", State: "running", GUI: true, NetMode: "restricted", CPUs: 2, MemoryMiB: 4096, IP: "192.168.122.10"}}
	m.data.metas = map[string]core.Meta{
		"lab1": {Name: "lab1", User: "pwn", GUI: true, Net: core.NetConfig{Mode: "restricted", Domains: []string{"example.com"}, IPs: []string{"1.2.3.4/32"}}, CPUs: 2, MemoryMiB: 4096, DiskGiB: 20, BaseImage: "offbox-base-abc123.qcow2", ConsolePassword: "secret", Created: "2026-01-01T00:00:00Z", Volumes: []core.Volume{{Source: "/host/data", Target: "/data", Tag: "offbox0", ReadOnly: true}}},
	}
	m.data.volumes = []core.NamedVolume{{Name: "loot", Path: "/repo/.state/volumes/loot", UsedBy: []string{"lab1"}}}
	m.data.bases = []core.BaseImageInfo{{Name: "offbox-base-abc123.qcow2", Path: "/repo/.cache/offbox-base-abc123.qcow2", Size: 4 << 30, ModTime: "2026-12-16T12:00:00Z", Current: true, Checksum: "abc123"}}
	m.data.checks = []core.CheckItem{{OK: true, Detail: "qemu-img"}, {OK: false, Missing: true, Detail: "nft"}}
	m.data.snapshots = map[string][]core.SnapshotInfo{"lab1": {{Name: "clean", Date: "2026-12-16T12:00:00Z"}}}
	m.data.currentBase = "offbox-base-abc123.qcow2"
	m.data.baseSummary = "offbox-base-abc123.qcow2 (4.00 GiB)"
	m.vmCursor, m.volCursor, m.baseCursor = 0, 0, 0
	for _, tab := range []tabID{tabVMs, tabVolumes, tabImages, tabHost} {
		m.tab = tab
		out := m.View()
		if !strings.Contains(out, "offbox") {
			t.Errorf("tab %d view missing header", tab)
		}
	}
	m.tab = tabVMs
	if out := m.View(); !strings.Contains(out, "lab1") || !strings.Contains(out, "example.com") || !strings.Contains(out, "clean") {
		t.Errorf("VM view missing expected details:\n%s", out)
	}
	m.mode = modeForm
	m.form = newCreateForm(false)
	if out := m.View(); !strings.Contains(out, "New CLI VM") || !strings.Contains(out, "Network") {
		t.Errorf("form view missing fields:\n%s", out)
	}
	m.mode = modeHelp
	if out := m.View(); !strings.Contains(out, "clone") || !strings.Contains(out, "snapshot") {
		t.Errorf("help view missing features:\n%s", out)
	}
}
