package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/ncnlvp/offbox/internal/core"
	"github.com/ncnlvp/offbox/internal/version"
)

func (m model) frameWidth() int {
	w := m.width
	if w <= 0 {
		w = 112
	}
	if w < 76 {
		w = 76
	}
	if w > 132 {
		w = 132
	}
	return w
}

func fitLine(left, right string, width int) string {
	lw := lipgloss.Width(left)
	rw := lipgloss.Width(right)
	gap := width - lw - rw
	if gap < 1 {
		return left + "  " + right
	}
	return left + strings.Repeat(" ", gap) + right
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
			if len([]rune(line))+1+len([]rune(w)) > width {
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

func (m model) renderHeader() string {
	width := m.frameWidth()
	left := brandStyle.Render("offbox") + " " + subtitleStyle.Render("disposable pentest VMs · KVM/libvirt")
	rightText := "v" + version.Current().Version
	if m.data.currentBase != "" {
		base := m.data.currentBase
		if len(base) > 30 {
			base = base[:27] + "..."
		}
		rightText += " · base " + base
	}
	right := dimStyle.Render(rightText)
	line1 := fitLine(left, right, width)
	tabs := []struct {
		id    tabID
		label string
		count int
	}{
		{tabVMs, "VMs", len(m.data.vms)},
		{tabVolumes, "Volumes", len(m.data.volumes)},
		{tabImages, "Images", len(m.data.bases)},
		{tabHost, "Host", 0},
	}
	var parts []string
	for i, t := range tabs {
		label := fmt.Sprintf("%d %s", i+1, t.label)
		if t.count > 0 || t.id == tabVMs || t.id == tabVolumes || t.id == tabImages {
			label += fmt.Sprintf(" (%d)", t.count)
		}
		if m.tab == t.id {
			parts = append(parts, tabActive.Render(label))
		} else {
			parts = append(parts, tabInactive.Render(label))
		}
	}
	return line1 + "\n" + lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

func stateBadge(state string) string {
	switch state {
	case "running":
		return badgeRunning.Render("running")
	case "shut off":
		return badgeStopped.Render("shut off")
	case "absent":
		return errStyle.Render("absent")
	default:
		return badgeWarn.Render(state)
	}
}

func (m model) renderVMTable() string {
	if len(m.data.vms) == 0 {
		return dimStyle.Render("No VMs yet.") + "\n\n" +
			valueStyle.Render("Press n to create a VM, g for a GUI VM, or use:") + "\n" +
			keyStyle.Render("./offbox new lab1 --net allow") + "\n" +
			keyStyle.Render("./offbox new win --gui --net restricted --domain example.com")
	}
	header := fmt.Sprintf("%-16s %-9s %-4s %-10s %-15s", "NAME", "STATE", "TYPE", "NET", "IP")
	lines := []string{headerStyle.Render(header)}
	for i, v := range m.data.vms {
		typ := "cli"
		if v.GUI {
			typ = "gui"
		}
		ip := v.IP
		if ip == "" {
			ip = "-"
		}
		line := fmt.Sprintf("%-16s %-9s %-4s %-10s %-15s", v.Name, v.State, typ, v.NetMode, ip)
		if i == m.vmCursor {
			lines = append(lines, selectedStyle.Render("▸ "+line))
		} else {
			lines = append(lines, rowStyle.Render("  "+line))
		}
	}
	return strings.Join(lines, "\n")
}

func (m model) renderVMDetails() string {
	meta, ok := m.selectedMeta()
	if !ok {
		return dimStyle.Render("Select a VM to see its details.")
	}
	sel := m.selectedVM()
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n", headerStyle.Render(meta.Name))
	state := "absent"
	if sel != nil {
		state = sel.State
	}
	fmt.Fprintf(&b, "%s %s\n", labelStyle.Render("State    :"), stateBadge(state))
	typ := "CLI"
	if meta.GUI {
		typ = "GUI (XFCE + SPICE)"
	}
	fmt.Fprintf(&b, "%s %s\n", labelStyle.Render("Type     :"), typ)
	fmt.Fprintf(&b, "%s %s\n", labelStyle.Render("Keyboard :"), core.KeymapForMeta(meta))
	mode := meta.Net.Mode
	if mode == "" {
		mode = "allow"
	}
	fmt.Fprintf(&b, "%s %s\n", labelStyle.Render("Network  :"), mode)
	if mode == "restricted" {
		if len(meta.Net.Domains) > 0 {
			fmt.Fprintf(&b, "%s %s\n", labelStyle.Render("  domains:"), strings.Join(meta.Net.Domains, ", "))
		}
		if len(meta.Net.IPs) > 0 {
			fmt.Fprintf(&b, "%s %s\n", labelStyle.Render("  ip/cidr:"), strings.Join(meta.Net.IPs, ", "))
		}
		if len(meta.Net.Domains) == 0 && len(meta.Net.IPs) == 0 {
			fmt.Fprintf(&b, "%s %s\n", labelStyle.Render("  allow  :"), "nothing allowed (all egress blocked)")
		}
	}
	fmt.Fprintf(&b, "%s %d vCPU · %d MiB · %d GiB\n", labelStyle.Render("Resources:"), meta.CPUs, meta.MemoryMiB, meta.DiskGiB)
	base := meta.BaseImage
	if base == "" {
		base = "legacy"
	}
	fmt.Fprintf(&b, "%s %s\n", labelStyle.Render("Base img :"), base)
	if sel != nil && sel.IP != "" {
		fmt.Fprintf(&b, "%s %s\n", labelStyle.Render("IP       :"), sel.IP)
	}
	pw := "not set"
	if meta.ConsolePassword != "" {
		pw = "set (serial login enabled)"
	}
	fmt.Fprintf(&b, "%s %s\n", labelStyle.Render("Console  :"), pw)
	fmt.Fprintf(&b, "%s %s\n", labelStyle.Render("Created  :"), meta.Created)
	fmt.Fprintf(&b, "%s\n", labelStyle.Render("Volumes  :"))
	if len(meta.Volumes) == 0 {
		b.WriteString("  " + dimStyle.Render("none") + "\n")
	} else {
		for _, v := range meta.Volumes {
			fmt.Fprintf(&b, "  %s → %s %s\n", v.Source, v.Target, dimStyle.Render("["+roLabel(v.ReadOnly)+"]"))
		}
	}
	fmt.Fprintf(&b, "%s\n", labelStyle.Render("Snapshots:"))
	snaps := m.data.snapshots[meta.Name]
	if len(snaps) == 0 {
		b.WriteString("  " + dimStyle.Render("none") + "\n")
	} else {
		var parts []string
		for _, s := range snaps {
			parts = append(parts, s.Name)
		}
		b.WriteString("  " + strings.Join(parts, ", ") + "\n")
	}
	b.WriteString("\n" + faintStyle.Render("Enter ssh/start · u start · s stop · x console · G gui · m network"))
	return b.String()
}

func (m model) renderVMsTab() string {
	inner := m.frameWidth() - 6
	if inner >= 96 {
		leftW := inner*58/100 - 2
		rightW := inner - leftW - 2
		left := panelStyle.Width(leftW).Render(m.renderVMTable())
		right := panelStyle.Width(rightW).Render(m.renderVMDetails())
		return lipgloss.JoinHorizontal(lipgloss.Top, left, right)
	}
	table := panelStyle.Width(inner).Render(m.renderVMTable())
	details := panelStyle.Width(inner).Render(m.renderVMDetails())
	return table + "\n" + details
}

func (m model) renderVolumesTab() string {
	inner := m.frameWidth() - 6
	if len(m.data.volumes) == 0 {
		body := dimStyle.Render("No named volumes yet.") + "\n\n" +
			valueStyle.Render("Press n to create one, or create a VM with -v loot:/loot.") + "\n" +
			faintStyle.Render("Named volumes live in .state/volumes/<name> and can be shared by several VMs.")
		return panelStyle.Width(inner).Render(body)
	}
	header := fmt.Sprintf("%-22s %-38s %s", "NAME", "HOST PATH", "USED BY")
	lines := []string{headerStyle.Render(header)}
	for i, v := range m.data.volumes {
		used := strings.Join(v.UsedBy, ",")
		if used == "" {
			used = "-"
		}
		line := fmt.Sprintf("%-22s %-38s %s", v.Name, v.Path, used)
		if i == m.volCursor {
			lines = append(lines, selectedStyle.Render("▸ "+line))
		} else {
			lines = append(lines, rowStyle.Render("  "+line))
		}
	}
	body := panelStyle.Width(inner).Render(strings.Join(lines, "\n"))
	sel := m.selectedVolume()
	detailText := ""
	if sel != nil {
		detailText = fmt.Sprintf("%s\n%s %s\n%s %s\n%s %s",
			headerStyle.Render(sel.Name),
			labelStyle.Render("Path    :"), sel.Path,
			labelStyle.Render("Used by :"), valueOrDash(sel.UsedBy),
			labelStyle.Render("Actions :"), "d delete this named volume (refused while in use) · n create",
		)
	}
	if detailText != "" {
		body += "\n" + panelStyle.Width(inner).Render(detailText)
	}
	return body
}

func valueOrDash(items []string) string {
	if len(items) == 0 {
		return "none"
	}
	return strings.Join(items, ", ")
}

func (m model) renderImagesTab() string {
	inner := m.frameWidth() - 6
	if len(m.data.bases) == 0 {
		body := dimStyle.Render("No golden images found.") + "\n\n" +
			valueStyle.Render("Build one with: ./offbox build --docker") + "\n" +
			faintStyle.Render("Versioned images are stored in .cache/offbox-base-<checksum>.qcow2.")
		return panelStyle.Width(inner).Render(body)
	}
	header := fmt.Sprintf("%-3s %-34s %-9s %-22s %s", "", "IMAGE", "SIZE", "USED BY", "MODIFIED")
	lines := []string{headerStyle.Render(header)}
	for i, b := range m.data.bases {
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
		line := fmt.Sprintf("%-3s %-34s %-9s %-22s %s", mark+" ", b.Name, humanBytes(b.Size), used, mod)
		if i == m.baseCursor {
			lines = append(lines, selectedStyle.Render("▸ "+line))
		} else {
			lines = append(lines, rowStyle.Render("  "+line))
		}
	}
	body := panelStyle.Width(inner).Render(strings.Join(lines, "\n"))
	sel := m.selectedBase()
	if sel != nil {
		cur := "no"
		if sel.Current {
			cur = "yes (current pointer)"
		}
		detail := fmt.Sprintf("%s\n%s %s\n%s %s\n%s %s\n%s %s\n%s %s",
			headerStyle.Render(sel.Name),
			labelStyle.Render("Path    :"), sel.Path,
			labelStyle.Render("Size    :"), humanBytes(sel.Size),
			labelStyle.Render("Modified:"), sel.ModTime,
			labelStyle.Render("Current :"), cur,
			labelStyle.Render("Used by :"), valueOrDash(sel.InUseBy),
		)
		if sel.Checksum != "" {
			detail += fmt.Sprintf("\n%s %s", labelStyle.Render("Checksum:"), sel.Checksum)
		}
		detail += "\n" + faintStyle.Render("Current image: "+m.data.baseSummary+" · g runs GC on unreferenced images")
		body += "\n" + panelStyle.Width(inner).Render(detail)
	}
	return body
}

func (m model) renderHostTab() string {
	inner := m.frameWidth() - 6
	info := version.Current()
	head := fmt.Sprintf("%s %s\n%s %s · %s\n%s %s\n%s %s",
		labelStyle.Render("Version  :"), version.String(),
		labelStyle.Render("Platform :"), info.OS+"/"+info.Arch, info.GoVersion,
		labelStyle.Render("Root     :"), core.Root,
		labelStyle.Render("Base     :"), m.data.baseSummary,
	)
	var lines []string
	bad := 0
	for _, it := range m.data.checks {
		status := "ok"
		statusStyle := okStyle
		if !it.OK {
			bad++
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
		lines = append(lines, fmt.Sprintf("%s  %s", statusStyle.Render(fmt.Sprintf("%-6s", status)), dimStyle.Render(detail)))
	}
	summary := okStyle.Render("all checks passed")
	if bad > 0 {
		summary = warnStyle.Render(fmt.Sprintf("%d item(s) need attention", bad))
	}
	body := headerStyle.Render("Host / prerequisites") + "  " + summary + "\n\n" + head + "\n" + strings.Join(lines, "\n")
	return panelStyle.Width(inner).Render(body)
}

func (m model) renderBody() string {
	switch m.tab {
	case tabVMs:
		return m.renderVMsTab()
	case tabVolumes:
		return m.renderVolumesTab()
	case tabImages:
		return m.renderImagesTab()
	case tabHost:
		return m.renderHostTab()
	}
	return ""
}

func (m model) renderStatus() string {
	if m.status == "" {
		return ""
	}
	if m.statusErr {
		return errorBoxStyle.Render("✗ " + m.status)
	}
	return okStyle.Render("✓ " + m.status)
}

func keyHint(k, d string) string {
	return keyStyle.Render(k) + " " + dimStyle.Render(d)
}

func (m model) renderFooter() string {
	switch m.mode {
	case modeForm:
		return strings.Join([]string{
			keyHint("↑↓/Tab", "field"),
			keyHint("←→", "toggle/adjust"),
			keyHint("Ctrl+S", "create & start"),
			keyHint("Esc", "cancel"),
		}, dimStyle.Render(" · "))
	case modeNetForm:
		return strings.Join([]string{
			keyHint("↑↓/Tab", "field"),
			keyHint("←→/space", "toggle network mode"),
			keyHint("Ctrl+S", "apply"),
			keyHint("Esc", "cancel"),
		}, dimStyle.Render(" · "))
	case modePrompt:
		return strings.Join([]string{keyHint("Enter", "confirm"), keyHint("Esc", "cancel")}, dimStyle.Render(" · "))
	case modeConfirm:
		return strings.Join([]string{keyHint("y", "confirm"), keyHint("n/Esc", "cancel")}, dimStyle.Render(" · "))
	case modeBusy:
		return keyHint("Ctrl+C", "quit")
	case modeHelp:
		return keyHint("any key", "close help")
	}
	var hints []string
	switch m.tab {
	case tabVMs:
		hints = []string{
			keyHint("Enter", "ssh/start"), keyHint("n", "new CLI"), keyHint("g", "new GUI"),
			keyHint("u", "start"), keyHint("s", "stop"), keyHint("x", "console"),
			keyHint("m", "network"), keyHint("R", "reset"), keyHint("d", "destroy"),
		}
	case tabVolumes:
		hints = []string{keyHint("n", "create"), keyHint("d", "delete"), keyHint("↑↓", "move")}
	case tabImages:
		hints = []string{keyHint("g", "gc unused"), keyHint("↑↓", "move")}
	case tabHost:
		hints = []string{keyHint("r", "re-check")}
	}
	hints = append(hints, keyHint("r", "refresh"), keyHint("Tab/1-4", "tabs"), keyHint("?", "help"), keyHint("q", "quit"))
	return strings.Join(hints, dimStyle.Render(" · "))
}

func (m model) renderPromptModal() string {
	width := m.frameWidth() - 10
	if width < 40 {
		width = 40
	}
	var b strings.Builder
	b.WriteString(headerStyle.Render(m.prompt.title) + "\n")
	if m.prompt.hint != "" {
		for _, line := range wrapText(m.prompt.hint, width-4) {
			b.WriteString(dimStyle.Render(line) + "\n")
		}
	}
	b.WriteString("\n")
	b.WriteString(focusValue.Render(m.prompt.value+"█") + "\n")
	return modalStyle.Width(width).Render(b.String())
}

func (m model) renderFormModal() string {
	f := &m.form
	width := m.frameWidth() - 8
	if width < 54 {
		width = 54
	}
	var b strings.Builder
	title := "New VM"
	if f.kind == "GUI" {
		title = "New GUI VM (XFCE + SPICE)"
	} else {
		title = "New CLI VM"
	}
	b.WriteString(headerStyle.Render(title) + "\n\n")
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
	width := m.frameWidth() - 8
	if width < 54 {
		width = 54
	}
	var b strings.Builder
	b.WriteString(headerStyle.Render("Network policy — "+f.vmName) + "\n\n")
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
	width := m.frameWidth() - 10
	if width < 44 {
		width = 44
	}
	var b strings.Builder
	b.WriteString(warnStyle.Render(m.confirm.title) + "\n\n")
	for _, line := range wrapText(m.confirm.detail, width-6) {
		b.WriteString(valueStyle.Render(line) + "\n")
	}
	b.WriteString("\n" + keyStyle.Render("y") + dimStyle.Render(" confirm") + "   " + keyStyle.Render("n/Esc") + dimStyle.Render(" cancel"))
	return modalStyle.Width(width).Render(b.String())
}

func (m model) renderBusyModal() string {
	width := m.frameWidth() - 10
	if width < 40 {
		width = 40
	}
	body := warnStyle.Render("Working...") + "\n\n" + valueStyle.Render(m.busyText) + "\n\n" + dimStyle.Render("Please wait; operations run in the background.")
	return modalStyle.Width(width).Render(body)
}

func (m model) renderHelp() string {
	width := m.frameWidth() - 8
	if width < 60 {
		width = 60
	}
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
	b.WriteString(titleStyle().Render("offbox TUI — help") + "\n\n")
	for _, sec := range sections {
		b.WriteString(headerStyle.Render(sec.title) + "\n")
		for _, row := range sec.rows {
			b.WriteString(fmt.Sprintf("  %-24s %s\n", keyStyle.Render(row[0]), dimStyle.Render(row[1])))
		}
		b.WriteString("\n")
	}
	b.WriteString(dimStyle.Render("Press any key to return. Modal dialogs: Enter confirm / Esc cancel, Ctrl+S submits the VM form."))
	return modalStyle.Width(width).Render(b.String())
}

func titleStyle() lipgloss.Style {
	return lipgloss.NewStyle().Bold(true).Foreground(accentColor)
}

func (m model) View() string {
	if m.mode == modeHelp {
		return m.renderHelp() + "\n"
	}
	var parts []string
	parts = append(parts, m.renderHeader(), "", m.renderBody())
	switch m.mode {
	case modePrompt:
		parts = append(parts, "", m.renderPromptModal())
	case modeForm:
		parts = append(parts, "", m.renderFormModal())
	case modeNetForm:
		parts = append(parts, "", m.renderNetFormModal())
	case modeConfirm:
		parts = append(parts, "", m.renderConfirmModal())
	case modeBusy:
		parts = append(parts, "", m.renderBusyModal())
	}
	if status := m.renderStatus(); status != "" && m.mode != modeBusy {
		parts = append(parts, "", status)
	}
	parts = append(parts, "", m.renderFooter())
	return strings.Join(parts, "\n") + "\n"
}
