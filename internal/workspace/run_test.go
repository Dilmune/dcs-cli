package workspace

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dilmune/dcs-cli/internal/ui"
)

type profileProbe struct{ reported chan colorprofile.Profile }

func (p profileProbe) Init() tea.Cmd { return nil }

func (p profileProbe) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if profile, ok := msg.(tea.ColorProfileMsg); ok {
		p.reported <- profile.Profile
		return p, tea.Quit
	}
	return p, nil
}

func (p profileProbe) View() tea.View { return tea.NewView("") }

func TestWorkspaceRunsInTheProfileItsStylesWereBuiltFrom(t *testing.T) {
	for _, want := range []colorprofile.Profile{colorprofile.TrueColor, colorprofile.ANSI256, colorprofile.ANSI, colorprofile.NoTTY} {
		t.Run(want.String(), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var out bytes.Buffer
			probe := profileProbe{reported: make(chan colorprofile.Profile, 1)}
			options := programOptions(ctx, Options{Input: strings.NewReader(""), Output: &out}, want)
			_, err := tea.NewProgram(probe, options...).Run()
			require.NoError(t, err)
			select {
			case got := <-probe.reported:
				assert.Equal(t, want, got)
			default:
				t.Fatal("the program never reported a color profile")
			}
		})
	}
}

func TestWorkspaceModelPaintsWithTheProfileItIsGiven(t *testing.T) {
	tests := []struct {
		profile colorprofile.Profile
		want    string
	}{
		{colorprofile.TrueColor, "\x1b[38;2;125;128;134mLoading...\x1b[m"},
		{colorprofile.ANSI256, "\x1b[38;5;244mLoading...\x1b[m"},
		{colorprofile.ANSI, "\x1b[37mLoading...\x1b[m"},
		{colorprofile.NoTTY, "Loading..."},
	}
	for _, tc := range tests {
		t.Run(tc.profile.String(), func(t *testing.T) {
			m := newModel(Options{Output: &bytes.Buffer{}, Mode: ui.ModeDark}, tc.profile)
			assert.Equal(t, tc.want, m.styles.muted.Render("Loading..."))
		})
	}
}
