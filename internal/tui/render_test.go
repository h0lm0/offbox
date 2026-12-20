package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/ncnlvp/offbox/internal/core"
)

func TestRenderBoxGeometry(t *testing.T) {
	box := renderBox("VMs", "2/3 up", "line one\nline two is much longer than the panel width and must be clipped", 40, 7, cCyan)
	lines := strings.Split(box, "\n")
	if len(lines) != 7 {
		t.Fatalf("expected 7 lines, got %d:\n%s", len(lines), box)
	}
	for i, line := range lines {
		if w := ansi.StringWidth(line); w != 40 {
			t.Fatalf("line %d width = %d, want 40: %q", i, w, line)
		}
	}
	if !strings.Contains(ansi.Strip(box), "VMs") || !strings.Contains(ansi.Strip(box), "2/3 up") {
		t.Fatalf("box title/tag missing:\n%s", box)
	}
}

func TestGaugeAndGraphHelpers(t *testing.T) {
	if got := ansi.StringWidth(meter(42, 12)); got != 12 {
		t.Fatalf("meter width = %d, want 12", got)
	}
	if got := ansi.StringWidth(meter(250, 10)); got != 10 {
		t.Fatalf("meter clamps width = %d, want 10", got)
	}
	if got := ansi.StringWidth(sparkline([]float64{10, 90, 40}, 8)); got != 8 {
		t.Fatalf("sparkline width = %d, want 8", got)
	}
	rows := areaGraph([]float64{0, 50, 100}, 6, 3)
	if len(rows) != 3 {
		t.Fatalf("areaGraph rows = %d, want 3", len(rows))
	}
	for i, row := range rows {
		if got := ansi.StringWidth(row); got != 6 {
			t.Fatalf("areaGraph row %d width = %d, want 6", i, got)
		}
	}
	if !strings.Contains(ansi.Strip(rows[2]), "█") {
		t.Fatalf("expected full blocks on bottom row: %q", ansi.Strip(rows[2]))
	}
}

func TestCPUSampleDelta(t *testing.T) {
	prev := cpuSample{valid: true, total: 1000, idle: 800, perTotal: []uint64{500, 500}, perIdle: []uint64{400, 400}}
	cur := cpuSample{valid: true, total: 1200, idle: 900, perTotal: []uint64{600, 600}, perIdle: []uint64{450, 450}}
	total, per := cpuPercents(prev, cur)
	if total < 49.9 || total > 50.1 {
		t.Fatalf("total cpu = %.2f, want 50", total)
	}
	if len(per) != 2 || per[0] < 49.9 || per[0] > 50.1 {
		t.Fatalf("per-cpu = %v, want ~50 each", per)
	}
}

func TestHostTelemetryViewRendersPanels(t *testing.T) {
	m := model{width: 140, height: 42, tab: tabHost}
	m.data.host = hostTelemetry{
		Hostname: "testbox", CPUs: 4, CPU: 37.5, PerCPU: []float64{10, 40, 55, 90},
		MemTotal: 16 << 30, MemUsed: 10 << 30, MemAvail: 6 << 30, MemCached: 3 << 30,
		SwapTotal: 2 << 30, SwapUsed: 1 << 30,
		Load: [3]float64{1.2, 0.9, 0.7}, Uptime: 26*time.Hour + 5*time.Minute,
		Disks: []hostDisk{{Label: "root", Path: "/", Total: 100 << 30, Used: 40 << 30}},
		NetRx: 1 << 30, NetTx: 512 << 20, Procs: 123,
	}
	m.cpuHistory = []float64{10, 20, 35, 30, 37.5, 42, 38, 25}
	m.data.checks = []core.CheckItem{{OK: true, Detail: "qemu-img"}, {OK: false, Missing: true, Detail: "nft"}}
	out := ansi.Strip(m.View())
	for _, want := range []string{"CPU", "Memory", "Disks", "Host / checks", "testbox", "C00", "C03", "testbox"} {
		if !strings.Contains(out, want) {
			t.Errorf("host view missing %q:\n%s", want, out)
		}
	}
	if lipgloss.Height(out) < 30 {
		t.Fatalf("host view unexpectedly small: %d lines", lipgloss.Height(out))
	}
}
