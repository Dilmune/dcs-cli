package ui

import (
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const (
	eventGap             = "  "
	eventMessageMinWidth = 24
	eventLabelMaxWidth   = 18
	eventWordSeparator   = "_"
)

type Event struct{ Type, Time, Message string }

type eventOutcome struct {
	word  string
	glyph string
	tone  Tone
}

func eventOutcomes() []eventOutcome {
	return []eventOutcome{
		{"error", GlyphFailed, ToneDanger},
		{"failed", GlyphFailed, ToneDanger},
		{"unhealthy", GlyphFailed, ToneDanger},
		{"success", GlyphHealthy, ToneSuccess},
		{"completed", GlyphHealthy, ToneSuccess},
		{"recovered", GlyphHealthy, ToneSuccess},
		{"started", GlyphInProgress, ToneMuted},
		{"progress", GlyphInProgress, ToneWarning},
		{"deploy", GlyphInProgress, ToneWarning},
		{"stale", GlyphInProgress, ToneWarning},
	}
}

func describeEvent(eventType string) eventOutcome {
	for _, outcome := range eventOutcomes() {
		if eventType == outcome.word || strings.HasSuffix(eventType, eventWordSeparator+outcome.word) {
			return outcome
		}
	}
	word := singleLine(strings.ReplaceAll(eventType, eventWordSeparator, " "))
	return eventOutcome{word, GlyphGone, ToneMuted}
}

func (o eventOutcome) label() string {
	return strings.TrimSpace(o.glyph + " " + o.word)
}

func PrintEvents(events []Event) {
	width := 0
	if IsTerminal() {
		width = TerminalWidth()
	}
	writeEvents(HumanOutput(), events, width, 0)
}

func PrintLiveEvent(event Event) {
	width := 0
	if IsTerminal() {
		width = TerminalWidth()
	}
	writeEvents(HumanOutput(), []Event{event}, width, eventLabelMaxWidth)
}

func singleLine(text string) string {
	return EscapeUnprintable(strings.Join(strings.Fields(text), " "))
}

func writeEvents(out io.Writer, events []Event, width, labelWidth int) {
	timeWidth := 0
	for _, event := range events {
		labelWidth = max(labelWidth, ansi.StringWidth(eventLabel(event, width)))
		timeWidth = max(timeWidth, ansi.StringWidth(singleLine(event.Time)))
	}
	for _, event := range events {
		tone := describeEvent(event.Type).tone
		lead := leftMargin + padCell(singleLine(event.Time), timeWidth) + eventGap +
			padCell(toneStyle(tone).Render(eventLabel(event, width)), labelWidth) + eventGap
		lines := eventMessageLines(event.Message, width-ansi.StringWidth(lead))
		indent := strings.Repeat(" ", ansi.StringWidth(lead))
		fmt.Fprintln(out, strings.TrimRight(lead+strings.Join(lines, "\n"+indent), " "))
	}
}

func eventLabel(event Event, width int) string {
	label := describeEvent(event.Type).label()
	if width == 0 {
		return label
	}
	return ansi.Truncate(label, eventLabelMaxWidth, tableEllipsis)
}

func eventMessageLines(message string, width int) []string {
	message = singleLine(message)
	if width < eventMessageMinWidth {
		return []string{message}
	}
	return strings.Split(ansi.Wrap(message, width, ""), "\n")
}
