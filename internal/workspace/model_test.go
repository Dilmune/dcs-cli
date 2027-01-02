package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dilmune/dcs-cli/internal/ui"
)

func testModel() model {
	root := Item{ID: "home", Title: "Your workspace", Children: []Item{
		{ID: "servers", Title: "Servers", Children: []Item{{ID: "live", Title: "Your servers", Request: &Request{Kind: Servers}}}},
		{ID: "sites", Title: "Sites & deploys", Body: "Sites"},
		{ID: "db", Title: "Databases", Children: []Item{{ID: "schema", Title: "dcs db schema", Command: "dcs db schema <name>", Body: "Inspect schema"}}},
		{ID: "storage", Title: "Storage", Children: []Item{{ID: "delete", Title: "dcs storage delete", Command: "dcs storage delete <key>", Body: "Deletes a file"}}},
		{ID: "access", Title: "Access", Body: "Keys"},
		{ID: "operations", Title: "Operations", Body: "Logs"},
	}}
	m := newModel(Options{Output: io.Discard, Catalog: root, NoColor: true, Mode: ui.ModeLight, RememberWelcome: func() error { return nil }}, colorprofile.NoTTY)
	m.identify = func() tea.Msg { return identityMsg{name: "Test account"} }
	m.fetch = func(req Request, generation int) (tea.Cmd, context.CancelFunc) {
		return func() tea.Msg {
			return loadedMsg{generation: generation, item: Item{ID: "live", Title: "Your servers", Request: &req, Children: []Item{{ID: "test", Title: "Fixture server", Body: "Details"}}}}
		}, func() {}
	}
	return m
}

func settle(t *testing.T, command tea.Cmd) []tea.Msg {
	t.Helper()
	require.NotNil(t, command)
	msg := command()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var messages []tea.Msg
	for _, sub := range batch {
		if sub != nil {
			messages = append(messages, settle(t, sub)...)
		}
	}
	return messages
}

func loadedFrom(t *testing.T, command tea.Cmd) loadedMsg {
	t.Helper()
	for _, msg := range settle(t, command) {
		if loaded, ok := msg.(loadedMsg); ok {
			return loaded
		}
	}
	t.Fatal("command produced no loadedMsg")
	return loadedMsg{}
}

func press(m model, key tea.KeyPressMsg) (model, tea.Cmd) {
	next, cmd := m.Update(key)
	return next.(model), cmd
}

func typed(r rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: r, Text: string(r)} }
func named(c rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: c} }
func ctrl(r rune) tea.KeyPressMsg  { return tea.KeyPressMsg{Code: r, Mod: tea.ModCtrl} }

func typeText(m model, text string) (model, tea.Cmd) {
	var commands []tea.Cmd
	for _, r := range text {
		next, command := press(m, typed(r))
		m = next
		commands = append(commands, command)
	}
	return m, tea.Batch(commands...)
}

func TestWorkspaceNavigationSearchAndInertReferences(t *testing.T) {
	m := testModel()
	var command tea.Cmd
	m, command = press(m, typed('3'))
	assert.Equal(t, "Databases", m.current.Title)
	assert.Nil(t, command)
	m, _ = typeText(m, "/delete")
	require.True(t, m.searching)
	require.Len(t, m.results(), 1)
	m, command = press(m, named(tea.KeyEnter))
	assert.Equal(t, "dcs storage delete", m.current.Title)
	assert.Nil(t, command, "opening a mutating command must never execute it")
	assert.Contains(t, m.render(), "NOT EXECUTED")
	m, _ = press(m, named(tea.KeyEscape))
	assert.Equal(t, "Databases", m.current.Title)
	assert.NotPanics(t, func() { m.render() })
	m, _ = press(m, typed('0'))
	assert.True(t, m.isHome())
	m, _ = press(m, typed('6'))
	assert.Equal(t, "Operations", m.current.Title)
}

func TestWorkspaceSearchRestoresCursorAndPasteIsNeverAnAction(t *testing.T) {
	m := testModel()
	m.cursor = 5
	m, _ = press(m, typed('/'))
	m, _ = typeText(m, "schema")
	m, _ = press(m, named(tea.KeyEnter))
	m, _ = press(m, named(tea.KeyEscape))
	assert.Equal(t, 5, m.cursor)
	assert.NotPanics(t, func() { m.render() })
	next, command := m.Update(tea.PasteMsg{Content: "q\rdelete"})
	m = next.(model)
	assert.Nil(t, command)
	assert.True(t, m.searching)
	assert.Equal(t, "qdelete", string(m.query))
	m, _ = press(m, ctrl('u'))
	assert.Empty(t, m.query)
	m, _ = typeText(m, "no such command")
	m, command = press(m, named(tea.KeyEnter))
	assert.Nil(t, command)
	assert.Contains(t, m.render(), "No matches")
	m, _ = press(m, named(tea.KeyEscape))
	assert.Equal(t, 5, m.cursor)

	m, _ = press(m, typed('?'))
	require.True(t, m.help)
	next, command = m.Update(tea.PasteMsg{Content: "servers"})
	m = next.(model)
	assert.Nil(t, command)
	assert.False(t, m.searching, "a paste behind the help overlay must not open a search the reader cannot see")
	assert.Empty(t, m.query)
}

func TestWorkspaceSearchDoesNotDuplicateTheCurrentCommandArea(t *testing.T) {
	m := testModel()
	m, _ = press(m, typed('3'))
	m, _ = typeText(m, "/schema")
	require.Len(t, m.results(), 1)
	assert.Equal(t, "schema", m.results()[0].item.ID)
}

func TestWorkspaceSearchPreservesTypedAndPastedSpaces(t *testing.T) {
	for _, query := range []string{"buckets", "storage buckets", "servers delete", "Next page", "  two  words  "} {
		for _, pasted := range []bool{false, true} {
			t.Run(fmt.Sprintf("%q/pasted=%t", query, pasted), func(t *testing.T) {
				m := testModel()
				m.root.Children = []Item{{ID: "target", Title: query, Command: query, Body: "Reference"}}
				m.current = m.root
				if pasted {
					next, command := m.Update(tea.PasteMsg{Content: query})
					m = next.(model)
					require.Nil(t, command)
				} else {
					m, _ = press(m, typed('/'))
					for _, r := range query {
						var command tea.Cmd
						m, command = press(m, typed(r))
						require.Nil(t, command)
					}
				}
				require.True(t, m.searching)
				require.Equal(t, query, string(m.query))
				require.Len(t, m.results(), 1)
				assert.Equal(t, "target", m.results()[0].item.ID)
				m, command := press(m, named(tea.KeyEnter))
				assert.Equal(t, "target", m.current.ID)
				assert.Nil(t, command, "a search result must remain an inert command reference")
			})
		}
	}
}

func TestWorkspaceSearchSpaceLimitAndEditing(t *testing.T) {
	m := testModel()
	m.cursor = 5
	m, _ = press(m, typed('/'))
	m, _ = typeText(m, strings.Repeat("界", queryLimit-1))
	m.cursor = 3
	m, _ = press(m, typed(' '))
	require.Equal(t, strings.Repeat("界", queryLimit-1)+" ", string(m.query))
	assert.Zero(t, m.cursor)
	m, _ = press(m, typed(' '))
	m, _ = press(m, typed('x'))
	require.Len(t, m.query, queryLimit)
	m, _ = press(m, named(tea.KeyBackspace))
	require.Equal(t, strings.Repeat("界", queryLimit-1), string(m.query))
	m, _ = press(m, typed(' '))
	m, _ = press(m, ctrl('h'))
	require.Len(t, m.query, queryLimit-1)
	m, _ = press(m, ctrl('u'))
	assert.Empty(t, m.query)
	m, _ = press(m, typed(' '))
	require.Equal(t, " ", string(m.query))
	m, _ = press(m, named(tea.KeyEscape))
	assert.False(t, m.searching)
	assert.Empty(t, m.query)
	assert.Equal(t, 5, m.cursor)
}

func TestWorkspaceLoadsRefreshesAndCancelsStaleResults(t *testing.T) {
	m := testModel()
	m, _ = press(m, typed('1'))
	m, command := press(m, named(tea.KeyEnter))
	require.True(t, m.pending)
	require.NotNil(t, command)
	oldMessage := loadedFrom(t, command)
	canceled := false
	m.cancelLoad = func() { canceled = true }
	m, _ = press(m, named(tea.KeyEscape))
	assert.True(t, canceled)
	next, _ := m.Update(oldMessage)
	m = next.(model)
	assert.Equal(t, "Servers", m.current.Title)
	m, command = press(m, named(tea.KeyEnter))
	next, _ = m.Update(loadedFrom(t, command))
	m = next.(model)
	assert.False(t, m.pending)
	assert.Equal(t, "Fixture server", m.current.Children[0].Title)
	m, command = press(m, typed('r'))
	assert.True(t, m.pending, "refresh must return the modified model, not its old value")
	require.NotNil(t, command)
	m, _ = press(m, typed('4'))
	m, command = press(m, named(tea.KeyEscape))
	assert.True(t, m.pending, "returning to a pending view restarts its canceled read")
	require.NotNil(t, command)
}

func TestWorkspaceLoadingIndicatorWaitsForSlowReadsOnly(t *testing.T) {
	m := testModel()
	m, _ = press(m, typed('1'))
	started := time.Now()
	m, command := press(m, named(tea.KeyEnter))
	require.True(t, m.pending)
	assert.False(t, m.loading, "a read that just started has nothing to show yet")
	assert.NotContains(t, m.render(), "Loading...")

	messages := settle(t, command)
	var loaded loadedMsg
	var tick loadingTickMsg
	for _, msg := range messages {
		switch typed := msg.(type) {
		case loadedMsg:
			loaded = typed
		case loadingTickMsg:
			tick = typed
		}
	}
	require.NotZero(t, loaded.item.ID)
	require.Equal(t, m.generation, tick.generation)
	assert.GreaterOrEqual(t, time.Since(started), loadingDelay, "the indicator tick fires no earlier than 150ms")

	fast, _ := m.Update(loaded)
	fast, _ = fast.(model).Update(tick)
	fastModel := fast.(model)
	assert.False(t, fastModel.pending)
	assert.False(t, fastModel.loading, "a tick landing after the read finished must not light the indicator")
	assert.NotContains(t, fastModel.render(), "Loading...")
	assert.Equal(t, "Fixture server", fastModel.current.Children[0].Title)

	slow, _ := m.Update(tick)
	slowModel := slow.(model)
	assert.True(t, slowModel.loading, "a read still pending when the tick fires shows the indicator")
	assert.Contains(t, slowModel.render(), "Loading...")
	assert.Contains(t, slowModel.footer(94, false), "esc cancel request")
	slow, _ = slowModel.Update(loaded)
	slowModel = slow.(model)
	assert.False(t, slowModel.loading)
	assert.NotContains(t, slowModel.render(), "Loading...")

	canceledModel, _ := press(m, named(tea.KeyEscape))
	canceled, _ := canceledModel.Update(tick)
	canceledModel = canceled.(model)
	assert.False(t, canceledModel.pending)
	assert.False(t, canceledModel.loading, "a tick from a canceled read must not light the indicator")
	assert.NotContains(t, canceledModel.render(), "Loading...")
}

func TestWorkspaceFirstRunOpensDirectlyAndRemembersOnlyOnNavigation(t *testing.T) {
	m := testModel()
	m.welcome = true
	remembered := 0
	m.remember = func() error { remembered++; return nil }
	require.NotNil(t, m.Init())
	next, _ := m.Update(m.Init()())
	m = next.(model)
	assert.Equal(t, "Test account", m.account)
	for _, title := range []string{"Servers", "Sites & deploys", "Databases", "Storage", "Access", "Operations"} {
		assert.Contains(t, m.render(), title, "all six areas must be visible before any keypress")
	}
	assert.Equal(t, 1, strings.Count(m.render(), "Dilmune Cloud"))
	assert.Equal(t, 1, strings.Count(m.render(), "Read-only"))
	assert.NotContains(t, m.render(), "Open workspace")
	_, command := press(m, typed('q'))
	assert.IsType(t, tea.QuitMsg{}, command())
	assert.Zero(t, remembered)
	m, command = press(m, named(tea.KeyDown))
	assert.Equal(t, 1, m.cursor)
	assert.Nil(t, command, "moving the selection must not write preferences")
	m, _ = press(m, typed('?'))
	assert.True(t, m.help)
	m, _ = press(m, named(tea.KeyEscape))
	m, command = press(m, named(tea.KeyEnter))
	assert.False(t, m.welcome)
	assert.Equal(t, "Sites & deploys", m.current.Title, "Enter opens the selected area, not another welcome screen")
	require.NotNil(t, command)
	next, _ = m.Update(command())
	m = next.(model)
	assert.Equal(t, 1, remembered)
	assert.Equal(t, "Test account", m.account)
	next, _ = m.Update(welcomeSavedMsg{err: errors.New("readonly disk")})
	assert.Contains(t, next.(model).render(), "Welcome preference could not be saved")
}

func TestWorkspaceFirstRunSearchDoesNotNeedAnExtraEnter(t *testing.T) {
	m := testModel()
	m.welcome = true
	remembered := 0
	m.remember = func() error { remembered++; return nil }
	m.fetch = func(Request, int) (tea.Cmd, context.CancelFunc) {
		t.Fatal("opening a command reference must not fetch a resource")
		return nil, nil
	}
	m, command := typeText(m, "/schema")
	require.True(t, m.searching)
	assert.Nil(t, command)
	assert.Zero(t, remembered)
	m, command = press(m, named(tea.KeyEnter))
	assert.Equal(t, "dcs db schema", m.current.Title)
	assert.False(t, m.welcome)
	require.NotNil(t, command)
	assert.IsType(t, welcomeSavedMsg{}, command(), "the only side effect is the local intro marker")
	assert.Equal(t, 1, remembered)
	m, _ = press(m, named(tea.KeyEscape))
	assert.True(t, m.isHome())
	assert.False(t, m.welcome, "returning home must not replay the introduction")
}

func TestWorkspaceLayoutBoundsAndWelcomeControls(t *testing.T) {
	for _, theme := range []ui.Mode{ui.ModeLight, ui.ModeDim, ui.ModeDark} {
		for _, size := range [][2]int{{20, 10}, {48, 20}, {60, 24}, {79, 24}, {80, 20}, {80, 21}, {80, 24}, {90, 28}, {110, 32}, {160, 48}} {
			for _, mode := range []string{"home", "welcome", "help", "search", "detail", "error", "loading"} {
				t.Run(fmt.Sprintf("%s/%dx%d/%s", theme, size[0], size[1], mode), func(t *testing.T) {
					m := testModel()
					m.styles = newStyles(io.Discard, theme, true)
					m.width, m.height = size[0], size[1]
					switch mode {
					case "welcome":
						m.welcome = true
					case "help":
						m.help = true
					case "search":
						m.startSearch()
					case "detail":
						m.current = Item{Title: "Details", Body: strings.Repeat("long detail ", 100)}
					case "error":
						m.err = errors.New("\x1b[31mFailure\x1b[0m")
					case "loading":
						m.loading = true
					}
					view := m.render()
					assert.NotContains(t, view, "\x1b")
					lines := strings.Split(view, "\n")
					assert.Len(t, lines, size[1])
					for _, line := range lines {
						assert.LessOrEqual(t, ansi.StringWidth(line), size[0])
					}
					if m.isTooSmall() {
						assert.Contains(t, view, "Ctrl+C")
						return
					}
					assert.LessOrEqual(t, ansi.StringWidth(m.footer(size[0]-6, true)), size[0]-6, "the keyboard footer must fit without truncation")
					if m.welcome {
						assert.Contains(t, view, "Operations")
						assert.Contains(t, view, "q quit")
						assert.NotContains(t, view, "PgDn", "first-run header and all six areas must fit")
					}
				})
			}
		}
	}
}

func TestWorkspaceSanitizesUntrustedText(t *testing.T) {
	item := cleanItem(Item{Title: "\x1b[31mHello\x1b[0m\u202e", Description: "one\r\ntwo", Body: "first\nsecond\x07", Fields: []Field{{Label: "IP", Value: "\x1b]0;evil\x07safe"}}})
	assert.Equal(t, "Hello", item.Title)
	assert.Equal(t, "onetwo", item.Description)
	assert.Equal(t, "first\nsecond", item.Body)
	assert.Equal(t, "safe", item.Fields[0].Value)
	assert.Equal(t, `'a'\''$(touch nope)'`, Quote("a'$(touch nope)"))
}

func TestWorkspaceHelpAndLongDetailsScroll(t *testing.T) {
	m := testModel()
	m, _ = press(m, typed('?'))
	assert.True(t, m.help)
	m, _ = press(m, named(tea.KeyPgDown))
	assert.Positive(t, m.scroll)
	m, _ = press(m, named(tea.KeyEscape))
	assert.False(t, m.help)
	m.current = Item{Title: "Long", Body: strings.Repeat("line\n", 100)}
	assert.Contains(t, m.render(), "PgDn")
	m, _ = press(m, named(tea.KeyPgDown))
	assert.Positive(t, m.scroll)
	m, _ = press(m, named(tea.KeyPgUp))
	assert.Zero(t, m.scroll)
}

const largestLogoWidth = 20

func TestWorkspaceLogoArtFitsTheCells(t *testing.T) {
	for _, size := range logoSizes() {
		t.Run(fmt.Sprintf("%dx%d", size.width, size.height), func(t *testing.T) {
			pixels := logoPixels(size.width)
			require.Len(t, pixels, size.height*pixelsPerRow)
			for _, row := range pixels {
				require.Len(t, row, size.width*pixelsPerCol)
				assert.Empty(t, strings.Trim(row, " csato"), "only the brand inks")
			}
			for y, row := range logoCells(size.width) {
				for x, cell := range row {
					inks := map[byte]bool{}
					for _, pixel := range cell {
						inks[pixel] = true
					}
					assert.LessOrEqual(t, len(inks), 2, "a cell holds two colours, row %d column %d", y, x)
				}
			}
			for _, pixel := range "csato" {
				assert.Contains(t, strings.Join(pixels, ""), string(pixel), "each size keeps every part of the cube")
			}
		})
	}
}

func TestWorkspaceLogoOutlineIsUnbroken(t *testing.T) {
	for _, size := range logoSizes() {
		pixels := logoPixels(size.width)
		at := func(x, y int) byte {
			if y < 0 || y >= len(pixels) || x < 0 || x >= len(pixels[y]) {
				return blankPixel
			}
			return pixels[y][x]
		}
		for y := range pixels {
			for x := range pixels[y] {
				if at(x, y) == blankPixel || at(x, y) == outlinePixel {
					continue
				}
				for _, beside := range []byte{at(x-1, y), at(x+1, y), at(x, y-1), at(x, y+1)} {
					assert.NotEqual(t, byte(blankPixel), beside, "%d wide: the page touches the cube at %d,%d", size.width, x, y)
				}
			}
		}
	}
}

func TestLogoCellsPutTheUpperColourInTheBackground(t *testing.T) {
	for _, tc := range []struct {
		cell   logoCell
		glyph  string
		ink    byte
		ground byte
	}{
		{logoCell{'c', 'c', 'c', 'c'}, " ", 'c', 'c'},
		{logoCell{' ', ' ', ' ', ' '}, " ", ' ', ' '},
		{logoCell{'c', 'c', 's', 's'}, "▄", 's', 'c'},
		{logoCell{'c', 's', 's', 's'}, "▟", 's', 'c'},
		{logoCell{'o', 'o', ' ', ' '}, "▀", 'o', ' '},
		{logoCell{' ', ' ', 'o', 'o'}, "▄", 'o', ' '},
	} {
		glyph, ink := tc.cell.shape()
		assert.Equal(t, tc.glyph, glyph, "%q", tc.cell)
		assert.Equal(t, tc.ink, ink, "%q", tc.cell)
		assert.Equal(t, tc.ground, tc.cell.ground(), "%q", tc.cell)
	}
}

func TestWorkspacePlainLogo(t *testing.T) {
	assert.Equal(t, []string{
		"       __       ",
		"   __#@@@@#__   ",
		" ####@@@@@@#### ",
		" ::####@@####:: ",
		" __''::##::''__ ",
		" @:'@__''__@ #@ ",
		" @@ @@@@@@@@ @@ ",
		"    '::@## '    ",
		"       ''       ",
	}, asciiLogoRows(16))
}

var (
	logoTrueColorInks = []string{"2;254;240;211", "2;218;199;178", "2;203;74;42", "2;242;100;58", "2;56;46;38"}
	logoANSI256Inks   = []string{"5;230", "5;223", "5;166", "5;202", "5;236"}
)

func TestWorkspaceLogoColorProfilesAndLayout(t *testing.T) {
	for _, theme := range []ui.Mode{ui.ModeLight, ui.ModeDim, ui.ModeDark} {
		for _, profile := range []colorprofile.Profile{colorprofile.TrueColor, colorprofile.ANSI256, colorprofile.ANSI, colorprofile.NoTTY} {
			t.Run(fmt.Sprintf("%s/%s", theme, profile), func(t *testing.T) {
				m := testModel()
				m.styles = workspaceStyles(ui.NewPainter(profile), theme)
				m.welcome = true
				logo := strings.Join(m.renderLogo(largestLogoWidth), "\n")
				if profile == colorprofile.NoTTY {
					assert.NotContains(t, logo, "\x1b")
					for _, glyph := range logo {
						assert.Less(t, glyph, rune(128))
					}
				} else {
					assert.Contains(t, logo, "\x1b[")
					assert.NotContains(t, logo, "█", "solid cells must use background fills to avoid font gaps")
				}
				switch profile {
				case colorprofile.TrueColor:
					for _, ink := range logoTrueColorInks {
						assert.Contains(t, logo, ink, "every theme draws the brand colours")
					}
				case colorprofile.ANSI256:
					for _, ink := range logoANSI256Inks {
						assert.Contains(t, logo, ink, "no ink may quantize to gray")
					}
				}
				for _, size := range logoSizes() {
					lines := m.renderLogo(size.width)
					require.Len(t, lines, size.height)
					for _, line := range lines {
						assert.Equal(t, size.width, ansi.StringWidth(line))
						if profile == colorprofile.NoTTY {
							assert.NotContains(t, line, "\x1b")
							for _, glyph := range line {
								assert.Less(t, glyph, rune(128))
							}
						}
					}
				}
				for _, size := range [][2]int{{48, 20}, {79, 24}, {80, 20}, {80, 21}, {80, 24}, {110, 32}} {
					m.width, m.height = size[0], size[1]
					view := m.render()
					assert.Contains(t, ansi.Strip(view), "Operations")
					assert.Contains(t, ansi.Strip(view), "q quit")
					assert.NotContains(t, view, "PgDn", "the first frame must fit without scrolling")
					for _, line := range strings.Split(view, "\n") {
						assert.LessOrEqual(t, ansi.StringWidth(line), size[0])
					}
				}
			})
		}
	}
}

func TestWorkspaceWelcomeReflowsWithoutLosingMenuOrSelection(t *testing.T) {
	m := testModel()
	m.welcome = true
	m.version = "3.7.1"
	m.account = strings.Repeat("Account name ", 12)
	for i := range m.root.Children {
		m.root.Children[i].Description = "Reference: commands for this area"
	}
	m.cursor = 5
	for _, size := range []struct {
		width, height int
		logoWidth     int
		headerAbove   bool
	}{{80, 24, 16, false}, {79, 24, 16, false}, {80, 20, 16, false}, {48, 20, 16, true},
		{60, 24, 16, true}, {64, 24, 16, false}, {80, 21, 16, false}, {86, 51, 16, false},
		{90, 28, 16, false}, {100, 30, 16, false}, {110, 32, 20, false}, {48, 20, 16, true},
		{110, 20, 16, false}, {110, 26, 16, false}, {110, 28, 20, false}, {240, 80, 20, false}} {
		t.Run(fmt.Sprintf("%dx%d", size.width, size.height), func(t *testing.T) {
			next, command := m.Update(tea.WindowSizeMsg{Width: size.width, Height: size.height})
			m = next.(model)
			assert.Nil(t, command, "resizing must not write the introduction preference")
			assert.True(t, m.welcome)
			assert.Equal(t, 5, m.cursor)
			view := m.render()
			lines := strings.Split(view, "\n")
			assert.Len(t, lines, size.height)
			for _, item := range m.root.Children {
				assert.Contains(t, view, item.Title)
			}
			assert.Contains(t, view, "› 6  Operations")
			assert.Contains(t, view, "q quit")
			assert.NotContains(t, view, "PgDn")
			assert.Equal(t, 1, strings.Count(view, "Dilmune Cloud"))
			assert.Equal(t, 1, strings.Count(view, "Read-only"))
			layout := m.responsiveWelcome(size.width-6, size.height-4)
			assert.Equal(t, size.logoWidth, layout.logo.width)
			assert.Equal(t, size.headerAbove, layout.headerAbove)
			start := 1
			if size.headerAbove {
				start += welcomeHeaderHeight
			}
			for i, row := range asciiLogoRows(size.logoWidth) {
				assert.Equal(t, row, lines[i+start][3:3+size.logoWidth], "the whole selected variant must fit beside the menu")
			}
		})
	}
}

func TestWorkspaceWelcomeYieldsToFocusedViewsAndNotices(t *testing.T) {
	m := testModel()
	m.welcome = true
	m.width, m.height = 110, 27
	assert.Equal(t, 20, m.responsiveWelcome(m.width-6, m.height-4).logo.width)
	m.notice = "A local preference could not be saved"
	view := m.render()
	assert.Contains(t, view, m.notice)
	assert.Contains(t, view, "Operations")
	assert.Contains(t, view, "@@@@", "a notice should select a smaller mark, not remove it")
	assert.Equal(t, 16, m.responsiveWelcome(m.width-6, m.height-5).logo.width)
	m.height = 30
	assert.Contains(t, m.render(), "@@@@")
	assert.Contains(t, m.render(), m.notice)
	assert.Equal(t, 20, m.responsiveWelcome(m.width-6, m.height-5).logo.width)
	m, _ = press(m, typed('?'))
	assert.Contains(t, m.render(), "Keyboard shortcuts")
	assert.NotContains(t, m.render(), "@@@@")
	m, _ = press(m, named(tea.KeyEscape))
	assert.Contains(t, m.render(), "@@@@")
	m, _ = press(m, typed('/'))
	assert.Contains(t, m.render(), "Find a command or resource")
	assert.NotContains(t, m.render(), "@@@@")
	m, _ = press(m, named(tea.KeyEscape))
	m, command := press(m, named(tea.KeyEnter))
	assert.Equal(t, "Servers", m.current.Title)
	assert.False(t, m.welcome)
	assert.NotContains(t, m.render(), "@@@@")
	require.NotNil(t, command)
	assert.IsType(t, welcomeSavedMsg{}, command())
	m, _ = press(m, named(tea.KeyEscape))
	assert.True(t, m.isHome())
	assert.NotContains(t, m.render(), "@@@@", "opening an area ends the introduction")
}

func TestWorkspaceLogoHonorsNoColor(t *testing.T) {
	m := testModel()
	m.styles = newStyles(io.Discard, ui.ModeDark, true)
	assert.True(t, m.styles.asciiLogo)
	assert.NotContains(t, strings.Join(m.renderLogo(largestLogoWidth), "\n"), "\x1b")
}

func TestWorkspaceLogoGrowthAndMenuBounds(t *testing.T) {
	for _, mode := range []ui.Mode{ui.ModeDark, ui.ModeLight, ui.ModeDim} {
		t.Run(string(mode), func(t *testing.T) { checkLogoGrowthAndMenuBounds(t, mode) })
	}
}

func checkLogoGrowthAndMenuBounds(t *testing.T, mode ui.Mode) {
	t.Helper()
	m := testModel()
	m.styles = workspaceStyles(ui.NewPainter(colorprofile.TrueColor), mode)
	largest := logoSizes()[0]
	m.welcome = true
	for _, notice := range []string{"", "Local preference could not be saved"} {
		m.notice = notice
		for _, height := range []int{20, 21, 22, 24, 28, 30, 40, 51} {
			previous := 0
			for width := minimumWidth; width <= 180; width++ {
				m.width, m.height = width, height
				capacity := height - 4
				if notice != "" {
					capacity--
				}
				layout := m.responsiveWelcome(width-6, capacity)
				require.True(t, layout.hasLogo(), "logo must remain visible at %dx%d", width, height)
				assert.LessOrEqual(t, layout.logo.width, largest.width, "larger terminals must give space to commands, not branding")
				assert.LessOrEqual(t, layout.logo.height, largest.height)
				assert.GreaterOrEqual(t, layout.logo.width, previous, "a wider window must never select a smaller mark")
				previous = layout.logo.width
				minimumMenuWidth := minimumWelcomeMenuWidth
				if layout.headerAbove {
					minimumMenuWidth = minimumCompactMenuWidth
				}
				assert.LessOrEqual(t, layout.logo.width+layout.gap+minimumMenuWidth, width-6)
				view := ansi.Strip(m.render())
				assert.NotContains(t, view, "PgDn")
				assert.Contains(t, view, "q quit")
				assert.Contains(t, view, notice)
				for _, item := range m.root.Children {
					assert.Contains(t, view, item.Title)
				}
				lines := strings.Split(view, "\n")
				require.Len(t, lines, height)
				for _, line := range lines {
					assert.LessOrEqual(t, ansi.StringWidth(line), width)
				}
			}
		}
	}
	for width := minimumWidth; width <= 180; width++ {
		previous := 0
		for height := minimumHeight; height <= 60; height++ {
			layout := m.responsiveWelcome(width-6, height-5)
			assert.GreaterOrEqual(t, layout.logo.width, previous, "a taller window must never select a smaller mark")
			previous = layout.logo.width
		}
	}
}

func TestEveryThemeDrawsTheSameCube(t *testing.T) {
	m := testModel()
	draw := func(mode ui.Mode, profile colorprofile.Profile) []string {
		m.styles = workspaceStyles(ui.NewPainter(profile), mode)
		return m.renderLogo(largestLogoWidth)
	}
	for _, mode := range []ui.Mode{ui.ModeLight, ui.ModeDim} {
		assert.Equal(t, draw(ui.ModeDark, colorprofile.TrueColor), draw(mode, colorprofile.TrueColor), string(mode))
		assert.Equal(t, asciiLogoRows(largestLogoWidth), draw(mode, colorprofile.NoTTY), string(mode))
	}
}
