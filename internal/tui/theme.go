package tui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

// Theme is a set of colors for the TUI. The built-in themes follow popular
// Neovim colorschemes.
type Theme struct {
	Name string

	Bg      color.Color // screen background
	Panel   color.Color // header bar, key pills, column headings
	Select  color.Color // selected row
	Border  color.Color
	Fg      color.Color
	Muted   color.Color
	Accent  color.Color // titles, keys, the hxe badge
	Running color.Color
	Warn    color.Color // starting
	Error   color.Color // failed, stderr
	Info    color.Color // exited
	Spark   color.Color // CPU history
}

func hex(s string) color.Color { return lipgloss.Color(s) }

// Themes lists the built-in themes. The first is the default.
var Themes = []Theme{
	{
		Name: "tokyonight", Bg: hex("#1a1b26"), Panel: hex("#24283b"), Select: hex("#283457"),
		Border: hex("#3b4261"), Fg: hex("#c0caf5"), Muted: hex("#565f89"), Accent: hex("#7aa2f7"),
		Running: hex("#9ece6a"), Warn: hex("#e0af68"), Error: hex("#f7768e"), Info: hex("#7dcfff"),
		Spark: hex("#bb9af7"),
	},
	{
		Name: "catppuccin-mocha", Bg: hex("#1e1e2e"), Panel: hex("#313244"), Select: hex("#45475a"),
		Border: hex("#585b70"), Fg: hex("#cdd6f4"), Muted: hex("#7f849c"), Accent: hex("#89b4fa"),
		Running: hex("#a6e3a1"), Warn: hex("#f9e2af"), Error: hex("#f38ba8"), Info: hex("#89dceb"),
		Spark: hex("#cba6f7"),
	},
	{
		Name: "catppuccin-latte", Bg: hex("#eff1f5"), Panel: hex("#e6e9ef"), Select: hex("#ccd0da"),
		Border: hex("#bcc0cc"), Fg: hex("#4c4f69"), Muted: hex("#8c8fa1"), Accent: hex("#1e66f5"),
		Running: hex("#40a02b"), Warn: hex("#df8e1d"), Error: hex("#d20f39"), Info: hex("#04a5e5"),
		Spark: hex("#8839ef"),
	},
	{
		Name: "gruvbox", Bg: hex("#282828"), Panel: hex("#3c3836"), Select: hex("#504945"),
		Border: hex("#665c54"), Fg: hex("#ebdbb2"), Muted: hex("#928374"), Accent: hex("#fabd2f"),
		Running: hex("#b8bb26"), Warn: hex("#fe8019"), Error: hex("#fb4934"), Info: hex("#83a598"),
		Spark: hex("#8ec07c"),
	},
	{
		Name: "kanagawa", Bg: hex("#1f1f28"), Panel: hex("#2a2a37"), Select: hex("#223249"),
		Border: hex("#54546d"), Fg: hex("#dcd7ba"), Muted: hex("#727169"), Accent: hex("#7e9cd8"),
		Running: hex("#98bb6c"), Warn: hex("#e6c384"), Error: hex("#e46876"), Info: hex("#7fb4ca"),
		Spark: hex("#957fb8"),
	},
	{
		Name: "rose-pine", Bg: hex("#191724"), Panel: hex("#1f1d2e"), Select: hex("#26233a"),
		Border: hex("#403d52"), Fg: hex("#e0def4"), Muted: hex("#6e6a86"), Accent: hex("#c4a7e7"),
		Running: hex("#9ccfd8"), Warn: hex("#f6c177"), Error: hex("#eb6f92"), Info: hex("#31748f"),
		Spark: hex("#ebbcba"),
	},
	{
		Name: "nord", Bg: hex("#2e3440"), Panel: hex("#3b4252"), Select: hex("#434c5e"),
		Border: hex("#4c566a"), Fg: hex("#d8dee9"), Muted: hex("#616e88"), Accent: hex("#88c0d0"),
		Running: hex("#a3be8c"), Warn: hex("#ebcb8b"), Error: hex("#bf616a"), Info: hex("#81a1c1"),
		Spark: hex("#b48ead"),
	},
	{
		Name: "onedark", Bg: hex("#282c34"), Panel: hex("#31353f"), Select: hex("#3e4452"),
		Border: hex("#4b5263"), Fg: hex("#abb2bf"), Muted: hex("#5c6370"), Accent: hex("#61afef"),
		Running: hex("#98c379"), Warn: hex("#e5c07b"), Error: hex("#e86671"), Info: hex("#56b6c2"),
		Spark: hex("#c678dd"),
	},
	{
		// The terminal's own colors and background.
		Name: "terminal", Bg: lipgloss.NoColor{}, Panel: lipgloss.Color("0"), Select: lipgloss.Color("8"),
		Border: lipgloss.Color("8"), Fg: lipgloss.NoColor{}, Muted: lipgloss.Color("8"), Accent: lipgloss.Color("12"),
		Running: lipgloss.Color("10"), Warn: lipgloss.Color("11"), Error: lipgloss.Color("9"), Info: lipgloss.Color("14"),
		Spark: lipgloss.Color("13"),
	},
}

// ThemeNames lists the built-in theme names.
func ThemeNames() []string {
	names := make([]string, len(Themes))
	for i, t := range Themes {
		names[i] = t.Name
	}
	return names
}

// themeIndex returns the index of the named theme, and false if there is
// none by that name.
func themeIndex(name string) (int, bool) {
	for i, t := range Themes {
		if strings.EqualFold(t.Name, name) {
			return i, true
		}
	}
	return 0, false
}

// paint renders s in fg on bg. Every piece of the screen is painted with an
// explicit background, so the theme's background shows behind all of it.
func paint(s string, fg, bg color.Color) string {
	return lipgloss.NewStyle().Foreground(fg).Background(bg).Render(s)
}

func paintBold(s string, fg, bg color.Color) string {
	return lipgloss.NewStyle().Bold(true).Foreground(fg).Background(bg).Render(s)
}

func (t Theme) stateColor(state string) color.Color {
	switch state {
	case "running":
		return t.Running
	case "starting":
		return t.Warn
	case "failed":
		return t.Error
	case "exited":
		return t.Info
	}
	return t.Muted
}
