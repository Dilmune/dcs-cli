package workspace

import (
	"io"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/dilmune/dcs-cli/internal/ui"
)

type styles struct {
	title, muted, accent, rule, success, warning, danger lipgloss.Style
	logoFace, logoSide, logoAccent                       lipgloss.Style
	selected                                             lipgloss.Style
	asciiLogo                                            bool
}

func newStyles(out io.Writer, mode ui.Mode, plain bool) styles {
	return workspaceStyles(ui.NewPainter(ui.TerminalProfile(out, plain)), mode)
}

func workspaceStyles(p ui.Painter, mode ui.Mode) styles {
	t := ui.Palette(mode)
	face, side, terracotta := logoInks(p)
	return styles{title: p.Bold(), muted: p.Token(t.Muted), accent: p.Token(t.Accent), rule: p.Token(t.Divider),
		success: p.Token(t.Success), warning: p.Token(t.Warning), danger: p.Token(t.Danger),
		logoFace: face, logoSide: side, logoAccent: terracotta,
		selected: p.Emphasize(p.Token(t.Accent)), asciiLogo: p.Bare()}
}

func (s styles) status(word string) string {
	if word == "" {
		return ""
	}
	glyph, tone := ui.StatusGlyph(word)
	return s.tone(tone).Render(glyph + " " + word)
}

func (s styles) tone(tone ui.Tone) lipgloss.Style {
	switch tone {
	case ui.ToneSuccess:
		return s.success
	case ui.ToneWarning:
		return s.warning
	case ui.ToneDanger:
		return s.danger
	default:
		return s.muted
	}
}

const keyValueIndent = 12 + 2

func (s styles) keyValueLines(f Field, width int) []string {
	if f.Value == "" {
		return nil
	}
	value := f.Value
	if f.IsStatus() {
		value = s.status(value)
	}
	lines := wrap(value, width-keyValueIndent)
	lines[0] = ui.FormatKeyValue(f.Label, lines[0], s.muted)
	indent := strings.Repeat(" ", keyValueIndent)
	for i := 1; i < len(lines); i++ {
		lines[i] = indent + lines[i]
	}
	return lines
}

func (s styles) subtitle(item Item) string {
	if item.Status == "" {
		return s.muted.Render(item.Description)
	}
	if item.Description == "" {
		return s.status(item.Status)
	}
	return s.status(item.Status) + s.muted.Render(" · "+item.Description)
}
