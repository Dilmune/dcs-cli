package ui

import (
	"errors"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

var ErrNonInteractive = errors.New("This command needs an answer, and there is no terminal to ask in.")

const (
	focusedAnswerMarker = "› "
	blurredAnswerMarker = "  "
)

const nonInteractiveAdvice = "Run it in a terminal, or check --help for flags that supply the answer."

type NonInteractiveError struct {
	Hint string
}

func (e *NonInteractiveError) Error() string {
	return ErrNonInteractive.Error() + "\n\n  " + e.Hint
}

func (e *NonInteractiveError) Unwrap() error {
	return ErrNonInteractive
}

func ExplainNonInteractive(err error, hint string) error {
	if errors.Is(err, ErrNonInteractive) {
		return &NonInteractiveError{Hint: hint}
	}
	return err
}

func nonInteractive() error {
	return &NonInteractiveError{Hint: nonInteractiveAdvice}
}

func promptTheme() huh.Theme {
	return huh.ThemeFunc(func(bool) *huh.Styles {
		s := huh.ThemeCharm(mode.HasDarkBackground())
		accent := Palette(mode).Accent

		s.Focused.Title = s.Focused.Title.Foreground(accent)
		s.Focused.SelectedOption = s.Focused.SelectedOption.Foreground(accent)
		s.Focused.SelectSelector = s.Focused.SelectSelector.Foreground(accent)
		s.Focused.FocusedButton = markAnswer(s.Focused.FocusedButton.Background(accent), focusedAnswerMarker)
		s.Focused.BlurredButton = markAnswer(s.Focused.BlurredButton.UnsetForeground().UnsetBackground(), blurredAnswerMarker)
		s.Focused.Option = s.Focused.Option.UnsetForeground()
		s.Focused.UnselectedOption = s.Focused.UnselectedOption.UnsetForeground()
		s.Focused.TextInput.Placeholder = s.Focused.TextInput.Placeholder.Foreground(Palette(mode).Muted)
		s.Focused.TextInput.Cursor = s.Focused.TextInput.Cursor.Foreground(accent)

		return s
	})
}

func markAnswer(button lipgloss.Style, marker string) lipgloss.Style {
	return button.Transform(func(answer string) string { return marker + answer })
}

func confirmField(message string, confirmed *bool) huh.Field {
	return huh.NewConfirm().
		Title(message).
		Affirmative("Yes").
		Negative("No").
		Value(confirmed)
}

func runPrompt(field huh.Field) error {
	return huh.NewForm(huh.NewGroup(field)).
		WithShowHelp(false).
		WithTheme(promptTheme()).
		WithProgramOptions(tea.WithColorProfile(painter.profile)).
		Run()
}

func Confirm(message string) (bool, error) {
	if !IsInteractive() {
		return false, nonInteractive()
	}
	var confirmed bool
	err := runPrompt(confirmField(message, &confirmed))
	return confirmed, err
}

func SelectOption(title string, options []huh.Option[string]) (string, error) {
	if !IsInteractive() {
		return "", nonInteractive()
	}
	var selected string
	err := runPrompt(huh.NewSelect[string]().
		Title(title).
		Options(options...).
		Value(&selected))
	return selected, err
}

func Input(title, placeholder string) (string, error) {
	if !IsInteractive() {
		return "", nonInteractive()
	}
	var value string
	err := runPrompt(huh.NewInput().
		Title(title).
		Placeholder(placeholder).
		Value(&value))
	return value, err
}

func InputPassword(title, placeholder string) (string, error) {
	if !IsInteractive() {
		return "", nonInteractive()
	}
	var value string
	err := runPrompt(huh.NewInput().
		Title(title).
		Placeholder(placeholder).
		EchoMode(huh.EchoModePassword).
		Value(&value))
	return value, err
}
