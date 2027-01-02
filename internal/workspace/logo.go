package workspace

import (
	"bytes"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/dilmune/dcs-cli/internal/ui"
)

const (
	welcomeColumnGap         = 4
	minimumWelcomeMenuWidth  = 38
	compactWelcomeColumnGap  = 2
	minimumCompactMenuWidth  = 20
	welcomeHeaderHeight      = 3
	welcomeBottomGap         = 1
	minimumWelcomeLogoWidth  = 16
	minimumWelcomeLogoHeight = 9
	maximumWelcomeLogoWidth  = 20
)

const (
	logoCreamANSI256 = "230"
	logoCreamANSI    = "15"
	logoShadeANSI256 = "223"
	logoShadeANSI    = "7"
	logoRedANSI256   = "166"
	logoRedANSI      = "1"
	logoTileANSI256  = "202"
	logoTileANSI     = "9"
	logoInkANSI256   = "236"
	logoInkANSI      = "0"
)

const (
	blankPixel   = ' '
	facePixel    = 'c'
	sidePixel    = 's'
	accentPixel  = 'a'
	tilePixel    = 't'
	outlinePixel = 'o'
	pixelsPerRow = 2
	pixelsPerCol = 2
)

type logoInks struct{ face, side, accent, tile, outline lipgloss.Style }

func newLogoInks(p ui.Painter) logoInks {
	ink := func(ansi, ansi256, truecolor string) lipgloss.Style {
		return p.Fixed(lipgloss.Color(ansi), lipgloss.Color(ansi256), lipgloss.Color(truecolor))
	}
	return logoInks{
		face:    ink(logoCreamANSI, logoCreamANSI256, "#fef0d3"),
		side:    ink(logoShadeANSI, logoShadeANSI256, "#dac7b2"),
		accent:  ink(logoRedANSI, logoRedANSI256, "#cb4a2a"),
		tile:    ink(logoTileANSI, logoTileANSI256, "#f2643a"),
		outline: ink(logoInkANSI, logoInkANSI256, "#382e26"),
	}
}

func (i logoInks) of(pixel byte) lipgloss.Style {
	switch pixel {
	case sidePixel:
		return i.side
	case accentPixel:
		return i.accent
	case tilePixel:
		return i.tile
	case outlinePixel:
		return i.outline
	default:
		return i.face
	}
}

func logoPixels(width int) []string {
	switch width {
	case 16:
		return []string{
			"              oooo              ",
			"          ooooccccoooo          ",
			"      ooooccccttttccccoooo      ",
			"  ooooccccccttttttttccccccoooo  ",
			"ooccccccccttttttttttttccccccccoo",
			"oossccccccccttttttttccccccccssoo",
			"oossssscccccccttttcccccccsssssoo",
			"oosssssssssccccccccccsssssssssoo",
			"oooooossssssssccccssssssssoooooo",
			"oosssooooossssssssssssooooccccoo",
			"oosssooaaaoooossssooooaaooccccoo",
			"ooaassooaaaaaaooooaaaaaaooccaaoo",
			"ooaaaaooaaaaaaaaaaaaaaaaooaaaaoo",
			"ooaaaaoossaaaaaaaaaaaaaaooaaaaoo",
			"  oooooossssssaaccccooaaoooooo  ",
			"      oooossssssccccoooooo      ",
			"          oooossccoooo          ",
			"              oooo              ",
		}
	case 20:
		return []string{
			"                  oooo                  ",
			"              ooooccccoooo              ",
			"          ooooccccccccccccoooo          ",
			"      ooooccccccccttttccccccccoooo      ",
			"  oooocccccccccttttttttttcccccccccoooo  ",
			"ooccccccccccttttttttttttttttccccccccccoo",
			"oosscccccccccccttttttttttcccccccccccssoo",
			"oossssscccccccccccttttcccccccccccsssssoo",
			"oosssssssssccccccccccccccccccsssssssssoo",
			"oossssssssssssccccccccccccssssssssssssoo",
			"oooooossssssssssssccccssssssssssssoooooo",
			"oossssoooossssssssssssssssssssooooccccoo",
			"oossssooaaoooossssssssssssooooooccccccoo",
			"oosssssooaaaaaoooossssooooaaaaooccccccoo",
			"ooaaaassooaaaaaaaaooooaaaaaaaaooccaaaaoo",
			"ooaaaaaaooaaaaaaaaaaaaaaaaaaaaooaaaaaaoo",
			"ooaaaaaaoossssaaaaaaaaaaooaaaaooaaaaaaoo",
			"  ooooaaoossssssssaaaaccooaaaaooaaoooo  ",
			"      oooossssssssssccccooaaaaoooo      ",
			"          oooossssssccccoooooo          ",
			"              oooossccoooo              ",
			"                  oooo                  ",
		}
	}
	return nil
}

type logoCell [pixelsPerRow * pixelsPerCol]byte

func logoCells(width int) [][]logoCell {
	pixels := logoPixels(width)
	rows := make([][]logoCell, len(pixels)/pixelsPerRow)
	for y := range rows {
		upper, lower := pixels[y*pixelsPerRow], pixels[y*pixelsPerRow+1]
		rows[y] = make([]logoCell, width)
		for x := range width {
			left, right := x*pixelsPerCol, x*pixelsPerCol+1
			rows[y][x] = logoCell{upper[left], upper[right], lower[left], lower[right]}
		}
	}
	return rows
}

var quadrants = [...]string{" ", "▘", "▝", "▀", "▖", "▌", "▞", "▛", "▗", "▚", "▐", "▜", "▄", "▙", "▟", "█"}

func (c logoCell) ground() byte {
	if bytes.IndexByte(c[:], blankPixel) >= 0 {
		return blankPixel
	}
	return c[0]
}

func (c logoCell) shape() (glyph string, ink byte) {
	bits := 0
	ink = c.ground()
	for i, pixel := range c {
		if pixel != c.ground() {
			bits |= 1 << i
			ink = pixel
		}
	}
	return quadrants[bits], ink
}

func (i logoInks) render(c logoCell) string {
	glyph, ink := c.shape()
	style := lipgloss.NewStyle()
	if ink != blankPixel {
		style = i.of(ink)
	}
	if c.ground() != blankPixel {
		style = style.Background(i.of(c.ground()).GetForeground())
	}
	return style.Render(glyph)
}

func (c logoCell) ascii() byte {
	drawn := func(pixel byte) bool { return pixel != blankPixel && pixel != outlinePixel }
	upper, lower := drawn(c[0]) || drawn(c[1]), drawn(c[2]) || drawn(c[3])
	switch {
	case !upper && !lower:
		return ' '
	case !upper:
		return '_'
	case !lower:
		return '\''
	}
	for _, pixel := range c {
		if pixel == accentPixel || pixel == tilePixel {
			return '@'
		}
	}
	for _, pixel := range c {
		if pixel == facePixel {
			return '#'
		}
	}
	return ':'
}

func asciiLogoRows(width int) []string {
	cells := logoCells(width)
	lines := make([]string, len(cells))
	for y, row := range cells {
		line := make([]byte, len(row))
		for x, cell := range row {
			line[x] = cell.ascii()
		}
		lines[y] = string(line)
	}
	return lines
}

func (m model) renderLogo(width int) []string {
	if m.styles.asciiLogo {
		return asciiLogoRows(width)
	}
	cells := logoCells(width)
	lines := make([]string, len(cells))
	for y, row := range cells {
		var line strings.Builder
		for _, cell := range row {
			line.WriteString(m.styles.logo.render(cell))
		}
		lines[y] = line.String()
	}
	return lines
}

func logoSizes() []logoSize { return []logoSize{{20, 11}, {16, 9}} }

func (m model) isWelcomeOverview() bool {
	return m.welcome && m.isHome() && !m.searching && !m.help && !m.loading && !m.hasError()
}

func (l welcomeLayout) hasLogo() bool { return l.logo.width > 0 }

func (m model) responsiveWelcome(width, height int) welcomeLayout {
	if !m.isWelcomeOverview() {
		return welcomeLayout{}
	}
	maxWidth := min(maximumWelcomeLogoWidth, max(minimumWelcomeLogoWidth, width/5))
	maxHeight := max(minimumWelcomeLogoHeight, (height-welcomeBottomGap)/2)
	for _, art := range logoSizes() {
		if art.width > maxWidth || art.height > maxHeight {
			continue
		}
		if art.width+welcomeColumnGap+minimumWelcomeMenuWidth <= width && art.height <= height-welcomeBottomGap {
			return welcomeLayout{logo: art, gap: welcomeColumnGap}
		}
		if art.width+compactWelcomeColumnGap+minimumCompactMenuWidth <= width && art.height <= height-welcomeHeaderHeight-welcomeBottomGap {
			return welcomeLayout{logo: art, gap: compactWelcomeColumnGap, headerAbove: true}
		}
	}
	return welcomeLayout{}
}

func (m model) welcomeView(width, capacity int, layout welcomeLayout) []string {
	logo := m.renderLogo(layout.logo.width)
	menuWidth := width - layout.logo.width - layout.gap
	var copy []string
	if !layout.headerAbove {
		copy = m.headerView(menuWidth)[1:]
	}
	copy = append(copy, m.homeView(menuWidth, capacity-len(copy), !layout.headerAbove)...)
	lines := make([]string, max(len(logo), len(copy)))
	for i := range lines {
		left, right := "", ""
		if i < len(logo) {
			left = logo[i]
		}
		if i < len(copy) {
			right = copy[i]
		}
		lines[i] = pad(left, layout.logo.width) + strings.Repeat(" ", layout.gap) + right
	}
	return lines
}
