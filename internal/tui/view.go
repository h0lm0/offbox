package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/ncnlvp/offbox/internal/core"
	"github.com/ncnlvp/offbox/internal/version"
)

func (m model) viewSize() (int, int) {
	w, h := m.width, m.height
	if w <= 0 {
		w = 112
	}
	if w < 80 {
		w = 80
	}
	if h <= 0 {
		h = 36
	}
	if h < 24 {
		h = 24
	}
	return w, h
}

func (m model) modalWidth(preferred int) int {
	w, _ := m.viewSize()
	w -= 8
	if w > preferred {
		w = preferred
	}
	if w < 44 {
		w = 44
	}
	return w
}

func wrapText(s string, width int) []string {
	if width < 10 {
		width = 10
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		words := strings.Fields(para)
		if len(words) == 0 {
			out = append(out, "")
			continue
		}
		line := ""
		for _, w := range words {
			if line == "" {
				line = w
				continue
			}
			if ansi.StringWidth(line)+1+ansi.StringWidth(w) > width {
				out = append(out, line)
				line = w
				continue
			}
			line += " " + w
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func (m model) renderTopBar(width int) string {
	tagline := "disposable pentest VMs"
	if width < 108 {
		tagline = ""
	}
	brand := brandStyle.Render(" offbox ")
	left := brand
	if tagline != "" {
		left += " " + subtitleStyle.Render(tagline)
	}
	tabs := []struct {
		id     tabID
		label  string
		count  int
		accent lipgloss.AdaptiveColor
	}{
		{tabVMs, "VMs", len(m.data.vms), cCyan},
		{tabVolumes, "Volumes", len(m.data.volumes), cGreen},
		{tabImages, "Images", len(m.data.bases), cYellow},
		{tabHost, "Host", 0, cPink},
	}
	parts := make([]string, 0, len(tabs))
	for i, t := range tabs {
		label := fmt.Sprintf("%d %s", i+1, t.label)
		if t.id == tabVMs || t.id == tabVolumes || t.id == tabImages {
			label += fmt.Sprintf(" %d", t.count)
		}
		parts = append(parts, tabStyle(t.accent, m.tab == t.id).Render(label))
	}
	tabLine := strings.Join(parts, " ")
	if width < 96 {
		tabLine = strings.Join([]string{
			tabStyle(cCyan, m.tab == tabVMs).Render("1"),
			tabStyle(cGreen, m.tab == tabVolumes).Render("2"),
			tabStyle(cYellow, m.tab == tabImages).Render("3"),
			tabStyle(cPink, m.tab == tabHost).Render("4"),
		}, " ")
	}
	left += "  " + tabLine

	now := m.now
	if now.IsZero() {
		now = time.Now()
	}
	right := dimStyle.Render("v"+version.Current().Version) + "  " + clockStyle.Render(now.Format("15:04:05"))
	line := fitLine(left, right, width)
	rule := gradientRule(width, []lipgloss.AdaptiveColor{cPurple, cBlue, cCyan, cGreen, cYellow, cOrange, cPink})
	return line + "\n" + rule
}

func (m model) renderFooter(width int) string {
	var hints []string
	switch m.mode {
	case modeForm:
		hints = []string{keyHint("↑↓/Tab", "field"), keyHint("←→", "toggle/adjust"), keyHint("Ctrl+S", "create"), keyHint("Esc", "cancel")}
	case modeNetForm:
		hints = []string{keyHint("↑↓/Tab", "field"), keyHint("←→/space", "mode"), keyHint("Ctrl+S", "apply"), keyHint("Esc", "cancel")}
	case modePrompt:
		hints = []string{keyHint("Enter", "confirm"), keyHint("Esc", "cancel")}
	case modeConfirm:
		hints = []string{keyHint("y", "confirm"), keyHint("n/Esc", "cancel")}
	case modeBusy:
		hints = []string{keyHint("Ctrl+C", "quit")}
	case modeHelp:
		hints = []string{keyHint("any key", "close help")}
	default:
		switch m.tab {
		case tabVMs:
			hints = []string{
				keyHint("Enter", "ssh/start"), keyHint("n", "new"), keyHint("g", "gui"),
				keyHint("u", "start"), keyHint("s", "stop"), keyHint("x", "console"),
				keyHint("m", "net"), keyHint("R", "reset"), keyHint("d", "destroy"),
			}
		case tabVolumes:
			hints = []string{keyHint("n", "create"), keyHint("d", "delete"), keyHint("↑↓", "move")}
		case tabImages:
			hints = []string{keyHint("g", "gc unused"), keyHint("↑↓", "move")}
		case tabHost:
			hints = []string{keyHint("r", "re-check")}
		}
		hints = append(hints, keyHint("r", "refresh"), keyHint("Tab/1-4", "tabs"), keyHint("?", "help"), keyHint("q", "quit"))
	}
	line := strings.Join(hints, dimStyle.Render(" │ "))
	if ansi.StringWidth(line) > width {
		line = ansi.Truncate(line, width, "…")
	}
	return fitWidth(line, width)
}

func (m model) renderStatusLine(width int) string {
	if m.status == "" {
		return ""
	}
	line := " " + okStyle.Render("✓ "+m.status)
	if m.statusErr {
		line = " " + errStyle.Render("✗ "+m.status)
	}
	return fitWidth(line, width)
}

// --- VMs tab -----------------------------------------------------------------

func (m model) renderVMsTab(width, height int) string {
	leftW := width * 44 / 100
	if leftW < 36 {
		leftW = 36
	}
	if leftW > 66 {
		leftW = 66
	}
	rightW := width - leftW
	leftTopH := height * 55 / 100
	if leftTopH < 8 {
		leftTopH = 8
	}
	if leftTopH > height-5 {
		leftTopH = height - 5
	}
	leftBottomH := height - leftTopH
	rightTopH := height * 53 / 100
	if rightTopH < 9 {
		rightTopH = 9
	}
	if rightTopH > height-5 {
		rightTopH = height - 5
	}
	rightBottomH := height - rightTopH

	left := lipgloss.JoinVertical(lipgloss.Top,
		m.renderVMsPanel(leftW, leftTopH),
		m.renderVolumesMiniPanel(leftW, leftBottomH),
	)
	right := lipgloss.JoinVertical(lipgloss.Top,
		m.renderVMDetailPanel(rightW, rightTopH),
		m.renderHostSummaryPanel(rightW, rightBottomH),
	)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

func (m model) renderVMsPanel(width, height int) string {
	innerW := width - 4
	innerH := height - 2
	running := 0
	for _, v := range m.data.vms {
		if v.State == "running" {
			running++
		}
	}
	tag := fmt.Sprintf("%d/%d up", running, len(m.data.vms))
	if len(m.data.vms) == 0 {
		content := strings.Join([]string{
			"",
			"  " + accentStyle(cCyan).Render("No VMs yet"),
			"",
			"  " + keyHint("n", "create a CLI VM") + "   " + keyHint("g", "create a GUI VM"),
			"  " + dimStyle.Render("./offbox new lab1 --net restricted --domain example.com"),
			"",
			"  " + dimStyle.Render("Enter starts/SSHs · m edits network policy · ? shows all keys"),
		}, "\n")
		return renderBox("VMs", tag, content, width, height, cCyan)
	}

	nameW := 16
	stateW := 10
	typeW := 4
	netW := 10
	var ipW int
	for {
		ipW = innerW - (2 + 1 + nameW + 1 + stateW + 1 + typeW + 1 + netW + 1)
		if ipW >= 15 {
			break
		}
		if netW > 10 {
			netW--
			continue
		}
		if nameW > 10 {
			nameW--
			continue
		}
		break
	}
	compact := false
	if innerW-(2+1+nameW+1+stateW+1+typeW+1+netW+1+13) < 0 {
		compact = true
		typeW = 0
		ipW = innerW - (2 + 1 + nameW + 1 + stateW + 1 + netW + 1)
		if ipW < 4 {
			ipW = 4
		}
	}
	var header string
	if compact {
		header = fmt.Sprintf("  %-*s %-*s %-*s %-*s", nameW, "NAME", stateW, "STATE", netW, "NET", ipW, "IP")
	} else {
		header = fmt.Sprintf("  %-*s %-*s %-*s %-*s %-*s", nameW, "NAME", stateW, "STATE", typeW, "TYPE", netW, "NET", ipW, "IP")
	}
	lines := []string{headerStyle.Render(fitPlain(header, innerW))}
	rowsAvail := innerH - 1
	if rowsAvail < 1 {
		rowsAvail = 1
	}
	total := len(m.data.vms)
	start, end := visibleWindow(total, m.vmCursor, rowsAvail)
	if total > rowsAvail && rowsAvail > 1 {
		rowsAvail--
		start, end = visibleWindow(total, m.vmCursor, rowsAvail)
	}
	for i := start; i < end; i++ {
		v := m.data.vms[i]
		typ := "cli"
		if v.GUI {
			typ = "gui"
		}
		netMode := v.NetMode
		if netMode == "" {
			netMode = "allow"
		}
		ip := v.IP
		if ip == "" {
			ip = "-"
		}
		if i == m.vmCursor {
			var plain string
			if compact {
				plain = fmt.Sprintf("%-*s %-*s %-*s %-*s",
					nameW, fitPlain(v.Name, nameW),
					stateW, fitPlain(v.State, stateW),
					netW, fitPlain(netMode, netW),
					ipW, fitPlain(ip, ipW))
			} else {
				plain = fmt.Sprintf("%-*s %-*s %-*s %-*s %-*s",
					nameW, fitPlain(v.Name, nameW),
					stateW, fitPlain(v.State, stateW),
					typeW, fitPlain(typ, typeW),
					netW, fitPlain(netMode, netW),
					ipW, fitPlain(ip, ipW))
			}
			lines = append(lines, selectedStyle.Width(innerW).Render("▶ "+fitPlain(plain, innerW-2)))
			continue
		}
		stateCell := stateBadgeCell(v.State, stateW)
		netCell := netBadgeCell(netMode, netW)
		row := "  " +
			accentStyle(cText).Render(padPlain(v.Name, nameW)) + " " +
			stateCell + " "
		if !compact {
			row += dimStyle.Render(padPlain(typ, typeW)) + " "
		}
		row += netCell + " " + dimStyle.Render(padPlain(ip, ipW))
		lines = append(lines, fitWidth(row, innerW))
	}
	if total > rowsAvail && len(lines) < innerH {
		lines = append(lines, dimStyle.Render(fmt.Sprintf("  ↕ %d–%d of %d", start+1, end, total)))
	}
	return renderBox("VMs", tag, strings.Join(lines, "\n"), width, height, cCyan)
}

func (m model) renderVolumesMiniPanel(width, height int) string {
	innerW := width - 4
	innerH := height - 2
	tag := fmt.Sprintf("%d", len(m.data.volumes))
	if len(m.data.volumes) == 0 {
		content := strings.Join([]string{
			"",
			"  " + dimStyle.Render("No named volumes yet."),
			"  " + keyHint("2", "open Volumes") + dimStyle.Render(" · ") + keyHint("n", "create"),
		}, "\n")
		return renderBox("Volumes", tag, content, width, height, cGreen)
	}
	lines := []string{headerStyle.Render(fitPlain(fmt.Sprintf("  %-18s %s", "NAME", "USED BY"), innerW))}
	maxRows := innerH - 1
	if maxRows < 1 {
		maxRows = 1
	}
	start := 0
	if len(m.data.volumes) > maxRows {
		start = len(m.data.volumes) - maxRows
	}
	for _, v := range m.data.volumes[start:] {
		used := strings.Join(v.UsedBy, ", ")
		if used == "" {
			used = "unused"
		}
		line := "  " + accentStyle(cGreen).Render(padPlain(v.Name, 18)) + " " + dimStyle.Render(fitPlain(used, innerW-22))
		lines = append(lines, fitWidth(line, innerW))
	}
	return renderBox("Volumes", tag, strings.Join(lines, "\n"), width, height, cGreen)
}

func (m model) renderVMDetailPanel(width, height int) string {
	meta, ok := m.selectedMeta()
	if !ok {
		content := strings.Join([]string{
			"",
			"  " + dimStyle.Render("Select a VM to inspect its details."),
			"",
			"  " + dimStyle.Render("Network policy, volumes, snapshots and resources appear here."),
		}, "\n")
		return renderBox("VM detail", "none", content, width, height, cBlue)
	}
	sel := m.selectedVM()
	state := "absent"
	if sel != nil {
		state = sel.State
	}
	typ := "CLI"
	if meta.GUI {
		typ = "GUI (XFCE + SPICE)"
	}
	mode := meta.Net.Mode
	if mode == "" {
		mode = "allow"
	}
	ip := "-"
	console := "not set"
	if meta.ConsolePassword != "" {
		console = "set (serial login)"
	}
	if sel != nil && sel.IP != "" {
		ip = sel.IP
	}
	base := meta.BaseImage
	if base == "" {
		base = "legacy"
	}
	lines := []string{
		kvLine("State", stateBadge(state)+"  "+dimStyle.Render("Type")+" "+valueStyle.Render(typ), 9),
		kvLine("Keyboard", valueStyle.Render(core.KeymapForMeta(meta))+"  "+dimStyle.Render("Network")+" "+netBadge(mode), 9),
		kvLine("Resources", valueStyle.Render(fmt.Sprintf("%d vCPU · %s RAM · %d GiB disk", meta.CPUs, humanBytesU(uint64(meta.MemoryMiB)*1024*1024), meta.DiskGiB)), 9),
		kvLine("Base img", dimStyle.Render(fitPlain(base, maxInt(8, width-18))), 9),
		kvLine("IP", valueStyle.Render(ip)+"  "+dimStyle.Render("Console")+" "+dimStyle.Render(console), 9),
		kvLine("Created", dimStyle.Render(meta.Created), 9),
		"",
		sectionLabel("Network", cCyan) + "  " + netBadge(mode),
	}
	switch mode {
	case "restricted":
		domains := strings.Join(meta.Net.Domains, ", ")
		ips := strings.Join(meta.Net.IPs, ", ")
		if domains == "" {
			domains = dimStyle.Render("none")
		}
		if ips == "" {
			ips = dimStyle.Render("none")
		}
		lines = append(lines,
			kvLine("domains", valueStyle.Render(domains), 9),
			kvLine("ip/cidr", valueStyle.Render(ips), 9),
		)
		if len(meta.Net.Domains) == 0 && len(meta.Net.IPs) == 0 {
			lines = append(lines, "        "+warnStyle.Render("no destination allowed; all egress blocked"))
		}
	case "none":
		lines = append(lines, "        "+dimStyle.Render("all VM egress blocked (host/SSH still works)"))
	default:
		lines = append(lines, "        "+dimStyle.Render("full NAT outbound access, like the host"))
	}
	lines = append(lines, sectionLabel("Storage", cGreen))
	vols := core.VolumesForMeta(meta)
	if len(vols) == 0 {
		lines = append(lines, kvLine("volumes", dimStyle.Render("none"), 9))
	} else {
		for i, v := range vols {
			label := ""
			if i == 0 {
				label = "volumes"
			}
			lines = append(lines, kvLine(label, valueStyle.Render(v.Source)+" → "+valueStyle.Render(v.Target)+" "+dimStyle.Render("["+roLabel(v.ReadOnly)+"]"), 9))
		}
	}
	snaps := m.data.snapshots[meta.Name]
	if len(snaps) == 0 {
		lines = append(lines, kvLine("snapshots", dimStyle.Render("none"), 9))
	} else {
		names := make([]string, 0, len(snaps))
		for _, s := range snaps {
			names = append(names, s.Name)
		}
		lines = append(lines, kvLine("snapshots", accentStyle(cYellow).Render(strings.Join(names, ", ")), 9))
	}
	return renderBox("VM", meta.Name+" · "+state, strings.Join(lines, "\n"), width, height, cBlue)
}

func (m model) renderHostSummaryPanel(width, height int) string {
	h := m.data.host
	hostName := h.Hostname
	if hostName == "" {
		hostName = "local"
	}
	innerW := width - 4
	barW := innerW * 26 / 100
	if barW < 8 {
		barW = 8
	}
	if barW > 22 {
		barW = 22
	}
	labelW := 7
	valW := innerW - labelW - barW - 3
	if valW < 8 {
		valW = 8
	}
	formatBar := func(pct float64, value string) string {
		return dimStyle.Render(fmt.Sprintf("%-*s", labelW, value)) + meter(pct, barW) + " " + valueStyle.Render(fitPlain(fmt.Sprintf("%5.1f%%", pct), valW))
	}
	lines := []string{
		formatBar(h.CPU, "CPU"),
	}
	lines = append(lines, formatBar(percentFrac(h.MemUsed, h.MemTotal), "MEM"))
	if len(h.Disks) > 0 {
		d := h.Disks[0]
		if len(h.Disks) > 1 {
			d = h.Disks[len(h.Disks)-1]
		}
		lines = append(lines, formatBar(percentFrac(d.Used, d.Total), "DISK"))
	}
	lines = append(lines,
		kvLine("load", valueStyle.Render(fmt.Sprintf("%.2f %.2f %.2f", h.Load[0], h.Load[1], h.Load[2]))+"  "+dimStyle.Render("up")+" "+valueStyle.Render(formatUptime(h.Uptime)), 7),
		kvLine("net", dimStyle.Render("↓")+" "+valueStyle.Render(humanBytesU(h.NetRx))+"  "+dimStyle.Render("↑")+" "+valueStyle.Render(humanBytesU(h.NetTx))+"  "+dimStyle.Render(fmt.Sprintf("%d procs", h.Procs)), 7),
	)
	ok, bad := 0, 0
	for _, it := range m.data.checks {
		if it.OK {
			ok++
		} else {
			bad++
		}
	}
	checks := okStyle.Render(fmt.Sprintf("%d ok", ok))
	if bad > 0 {
		checks += " " + warnStyle.Render(fmt.Sprintf("· %d attention", bad))
	} else {
		checks += " " + dimStyle.Render("· all good")
	}
	lines = append(lines, kvLine("checks", checks, 7))
	return renderBox("Host", hostName, strings.Join(lines, "\n"), width, height, cPurple)
}

// --- Volumes tab -------------------------------------------------------------

func (m model) renderVolumesTab(width, height int) string {
	leftW := width * 57 / 100
	if leftW < 38 {
		leftW = 38
	}
	if leftW > 84 {
		leftW = 84
	}
	rightW := width - leftW
	if rightW < 28 {
		leftW = width - 28
		rightW = 28
	}
	topRightH := height * 46 / 100
	if topRightH < 8 {
		topRightH = 8
	}
	if topRightH > height-6 {
		topRightH = height - 6
	}
	rightBottomH := height - topRightH

	list := m.renderVolumesPanel(leftW, height)
	detail := m.renderVolumeDetailPanel(rightW, topRightH)
	host := m.renderHostSummaryPanel(rightW, rightBottomH)
	right := lipgloss.JoinVertical(lipgloss.Top, detail, host)
	return lipgloss.JoinHorizontal(lipgloss.Top, list, right)
}

func (m model) renderVolumesPanel(width, height int) string {
	innerW := width - 4
	innerH := height - 2
	tag := fmt.Sprintf("%d", len(m.data.volumes))
	if len(m.data.volumes) == 0 {
		content := strings.Join([]string{
			"",
			"  " + accentStyle(cGreen).Render("No named volumes yet."),
			"",
			"  " + keyHint("n", "create a named volume"),
			"  " + dimStyle.Render("or create a VM with ") + keyStyle.Render("-v loot:/loot"),
			"",
			"  " + dimStyle.Render("Named volumes live in .state/volumes/<name> and persist across destroy."),
		}, "\n")
		return renderBox("Volumes", tag, content, width, height, cGreen)
	}
	nameW := 18
	if innerW < 64 {
		nameW = 12
	}
	pathW := innerW - 2 - nameW - 1 - 14
	if pathW < 12 {
		pathW = 12
	}
	usedW := innerW - 2 - nameW - 1 - pathW - 1
	if usedW < 8 {
		usedW = 8
	}
	header := fmt.Sprintf("  %-*s %-*s %-*s", nameW, "NAME", pathW, "HOST PATH", usedW, "USED BY")
	lines := []string{headerStyle.Render(fitPlain(header, innerW))}
	rowsAvail := innerH - 1
	if len(m.data.volumes) > rowsAvail && rowsAvail > 1 {
		rowsAvail--
	}
	if rowsAvail < 1 {
		rowsAvail = 1
	}
	start, end := visibleWindow(len(m.data.volumes), m.volCursor, rowsAvail)
	for i := start; i < end; i++ {
		v := m.data.volumes[i]
		used := strings.Join(v.UsedBy, ", ")
		if used == "" {
			used = "-"
		}
		if i == m.volCursor {
			plain := fmt.Sprintf("%-*s %-*s %-*s",
				nameW, fitPlain(v.Name, nameW),
				pathW, fitPlain(v.Path, pathW),
				usedW, fitPlain(used, usedW))
			lines = append(lines, selectedStyle.Width(innerW).Render("▶ "+fitPlain(plain, innerW-2)))
		} else {
			row := "  " + accentStyle(cText).Render(padPlain(v.Name, nameW)) + " " +
				dimStyle.Render(padPlain(v.Path, pathW)) + " " +
				valueStyle.Render(padPlain(used, usedW))
			lines = append(lines, fitWidth(row, innerW))
		}
	}
	if len(m.data.volumes) > rowsAvail && len(lines) < innerH {
		lines = append(lines, dimStyle.Render(fmt.Sprintf("  ↕ %d–%d of %d", start+1, end, len(m.data.volumes))))
	}
	return renderBox("Volumes", tag, strings.Join(lines, "\n"), width, height, cGreen)
}

func (m model) renderVolumeDetailPanel(width, height int) string {
	sel := m.selectedVolume()
	if sel == nil {
		content := strings.Join([]string{
			"",
			"  " + dimStyle.Render("Select a named volume to inspect it."),
		}, "\n")
		return renderBox("Volume detail", "none", content, width, height, cGreen)
	}
	used := strings.Join(sel.UsedBy, ", ")
	if used == "" {
		used = "unused"
	}
	state := okStyle.Render("in use")
	if len(sel.UsedBy) == 0 {
		state = dimStyle.Render("unused")
	}
	lines := []string{
		kvLine("Path", valueStyle.Render(sel.Path), 8),
		kvLine("State", state+"  "+dimStyle.Render("used by")+" "+valueStyle.Render(used), 8),
		"",
		sectionLabel("Actions", cGreen),
		"  " + keyHint("n", "create") + "   " + keyHint("d", "delete") + "   " + dimStyle.Render("in-use volumes cannot be deleted"),
	}
	return renderBox("Volume", sel.Name, strings.Join(lines, "\n"), width, height, cGreen)
}

// --- Images tab --------------------------------------------------------------

func (m model) renderImagesTab(width, height int) string {
	leftW := width * 60 / 100
	if leftW < 42 {
		leftW = 42
	}
	if leftW > 88 {
		leftW = 88
	}
	rightW := width - leftW
	if rightW < 28 {
		leftW = width - 28
		rightW = 28
	}
	topRightH := height * 50 / 100
	if topRightH < 8 {
		topRightH = 8
	}
	if topRightH > height-6 {
		topRightH = height - 6
	}
	rightBottomH := height - topRightH

	list := m.renderImagesPanel(leftW, height)
	detail := m.renderImageDetailPanel(rightW, topRightH)
	host := m.renderHostSummaryPanel(rightW, rightBottomH)
	right := lipgloss.JoinVertical(lipgloss.Top, detail, host)
	return lipgloss.JoinHorizontal(lipgloss.Top, list, right)
}

func (m model) renderImagesPanel(width, height int) string {
	innerW := width - 4
	innerH := height - 2
	tag := fmt.Sprintf("%d", len(m.data.bases))
	if len(m.data.bases) == 0 {
		content := strings.Join([]string{
			"",
			"  " + accentStyle(cYellow).Render("No golden images found."),
			"",
			"  " + keyHint("b", "build with ./offbox build --docker"),
			"  " + dimStyle.Render("Versioned images live in .cache/offbox-base-<checksum>.qcow2."),
		}, "\n")
		return renderBox("Images", tag, content, width, height, cYellow)
	}
	nameW := 34
	sizeW := 9
	usedW := 16
	fixed := 3 + nameW + 1 + sizeW + 1 + usedW + 1
	modW := innerW - fixed
	if modW < 16 {
		nameW = innerW - (3 + 1 + sizeW + 1 + usedW + 1 + 16)
		if nameW < 14 {
			nameW = 14
		}
		usedW = 12
		modW = innerW - (3 + nameW + 1 + sizeW + 1 + usedW + 1)
		if modW < 8 {
			modW = 8
		}
	}
	header := fmt.Sprintf("   %-*s %-*s %-*s %-*s", nameW, "IMAGE", sizeW, "SIZE", usedW, "USED BY", modW, "MODIFIED")
	lines := []string{headerStyle.Render(fitPlain(header, innerW))}
	rowsAvail := innerH - 1
	if len(m.data.bases) > rowsAvail && rowsAvail > 1 {
		rowsAvail--
	}
	if rowsAvail < 1 {
		rowsAvail = 1
	}
	start, end := visibleWindow(len(m.data.bases), m.baseCursor, rowsAvail)
	for i := start; i < end; i++ {
		b := m.data.bases[i]
		mark := " "
		if b.Current {
			mark = "●"
		}
		used := strings.Join(b.InUseBy, ",")
		if used == "" {
			used = "-"
		}
		mod := b.ModTime
		if len(mod) >= 19 {
			mod = mod[:19]
		}
		if i == m.baseCursor {
			plain := fmt.Sprintf("%s %-*s %-*s %-*s %-*s",
				mark,
				nameW, fitPlain(b.Name, nameW),
				sizeW, humanBytes(b.Size),
				usedW, fitPlain(used, usedW),
				modW, fitPlain(mod, modW))
			lines = append(lines, selectedStyle.Width(innerW).Render("▶ "+fitPlain(plain, innerW-2)))
		} else {
			row := "  " + lipgloss.NewStyle().Foreground(cYellow).Render(mark) + " " +
				accentStyle(cText).Render(padPlain(b.Name, nameW)) + " " +
				valueStyle.Render(padPlain(humanBytes(b.Size), sizeW)) + " " +
				dimStyle.Render(padPlain(used, usedW)) + " " +
				dimStyle.Render(padPlain(mod, modW))
			lines = append(lines, fitWidth(row, innerW))
		}
	}
	if len(m.data.bases) > rowsAvail && len(lines) < innerH {
		lines = append(lines, dimStyle.Render(fmt.Sprintf("  ↕ %d–%d of %d", start+1, end, len(m.data.bases))))
	}
	return renderBox("Images", tag, strings.Join(lines, "\n"), width, height, cYellow)
}

func (m model) renderImageDetailPanel(width, height int) string {
	sel := m.selectedBase()
	if sel == nil {
		content := strings.Join([]string{
			"",
			"  " + dimStyle.Render("Select a golden image to inspect it."),
		}, "\n")
		return renderBox("Image detail", "none", content, width, height, cYellow)
	}
	cur := "no"
	if sel.Current {
		cur = "yes (current pointer)"
	}
	lines := []string{
		kvLine("Path", dimStyle.Render(sel.Path), 9),
		kvLine("Size", valueStyle.Render(humanBytes(sel.Size))+"  "+dimStyle.Render("Modified")+" "+valueStyle.Render(sel.ModTime), 9),
		kvLine("Current", valueStyle.Render(cur), 9),
		kvLine("Used by", valueStyle.Render(valueOrDash(sel.InUseBy)), 9),
	}
	if sel.Checksum != "" {
		lines = append(lines, kvLine("Checksum", valueStyle.Render(sel.Checksum), 9))
	}
	lines = append(lines, "", "  "+keyHint("g", "garbage collect unreferenced images"))
	return renderBox("Image", sel.Name, strings.Join(lines, "\n"), width, height, cYellow)
}

// --- Host tab ----------------------------------------------------------------

func (m model) renderHostTab(width, height int) string {
	leftW := width * 53 / 100
	if leftW < 40 {
		leftW = 40
	}
	if leftW > 80 {
		leftW = 80
	}
	rightW := width - leftW
	if rightW < 30 {
		leftW = width - 30
		rightW = 30
	}
	leftTopH := height * 64 / 100
	if leftTopH < 8 {
		leftTopH = 8
	}
	if leftTopH > height-6 {
		leftTopH = height - 6
	}
	leftBottomH := height - leftTopH
	rightTopH := height * 26 / 100
	if rightTopH < 7 {
		rightTopH = 7
	}
	if rightTopH > 11 {
		rightTopH = 11
	}
	if rightTopH > height-8 {
		rightTopH = height - 8
	}
	rightBottomH := height - rightTopH

	left := lipgloss.JoinVertical(lipgloss.Top,
		m.renderCPUPanel(leftW, leftTopH),
		m.renderMemoryPanel(leftW, leftBottomH),
	)
	right := lipgloss.JoinVertical(lipgloss.Top,
		m.renderDisksPanel(rightW, rightTopH),
		m.renderChecksPanel(rightW, rightBottomH),
	)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
}

func (m model) renderCPUPanel(width, height int) string {
	h := m.data.host
	innerW := width - 4
	hostName := h.Hostname
	if hostName == "" {
		hostName = "local"
	}
	barW := innerW * 30 / 100
	if barW < 10 {
		barW = 10
	}
	if barW > 28 {
		barW = 28
	}
	lines := []string{
		dimStyle.Render("total  ") + meter(h.CPU, barW) + " " + valueStyle.Render(fmt.Sprintf("%5.1f%%", h.CPU)) +
			dimStyle.Render(fmt.Sprintf("   %d cores   load %.2f %.2f %.2f", h.CPUs, h.Load[0], h.Load[1], h.Load[2])),
	}
	coreLines := []string{}
	per := h.PerCPU
	coreRows := 0
	if len(per) == 0 {
		coreLines = append(coreLines, dimStyle.Render("per-core usage unavailable (waiting for /proc/stat samples)"))
		coreRows = 1
	} else {
		cols := innerW / 13
		if cols < 1 {
			cols = 1
		}
		if cols > 6 {
			cols = 6
		}
		cellW := (innerW - (cols - 1)) / cols
		if cellW < 9 {
			cellW = 9
		}
		for i := 0; i < len(per); i += cols {
			var row strings.Builder
			for j := 0; j < cols && i+j < len(per); j++ {
				idx := i + j
				pct := per[idx]
				col := lipgloss.NewStyle().Foreground(meterColor(pct))
				cell := dimStyle.Render(fmt.Sprintf("C%02d ", idx)) + col.Render("■") + " " + col.Render(fmt.Sprintf("%3.0f%%", pct))
				row.WriteString(fitWidth(cell, cellW))
				if j < cols-1 {
					row.WriteByte(' ')
				}
			}
			coreLines = append(coreLines, fitWidth(row.String(), innerW))
			coreRows++
		}
	}
	innerH := height - 2
	graphH := innerH - len(lines) - coreRows - 1
	if graphH < 2 {
		graphH = 2
	}
	if graphH > 16 {
		graphH = 16
	}
	lines = append(lines, areaGraph(m.cpuHistory, innerW, graphH)...)
	if len(coreLines) > 0 {
		lines = append(lines, "")
		lines = append(lines, coreLines...)
	}
	return renderBox("CPU", hostName, strings.Join(lines, "\n"), width, height, cBlue)
}

func (m model) renderMemoryPanel(width, height int) string {
	h := m.data.host
	innerW := width - 4
	ramPct := percentFrac(h.MemUsed, h.MemTotal)
	barW := innerW - 18
	if barW < 10 {
		barW = 10
	}
	if barW > 44 {
		barW = 44
	}
	usedStr := "-"
	totalStr := "-"
	if h.MemTotal > 0 {
		usedStr = humanBytesU(h.MemUsed)
		totalStr = humanBytesU(h.MemTotal)
	}
	lines := []string{
		dimStyle.Render(fmt.Sprintf("%-6s", "RAM")) + meter(ramPct, barW) + " " + valueStyle.Render(fmt.Sprintf("%5.1f%%", ramPct)),
		kvLine("used", valueStyle.Render(usedStr)+dimStyle.Render(" / "+totalStr), 8),
		kvLine("avail", valueStyle.Render(humanBytesU(h.MemAvail)), 8),
		kvLine("cached", valueStyle.Render(humanBytesU(h.MemCached)), 8),
	}
	swapPct := percentFrac(h.SwapUsed, h.SwapTotal)
	if h.SwapTotal > 0 {
		swapBarW := barW
		if swapBarW > 28 {
			swapBarW = 28
		}
		lines = append(lines, dimStyle.Render(fmt.Sprintf("%-6s", "SWAP"))+meter(swapPct, swapBarW)+" "+
			valueStyle.Render(fmt.Sprintf("%5.1f%%", swapPct))+
			dimStyle.Render(fmt.Sprintf("  %s / %s", humanBytesU(h.SwapUsed), humanBytesU(h.SwapTotal))))
	} else {
		lines = append(lines, kvLine("swap", dimStyle.Render("not configured"), 8))
	}
	return renderBox("Memory", "", strings.Join(lines, "\n"), width, height, cPink)
}

func (m model) renderDisksPanel(width, height int) string {
	h := m.data.host
	innerW := width - 4
	var lines []string
	if len(h.Disks) == 0 {
		lines = []string{"", "  " + dimStyle.Render("No filesystem information available.")}
	} else {
		barW := innerW - 34
		if barW < 8 {
			barW = 8
		}
		if barW > 22 {
			barW = 22
		}
		for _, d := range h.Disks {
			pct := percentFrac(d.Used, d.Total)
			line := dimStyle.Render(fmt.Sprintf("%-5s", d.Label)) + " " + meter(pct, barW) + " " +
				valueStyle.Render(fmt.Sprintf("%5.1f%%", pct)) +
				dimStyle.Render(fmt.Sprintf("  %s/%s", humanBytesU(d.Used), humanBytesU(d.Total)))
			lines = append(lines, fitWidth(line, innerW))
			lines = append(lines, "      "+dimStyle.Render(fitPlain(d.Path, maxInt(8, innerW-6))))
		}
	}
	return renderBox("Disks", "", strings.Join(lines, "\n"), width, height, cGreen)
}

func (m model) renderChecksPanel(width, height int) string {
	h := m.data.host
	info := version.Current()
	hostName := h.Hostname
	if hostName == "" {
		hostName = "local"
	}
	ok, bad := 0, 0
	for _, it := range m.data.checks {
		if it.OK {
			ok++
		} else {
			bad++
		}
	}
	tag := fmt.Sprintf("%d ok · %d attention", ok, bad)
	if bad == 0 {
		tag = fmt.Sprintf("%d ok · all good", ok)
	}
	lines := []string{
		kvLine("system", valueStyle.Render(hostName)+"  "+dimStyle.Render(info.OS+"/"+info.Arch+" · "+info.GoVersion), 8),
		kvLine("root", dimStyle.Render(core.Root), 8),
		kvLine("uptime", valueStyle.Render(formatUptime(h.Uptime))+"  "+dimStyle.Render("load")+" "+valueStyle.Render(fmt.Sprintf("%.2f %.2f %.2f", h.Load[0], h.Load[1], h.Load[2])), 8),
		kvLine("net", dimStyle.Render("↓")+" "+valueStyle.Render(humanBytesU(h.NetRx))+"  "+dimStyle.Render("↑")+" "+valueStyle.Render(humanBytesU(h.NetTx))+"  "+dimStyle.Render(fmt.Sprintf("%d procs", h.Procs)), 8),
		"",
		sectionLabel("Host / prerequisites", cPurple),
	}
	for _, it := range m.data.checks {
		status := "ok"
		statusStyle := okStyle
		if !it.OK {
			if it.Missing {
				status = "absent"
				statusStyle = warnStyle
			} else {
				status = "ERROR"
				statusStyle = errStyle
			}
		}
		detail := it.Detail
		if it.Label != "" && it.Label != "MISSING" && !strings.Contains(detail, it.Label) {
			detail = it.Label + "  " + detail
		}
		lines = append(lines, statusStyle.Render(fmt.Sprintf("%-6s", status))+" "+dimStyle.Render(detail))
	}
	if len(m.data.checks) == 0 {
		lines = append(lines, dimStyle.Render("No checks available. Press r to run them."))
	}
	return renderBox("Host / checks", tag, strings.Join(lines, "\n"), width, height, cPurple)
}

// --- main body & view --------------------------------------------------------

func (m model) renderBody(width, height int) string {
	switch m.tab {
	case tabVMs:
		return m.renderVMsTab(width, height)
	case tabVolumes:
		return m.renderVolumesTab(width, height)
	case tabImages:
		return m.renderImagesTab(width, height)
	case tabHost:
		return m.renderHostTab(width, height)
	}
	return ""
}

func (m model) renderHelp(width, height int) string {
	sections := []struct {
		title string
		rows  [][2]string
	}{
		{"Global", [][2]string{
			{"1-4 / Tab / Shift+Tab", "switch tabs: VMs, Volumes, Images, Host"},
			{"r", "refresh all data"},
			{"?", "toggle this help"},
			{"q / Ctrl+C", "quit"},
		}},
		{"VMs", [][2]string{
			{"↑↓ / j k", "move selection"},
			{"Enter", "SSH into running VM (or start it)"},
			{"n / g", "create a CLI / GUI VM (full form: keyboard, network, resources, volumes, console password)"},
			{"u / s", "start / stop"},
			{"m", "change network policy (allow/restricted/none + domains/IPs)"},
			{"x", "open serial console (virsh console)"},
			{"G", "open SPICE display for a GUI VM (viewer runs in background, TUI stays active)"},
			{"R / d", "reset (fresh disk, volumes kept) / destroy"},
			{"c", "clone VM configuration + disk (stopped source)"},
			{"v / V", "attach / detach a virtiofs volume (stopped VM)"},
			{"S / T / D", "create / restore / delete an internal qcow2 snapshot (stopped VM)"},
		}},
		{"Volumes", [][2]string{
			{"n", "create an empty named volume"},
			{"d", "delete selected named volume (refused while in use)"},
		}},
		{"Images", [][2]string{
			{"g", "garbage collect unreferenced golden images, temp files and builder leftovers"},
		}},
		{"Host", [][2]string{
			{"r", "re-run host prerequisite checks"},
		}},
	}
	var b strings.Builder
	b.WriteString(sectionLabel("Keybindings", cYellow) + "\n\n")
	for _, sec := range sections {
		b.WriteString(accentStyle(cCyan).Render(sec.title) + "\n")
		for _, row := range sec.rows {
			b.WriteString(fmt.Sprintf("  %-24s %s\n", keyStyle.Render(row[0]), dimStyle.Render(row[1])))
		}
		b.WriteString("\n")
	}
	b.WriteString(dimStyle.Render("Press any key to return. Modal dialogs: Enter confirm / Esc cancel, Ctrl+S submits the VM form."))
	boxW := width - 4
	if boxW > 116 {
		boxW = 116
	}
	boxH := height
	if boxH > 38 {
		boxH = 38
	}
	box := renderBox("offbox TUI — help", "any key closes", strings.TrimRight(b.String(), "\n"), boxW, boxH, cYellow)
	return lipgloss.Place(width, height, lipgloss.Center, lipgloss.Center, box)
}

func (m model) renderPromptModal() string {
	width := m.modalWidth(62)
	var b strings.Builder
	b.WriteString(titleStyle().Render(m.prompt.title) + "\n")
	if m.prompt.hint != "" {
		for _, line := range wrapText(m.prompt.hint, width-6) {
			b.WriteString(dimStyle.Render(line) + "\n")
		}
	}
	b.WriteString("\n")
	b.WriteString(focusValue.Render(m.prompt.value+"█") + "\n")
	return modalStyle.Width(width).Render(b.String())
}

func (m model) renderFormModal() string {
	f := &m.form
	width := m.modalWidth(78)
	var b strings.Builder
	title := "New VM"
	if f.kind == "GUI" {
		title = "New GUI VM (XFCE + SPICE)"
	} else {
		title = "New CLI VM"
	}
	b.WriteString(titleStyle().Render(title) + "\n\n")
	labelFor := func(field int) string {
		switch field {
		case fieldName:
			return "Name"
		case fieldKind:
			return "Type"
		case fieldKeymap:
			return "Keymap"
		case fieldNet:
			return "Network"
		case fieldDomains:
			return "Domains"
		case fieldIPs:
			return "IP/CIDR"
		case fieldCPUs:
			return "vCPUs"
		case fieldMem:
			return "Memory MiB"
		case fieldDisk:
			return "Disk GiB"
		case fieldVolumes:
			return "Volumes"
		case fieldPassword:
			return "Console pw"
		}
		return ""
	}
	valueFor := func(field int) string {
		switch field {
		case fieldKind:
			return "‹ " + f.kind + " ›"
		case fieldNet:
			return "‹ " + f.net + " ›"
		case fieldCPUs:
			return "‹ " + f.cpus + " ›"
		case fieldMem:
			return "‹ " + f.mem + " ›"
		case fieldDisk:
			return "‹ " + f.disk + " ›"
		case fieldPassword:
			if f.password == "" {
				return "(none)"
			}
			return strings.Repeat("•", len([]rune(f.password)))
		default:
			ptr := f.textValuePtr(field)
			if ptr == nil {
				return ""
			}
			if *ptr == "" {
				switch field {
				case fieldDomains:
					return "(comma/space separated, e.g. example.com, api.github.com)"
				case fieldIPs:
					return "(comma/space separated, e.g. 1.2.3.4/32)"
				case fieldVolumes:
					return "(space separated, e.g. loot:/loot ./src:/src:ro)"
				default:
					return ""
				}
			}
			return *ptr
		}
	}
	for _, field := range f.activeFields() {
		label := fmt.Sprintf("%-11s", labelFor(field))
		val := valueFor(field)
		if field == f.focus {
			cursor := ""
			if field == fieldName || field == fieldKeymap || field == fieldDomains || field == fieldIPs || field == fieldVolumes || field == fieldPassword {
				cursor = "█"
			}
			b.WriteString(focusLabel.Render("› "+label) + " " + focusValue.Render(val+cursor) + "\n")
		} else {
			style := valueStyle
			if strings.HasPrefix(val, "(") {
				style = dimStyle
			}
			b.WriteString("  " + labelStyle.Render(label) + " " + style.Render(val) + "\n")
		}
	}
	if f.net == "restricted" {
		b.WriteString(dimStyle.Render("  restricted mode only allows the listed domains and IP/CIDR blocks.") + "\n")
	} else if f.net == "none" {
		b.WriteString(dimStyle.Render("  none mode blocks all VM egress; only host/SSH keeps working.") + "\n")
	}
	b.WriteString(dimStyle.Render("  keymap: fr (azerty), us (qwerty), de, gb, ... applied to console and X11.") + "\n")
	if f.err != "" {
		b.WriteString("\n" + errorBoxStyle.Render("✗ "+f.err) + "\n")
	}
	b.WriteString("\n" + dimStyle.Render("Enter next / Ctrl+S create · Tab field · ←→ toggle or adjust number · Esc cancel"))
	return modalStyle.Width(width).Render(b.String())
}

func (m model) renderNetFormModal() string {
	f := &m.netForm
	width := m.modalWidth(70)
	var b strings.Builder
	b.WriteString(titleStyle().Render("Network policy — "+f.vmName) + "\n\n")
	labelFor := func(field int) string {
		switch field {
		case netFieldMode:
			return "Mode"
		case netFieldDomains:
			return "Domains"
		case netFieldIPs:
			return "IP/CIDR"
		}
		return ""
	}
	valueFor := func(field int) string {
		switch field {
		case netFieldMode:
			return "‹ " + f.mode + " ›"
		case netFieldDomains:
			if strings.TrimSpace(f.domains) == "" {
				return "(comma/space separated, e.g. example.com, api.github.com)"
			}
			return f.domains
		case netFieldIPs:
			if strings.TrimSpace(f.ips) == "" {
				return "(comma/space separated, e.g. 1.2.3.4/32)"
			}
			return f.ips
		}
		return ""
	}
	for _, field := range f.activeFields() {
		label := fmt.Sprintf("%-9s", labelFor(field))
		val := valueFor(field)
		if field == f.focus {
			cursor := ""
			if field == netFieldDomains || field == netFieldIPs {
				cursor = "█"
			}
			b.WriteString(focusLabel.Render("› "+label) + " " + focusValue.Render(val+cursor) + "\n")
		} else {
			style := valueStyle
			if strings.HasPrefix(val, "(") {
				style = dimStyle
			}
			b.WriteString("  " + labelStyle.Render(label) + " " + style.Render(val) + "\n")
		}
	}
	if f.mode == "restricted" {
		if strings.TrimSpace(f.domains) == "" && strings.TrimSpace(f.ips) == "" {
			b.WriteString(dimStyle.Render("  restricted with no domains/IPs blocks all outbound traffic.") + "\n")
		} else {
			b.WriteString(dimStyle.Render("  restricted mode only allows the listed domains and IP/CIDR blocks.") + "\n")
		}
	} else if f.mode == "none" {
		b.WriteString(dimStyle.Render("  none mode blocks all VM egress; only host/SSH keeps working.") + "\n")
	} else {
		b.WriteString(dimStyle.Render("  allow mode gives the VM full NAT access like the host.") + "\n")
	}
	if f.err != "" {
		b.WriteString("\n" + errorBoxStyle.Render("✗ "+f.err) + "\n")
	}
	b.WriteString("\n" + dimStyle.Render("Enter next / Ctrl+S apply · Tab field · ←→/space toggle mode · Esc cancel"))
	return modalStyle.Width(width).Render(b.String())
}

func (m model) renderConfirmModal() string {
	width := m.modalWidth(64)
	var b strings.Builder
	b.WriteString(warnStyle.Render(m.confirm.title) + "\n\n")
	for _, line := range wrapText(m.confirm.detail, width-8) {
		b.WriteString(valueStyle.Render(line) + "\n")
	}
	b.WriteString("\n" + keyStyle.Render("y") + dimStyle.Render(" confirm") + "   " + keyStyle.Render("n/Esc") + dimStyle.Render(" cancel"))
	return modalStyle.Width(width).Render(b.String())
}

func (m model) renderBusyModal() string {
	width := m.modalWidth(54)
	body := warnStyle.Render("Working...") + "\n\n" + valueStyle.Render(m.busyText) + "\n\n" + dimStyle.Render("Please wait; operations run in the background.")
	return modalStyle.Width(width).Render(body)
}

func (m model) View() string {
	width, height := m.viewSize()
	top := m.renderTopBar(width)
	footer := m.renderFooter(width)
	status := m.renderStatusLine(width)
	used := lipgloss.Height(top) + lipgloss.Height(footer)
	if status != "" {
		used++
	}
	bodyH := height - used
	if bodyH < 12 {
		bodyH = 12
	}

	var body string
	switch m.mode {
	case modeHelp:
		body = m.renderHelp(width, bodyH)
	case modePrompt:
		body = lipgloss.Place(width, bodyH, lipgloss.Center, lipgloss.Center, m.renderPromptModal())
	case modeForm:
		body = lipgloss.Place(width, bodyH, lipgloss.Center, lipgloss.Center, m.renderFormModal())
	case modeNetForm:
		body = lipgloss.Place(width, bodyH, lipgloss.Center, lipgloss.Center, m.renderNetFormModal())
	case modeConfirm:
		body = lipgloss.Place(width, bodyH, lipgloss.Center, lipgloss.Center, m.renderConfirmModal())
	case modeBusy:
		body = lipgloss.Place(width, bodyH, lipgloss.Center, lipgloss.Center, m.renderBusyModal())
	default:
		body = m.renderBody(width, bodyH)
	}

	parts := []string{top, body}
	if status != "" {
		parts = append(parts, status)
	}
	parts = append(parts, footer)
	return strings.Join(parts, "\n")
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func valueOrDash(items []string) string {
	if len(items) == 0 {
		return "none"
	}
	return strings.Join(items, ", ")
}
