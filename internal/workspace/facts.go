package workspace

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/dilmune/dcs-cli/internal/ui"
)

const (
	listMarker        = "  "
	columnGap         = "  "
	minimumTitleWidth = 12
)

type factColumns struct{ title, status int }

func (c factColumns) shown() bool { return c.status > 0 }

func measureFacts(results []searchResult, width int) factColumns {
	var columns factColumns
	description := 0
	for _, result := range results {
		columns.title = max(columns.title, lipgloss.Width(result.item.Title))
		if result.item.Status != "" {
			glyph, _ := ui.StatusGlyph(result.item.Status)
			columns.status = max(columns.status, lipgloss.Width(glyph+" "+result.item.Status))
		}
		description = max(description, lipgloss.Width(result.item.Description))
	}
	room := width - len(listMarker) - 2*len(columnGap) - columns.status - description
	columns.title = min(columns.title, max(minimumTitleWidth, room))
	return columns
}

func (s styles) facts(item Item, columns factColumns) string {
	status := strings.Repeat(" ", columns.status)
	if item.Status != "" {
		status = pad(s.status(item.Status), columns.status)
	}
	return columnGap + strings.TrimRight(status+columnGap+s.muted.Render(item.Description), " ")
}
