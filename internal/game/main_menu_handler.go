package game

import (
	"fmt"
	"strings"
	"time"

	"termtyper/internal/game/challenge"
	"termtyper/internal/game/stats"
	"termtyper/internal/game/words"
	"termtyper/internal/ports"

	"bloomfx.dev/bloom"
	"bloomfx.dev/bloom/on"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/muesli/termenv"
)

const (
	mainMenuRowWidth  = 26
	mainMenuLeftWidth = 29 // menu rows + right padding + divider border
	mainMenuSplitMinW = 70 // inner width at which the right detail pane appears
	mainMenuHubMaxW   = 78
)

var defaultMainMenuItems = []string{
	"Timer",
	"Word Count",
	"Zen",
	"Daily",
	"Race",
	"Profile",
	"Leaderboard",
}

// mainMenuClickMsg selects a clicked item, or opens it if already selected.
type mainMenuClickMsg struct{ index int }

type MainMenuHandler struct {
	*BaseStateHandler
	MainMenuSelection      []string
	cursor                 int
	level                  int
	report                 stats.Report
	hasStats               bool
	dailyDone              bool
	dailyWPM               float64
	dailyAccuracy          float64
	timerTestWordGenerator words.WordGenerator
	wordTestWordGenerator  words.WordGenerator
	currentUser            *ports.ApplicationUser
}

func NewMainMenuHandler(user *ports.ApplicationUser, m *model) *MainMenuHandler {
	cfg := activeConfig(user)
	themeName := cfg.Theme
	if themeName == "" {
		themeName = "Magenta"
	}
	themeColor := GetThemeColor(themeName)
	m.styles = createStyles(m.termProfile, m.foregroundColor, themeColor)

	timerGen := words.NewGenerator()
	timerGen.Punctuation = cfg.Punctuation

	wordGen := words.NewGenerator()
	wordGen.Punctuation = cfg.Punctuation

	items := make([]string, len(defaultMainMenuItems))
	copy(items, defaultMainMenuItems)

	return &MainMenuHandler{
		BaseStateHandler:       NewBaseStateHandler(StateMainMenu),
		MainMenuSelection:      items,
		currentUser:            user,
		cursor:                 0,
		timerTestWordGenerator: timerGen,
		wordTestWordGenerator:  wordGen,
	}
}

func (h *MainMenuHandler) items() []string {
	if len(h.MainMenuSelection) == 0 {
		return defaultMainMenuItems
	}
	return h.MainMenuSelection
}

func (h *MainMenuHandler) activeUser(m *model) *ports.ApplicationUser {
	if m != nil && m.session != nil && m.session.User != nil {
		return m.session.User
	}
	return h.currentUser
}

func activeConfig(user *ports.ApplicationUser) ports.UserConfig {
	if user != nil && user.Config != nil {
		return *user.Config
	}
	return ports.DefaultConfig
}

func userDisplayName(user *ports.ApplicationUser) string {
	if user == nil {
		return "Guest"
	}
	if user.DisplayName != "" {
		return user.DisplayName
	}
	if user.Username != "" {
		return user.Username
	}
	return "Guest"
}

func (h *MainMenuHandler) OnEnter(context *StateContext) tea.Cmd {
	h.level = 0
	h.report = stats.Report{}
	h.hasStats = false
	h.dailyDone = false
	h.dailyWPM = 0
	h.dailyAccuracy = 0

	var m *model
	if context != nil {
		m = context.model
	}
	user := h.activeUser(m)
	if user == nil || user.Id <= 0 || m == nil {
		return nil
	}

	if m.stores.History != nil {
		records, rerr := m.stores.History.TestHistory(user.Id, profileHistoryLimit)
		lifetime, lerr := m.stores.History.LifetimeStats(user.Id)

		var rep stats.Report
		if rerr == nil {
			rep = stats.FromHistory(records)
		} else {
			rep = stats.FromHistory(nil)
		}
		if lerr == nil {
			rep = rep.WithLifetime(lifetime)
		}
		if (lerr == nil && lifetime.Tests > 0) || (rerr == nil && len(records) > 0) {
			h.report = rep
			h.level = rep.Level.Number
			h.hasStats = true
		}
	}

	if m.stores.Daily != nil {
		day := challenge.DayIndex(time.Now())
		if attempt, err := m.stores.Daily.DailyAttempt(user.Id, day); err == nil && attempt != nil {
			h.dailyDone = true
			h.dailyWPM = attempt.WPM
			h.dailyAccuracy = attempt.Accuracy
		}
	}

	return nil
}

func (h *MainMenuHandler) moveCursor(delta int) {
	n := len(h.items())
	if n == 0 {
		return
	}
	h.cursor = (h.cursor + delta + n) % n
}

func (h *MainMenuHandler) openSelected(context *StateContext) (StateHandler, tea.Cmd) {
	items := h.items()
	if h.cursor < 0 || h.cursor >= len(items) {
		return h, nil
	}

	// Keep currentUser synced with any settings change made through ';'.
	if context != nil && context.model != nil && context.model.session != nil && context.model.session.User != nil && h.currentUser == nil {
		h.currentUser = context.model.session.User
	}

	switch items[h.cursor] {
	case "Timer":
		return NewTimerTestHandler(*h), nil
	case "Word Count":
		return NewWordCountTestHandler(*h), nil
	case "Zen":
		return NewZenModeHandler(*h), nil
	case "Profile":
		return NewProfileHandler(), nil
	case "Leaderboard":
		return NewLeaderboardHandler(), nil
	case "Daily":
		daily := NewDailyHandler()
		return daily, daily.Init()
	case "Race":
		return NewRaceHandler(context.model.raceHub, context.model.raceInbox, context.model.raceDone, context.model.session.User), nil
	}
	return h, nil
}

func (h *MainMenuHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	switch msg := msg.(type) {
	case mainMenuClickMsg:
		items := h.items()
		if msg.index < 0 || msg.index >= len(items) {
			return h, nil
		}
		if h.cursor == msg.index {
			return h.openSelected(context)
		}
		h.cursor = msg.index
		return h, nil

	case tea.KeyMsg:
		key := msg.String()
		switch key {
		case "enter":
			return h.openSelected(context)
		case "up", "k":
			h.moveCursor(-1)
		case "down", "j":
			h.moveCursor(1)
		case "home":
			h.cursor = 0
		case "end":
			if n := len(h.items()); n > 0 {
				h.cursor = n - 1
			}
		case "1", "2", "3", "4", "5", "6", "7":
			idx := int(key[0] - '1')
			if idx >= 0 && idx < len(h.items()) {
				h.cursor = idx
				return h.openSelected(context)
			}
		case "esc":
			return NewPreAuthHandler(), nil
		}
	}
	return h, nil
}

func (h *MainMenuHandler) Render(m *model) string {
	screen := NewScreen(m.width, m.height, m.styles)
	if screen.InnerWidth() < 1 || screen.InnerHeight() < 1 {
		return ""
	}
	if screen.tooSmall() {
		return screen.Place("")
	}
	return bloom.Render(screen.InnerWidth(), screen.InnerHeight(), h.content(m))
}

func (h *MainMenuHandler) RenderLayout(m *model) bloom.Child {
	screen := NewScreen(m.width, m.height, m.styles)
	if screen.InnerWidth() < 1 || screen.InnerHeight() < 1 {
		return bloom.Text("")
	}
	if screen.tooSmall() {
		return frameLayout(bloom.Centered(bloom.Text(screen.tooSmallMessage())), m.width, m.height, m.styles)
	}
	return frameLayout(h.content(m), m.width, m.height, m.styles)
}

func (h *MainMenuHandler) content(m *model) bloom.Child {
	screen := NewScreen(m.width, m.height, m.styles)
	innerW, innerH := screen.InnerWidth(), screen.InnerHeight()
	styles := m.styles
	user := h.activeUser(m)
	cfg := activeConfig(user)

	topBar := h.headerBar(innerW, user, cfg, styles)
	bottomBar := h.footerBar(innerW, styles)

	showRules := innerH >= 16
	showSections := innerH >= 14

	leftMenu := h.menuList(user, cfg, styles, showSections)

	var stage bloom.Child
	if innerW >= mainMenuSplitMinW {
		hubW := min(innerW-4, mainMenuHubMaxW)
		divider := lipgloss.NewStyle().
			PaddingRight(2).
			Border(lipgloss.NormalBorder(), false, true, false, false)
		if !termenv.EnvNoColor() {
			divider = divider.BorderForeground(lipgloss.Color(styles.themeColor))
		}
		hub := bloom.Row(
			bloom.Fixed(mainMenuLeftWidth, bloom.Box(divider, leftMenu)),
			bloom.Fixed(3, nil),
			bloom.Fill(h.detailPane(user, cfg, styles)),
		)
		stage = bloom.Column(
			bloom.Fill(nil),
			bloom.Row(
				bloom.Fill(nil),
				bloom.Fixed(hubW, hub),
				bloom.Fill(nil),
			),
			bloom.Fill(nil),
		)
	} else {
		stage = bloom.Column(
			bloom.Fill(nil),
			bloom.Row(
				bloom.Fill(nil),
				bloom.Fixed(min(mainMenuRowWidth, innerW), leftMenu),
				bloom.Fill(nil),
			),
			bloom.Fill(nil),
		)
	}

	rows := []bloom.Child{topBar}
	if showRules {
		rows = append(rows, h.ruleRow(innerW, styles))
	}
	rows = append(rows, bloom.Fill(stage))
	if showRules {
		rows = append(rows, h.ruleRow(innerW, styles))
	}
	rows = append(rows, bottomBar)

	return bloom.Column(rows...)
}

func (h *MainMenuHandler) headerBar(innerW int, user *ports.ApplicationUser, cfg ports.UserConfig, styles Styles) bloom.Child {
	brand := styles.themeFunc("TermTyper").Bold().String()
	dur := profileDuration(time.Duration(cfg.Time) * time.Second)
	wordsCount := fmt.Sprintf("%dw", cfg.Words)
	lang := cfg.Language
	if lang == "" {
		lang = "english"
	}
	punct := "punct off"
	if cfg.Punctuation {
		punct = "punct on"
	}
	diff := cfg.Difficulty
	if diff == "" {
		diff = "normal"
	}

	left := brand
	switch {
	case innerW >= 74:
		summary := fmt.Sprintf("%s · %s · %s · %s · %s", dur, wordsCount, profileTruncate(lang, 16), punct, diff)
		left += "   " + style(summary, styles.toEnter)
	case innerW >= 54:
		summary := fmt.Sprintf("%s · %s · %s", dur, wordsCount, diff)
		left += "  " + style(summary, styles.toEnter)
	}

	nameLimit := max(innerW/3, 10)
	right := style(profileTruncate(userDisplayName(user), nameLimit), styles.correct)
	if h.level > 0 {
		right += style(" · ", styles.toEnter) + style(fmt.Sprintf("Level %d", h.level), styles.themeFunc)
	}

	return bloom.Row(
		bloom.Fixed(1, nil),
		bloom.Text(left).Truncate(),
		bloom.Fill(nil),
		bloom.Text(right).Truncate(),
		bloom.Fixed(1, nil),
	)
}

func (h *MainMenuHandler) footerBar(innerW int, styles Styles) bloom.Child {
	var hint string
	switch {
	case innerW >= 64:
		hint = "↑↓/jk move · 1-7 open · enter select · ; settings · esc logout"
	case innerW >= 46:
		hint = "↑↓ move · 1-7 open · ; settings · esc logout"
	default:
		hint = "↑↓ move · enter open · ; set · esc"
	}
	return bloom.Row(
		bloom.Fixed(1, nil),
		bloom.Text(style(hint, styles.toEnter)).Truncate(),
		bloom.Fill(nil),
	)
}

func (h *MainMenuHandler) ruleRow(innerW int, styles Styles) bloom.Child {
	line := style(strings.Repeat("─", max(innerW-2, 0)), styles.toEnter)
	return bloom.Row(
		bloom.Fixed(1, nil),
		bloom.Text(line).NoWrap(),
		bloom.Fixed(1, nil),
	)
}

func (h *MainMenuHandler) menuList(user *ports.ApplicationUser, cfg ports.UserConfig, styles Styles, showSections bool) bloom.Child {
	items := h.items()
	rows := make([]bloom.Child, 0, len(items)+3)
	if showSections {
		rows = append(rows, bloom.Text(style("  PLAY", styles.toEnter)).NoWrap())
	}

	for i, choice := range items {
		if showSections && i > 0 && choice == "Profile" {
			rows = append(rows,
				bloom.Fixed(1, nil),
				bloom.Text(style("  ACCOUNT", styles.toEnter)).NoWrap(),
			)
		}

		badge := h.itemBadge(choice, user, cfg)
		num := fmt.Sprintf("%d ", i+1)
		used := 2 + lipgloss.Width(num) + lipgloss.Width(choice) + lipgloss.Width(badge)
		gap := max(mainMenuRowWidth-used, 1)

		var line string
		if h.cursor == i {
			badgeStr := ""
			if badge != "" {
				badgeStr = style(badge, styles.correct)
			}
			line = style("> ", styles.themeFunc) +
				style(num, styles.themeFunc) +
				styles.themeFunc(choice).Bold().String() +
				strings.Repeat(" ", gap) +
				badgeStr
		} else {
			badgeStr := ""
			if badge != "" {
				badgeStr = style(badge, styles.toEnter)
			}
			line = "  " +
				style(num, styles.toEnter) +
				style(choice, styles.correct) +
				strings.Repeat(" ", gap) +
				badgeStr
		}

		idx := i
		rows = append(rows, bloom.Text(line).NoWrap().On(
			on.Click(on.Msg(mainMenuClickMsg{index: idx})),
		))
	}

	return bloom.Column(rows...)
}

func (h *MainMenuHandler) itemBadge(choice string, user *ports.ApplicationUser, cfg ports.UserConfig) string {
	switch choice {
	case "Timer":
		return profileDuration(time.Duration(cfg.Time) * time.Second)
	case "Word Count":
		return fmt.Sprintf("%dw", cfg.Words)
	case "Zen":
		return "free"
	case "Daily":
		if user == nil || user.Id <= 0 {
			return "sign in"
		}
		if h.dailyDone {
			return "done"
		}
		return "ready"
	case "Race":
		return "1v1 / AI"
	case "Profile":
		if h.level > 0 {
			return fmt.Sprintf("Lv %d", h.level)
		}
		if user == nil || user.Id <= 0 {
			return "guest"
		}
		return ""
	default:
		return ""
	}
}

func (h *MainMenuHandler) modeStats(testType string) (stats.TypeStats, bool) {
	for _, ts := range h.report.ByType {
		if ts.TestType == testType {
			return ts, true
		}
	}
	return stats.TypeStats{}, false
}

func (h *MainMenuHandler) detailPane(user *ports.ApplicationUser, cfg ports.UserConfig, styles Styles) bloom.Child {
	items := h.items()
	selected := ""
	if h.cursor >= 0 && h.cursor < len(items) {
		selected = items[h.cursor]
	}

	lang := cfg.Language
	if lang == "" {
		lang = "english"
	}
	punct := "off"
	if cfg.Punctuation {
		punct = "on"
	}
	dur := profileDuration(time.Duration(cfg.Time) * time.Second)

	var heading, subtitle string
	var rows []string

	kv := func(label, value string) string {
		return style(fmt.Sprintf("%-12s", label), styles.toEnter) + " " + value
	}

	appendModeStats := func(testType string) {
		if ts, ok := h.modeStats(testType); ok {
			rows = append(rows,
				"",
				kv("Speed", style(profileWPM(ts.BestWPM)+" best", styles.themeFunc)+
					style(" · ", styles.toEnter)+
					style(profileWPM(ts.AvgWPM)+" avg WPM", styles.correct)),
				kv("Completed", style(fmt.Sprintf("%d%s", ts.Tests, profileTestSuffix(ts.Tests)), styles.correct)),
			)
			if len(h.report.RecentWPM) > 0 {
				rows = append(rows, kv("Recent", style(profileSparkline(h.report.RecentWPM), styles.themeFunc)))
			}
			return
		}
		rows = append(rows, "", style("Press enter to start · ; for settings", styles.toEnter))
	}

	switch selected {
	case "Timer":
		heading = "Timed Sprint"
		subtitle = "Beat the clock before time runs out."
		rows = append(rows,
			kv("Duration", style(dur, styles.correct)),
			kv("Word list", style(lang, styles.correct)),
			kv("Punctuation", style(punct, styles.correct)),
		)
		appendModeStats("timer")

	case "Word Count":
		heading = "Fixed Passage"
		subtitle = "Finish a set word count at top speed."
		rows = append(rows,
			kv("Passage", style(fmt.Sprintf("%d words", cfg.Words), styles.correct)),
			kv("Word list", style(lang, styles.correct)),
			kv("Punctuation", style(punct, styles.correct)),
		)
		appendModeStats("words")

	case "Zen":
		heading = "Freeform Practice"
		subtitle = "Open canvas with a stopwatch, no target."
		rows = append(rows,
			kv("Pacing", style("unrestricted", styles.correct)),
			kv("Controls", style("ctrl+r restart · esc menu", styles.correct)),
		)
		appendModeStats("zen")

	case "Daily":
		heading = "Today's Challenge"
		subtitle = "One shared passage per UTC day."
		var status string
		switch {
		case user == nil || user.Id <= 0:
			status = style("sign in required", styles.toEnter)
		case h.dailyDone:
			status = style(fmt.Sprintf("done · %.1f WPM · %.0f%%", h.dailyWPM, h.dailyAccuracy), styles.themeFunc)
		default:
			status = style("ready to play", styles.themeFunc)
		}
		until := time.Until(challenge.NextReset(time.Now())).Round(time.Minute)
		rows = append(rows,
			kv("Today", status),
			kv("Next reset", style("in "+profileDuration(until), styles.correct)),
		)

	case "Race":
		heading = "Head-to-Head Sprint"
		subtitle = "Real-time 25-word sprint vs player or AI."
		rows = append(rows,
			kv("Live 1v1", style("quick match or room code", styles.correct)),
			kv("Solo vs AI", style("5 paces (30 to 250 WPM)", styles.correct)),
		)
		appendModeStats("race")

	case "Profile":
		heading = "Player Analytics"
		subtitle = "XP progress, mode stats, and test history."
		switch {
		case h.hasStats:
			lvl := h.report.Level
			rows = append(rows,
				kv("Progress", style(fmt.Sprintf("Level %d", lvl.Number), styles.themeFunc)+
					style(fmt.Sprintf(" · %d/%d XP", lvl.Into, lvl.Required), styles.toEnter)),
				kv("Speed", style(profileWPM(h.report.BestWPM)+" best", styles.themeFunc)+
					style(" · ", styles.toEnter)+
					style(profileWPM(h.report.AvgWPM)+" avg WPM", styles.correct)),
				kv("Activity", style(fmt.Sprintf("%d%s", h.report.Tests, profileTestSuffix(h.report.Tests)), styles.correct)+
					style(" · ", styles.toEnter)+
					style(profileDuration(h.report.TotalTime)+" typed", styles.correct)),
			)
			if len(h.report.RecentWPM) > 0 {
				rows = append(rows, kv("Recent", style(profileSparkline(h.report.RecentWPM), styles.themeFunc)))
			}
		case user != nil && user.Id > 0:
			rows = append(rows,
				kv("Status", style("no completed tests yet", styles.correct)),
				kv("Next step", style("finish a test to earn XP", styles.toEnter)),
			)
		default:
			rows = append(rows,
				kv("Session", style("Guest (stats not saved)", styles.correct)),
				kv("Account", style("esc to sign in or register", styles.toEnter)),
			)
		}

	case "Leaderboard":
		heading = "Global Standings"
		subtitle = "Top WPM and accuracy across all players."
		rows = append(rows,
			kv("Windows", style("all-time · weekly · daily", styles.correct)),
			kv("Boards", style("15s · 30s · 60s · 120s", styles.correct)),
		)
	}

	children := []bloom.Child{
		bloom.Text(styles.themeFunc(heading).Bold().String()).Truncate(),
		bloom.Text(style(subtitle, styles.toEnter)).Truncate(),
		bloom.Fixed(1, nil),
	}
	for _, r := range rows {
		if r == "" {
			children = append(children, bloom.Fixed(1, nil))
			continue
		}
		children = append(children, bloom.Text(r).Truncate())
	}
	return bloom.Column(children...)
}
