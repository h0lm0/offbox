package tui

import "github.com/charmbracelet/lipgloss"

var (
	accentColor  = lipgloss.AdaptiveColor{Light: "#5B3FD6", Dark: "#B79CFF"}
	accent2Color = lipgloss.AdaptiveColor{Light: "#0B7285", Dark: "#66D9E8"}
	successColor = lipgloss.AdaptiveColor{Light: "#2B8A3E", Dark: "#69DB7C"}
	warnColor    = lipgloss.AdaptiveColor{Light: "#E67700", Dark: "#FFD43B"}
	dangerColor  = lipgloss.AdaptiveColor{Light: "#C92A2A", Dark: "#FF8787"}
	mutedColor   = lipgloss.AdaptiveColor{Light: "#6C757D", Dark: "#8B949E"}
	textColor    = lipgloss.AdaptiveColor{Light: "#212529", Dark: "#E6EDF3"}
	borderColor  = lipgloss.AdaptiveColor{Light: "#CED4DA", Dark: "#30363D"}
	panelBg      = lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#0D1117"}
	selBg        = lipgloss.AdaptiveColor{Light: "#EDE7FF", Dark: "#2A2148"}
)

var (
	brandStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(accentColor).Padding(0, 1)
	subtitleStyle = lipgloss.NewStyle().Foreground(mutedColor)
	tabActive     = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#FFFFFF")).Background(accentColor).Padding(0, 1)
	tabInactive   = lipgloss.NewStyle().Foreground(mutedColor).Padding(0, 1)
	headerStyle   = lipgloss.NewStyle().Bold(true).Foreground(accent2Color)
	selectedStyle = lipgloss.NewStyle().Bold(true).Foreground(accentColor).Background(selBg)
	rowStyle      = lipgloss.NewStyle().Foreground(textColor)
	dimStyle      = lipgloss.NewStyle().Foreground(mutedColor)
	faintStyle    = lipgloss.NewStyle().Faint(true)
	okStyle       = lipgloss.NewStyle().Bold(true).Foreground(successColor)
	warnStyle     = lipgloss.NewStyle().Bold(true).Foreground(warnColor)
	errStyle      = lipgloss.NewStyle().Bold(true).Foreground(dangerColor)
	keyStyle      = lipgloss.NewStyle().Bold(true).Foreground(accent2Color)
	labelStyle    = lipgloss.NewStyle().Bold(true).Foreground(textColor)
	valueStyle    = lipgloss.NewStyle().Foreground(textColor)
	focusLabel    = lipgloss.NewStyle().Bold(true).Foreground(accentColor)
	focusValue    = lipgloss.NewStyle().Foreground(textColor).Background(selBg)
	panelStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(borderColor).Background(panelBg).Padding(0, 1)
	modalStyle    = lipgloss.NewStyle().Border(lipgloss.DoubleBorder()).BorderForeground(accentColor).Background(panelBg).Padding(1, 2)
	badgeRunning  = lipgloss.NewStyle().Bold(true).Foreground(successColor)
	badgeStopped  = lipgloss.NewStyle().Foreground(mutedColor)
	badgeWarn     = lipgloss.NewStyle().Bold(true).Foreground(warnColor)
	errorBoxStyle = lipgloss.NewStyle().Foreground(dangerColor).Bold(true)
)
