package ui

import (
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpinnerDrawsTheAccentTokenOfTheResolvedMode(t *testing.T) {
	for _, mode := range []Mode{ModeLight, ModeDim, ModeDark} {
		for _, plainOutput := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/plain=%t", mode, plainOutput), func(t *testing.T) {
				withStyles(t, mode, plainOutput)
				m := newSpinnerModel("Creating server")
				assert.Equal(t, Accent.Render("⣾ "), m.spinner.View())
				assert.Empty(t, m.View().Content, "a fast read never flashes")
				m = shownSpinner(t, m)
				assert.Equal(t, "  "+Accent.Render("⣾ ")+" "+Muted.Render("Creating server"), m.View().Content)
				if plainOutput {
					assert.NotContains(t, m.View().Content, "\x1b")
				}
			})
		}
	}
}

func TestSpinnerKeepsTheDesignFrameInterval(t *testing.T) {
	m := newSpinnerModel("Creating server")
	assert.Equal(t, 80*time.Millisecond, m.spinner.Spinner.FPS)
	assert.Equal(t, spinner.Dot.Frames, m.spinner.Spinner.Frames)
}

func shownSpinner(t *testing.T, m spinnerModel) spinnerModel {
	t.Helper()
	next, _ := m.Update(spinnerShowMsg{})
	shown, ok := next.(spinnerModel)
	require.True(t, ok)
	return shown
}

func TestSpinnerWaitsForTheLoadingDelay(t *testing.T) {
	started := time.Now()
	assert.Equal(t, spinnerShowMsg{}, newSpinnerModel("Creating server").Init()())
	assert.GreaterOrEqual(t, time.Since(started), 150*time.Millisecond)
}

func TestRunWithSpinnerIsSilentInQuietMode(t *testing.T) {
	SetQuiet(true)
	t.Cleanup(func() { SetQuiet(false) })
	ran := false
	stderr := os.Stderr
	t.Cleanup(func() { os.Stderr = stderr })
	errFile, err := os.CreateTemp(t.TempDir(), "stderr")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, errFile.Close()) })
	os.Stderr = errFile
	require.NoError(t, RunWithSpinner("Creating server", func() error { ran = true; return nil }))
	assert.True(t, ran)
	printed, err := os.ReadFile(errFile.Name())
	require.NoError(t, err)
	assert.Empty(t, string(printed))
}

func TestSpinnerDrawsNothingOnceItIsDone(t *testing.T) {
	m := shownSpinner(t, newSpinnerModel("Creating server"))
	m.done = true
	assert.Empty(t, m.View().Content)
}

func TestRunAlongsideAnswersOnlyAfterTheOperation(t *testing.T) {
	displayBroke := errors.New("terminal gone")
	requestFailed := errors.New("request failed")
	tests := []struct {
		name      string
		showErr   error
		fnErr     error
		wantIs    []error
		wantText  string
		wantExact error
	}{
		{name: "both succeed"},
		{name: "operation error is returned untouched", fnErr: requestFailed, wantExact: requestFailed},
		{name: "display error is wrapped", showErr: displayBroke, wantIs: []error{displayBroke}, wantText: "show progress spinner: terminal gone"},
		{name: "both errors survive", showErr: displayBroke, fnErr: requestFailed, wantIs: []error{displayBroke, requestFailed}, wantText: "request failed\nshow progress spinner: terminal gone"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			release := make(chan struct{})
			var doneCalled bool
			result := make(chan error, 1)
			go func() {
				result <- runAlongside(
					func() error { return tt.showErr },
					func() error { <-release; return tt.fnErr },
					func() { doneCalled = true },
				)
			}()

			select {
			case <-result:
				t.Fatal("answered while the operation was still running")
			case <-time.After(50 * time.Millisecond):
			}
			close(release)

			err := <-result
			assert.True(t, doneCalled)
			switch {
			case tt.wantExact != nil:
				assert.Same(t, tt.wantExact, err)
			case len(tt.wantIs) == 0:
				assert.NoError(t, err)
			default:
				for _, want := range tt.wantIs {
					assert.ErrorIs(t, err, want)
				}
				assert.Equal(t, tt.wantText, err.Error())
			}
		})
	}
}

func TestSpinnerStaysOffStdoutInJSONMode(t *testing.T) {
	previous := GetOutputFormat()
	SetOutputFormat(FormatJSON)
	t.Cleanup(func() { SetOutputFormat(previous) })
	stdout, stderr := os.Stdout, os.Stderr
	t.Cleanup(func() { os.Stdout, os.Stderr = stdout, stderr })
	outFile, err := os.CreateTemp(t.TempDir(), "stdout")
	require.NoError(t, err)
	errFile, err := os.CreateTemp(t.TempDir(), "stderr")
	require.NoError(t, err)
	t.Cleanup(func() {
		assert.NoError(t, outFile.Close())
		assert.NoError(t, errFile.Close())
	})
	os.Stdout, os.Stderr = outFile, errFile

	program := newSpinnerProgram("Working...", tea.WithInput(nil), tea.WithWindowSize(80, 24))
	go func() {
		time.Sleep(loadingDelay + 200*time.Millisecond)
		program.Send(spinnerDoneMsg{})
	}()
	_, err = program.Run()
	require.NoError(t, err)

	written, err := os.ReadFile(outFile.Name())
	require.NoError(t, err)
	assert.Empty(t, string(written))
	shown, err := os.ReadFile(errFile.Name())
	require.NoError(t, err)
	assert.Contains(t, string(shown), "Working")
}
