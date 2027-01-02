package ui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
)

func confirmView(confirmed bool) string {
	field := confirmField("Delete server web-1?", &confirmed)
	form := huh.NewForm(huh.NewGroup(field)).WithShowHelp(false).WithTheme(promptTheme()).WithWidth(60)
	form.Init()
	return ansi.Strip(form.View())
}

func TestConfirmMarksTheSelectedAnswerInText(t *testing.T) {
	no, yes := confirmView(false), confirmView(true)
	assert.Contains(t, no, "› No")
	assert.NotContains(t, no, "› Yes")
	assert.Contains(t, yes, "› Yes")
	assert.NotContains(t, yes, "› No")
}

func answerAfter(t *testing.T, keys ...rune) bool {
	t.Helper()
	var confirmed bool
	form := huh.NewForm(huh.NewGroup(confirmField("Delete server web-1?", &confirmed))).WithTheme(promptTheme())
	form.Init()
	for _, key := range keys {
		form.Update(tea.KeyPressMsg{Code: key})
	}
	return confirmed
}

func TestEnterGivesTheMarkedAnswer(t *testing.T) {
	assert.False(t, answerAfter(t, tea.KeyEnter))
	assert.True(t, answerAfter(t, tea.KeyLeft, tea.KeyEnter))
}

func TestUnselectedAnswersUseTheTerminalsOwnColor(t *testing.T) {
	for _, m := range []Mode{ModeDark, ModeLight, ModeDim} {
		withStyles(t, m, false)
		s := promptTheme().Theme(false).Focused
		for _, style := range []lipgloss.Style{s.Option, s.UnselectedOption, s.BlurredButton} {
			assert.Equal(t, lipgloss.NoColor{}, style.GetForeground(), string(m))
			assert.Equal(t, lipgloss.NoColor{}, style.GetBackground(), string(m))
		}
	}
}
