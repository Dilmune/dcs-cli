package workspace

import (
	"strings"

	"charm.land/lipgloss/v2"
)

const (
	wideHintGap   = "   "
	narrowHintGap = "  "
)

type hint struct {
	key, narrowKey, label string
	optional              bool
}

func (h hint) text(narrow bool) string {
	if narrow && h.narrowKey != "" {
		return h.narrowKey + " " + h.label
	}
	return h.key + " " + h.label
}

func (m model) footer(width int, scrolls bool) string {
	hints := m.hints(scrolls)
	if line := joinHints(hints, false); lipgloss.Width(line) <= width {
		return line
	}
	line := joinHints(hints, true)
	for lipgloss.Width(line) > width {
		trimmed, dropped := dropOptionalHint(hints)
		if !dropped {
			return line
		}
		hints = trimmed
		line = joinHints(hints, true)
	}
	return line
}

func (m model) hints(scrolls bool) []hint {
	var (
		back   = hint{key: "esc", label: "back"}
		find   = hint{key: "/", label: "find", optional: true}
		help   = hint{key: "?", label: "help"}
		quit   = hint{key: "q", label: "quit"}
		move   = hint{key: "↑↓", label: "move"}
		open   = hint{key: "enter", narrowKey: "↵", label: "open"}
		scroll = hint{key: "PgUp/PgDn", label: "scroll", optional: true}
	)
	var hints []hint
	add := func(works bool, h hint) {
		if works {
			hints = append(hints, h)
		}
	}
	results := m.results()
	canMove, canOpen := len(results) > 1, m.canOpenSelected(results)
	switch {
	case m.help:
		hints = []hint{back}
		add(scrolls, scroll)
		return append(hints, quit)
	case m.searching:
		add(canMove, move)
		add(canOpen, open)
		hints = append(hints, back)
		add(len(m.query) > 0, hint{key: "ctrl+u", label: "clear"})
		return append(hints, hint{key: "ctrl+c", label: "quit", optional: true})
	case m.loading:
		return []hint{{key: "esc", label: "cancel request"}, {key: "0", label: "home"}, quit}
	case m.hasError():
		add(m.canRefresh(), hint{key: "r", label: "retry"})
		return append(hints, back, help, quit)
	}
	add(canMove, move)
	add(canOpen, open)
	add(!m.isHome(), back)
	hints = append(hints, find)
	add(m.canRefresh(), hint{key: "r", label: "refresh", optional: true})
	add(scrolls, scroll)
	return append(hints, help, quit)
}

func (m model) canOpenSelected(results []searchResult) bool {
	return len(results) > 0 && results[min(m.cursor, len(results)-1)].item.CanOpen()
}

func joinHints(hints []hint, narrow bool) string {
	gap := wideHintGap
	if narrow {
		gap = narrowHintGap
	}
	parts := make([]string, len(hints))
	for i, h := range hints {
		parts[i] = h.text(narrow)
	}
	return strings.Join(parts, gap)
}

func dropOptionalHint(hints []hint) ([]hint, bool) {
	for i, h := range hints {
		if h.optional {
			return append(append([]hint(nil), hints[:i]...), hints[i+1:]...), true
		}
	}
	return hints, false
}
