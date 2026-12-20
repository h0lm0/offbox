package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// fitWidth truncates or right-pads any (possibly ANSI-styled) string to width.
func fitWidth(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = strings.ReplaceAll(s, "\t", "  ")
	if ansi.StringWidth(s) > width {
		s = ansi.Truncate(s, width, "…")
	}
	if pad := width - ansi.StringWidth(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}

func fitPlain(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if ansi.StringWidth(s) <= width {
		return s
	}
	return ansi.Truncate(s, width, "…")
}

func fitLine(left, right string, width int) string {
	lw := ansi.StringWidth(left)
	rw := ansi.StringWidth(right)
	gap := width - lw - rw
	if gap < 1 {
		return ansi.Truncate(left+" "+right, width, "…")
	}
	return left + strings.Repeat(" ", gap) + right
}

func padPlain(s string, width int) string {
	if width <= 0 {
		return ""
	}
	s = fitPlain(s, width)
	if pad := width - ansi.StringWidth(s); pad > 0 {
		s += strings.Repeat(" ", pad)
	}
	return s
}

// renderBox draws a btop-style rounded panel with a title embedded in the top
// border and an optional right-aligned tag. It always occupies exactly
// width x height terminal cells.
func renderBox(title, tag, content string, width, height int, accent lipgloss.AdaptiveColor) string {
	if width < 12 {
		width = 12
	}
	if height < 3 {
		height = 3
	}
	border := lipgloss.NewStyle().Foreground(accent)
	titleSt := lipgloss.NewStyle().Bold(true).Foreground(accent)
	tagSt := lipgloss.NewStyle().Foreground(cMuted)

	title = strings.TrimSpace(title)
	if title == "" {
		title = " "
	}
	tag = strings.TrimSpace(tag)

	titleW := ansi.StringWidth(title)
	useTag := tag != ""
	tagW := 0
	if useTag {
		tagW = ansi.StringWidth(tag)
		fill := width - titleW - tagW - 8
		if fill < 1 {
			useTag = false
		}
	}
	if !useTag {
		maxTitle := width - 8
		if maxTitle < 1 {
			maxTitle = 1
		}
		title = fitPlain(title, maxTitle)
		titleW = ansi.StringWidth(title)
	}

	var top strings.Builder
	fill := width - titleW - 6
	if useTag {
		fill = width - titleW - tagW - 8
		top.WriteString(border.Render("╭─ "))
		top.WriteString(titleSt.Render(title))
		top.WriteString(border.Render(" " + strings.Repeat("─", fill) + " "))
		top.WriteString(tagSt.Render(tag))
		top.WriteString(border.Render(" ─╮"))
	} else {
		if fill < 0 {
			fill = 0
		}
		top.WriteString(border.Render("╭─ "))
		top.WriteString(titleSt.Render(title))
		top.WriteString(border.Render(" " + strings.Repeat("─", fill) + "─╮"))
	}

	innerH := height - 2
	contentW := width - 4
	lines := []string{}
	if content != "" {
		lines = strings.Split(strings.TrimRight(content, "\n"), "\n")
	}

	var out strings.Builder
	out.WriteString(top.String())
	out.WriteByte('\n')
	for i := 0; i < innerH; i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		out.WriteString(border.Render("│"))
		out.WriteByte(' ')
		out.WriteString(fitWidth(line, contentW))
		out.WriteByte(' ')
		out.WriteString(border.Render("│"))
		if i < innerH-1 {
			out.WriteByte('\n')
		}
	}
	if innerH > 0 {
		out.WriteByte('\n')
	}
	out.WriteString(border.Render("╰" + strings.Repeat("─", width-2) + "╯"))
	return out.String()
}

func gradientRule(width int, colors []lipgloss.AdaptiveColor) string {
	if width <= 0 {
		return ""
	}
	if len(colors) == 0 {
		colors = []lipgloss.AdaptiveColor{cPurple}
	}
	var b strings.Builder
	for i, c := range colors {
		start := i * width / len(colors)
		end := (i + 1) * width / len(colors)
		if end <= start {
			continue
		}
		b.WriteString(lipgloss.NewStyle().Foreground(c).Render(strings.Repeat("─", end-start)))
	}
	return b.String()
}

func percentFrac(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return math.Max(0, math.Min(100, float64(used)*100/float64(total)))
}

func meterColor(pct float64) lipgloss.AdaptiveColor {
	switch {
	case pct >= 85:
		return cRed
	case pct >= 65:
		return cYellow
	default:
		return cGreen
	}
}

// meter renders a compact btop-like block gauge.
func meter(pct float64, width int) string {
	if width < 1 {
		width = 1
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	filled := int(math.Round(pct / 100 * float64(width)))
	if filled > width {
		filled = width
	}
	fill := lipgloss.NewStyle().Foreground(meterColor(pct)).Render(strings.Repeat("█", filled))
	track := lipgloss.NewStyle().Foreground(cBorder).Render(strings.Repeat("░", width-filled))
	return fill + track
}

var sparkBlocks = []rune("▁▂▃▄▅▆▇█")

// sparkline renders the last `width` values as an 8-level block graph.
func sparkline(values []float64, width int) string {
	if width < 1 {
		return ""
	}
	if len(values) == 0 {
		return lipgloss.NewStyle().Foreground(cBorder).Render(strings.Repeat("·", width))
	}
	if len(values) > width {
		values = values[len(values)-width:]
	}
	start := width - len(values)
	var b strings.Builder
	if start > 0 {
		b.WriteString(lipgloss.NewStyle().Foreground(cBorder).Render(strings.Repeat("·", start)))
	}
	for _, v := range values {
		if v < 0 {
			v = 0
		}
		if v > 100 {
			v = 100
		}
		idx := int(math.Round(v / 100 * float64(len(sparkBlocks)-1)))
		if idx < 0 {
			idx = 0
		}
		if idx >= len(sparkBlocks) {
			idx = len(sparkBlocks) - 1
		}
		b.WriteString(lipgloss.NewStyle().Foreground(meterColor(v)).Render(string(sparkBlocks[idx])))
	}
	return b.String()
}

func areaGraph(values []float64, width, rows int) []string {
	if width < 1 || rows < 1 {
		return nil
	}
	// Pad on the left with zeros so new samples grow in from the right.
	cols := make([]float64, width)
	offset := width - len(values)
	for i, v := range values {
		idx := offset + i
		if idx < 0 {
			continue
		}
		if idx >= width {
			continue
		}
		if v < 0 {
			v = 0
		}
		if v > 100 {
			v = 100
		}
		cols[idx] = v
	}
	full := []rune("▁▂▃▄▅▆▇█")
	out := make([]string, rows)
	for row := 0; row < rows; row++ {
		fromBottom := rows - 1 - row
		var b strings.Builder
		for _, v := range cols {
			eighths := int(v/100*float64(rows*8) + 0.5)
			rem := eighths - fromBottom*8
			if rem <= 0 {
				b.WriteByte(' ')
				continue
			}
			ch := '█'
			if rem < 8 {
				if rem > 8 {
					rem = 8
				}
				ch = full[rem-1]
			}
			b.WriteString(lipgloss.NewStyle().Foreground(meterColor(v)).Render(string(ch)))
		}
		out[row] = b.String()
	}
	return out
}

func formatUptime(d time.Duration) string {
	secs := int64(d.Seconds())
	if secs <= 0 {
		return "-"
	}
	days := secs / 86400
	hours := (secs % 86400) / 3600
	mins := (secs % 3600) / 60
	if days > 0 {
		return fmt.Sprintf("%dd %02dh%02dm", days, hours, mins)
	}
	return fmt.Sprintf("%02dh%02dm", hours, mins)
}

func stateBadge(state string) string {
	switch state {
	case "running":
		return badgeRunning.Render("● running")
	case "shut off":
		return badgeStopped.Render("○ shut off")
	case "absent":
		return errStyle.Render("✕ absent")
	default:
		return badgeWarn.Render("◌ " + state)
	}
}

func netBadge(mode string) string {
	if mode == "" {
		mode = "allow"
	}
	switch mode {
	case "allow":
		return lipgloss.NewStyle().Foreground(cGreen).Render("allow")
	case "restricted":
		return lipgloss.NewStyle().Foreground(cYellow).Render("restricted")
	case "none":
		return lipgloss.NewStyle().Foreground(cRed).Render("none")
	default:
		return lipgloss.NewStyle().Foreground(cYellow).Render(mode)
	}
}

func stateBadgeCell(state string, width int) string {
	raw := "◌ " + state
	style := badgeWarn
	switch state {
	case "running":
		raw = "● running"
		style = badgeRunning
	case "shut off":
		raw = "○ shut off"
		style = badgeStopped
	case "absent":
		raw = "✕ absent"
		style = errStyle
	}
	raw = fitPlain(raw, width)
	pad := maxInt(0, width-ansi.StringWidth(raw))
	return style.Render(raw) + strings.Repeat(" ", pad)
}

func netBadgeCell(mode string, width int) string {
	if mode == "" {
		mode = "allow"
	}
	raw := fitPlain(mode, width)
	pad := maxInt(0, width-ansi.StringWidth(raw))
	return netBadge(mode) + strings.Repeat(" ", pad)
}

func keyHint(k, d string) string {
	return keyStyle.Render(k) + " " + dimStyle.Render(d)
}

func sectionLabel(title string, accent lipgloss.AdaptiveColor) string {
	return lipgloss.NewStyle().Bold(true).Foreground(accent).Render("▍ " + title)
}

func kvLine(label, value string, labelW int) string {
	if labelW < 6 {
		labelW = 6
	}
	return lipgloss.NewStyle().Foreground(cMuted).Render(fmt.Sprintf("%-*s", labelW, label)) + " " + value
}

func visibleWindow(count, cursor, size int) (int, int) {
	if size < 1 {
		size = 1
	}
	if count <= size {
		return 0, count
	}
	start := cursor - size/2
	if start < 0 {
		start = 0
	}
	if start+size > count {
		start = count - size
	}
	return start, start + size
}

func humanBytesU(n uint64) string {
	if n > uint64(^uint64(0)>>1) {
		return humanBytes(1<<62 - 1)
	}
	return humanBytes(int64(n))
}
