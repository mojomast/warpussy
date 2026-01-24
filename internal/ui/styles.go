package ui

import "github.com/charmbracelet/lipgloss"

// Color palette - Warp-inspired dark theme
var (
	// Primary colors
	PrimaryColor   = lipgloss.Color("#7C3AED") // Purple
	SecondaryColor = lipgloss.Color("#06B6D4") // Cyan
	AccentColor    = lipgloss.Color("#F59E0B") // Amber

	// Background colors
	BgDark      = lipgloss.Color("#0D1117")
	BgMedium    = lipgloss.Color("#161B22")
	BgLight     = lipgloss.Color("#21262D")
	BgHighlight = lipgloss.Color("#30363D")

	// Text colors
	TextPrimary   = lipgloss.Color("#E6EDF3")
	TextSecondary = lipgloss.Color("#8B949E")
	TextMuted     = lipgloss.Color("#6E7681")

	// Status colors
	SuccessColor = lipgloss.Color("#3FB950")
	ErrorColor   = lipgloss.Color("#F85149")
	WarningColor = lipgloss.Color("#D29922")
	InfoColor    = lipgloss.Color("#58A6FF")
)

// Styles
var (
	// Block styles
	BlockStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(BgHighlight).
			Padding(0, 1).
			MarginBottom(1)

	ActiveBlockStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(PrimaryColor).
				Padding(0, 1).
				MarginBottom(1)

	// Command prompt styles
	PromptStyle = lipgloss.NewStyle().
			Foreground(PrimaryColor).
			Bold(true)

	DirectoryStyle = lipgloss.NewStyle().
			Foreground(SecondaryColor)

	GitBranchStyle = lipgloss.NewStyle().
			Foreground(AccentColor)

	// Input styles
	InputStyle = lipgloss.NewStyle().
			Background(BgLight).
			Foreground(TextPrimary).
			Padding(0, 1)

	PlaceholderStyle = lipgloss.NewStyle().
				Foreground(TextMuted).
				Italic(true)

	// Output styles
	OutputStyle = lipgloss.NewStyle().
			Foreground(TextPrimary)

	ErrorOutputStyle = lipgloss.NewStyle().
				Foreground(ErrorColor)

	// Header styles
	HeaderStyle = lipgloss.NewStyle().
			Background(BgMedium).
			Foreground(TextPrimary).
			Padding(0, 2).
			Bold(true)

	// Status bar styles
	StatusBarStyle = lipgloss.NewStyle().
			Background(BgMedium).
			Foreground(TextSecondary).
			Padding(0, 1)

	StatusItemStyle = lipgloss.NewStyle().
			Foreground(TextSecondary).
			Padding(0, 1)

	StatusKeyStyle = lipgloss.NewStyle().
			Foreground(PrimaryColor).
			Bold(true)

	// Suggestion/autocomplete styles
	SuggestionStyle = lipgloss.NewStyle().
			Background(BgLight).
			Foreground(TextPrimary).
			Padding(0, 1)

	SuggestionSelectedStyle = lipgloss.NewStyle().
				Background(PrimaryColor).
				Foreground(TextPrimary).
				Padding(0, 1)

	// Scrollbar styles
	ScrollbarStyle = lipgloss.NewStyle().
			Foreground(BgHighlight)

	ScrollbarThumbStyle = lipgloss.NewStyle().
				Foreground(TextMuted)

	// Title styles
	TitleStyle = lipgloss.NewStyle().
			Foreground(TextPrimary).
			Bold(true).
			MarginBottom(1)

	SubtitleStyle = lipgloss.NewStyle().
			Foreground(TextSecondary).
			MarginBottom(1)

	// Help styles
	HelpKeyStyle = lipgloss.NewStyle().
			Foreground(PrimaryColor)

	HelpDescStyle = lipgloss.NewStyle().
			Foreground(TextMuted)

	// AI suggestion styles
	AIStyle = lipgloss.NewStyle().
		Background(lipgloss.Color("#1C1C3A")).
		Foreground(lipgloss.Color("#A78BFA")).
		Padding(0, 1).
		Italic(true)

	AILabelStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("#7C3AED")).
			Bold(true)
)

// Helper functions for consistent styling
func RenderBlock(content string, active bool) string {
	if active {
		return ActiveBlockStyle.Render(content)
	}
	return BlockStyle.Render(content)
}

func RenderPrompt(dir, branch string) string {
	prompt := PromptStyle.Render("❯ ")
	dirPart := DirectoryStyle.Render(dir)
	if branch != "" {
		branchPart := GitBranchStyle.Render(" " + branch)
		return dirPart + branchPart + " " + prompt
	}
	return dirPart + " " + prompt
}

func RenderStatusBar(items ...string) string {
	var parts []string
	for _, item := range items {
		parts = append(parts, StatusItemStyle.Render(item))
	}
	return StatusBarStyle.Render(lipgloss.JoinHorizontal(lipgloss.Left, parts...))
}

func RenderHelp(bindings map[string]string) string {
	var parts []string
	for key, desc := range bindings {
		parts = append(parts, HelpKeyStyle.Render(key)+" "+HelpDescStyle.Render(desc))
	}
	return lipgloss.JoinHorizontal(lipgloss.Left, parts...)
}
