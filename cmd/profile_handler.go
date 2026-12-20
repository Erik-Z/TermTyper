package cmd

import (
	"fmt"
	"math"
	"strings"
	"time"

	"termtyper/database"
	"termtyper/stats"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	profileHistoryLimit = 1000
	profileBarWidth     = 20
	profileModeNameLen  = 5
	profileSplitRatio   = 66 // percent of the width given to the stats pane
)

var profileNavItems = []string{"Test History", "User Settings", "Change Password"}

var profileSparkBlocks = []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

// ProfileHandler shows the user's typing analytics next to a navigation menu.
type ProfileHandler struct {
	*BaseStateHandler
	cursor int
	report stats.Report
	loaded bool
	err    error
}

func NewProfileHandler() *ProfileHandler {
	return &ProfileHandler{BaseStateHandler: NewBaseStateHandler(StateProfile)}
}

// OnEnter loads the analytics once, when the screen is installed.
func (h *ProfileHandler) OnEnter(context *StateContext) tea.Cmd {
	h.loaded = false
	h.err = nil

	m := context.model
	var user *database.ApplicationUser
	if m.session != nil {
		user = m.session.User
	}
	if user == nil || user.Id <= 0 {
		h.loaded = true
		return nil
	}

	records, lifetime, err := h.load(m, user)
	if err != nil {
		h.err = err
		h.loaded = true
		return nil
	}
	h.report = stats.FromHistory(records).WithLifetime(lifetime)
	h.loaded = true
	return nil
}

func (h *ProfileHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			return NewMainMenuHandler(context.model.session.User, context.model), nil
		case "up", "k":
			h.cursor = (h.cursor - 1 + len(profileNavItems)) % len(profileNavItems)
		case "down", "j":
			h.cursor = (h.cursor + 1) % len(profileNavItems)
		case "enter":
			switch profileNavItems[h.cursor] {
			case "Test History":
				return NewTestHistoryHandler(), nil
			case "User Settings":
				return NewUserSettingsHandler(context.model.session.User), nil
			case "Change Password":
				return NewChangePasswordHandler(), nil
			}
		}
	}
	return h, nil
}

func (h *ProfileHandler) Render(m *model) string {
	screen := NewScreen(m.width, m.height, m.styles)
	termWidth, termHeight := screen.InnerWidth(), screen.InnerHeight()
	if termWidth < 1 || termHeight < 1 {
		return ""
	}

	block := h.renderDashboard(m, termWidth, termHeight)
	return screen.Place(block)
}

func (h *ProfileHandler) renderDashboard(m *model, width, height int) string {
	styles := m.styles

	var user *database.ApplicationUser
	if m.session != nil {
		user = m.session.User
	}

	leftWidth := (width - 1) * profileSplitRatio / 100
	leftWidth = max(leftWidth, 1)
	rightWidth := max(width-1-leftWidth, 1)

	left := centerBlock(h.leftPane(m, user, leftWidth-1, height), leftWidth-1, height)
	for i := range left {
		left[i] = " " + left[i]
	}
	right := centerLines(h.navLines(styles, rightWidth), rightWidth, height)

	divider := style("║", styles.themeFunc)
	leftStyle := lipgloss.NewStyle().Width(leftWidth)
	rightStyle := lipgloss.NewStyle().Width(rightWidth)

	rows := make([]string, 0, height)
	for i := 0; i < height; i++ {
		rows = append(rows, leftStyle.Render(left[i])+divider+rightStyle.Render(right[i]))
	}
	return strings.Join(rows, "\n")
}

func centerBlock(lines []string, width, height int) []string {
	blockWidth := 0
	for _, line := range lines {
		if w := lipgloss.Width(line); w > blockWidth {
			blockWidth = w
		}
	}
	blockWidth = min(blockWidth, width)
	leftPad := max((width-blockWidth)/2, 0)
	topPad := max((height-len(lines))/2, 0)
	pad := strings.Repeat(" ", leftPad)

	out := make([]string, 0, height)
	for i := 0; i < height; i++ {
		if j := i - topPad; j >= 0 && j < len(lines) {
			out = append(out, pad+ansi.Truncate(lines[j], width-leftPad, "…"))
		} else {
			out = append(out, "")
		}
	}
	return out
}

func (h *ProfileHandler) leftPane(m *model, user *database.ApplicationUser, width, height int) []string {
	styles := m.styles
	lines := []string{profileTitle(user, styles, width)}

	switch {
	case user == nil || user.Id <= 0:
		lines = append(lines, "", style("Sign in to track your analytics.", styles.toEnter))
	case h.err != nil:
		lines = append(lines, "", style(h.err.Error(), styles.mistake))
	case !h.loaded:
		lines = append(lines, "", style("loading...", styles.toEnter))
	default:
		lines = append(lines, profileLevelLine(h.report.Level, styles, width))
		if h.report.Tests == 0 {
			lines = append(lines, "", style("No tests yet. Finish a test to see your analytics.", styles.toEnter))
		} else {
			lines = append(lines, h.statsLines(h.report, styles, height)...)
		}
	}

	return h.fitLines(lines, width, height)
}

// centerLines centers each line in the pane and pads the block vertically.
func centerLines(lines []string, width, height int) []string {
	topPad := max((height-len(lines))/2, 0)

	out := make([]string, 0, height)
	for i := 0; i < height; i++ {
		if j := i - topPad; j >= 0 && j < len(lines) {
			line := ansi.Truncate(lines[j], width, "…")
			pad := max((width-lipgloss.Width(line))/2, 0)
			out = append(out, strings.Repeat(" ", pad)+line)
		} else {
			out = append(out, "")
		}
	}
	return out
}

func (h *ProfileHandler) navLines(styles Styles, width int) []string {
	lines := make([]string, 0, len(profileNavItems)+3)
	for i, item := range profileNavItems {
		lines = append(lines, wrapWithCursor(h.cursor == i, style(item, styles.correct), styles.themeFunc))
	}

	hint := "enter: open · esc: back"
	if lipgloss.Width(hint) <= width-2 {
		return append(lines, "", style(hint, styles.toEnter))
	}
	return append(lines, "", style("enter: open", styles.toEnter), style("esc: back", styles.toEnter))
}

// fitLines truncates each line to width and the block to height.
func (h *ProfileHandler) fitLines(lines []string, width, height int) []string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, ansi.Truncate(line, width, "…"))
	}
	if len(out) > height {
		out = out[:max(height, 0)]
	}
	return out
}

// load fetches the retained history and the lifetime counters.
func (h *ProfileHandler) load(m *model, user *database.ApplicationUser) ([]database.TestRecord, database.LifetimeStats, error) {
	if m.stores.History == nil {
		return nil, database.LifetimeStats{}, nil
	}
	records, err := m.stores.History.TestHistory(user.Id, profileHistoryLimit)
	if err != nil {
		return nil, database.LifetimeStats{}, err
	}
	lifetime, err := m.stores.History.LifetimeStats(user.Id)
	if err != nil {
		return records, database.LifetimeStats{}, err
	}
	return records, lifetime, nil
}

// statsLines is the analytics half. Modes are trimmed to whatever height is
// left so the navigation pane always fits.
func (h *ProfileHandler) statsLines(report stats.Report, styles Styles, height int) []string {
	lines := []string{
		"",
		style("Speed (WPM)", styles.themeFunc),
		"  best " + style(profileWPM(report.BestWPM), styles.themeFunc) +
			" · avg " + style(profileWPM(report.AvgWPM), styles.themeFunc) +
			" · cons " + style(profilePercent(report.Consistency), styles.themeFunc),
		"",
		style("Accuracy", styles.themeFunc),
		"  avg " + style(profilePercent(report.AvgAccuracy), styles.themeFunc) +
			" · mistakes " + style(fmt.Sprintf("%d", report.Mistakes), styles.themeFunc),
		"",
		style("Activity (all time)", styles.themeFunc),
		"  " + style(fmt.Sprintf("%d", report.Tests), styles.themeFunc) + profileTestSuffix(report.Tests) +
			" · " + style(profileDuration(report.TotalTime), styles.themeFunc) + " typed" +
			" · " + style(fmt.Sprintf("%d", report.TotalWords), styles.themeFunc) + " words",
	}

	budget := height - len(lines) - 2 // the blank line and the Modes header
	if len(report.RecentWPM) > 0 {
		budget -= 3 // blank line, Recent WPM header and sparkline
	}
	if len(report.ByType) > 0 && budget >= 1 {
		lines = append(lines, "", style("Modes (recent)", styles.themeFunc))

		shown := len(report.ByType)
		if shown > budget {
			shown = budget
			if budget >= 2 {
				shown = budget - 1
			}
		}
		for _, ts := range report.ByType[:shown] {
			lines = append(lines, fmt.Sprintf("  %-*s %s · avg %s · best %s",
				profileModeNameLen, ts.TestType,
				style(fmt.Sprintf("%d", ts.Tests), styles.themeFunc)+profileTestSuffix(ts.Tests),
				style(profileWPM(ts.AvgWPM), styles.themeFunc),
				style(profileWPM(ts.BestWPM), styles.themeFunc)))
		}
		if hidden := len(report.ByType) - shown; hidden > 0 {
			lines = append(lines, style(fmt.Sprintf("  +%d more", hidden), styles.toEnter))
		}
	}

	if len(report.RecentWPM) > 0 {
		lines = append(lines, "", style("Recent WPM", styles.themeFunc))
		lines = append(lines, "  "+style(profileSparkline(report.RecentWPM), styles.themeFunc))
	}

	return lines
}

func profileTitle(user *database.ApplicationUser, styles Styles, width int) string {
	title := style("Profile", styles.themeFunc)
	if user == nil {
		return title
	}
	name := user.DisplayName
	if name == "" {
		name = user.Username
	}
	if name == "" {
		return title
	}
	return title + "  " + style(profileTruncate(name, max(width-9, 0)), styles.correct)
}

func profileLevelLine(level stats.Level, styles Styles, width int) string {
	barWidth := min(profileBarWidth, max(width-22, 5))

	filled := 0
	if level.Required > 0 {
		filled = int(math.Round(float64(level.Into) / float64(level.Required) * float64(barWidth)))
	}
	filled = min(max(filled, 0), barWidth)
	bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)

	return fmt.Sprintf("%s  %s  %s",
		style(fmt.Sprintf("Level %d", level.Number), styles.themeFunc),
		style(bar, styles.themeFunc),
		style(fmt.Sprintf("%d/%d XP", level.Into, level.Required), styles.toEnter))
}

// profileSparkline scales the series between its min and max onto block runes.
// A flat series sits at mid height.
func profileSparkline(values []float64) string {
	if len(values) == 0 {
		return ""
	}
	low, high := values[0], values[0]
	for _, v := range values {
		low = math.Min(low, v)
		high = math.Max(high, v)
	}

	var b strings.Builder
	for _, v := range values {
		idx := (len(profileSparkBlocks) - 1) / 2
		if high > low {
			idx = int(math.Round((v - low) / (high - low) * float64(len(profileSparkBlocks)-1)))
		}
		b.WriteRune(profileSparkBlocks[min(max(idx, 0), len(profileSparkBlocks)-1)])
	}
	return b.String()
}

func profileWPM(v float64) string {
	return fmt.Sprintf("%.1f", v)
}

func profilePercent(v float64) string {
	return fmt.Sprintf("%.0f%%", v)
}

func profileTestSuffix(n int) string {
	if n == 1 {
		return " test"
	}
	return " tests"
}

// profileDuration renders a typed-time total like "3h 12m".
func profileDuration(d time.Duration) string {
	if d <= 0 {
		return "0m"
	}
	hours := int(d / time.Hour)
	minutes := int((d % time.Hour) / time.Minute)
	seconds := int((d % time.Minute) / time.Second)

	switch {
	case hours > 0 && minutes > 0:
		return fmt.Sprintf("%dh %dm", hours, minutes)
	case hours > 0:
		return fmt.Sprintf("%dh", hours)
	case minutes > 0:
		return fmt.Sprintf("%dm", minutes)
	default:
		return fmt.Sprintf("%ds", seconds)
	}
}

func profileTruncate(s string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	if limit == 1 {
		return string(runes[:1])
	}
	return string(runes[:limit-1]) + "…"
}

func profileModeName(testType string) string {
	if len(testType) > profileModeNameLen {
		return testType[:profileModeNameLen]
	}
	return testType
}
