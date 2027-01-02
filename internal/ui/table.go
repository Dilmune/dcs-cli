package ui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	tableLeftMargin  = 2
	tableCellPadding = 3
	tableMinColWidth = 8
	tableEllipsis    = "…"
	leftMargin       = "  "

	keyValueLabelWidth = 12
	keyValueGap        = "  "
)

func PrintTable(headers []string, rows [][]string) {
	PrintTableFixed(headers, rows, nil)
}

func PrintTableFixed(headers []string, rows [][]string, fixed []bool) {
	PrintTableWithMinimum(headers, rows, fixed, tableMinColWidth)
}

func PrintTableWithMinimum(headers []string, rows [][]string, fixed []bool, minColWidth int) {
	if len(rows) == 0 {
		fmt.Println(Muted.Render(leftMargin + "No results found."))
		return
	}
	fmt.Print(renderTable(headers, rows, fixed, minColWidth, TerminalWidth()))
}

func renderTable(headers []string, rows [][]string, fixed []bool, minColWidth, termWidth int) string {
	widths := contentWidths(headers, rows)
	last := len(widths) - 1
	for i := range widths[:max(0, last)] {
		widths[i] += tableCellPadding
	}
	fitToTerminal(widths, fixed, minColWidth, termWidth)

	var b strings.Builder
	b.WriteString(leftMargin)
	for i, h := range headers {
		b.WriteString(Muted.Render(padColumn(strings.ToUpper(h), i, widths)))
	}
	b.WriteString("\n")

	b.WriteString(leftMargin)
	for _, w := range widths {
		b.WriteString(Divider.Render(strings.Repeat("─", w)))
	}
	b.WriteString("\n")

	for _, row := range rows {
		b.WriteString(leftMargin)
		for i, cell := range row {
			if i < len(widths) {
				cell = ansi.Truncate(cell, widths[i]-gutter(i, widths), tableEllipsis)
				b.WriteString(padColumn(cell, i, widths))
			}
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")
	return b.String()
}

func gutter(column int, widths []int) int {
	if column == len(widths)-1 {
		return 0
	}
	return tableCellPadding
}

func padColumn(cell string, column int, widths []int) string {
	if column == len(widths)-1 {
		return cell
	}
	return padCell(cell, widths[column])
}

func padCell(s string, width int) string {
	if gap := width - ansi.StringWidth(s); gap > 0 {
		return s + strings.Repeat(" ", gap)
	}
	return s
}

func contentWidths(headers []string, rows [][]string) []int {
	widths := make([]int, len(headers))
	for i, h := range headers {
		widths[i] = ansi.StringWidth(h)
	}
	for _, row := range rows {
		for i, cell := range row {
			if i < len(widths) {
				if n := ansi.StringWidth(cell); n > widths[i] {
					widths[i] = n
				}
			}
		}
	}
	return widths
}

func fitToTerminal(widths []int, fixed []bool, minColWidth, termWidth int) {
	total := tableLeftMargin
	for _, w := range widths {
		total += w
	}
	excess := total - termWidth
	for excess > 0 {
		maxIdx, maxW := -1, 0
		for i, w := range widths {
			if isFixed(fixed, i) {
				continue
			}
			if w > maxW {
				maxW = w
				maxIdx = i
			}
		}
		if maxIdx < 0 {
			break
		}
		floor := minColWidth + gutter(maxIdx, widths)
		if widths[maxIdx] <= floor {
			break
		}
		shrink := min(excess, widths[maxIdx]-floor)
		widths[maxIdx] -= shrink
		excess -= shrink
	}
}

func isFixed(fixed []bool, i int) bool {
	return i < len(fixed) && fixed[i]
}

func PrintKeyValue(label, value string) {
	if line := formatKeyValue(label, value); line != "" {
		fmt.Fprintln(HumanOutput(), line)
	}
}

func PrintKeyValues(pairs [][2]string) {
	for _, p := range pairs {
		PrintKeyValue(p[0], p[1])
	}
}

func formatKeyValue(label, value string) string {
	if line := FormatKeyValue(label, value, Muted); line != "" {
		return leftMargin + line
	}
	return ""
}

func FormatKeyValue(label, value string, labelStyle lipgloss.Style) string {
	if value == "" {
		return ""
	}
	pad := keyValueLabelWidth - ansi.StringWidth(label)
	if pad < 0 {
		pad = 0
	}
	return labelStyle.Render(strings.Repeat(" ", pad)+label) + keyValueGap + value
}

func PrintSection(title string) {
	out := HumanOutput()
	fmt.Fprintln(out)
	fmt.Fprintf(out, "%s%s\n", leftMargin, Title.Render(title))
	fmt.Fprintln(out)
}
