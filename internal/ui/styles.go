package ui

import (
	catppuccin "github.com/catppuccin/go"
	"github.com/charmbracelet/lipgloss"
)

type palette struct {
	RedPiece     lipgloss.Color
	RedKing      lipgloss.Color
	WhitePiece   lipgloss.Color
	WhiteKing    lipgloss.Color
	LightSq      lipgloss.Color
	DarkSq       lipgloss.Color
	CursorSq     lipgloss.Color
	SelectedSq   lipgloss.Color
	StepSq       lipgloss.Color
	CaptureSq    lipgloss.Color
	LastOriginSq lipgloss.Color
	LastDestSq   lipgloss.Color
	LastCapSq    lipgloss.Color
	FlashSq      lipgloss.Color
	StepFg       lipgloss.Color
	CaptureFg    lipgloss.Color
	OriginFg     lipgloss.Color
	CapMarkerFg  lipgloss.Color
	Title        lipgloss.Color
	Accent       lipgloss.Color
	Text         lipgloss.Color
	Subtext      lipgloss.Color
	Muted        lipgloss.Color
	Surface      lipgloss.Color
	Border       lipgloss.Color
	Error        lipgloss.Color
	Win          lipgloss.Color
}

var colors = func() palette {
	m := catppuccin.Mocha
	return palette{
		RedPiece:     lipgloss.Color("#ff5c77"),
		RedKing:      lipgloss.Color("#ff8fa3"),
		WhitePiece:   lipgloss.Color("#f5f7ff"),
		WhiteKing:    lipgloss.Color("#ffe599"),
		LightSq:      lipgloss.Color("#585b70"),
		DarkSq:       lipgloss.Color("#1e2030"),
		CursorSq:     lipgloss.Color("#494d64"),
		SelectedSq:   lipgloss.Color("#5c4b22"),
		StepSq:       lipgloss.Color("#234733"),
		CaptureSq:    lipgloss.Color("#1f544c"),
		LastOriginSq: lipgloss.Color("#3b4261"),
		LastDestSq:   lipgloss.Color("#3d4d7a"),
		LastCapSq:    lipgloss.Color("#522434"),
		FlashSq:      lipgloss.Color("#735e22"),
		StepFg:       lipgloss.Color(m.Green().Hex),
		CaptureFg:    lipgloss.Color(m.Teal().Hex),
		OriginFg:     lipgloss.Color("#f9e2af"),
		CapMarkerFg:  lipgloss.Color("#ff7b93"),
		Title:        lipgloss.Color(m.Mauve().Hex),
		Accent:       lipgloss.Color(m.Yellow().Hex),
		Text:         lipgloss.Color(m.Text().Hex),
		Subtext:      lipgloss.Color(m.Subtext0().Hex),
		Muted:        lipgloss.Color(m.Overlay0().Hex),
		Surface:      lipgloss.Color(m.Surface0().Hex),
		Border:       lipgloss.Color(m.Surface2().Hex),
		Error:        lipgloss.Color(m.Red().Hex),
		Win:          lipgloss.Color(m.Green().Hex),
	}
}()

var (
	titleStyle     = lipgloss.NewStyle().Bold(true).Foreground(colors.Title)
	subtitleStyle  = lipgloss.NewStyle().Foreground(colors.Subtext)
	selectedStyle  = lipgloss.NewStyle().Bold(true).Foreground(colors.Accent)
	normalStyle    = lipgloss.NewStyle().Foreground(colors.Text)
	helpStyle      = lipgloss.NewStyle().Foreground(colors.Muted)
	errorStyle     = lipgloss.NewStyle().Bold(true).Foreground(colors.Error)
	turnStyle      = lipgloss.NewStyle().Bold(true).Foreground(colors.Win)
	waitTurnStyle  = lipgloss.NewStyle().Foreground(colors.Subtext)
	redStyle       = lipgloss.NewStyle().Bold(true).Foreground(colors.RedPiece)
	whiteStyle     = lipgloss.NewStyle().Bold(true).Foreground(colors.WhitePiece)
	stepStyle      = lipgloss.NewStyle().Bold(true).Foreground(colors.StepFg)
	captureStyle   = lipgloss.NewStyle().Bold(true).Foreground(colors.CaptureFg)
	originStyle    = lipgloss.NewStyle().Bold(true).Foreground(colors.OriginFg)
	capMarkerStyle = lipgloss.NewStyle().Bold(true).Foreground(colors.CapMarkerFg)
	coordStyle     = lipgloss.NewStyle().Foreground(colors.Subtext)
	codeBoxStyle   = lipgloss.NewStyle().
			Bold(true).
			Foreground(colors.Text).
			Background(colors.Surface).
			Padding(0, 2)
	historyBoxStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(colors.Border).
			Padding(0, 1).
			Width(26)
)
