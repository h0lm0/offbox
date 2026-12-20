package tui

import "github.com/charmbracelet/lipgloss"

// btop-inspired palette. Dark values are the primary target; light variants
// keep the same colorful identity while remaining readable on light terminals.
var (
	cInk     = lipgloss.AdaptiveColor{Light: "#0B0F14", Dark: "#0B0F14"}
	cText    = lipgloss.AdaptiveColor{Light: "#24292F", Dark: "#E6EDF3"}
	cMuted   = lipgloss.AdaptiveColor{Light: "#57606A", Dark: "#7D8590"}
	cFaint   = lipgloss.AdaptiveColor{Light: "#8C959F", Dark: "#4B5563"}
	cBorder  = lipgloss.AdaptiveColor{Light: "#BFC7D1", Dark: "#2B3440"}
	cBg      = lipgloss.AdaptiveColor{Light: "#F6F8FA", Dark: "#0D1117"}
	cPanelBg = lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#0E141B"}
	cSelect  = lipgloss.AdaptiveColor{Light: "#E7F5FF", Dark: "#1C2A3A"}

	cCyan   = lipgloss.AdaptiveColor{Light: "#0C8599", Dark: "#56D4DD"}
	cBlue   = lipgloss.AdaptiveColor{Light: "#1971C2", Dark: "#61AFEF"}
	cPurple = lipgloss.AdaptiveColor{Light: "#7048E8", Dark: "#C099FF"}
	cPink   = lipgloss.AdaptiveColor{Light: "#C2255C", Dark: "#FF79C6"}
	cGreen  = lipgloss.AdaptiveColor{Light: "#2B8A3E", Dark: "#8CE99A"}
	cYellow = lipgloss.AdaptiveColor{Light: "#A57400", Dark: "#FFD43B"}
	cOrange = lipgloss.AdaptiveColor{Light: "#D9480F", Dark: "#FFA94D"}
	cRed    = lipgloss.AdaptiveColor{Light: "#C92A2A", Dark: "#FF6B6B"}
)

var (
	brandStyle    = lipgloss.NewStyle().Bold(true).Foreground(cInk).Background(cPurple).Padding(0, 1)
	subtitleStyle = lipgloss.NewStyle().Foreground(cMuted)
	clockStyle    = lipgloss.NewStyle().Bold(true).Foreground(cBlue)
	headerStyle   = lipgloss.NewStyle().Bold(true).Foreground(cCyan)
	titleStyleRun = lipgloss.NewStyle().Bold(true)
	labelStyle    = lipgloss.NewStyle().Bold(true).Foreground(cText)
	valueStyle    = lipgloss.NewStyle().Foreground(cText)
	dimStyle      = lipgloss.NewStyle().Foreground(cMuted)
	faintStyle    = lipgloss.NewStyle().Foreground(cFaint)
	rowStyle      = lipgloss.NewStyle().Foreground(cText)
	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(cText).Background(cSelect)
	keyStyle      = lipgloss.NewStyle().Bold(true).Foreground(cCyan)
	sectionStyle  = lipgloss.NewStyle().Bold(true)
	okStyle       = lipgloss.NewStyle().Bold(true).Foreground(cGreen)
	warnStyle     = lipgloss.NewStyle().Bold(true).Foreground(cYellow)
	errStyle      = lipgloss.NewStyle().Bold(true).Foreground(cRed)
	focusLabel    = lipgloss.NewStyle().Bold(true).Foreground(cPurple)
	focusValue    = lipgloss.NewStyle().Foreground(cText).Background(cSelect)
	errorBoxStyle = lipgloss.NewStyle().Foreground(cRed).Bold(true)

	badgeRunning = lipgloss.NewStyle().Bold(true).Foreground(cGreen)
	badgeStopped = lipgloss.NewStyle().Foreground(cMuted)
	badgeWarn    = lipgloss.NewStyle().Bold(true).Foreground(cYellow)

	modalStyle     = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(cPurple).Padding(1, 2)
	panelBodyStyle = lipgloss.NewStyle().Foreground(cText)
)

func titleStyle() lipgloss.Style {
	return titleStyleRun.Foreground(cPurple)
}

func accentStyle(c lipgloss.AdaptiveColor) lipgloss.Style {
	return lipgloss.NewStyle().Bold(true).Foreground(c)
}

func tabStyle(accent lipgloss.AdaptiveColor, active bool) lipgloss.Style {
	if active {
		return lipgloss.NewStyle().Bold(true).Foreground(cInk).Background(accent).Padding(0, 1)
	}
	return lipgloss.NewStyle().Foreground(accent).Padding(0, 1)
}
