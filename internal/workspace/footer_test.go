package workspace

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/stretchr/testify/assert"
)

func at(m model, item Item) model {
	m.current, m.history = item, []frameState{{item: m.root}}
	return m
}

func twoServers() Item {
	second := serverFixture()
	second.ID, second.Title, second.Status, second.Description = "srv-2", "web", "provisioning", "digitalocean · blr1"
	return Item{ID: "live", Title: "Your servers", Children: []Item{serverFixture(), second}, Request: &Request{Kind: Servers}}
}

func TestFooterListsOnlyKeysThatWork(t *testing.T) {
	const wide = 120
	home := testModel()
	detail := at(testModel(), serverFixture())
	live := at(testModel(), twoServers())
	single := at(testModel(), Item{Title: "One", Children: []Item{serverFixture()}})
	failed := at(testModel(), twoServers())
	failed.err = errors.New("boom")
	searching := testModel()
	searching.startSearch()
	noMatch := searching
	noMatch.query = []rune("zzz")
	help := testModel()
	help.help = true

	tests := []struct {
		name    string
		m       model
		scrolls bool
		want    string
	}{
		{"home has nowhere to go back to", home, false, "↑↓ move   enter open   / find   ? help   q quit"},
		{"a detail has nothing to move to or open", detail, false, "esc back   / find   ? help   q quit"},
		{"a long detail scrolls", detail, true, "esc back   / find   PgUp/PgDn scroll   ? help   q quit"},
		{"a live list refreshes", live, false, "↑↓ move   enter open   esc back   / find   r refresh   ? help   q quit"},
		{"one row cannot move", single, false, "enter open   esc back   / find   ? help   q quit"},
		{"a failed read offers retry", failed, false, "r retry   esc back   ? help   q quit"},
		{"an empty search has nothing to clear", searching, false, "↑↓ move   enter open   esc back   ctrl+c quit"},
		{"a search without matches cannot open", noMatch, false, "esc back   ctrl+u clear   ctrl+c quit"},
		{"short help", help, false, "esc back   q quit"},
		{"long help", help, true, "esc back   PgUp/PgDn scroll   q quit"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, tc.m.footer(wide, tc.scrolls))
		})
	}
}

func TestFooterKeepsTheWayOutWhenItIsNarrow(t *testing.T) {
	m := at(testModel(), twoServers())
	for width := minimumWidth - 6; width <= 120; width++ {
		line := m.footer(width, true)
		assert.LessOrEqual(t, lipgloss.Width(line), width)
		for _, key := range []string{"esc back", "? help", "q quit"} {
			assert.Contains(t, line, key)
		}
	}
}

func TestNarrowListShowsEveryRowsFacts(t *testing.T) {
	m := at(testModel(), twoServers())
	m.width, m.height = 80, 24
	view := m.render()
	assert.Contains(t, view, "› Fixture server  ● active        hetzner · hel1")
	assert.Contains(t, view, "  web             ◐ provisioning  digitalocean · blr1")
	assert.Equal(t, 1, strings.Count(view, "● active"), "the selected row's facts are not repeated below the list")
}

func TestNarrowListKeepsTheStatusWhenTitlesAreLong(t *testing.T) {
	list := twoServers()
	list.Children[0].Title = strings.Repeat("long-name-", 8)
	m := at(testModel(), list)
	for _, width := range []int{48, 60, 80} {
		m.width, m.height = width, 24
		view := m.render()
		assert.Contains(t, view, "● active", "width %d", width)
		assert.Contains(t, view, "◐ provisioning", "width %d", width)
	}
}

func TestHomeShowsEveryDescriptionWhenTheyFit(t *testing.T) {
	m := testModel()
	m.welcome = true
	descriptions := []string{"Live views, SSH commands", "Live views, deploy commands", "Schemas, queries, backups", "Buckets and files", "Keys and account", "Logs, environment, processes"}
	for i := range m.root.Children {
		m.root.Children[i].Description = descriptions[i]
	}
	m.width, m.height = 80, 24
	view := m.render()
	for _, description := range descriptions {
		assert.Contains(t, view, description)
	}
}

func TestPagerRowsKeepTheirDescription(t *testing.T) {
	list := twoServers()
	list.Children = append(list.Children, Item{Title: "Next page", Description: "Read page 2.", Request: &Request{Kind: Servers, Page: 2}})
	m := at(testModel(), list)
	m.width, m.height = 80, 24
	assert.Regexp(t, `Next page +Read page 2\.`, m.render())
}

func TestEnterDoesNothingOnAFailedRead(t *testing.T) {
	m := at(testModel(), twoServers())
	m.err = errors.New("boom")
	next, command := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Nil(t, command)
	assert.Equal(t, "Your servers", next.(model).current.Title)
}
