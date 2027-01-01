package ui

import (
	"fmt"
	"io"
	"strings"
	"sync"
)

const progressBarWidth = 30

type ProgressWriter struct {
	total   int64
	written int64
	mu      sync.Mutex
	label   string
}

func NewProgressWriter(total int64, label string) *ProgressWriter {
	return &ProgressWriter{total: total, label: label}
}

func (pw *ProgressWriter) WrapReader(r io.Reader) io.Reader {
	return &progressReader{r: r, pw: pw}
}

func (pw *ProgressWriter) Finish() {
	pw.mu.Lock()
	defer pw.mu.Unlock()
	bar := Success.Render(strings.Repeat("█", progressBarWidth))
	fmt.Fprintf(HumanOutput(), "\r  %s [%s] 100%%\n", pw.label, bar)
}

func (pw *ProgressWriter) render() {
	pw.mu.Lock()
	defer pw.mu.Unlock()

	var pct float64
	if pw.total > 0 {
		pct = float64(pw.written) / float64(pw.total)
	}
	filled := int(pct * float64(progressBarWidth))
	if filled > progressBarWidth {
		filled = progressBarWidth
	}
	empty := progressBarWidth - filled

	barFilled := Accent.Render(strings.Repeat("█", filled))
	barEmpty := Divider.Render(strings.Repeat("░", empty))
	pctStr := fmt.Sprintf("%3.0f%%", pct*100)

	fmt.Fprintf(HumanOutput(), "\r  %s [%s%s] %s", pw.label, barFilled, barEmpty, pctStr)
}

type progressReader struct {
	r  io.Reader
	pw *ProgressWriter
}

func (pr *progressReader) Read(p []byte) (int, error) {
	n, err := pr.r.Read(p)
	if n > 0 {
		pr.pw.mu.Lock()
		pr.pw.written += int64(n)
		pr.pw.mu.Unlock()
		pr.pw.render()
	}
	return n, err
}
