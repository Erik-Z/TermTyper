package game

import (
	"fmt"
	"math"
	"strings"
	"time"

	"termtyper/internal/game/stats"
	"termtyper/internal/ports"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/anim"
	"bloomfx.dev/bloom/fx"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

const (
	profileHistoryLimit = 1000
	profileBarWidth     = 20
	profileModeNameLen  = 5
)

var profileNavItems = []string{"Test History", "User Settings", "Change Password"}

var profileSparkBlocks = []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

type ProfileHandler struct {
	*BaseStateHandler
	cursor int
	report stats.Report
	loaded bool
	err    error

	// xpShimmer is the phase of the highlight sweeping the XP bar, running
	// while the profile is on screen.
	xpShimmer anim.Sequence
}

func NewProfileHandler() *ProfileHandler {
	return &ProfileHandler{
		BaseStateHandler: NewBaseStateHandler(StateProfile),
		xpShimmer:        anim.NewLoop(1400*time.Millisecond, anim.FPS(30)),
	}
}

// OnEnter loads the analytics once, when the screen is installed.
func (h *ProfileHandler) OnEnter(context *StateContext) tea.Cmd {
	h.loaded = false
	h.err = nil

	m := context.model
	var user *ports.ApplicationUser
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
	// The XP bar is on screen from here on, so its shimmer starts with it.
	return h.xpShimmer.Loop()
}

func (h *ProfileHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	cmd := anim.Update(msg, &h.xpShimmer)
	next, nextCmd := h.handleKey(msg, context)
	return next, tea.Batch(nextCmd, cmd)
}

func (h *ProfileHandler) handleKey(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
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
	if screen.InnerWidth() < 1 || screen.InnerHeight() < 1 {
		return ""
	}
	return bloom.Render(screen.InnerWidth(), screen.InnerHeight(), h.dashboard(m))
}

func (h *ProfileHandler) RenderLayout(m *model) bloom.Child {
	screen := NewScreen(m.width, m.height, m.styles)
	if screen.InnerWidth() < 1 || screen.InnerHeight() < 1 {
		return bloom.Text("")
	}
	return frameLayout(h.dashboard(m), m.width, m.height, m.styles)
}

func (h *ProfileHandler) dashboard(m *model) bloom.Child {
	styles := m.styles

	var user *ports.ApplicationUser
	if m.session != nil {
		user = m.session.User
	}

	divider := lipgloss.NewStyle().
		Border(lipgloss.DoubleBorder(), false, true, false, false).
		BorderForeground(lipgloss.Color(styles.themeColor))

	return bloom.Row(
		bloom.Grow(2, bloom.Box(divider, h.statsPane(m, user))).Min(30),
		bloom.Fill(h.navPane(styles)).Min(18),
	)
}

func (h *ProfileHandler) statsPane(m *model, user *ports.ApplicationUser) bloom.Child {
	styles := m.styles
	children := []bloom.Child{bloom.Text(profileTitle(user, styles)).Truncate()}

	switch {
	case user == nil || user.Id <= 0:
		children = append(children,
			bloom.Fixed(1, nil),
			bloom.Text(style("Sign in to track your analytics.", styles.toEnter)).Truncate(),
		)
	case h.err != nil:
		children = append(children,
			bloom.Fixed(1, nil),
			bloom.Text(style(h.err.Error(), styles.mistake)).Truncate(),
		)
	case !h.loaded:
		children = append(children,
			bloom.Fixed(1, nil),
			bloom.Text(style("loading...", styles.toEnter)).Truncate(),
		)
	default:
		children = append(children, h.levelLine(h.report.Level, styles))
		if h.report.Tests == 0 {
			children = append(children,
				bloom.Fixed(1, nil),
				bloom.Text(style("No tests yet. Finish a test to see your analytics.", styles.toEnter)).Truncate(),
			)
		} else {
			height := NewScreen(m.width, m.height, styles).InnerHeight()
			for _, line := range h.statsLines(h.report, styles, height) {
				children = append(children, bloom.Text(line).Truncate())
			}
		}
	}

	return bloom.Centered(bloom.Column(children...))
}

// levelLine is the level row, with the XP bar shimmering.
func (h *ProfileHandler) levelLine(level stats.Level, styles Styles) bloom.Child {
	return bloom.Row(
		bloom.Text(style(fmt.Sprintf("Level %d", level.Number), styles.themeFunc)).Truncate(),
		bloom.Text("  ").Truncate(),
		bloom.Transition(h.xpShimmer.Float(), bloom.Text(style(profileLevelBar(level), styles.themeFunc)), fx.Shimmer{}),
		bloom.Text(style(fmt.Sprintf("  %d/%d XP", level.Into, level.Required), styles.toEnter)).Truncate(),
	)
}

func (h *ProfileHandler) navPane(styles Styles) bloom.Child {
	children := make([]bloom.Child, 0, len(profileNavItems)+3)
	for i, item := range profileNavItems {
		line := wrapWithCursor(h.cursor == i, style(item, styles.correct), styles.themeFunc)
		children = append(children, bloom.Centered(bloom.Text(line)))
	}
	children = append(children,
		bloom.Fixed(1, nil),
		bloom.Centered(bloom.Text(style("enter: open · esc: back", styles.toEnter))),
	)
	return bloom.Centered(bloom.Column(children...))
}

func (h *ProfileHandler) load(m *model, user *ports.ApplicationUser) ([]ports.TestRecord, ports.LifetimeStats, error) {
	if m.stores.History == nil {
		return nil, ports.LifetimeStats{}, nil
	}
	records, err := m.stores.History.TestHistory(user.Id, profileHistoryLimit)
	if err != nil {
		return nil, ports.LifetimeStats{}, err
	}
	lifetime, err := m.stores.History.LifetimeStats(user.Id)
	if err != nil {
		return records, ports.LifetimeStats{}, err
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

func profileTitle(user *ports.ApplicationUser, styles Styles) string {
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
	return title + "  " + style(name, styles.correct)
}

// profileLevelBar is the XP bar: filled blocks for the progress into the
// level, unfilled for what remains.
func profileLevelBar(level stats.Level) string {
	filled := 0
	if level.Required > 0 {
		filled = int(math.Round(float64(level.Into) / float64(level.Required) * float64(profileBarWidth)))
	}
	filled = min(max(filled, 0), profileBarWidth)
	return strings.Repeat("█", filled) + strings.Repeat("░", profileBarWidth-filled)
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
