package cmd

import (
	"fmt"
	"termtyper/typing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type ResultsHandler struct {
	*BaseStateHandler
	testType         string
	outcome          typing.TestOutcome
	wordsToEnter     []rune
	testRecord       []typing.KeyPress
	mainMenu         MainMenuHandler
	resultsSelection []string
	cursor           int
	wpmChart         *WPMChartBubble
}

func (h *ResultsHandler) HandleInput(msg tea.Msg, context *StateContext) (StateHandler, tea.Cmd) {
	newCursor := h.cursor
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "esc":
			return NewMainMenuHandler(context.model.session.User, context.model), nil

		case "enter":
			switch h.resultsSelection[newCursor] {
			case "Next Test":
				switch h.testType {
				case "timer":
					return NewTimerTestHandler(h.mainMenu), nil
				case "wordcount":
					return NewWordCountTestHandler(h.mainMenu), nil
				}
			case "Main Menu":
				return NewMainMenuHandler(context.model.session.User, context.model), nil
			case "Replay":
				return NewReplayHandler(h.wordsToEnter, h.testRecord, h.mainMenu, h.testType), nil
			}

		case "left", "h":
			if h.cursor == 0 {
				newCursor = len(h.resultsSelection) - 1
			} else {
				newCursor--
			}

		case "right", "l":
			if h.cursor == len(h.resultsSelection)-1 {
				newCursor = 0
			} else {
				newCursor++
			}
		}
	}
	h.cursor = newCursor
	return h, nil
}

func (h *ResultsHandler) Render(m *model) string {
	termWidth, termHeight := m.width-2, m.height-2

	title := style("Test Results", m.styles.themeFunc)
	title = lipgloss.NewStyle().PaddingBottom(1).Render(title)

	content := []string{
		fmt.Sprintf("WPM: %d", int(h.outcome.WPM)),
		fmt.Sprintf("Accuracy: %.1f%%", h.outcome.Accuracy),
	}

	var menuItems []string
	menuItemsStyle := lipgloss.NewStyle().Padding(0, 0, 0, 0)
	for i, choice := range h.resultsSelection {
		choiceShow := style(choice, m.styles.toEnter)
		choiceShow = wrapWithCursor(h.cursor == i, choiceShow, m.styles.correct)
		choiceShow = menuItemsStyle.Render(choiceShow)
		menuItems = append(menuItems, choiceShow)
	}

	resultsMenu := lipgloss.JoinHorizontal(lipgloss.Center, menuItems...)

	fullParagraph := lipgloss.JoinVertical(
		lipgloss.Center, resultsStyle.Padding(0).Render(title),
		menuItemsStyle.Padding(0).Render(content...),
		h.wpmChart.View(),
		menuItemsStyle.Render(resultsMenu),
	)
	s := lipgloss.Place(termWidth, termHeight, lipgloss.Center, lipgloss.Center, fullParagraph)

	return s
}

func (h *ResultsHandler) ValidateTransition(to StateType, context *StateContext) bool {
	validTransitions := context.transitionMap[StateResults]
	for _, validState := range validTransitions {
		if validState == to {
			return true
		}
	}
	return false
}
