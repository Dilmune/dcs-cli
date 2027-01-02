package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/term"
)

const (
	progressBarWidth  = 30
	unfinishedPercent = 99
)

type ProgressWriter struct {
	mu           sync.Mutex
	out          io.Writer
	now          func() time.Time
	label        string
	total        int64
	written      int64
	started      time.Time
	lastDraw     time.Time
	drawnPercent int
	visible      bool
	drawn        bool
	closed       bool
}

func NewProgressWriter(total int64, label string) *ProgressWriter {
	return newProgressWriter(HumanOutput(), total, label, canDrawProgress(), time.Now)
}

func newProgressWriter(out io.Writer, total int64, label string, visible bool, now func() time.Time) *ProgressWriter {
	return &ProgressWriter{out: out, now: now, label: label, total: total, started: now(), visible: visible}
}

func canDrawProgress() bool {
	file, isFile := HumanOutput().(*os.File)
	return !quiet && isFile && term.IsTerminal(int(file.Fd()))
}

func (pw *ProgressWriter) WrapReader(r io.Reader) io.Reader {
	return &progressReader{r: r, pw: pw}
}

func (pw *ProgressWriter) Finish() {
	pw.mu.Lock()
	defer pw.mu.Unlock()
	if pw.drawn && !pw.closed {
		bar := Success.Render(strings.Repeat("█", progressBarWidth))
		fmt.Fprintf(pw.out, "\r  %s [%s] 100%%\n", pw.label, bar)
	}
	pw.closed = true
}

func (pw *ProgressWriter) Stop() {
	pw.mu.Lock()
	defer pw.mu.Unlock()
	if pw.drawn && !pw.closed {
		fmt.Fprintln(pw.out)
	}
	pw.closed = true
}

func (pw *ProgressWriter) advance(n int) {
	pw.mu.Lock()
	defer pw.mu.Unlock()
	pw.written += int64(n)
	percent := pw.percent()
	if !pw.shouldDraw(percent) {
		return
	}
	if !pw.drawn {
		fmt.Fprintln(pw.out)
	}
	pw.drawn, pw.drawnPercent, pw.lastDraw = true, percent, pw.now()

	filled := percent * progressBarWidth / 100
	barFilled := Accent.Render(strings.Repeat("█", filled))
	barEmpty := Divider.Render(strings.Repeat("░", progressBarWidth-filled))
	fmt.Fprintf(pw.out, "\r  %s [%s%s] %3d%%", pw.label, barFilled, barEmpty, percent)
}

func (pw *ProgressWriter) percent() int {
	if pw.total <= 0 {
		return 0
	}
	return int(min(unfinishedPercent, pw.written*100/pw.total))
}

func (pw *ProgressWriter) shouldDraw(percent int) bool {
	if !pw.visible || pw.closed {
		return false
	}
	if !pw.drawn {
		return pw.now().Sub(pw.started) >= loadingDelay
	}
	if percent == pw.drawnPercent {
		return false
	}
	return percent == unfinishedPercent || pw.now().Sub(pw.lastDraw) >= spinnerFrameInterval
}

type progressReader struct {
	r  io.Reader
	pw *ProgressWriter
}

func (pr *progressReader) Read(p []byte) (int, error) {
	n, err := pr.r.Read(p)
	if n > 0 {
		pr.pw.advance(n)
	}
	return n, err
}
