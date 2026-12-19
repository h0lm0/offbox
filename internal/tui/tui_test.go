package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/ncnlvp/offbox/internal/core"
)

func TestCreateFormDefaultsAndRestrictedFields(t *testing.T) {
	f := newCreateForm(false)
	f.name = "lab-test"
	opts, err := f.buildOpts()
	if err != nil {
		t.Fatalf("buildOpts defaults: %v", err)
	}
	if opts.Name != "lab-test" || opts.GUI || opts.Net != "allow" || opts.CPUs != core.DefaultVCPUs || opts.User != core.DefaultUser || opts.Keymap != core.DefaultKeymap {
		t.Fatalf("unexpected opts: %+v", opts)
	}
	f.keymap = "US"
	opts, err = f.buildOpts()
	if err != nil || opts.Keymap != "us" {
		t.Fatalf("custom keymap not normalized: %+v err=%v", opts, err)
	}
	f.keymap = "bad keymap"
	if _, err := f.buildOpts(); err == nil {
		t.Fatal("expected invalid keymap error")
	}
	f.keymap = core.DefaultKeymap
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
		"lab1": {Name: "lab1", User: "pwn", GUI: true, Keymap: "fr", Net: core.NetConfig{Mode: "restricted", Domains: []string{"example.com"}, IPs: []string{"1.2.3.4/32"}}, CPUs: 2, MemoryMiB: 4096, DiskGiB: 20, BaseImage: "offbox-base-abc123.qcow2", ConsolePassword: "secret", Created: "2026-01-01T00:00:00Z", Volumes: []core.Volume{{Source: "/host/data", Target: "/data", Tag: "offbox0", ReadOnly: true}}},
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
	if out := m.View(); !strings.Contains(out, "lab1") || !strings.Contains(out, "example.com") || !strings.Contains(out, "clean") || !strings.Contains(out, "Keyboard") {
		t.Errorf("VM view missing expected details:\n%s", out)
	}
	m.mode = modeForm
	m.form = newCreateForm(false)
	if out := m.View(); !strings.Contains(out, "New CLI VM") || !strings.Contains(out, "Network") || !strings.Contains(out, "Keymap") {
		t.Errorf("form view missing fields:\n%s", out)
	}
	m.mode = modeNetForm
	m.netForm = newNetFormState(m.data.metas["lab1"])
	if out := m.View(); !strings.Contains(out, "Network policy") || !strings.Contains(out, "restricted") || !strings.Contains(out, "example.com") {
		t.Errorf("network form view missing fields:\n%s", out)
	}
	m.mode = modeHelp
	if out := m.View(); !strings.Contains(out, "clone") || !strings.Contains(out, "snapshot") || !strings.Contains(out, "network policy") {
		t.Errorf("help view missing features:\n%s", out)
	}
}

func TestNetFormBuildAndCycle(t *testing.T) {
	meta := core.Meta{Name: "lab1", Net: core.NetConfig{Mode: "restricted", Domains: []string{"example.com"}, IPs: []string{"1.2.3.4/32"}}}
	f := newNetFormState(meta)
	mode, domains, ips, err := f.build()
	if err != nil || mode != "restricted" || len(domains) != 1 || len(ips) != 1 {
		t.Fatalf("unexpected net form build: %q %v %v %v", mode, domains, ips, err)
	}
	f.focus = netFieldIPs
	f.cycleMode(1)
	if f.mode != "none" || f.focus != netFieldMode {
		t.Fatalf("cycle to none should reset focus: mode=%s focus=%d", f.mode, f.focus)
	}
	if active := f.activeFields(); len(active) != 1 || active[0] != netFieldMode {
		t.Fatalf("none mode should only show mode field: %v", active)
	}
	mode, domains, ips, err = f.build()
	if err != nil || mode != "none" || len(domains) != 0 || len(ips) != 0 {
		t.Fatalf("none build should drop allowlists: %q %v %v %v", mode, domains, ips, err)
	}
	f.mode = "restricted"
	f.domains = "example.com, api.github.com"
	f.ips = "10.0.0.0/24"
	mode, domains, ips, err = f.build()
	if err != nil || mode != "restricted" || len(domains) != 2 || len(ips) != 1 {
		t.Fatalf("restricted build failed: %q %v %v %v", mode, domains, ips, err)
	}
	f.domains = "bad domain!"
	if _, _, _, err := f.build(); err == nil {
		t.Fatal("expected invalid domain error")
	}
}

func TestUpdateKeyOpensNetworkForm(t *testing.T) {
	m := model{width: 120, height: 40, tab: tabVMs}
	m.data.vms = []core.VMInfo{{Name: "lab1", State: "running", NetMode: "allow"}}
	m.data.metas = map[string]core.Meta{"lab1": {Name: "lab1", User: "pwn", Keymap: "fr", Net: core.NetConfig{Mode: "allow"}}}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	mm, ok := next.(model)
	if !ok || mm.mode != modeNetForm || mm.netForm.vmName != "lab1" || mm.netForm.mode != "allow" {
		t.Fatalf("m did not open network form: %+v", next)
	}
	next, _ = mm.Update(tea.KeyMsg{Type: tea.KeyRight})
	mm = next.(model)
	if mm.netForm.mode != "restricted" {
		t.Fatalf("right did not cycle network mode: %q", mm.netForm.mode)
	}
}

func TestOpenGUICommandReturnsImmediately(t *testing.T) {
	dir := t.TempDir()
	marker := filepath.Join(dir, "args")
	script := filepath.Join(dir, "spicy")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" > '"+marker+"'\n"), 0o755); err != nil {
		t.Fatalf("write fake viewer: %v", err)
	}
	msg := openGUICommand(core.Meta{Name: "desk"}, script, "spicy", "spice://127.0.0.1:5900")()
	done, ok := msg.(actionDoneMsg)
	if !ok || done.err != nil || !strings.Contains(done.message, "background") {
		t.Fatalf("unexpected GUI launch result: %#v", msg)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		data, err := os.ReadFile(marker)
		if err == nil {
			if got := strings.TrimSpace(string(data)); got != "--uri spice://127.0.0.1:5900" {
				t.Fatalf("unexpected viewer args: %q", got)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("viewer was not launched: %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
