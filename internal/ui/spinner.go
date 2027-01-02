package ui

import (
	"errors"
	"fmt"
	"os"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
)

const (
	spinnerFrameInterval = 80 * time.Millisecond
	loadingDelay         = 150 * time.Millisecond
)

type spinnerModel struct {
	spinner spinner.Model
	message string
	shown   bool
	done    bool
}

type spinnerDoneMsg struct{}

type spinnerShowMsg struct{}

func newSpinnerModel(message string) spinnerModel {
	s := spinner.New()
	s.Spinner = spinner.Spinner{Frames: spinner.Dot.Frames, FPS: spinnerFrameInterval}
	s.Style = Accent
	return spinnerModel{
		spinner: s,
		message: message,
	}
}

func (m spinnerModel) Init() tea.Cmd {
	return tea.Tick(loadingDelay, func(time.Time) tea.Msg { return spinnerShowMsg{} })
}

func (m spinnerModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case spinnerShowMsg:
		m.shown = true
		return m, m.spinner.Tick
	case spinnerDoneMsg:
		m.done = true
		return m, tea.Quit
	case tea.KeyPressMsg:
		return m, tea.Quit
	}
	var cmd tea.Cmd
	m.spinner, cmd = m.spinner.Update(msg)
	return m, cmd
}

func (m spinnerModel) View() tea.View {
	if m.done || !m.shown {
		return tea.NewView("")
	}
	return tea.NewView(fmt.Sprintf("  %s %s", m.spinner.View(), Muted.Render(m.message)))
}

func newSpinnerProgram(message string, options ...tea.ProgramOption) *tea.Program {
	options = append(options, tea.WithColorProfile(painter.profile), tea.WithOutput(HumanOutput()))
	return tea.NewProgram(newSpinnerModel(message), options...)
}

func RunWithSpinner(message string, fn func() error) error {
	if quiet {
		return fn()
	}
	if !IsInteractive() {
		fmt.Fprintf(os.Stderr, "  %s\n", message)
		return fn()
	}

	p := newSpinnerProgram(message)
	return runAlongside(func() error {
		_, err := p.Run()
		return err
	}, fn, func() { p.Send(spinnerDoneMsg{}) })
}

func runAlongside(show, fn func() error, done func()) error {
	errCh := make(chan error, 1)
	go func() {
		err := fn()
		done()
		errCh <- err
	}()

	showErr := show()
	err := <-errCh
	if showErr != nil {
		return errors.Join(err, fmt.Errorf("show progress spinner: %w", showErr))
	}
	return err
}
