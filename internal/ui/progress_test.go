package ui

import (
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeClock struct{ at time.Time }

func (c *fakeClock) now() time.Time { return c.at }

func (c *fakeClock) pass(d time.Duration) { c.at = c.at.Add(d) }

func TestProgressWriter_WrapReader(t *testing.T) {
	data := []byte("hello world, this is test data for progress tracking")
	pw := NewProgressWriter(int64(len(data)), "Test")
	result, err := io.ReadAll(pw.WrapReader(bytes.NewReader(data)))
	require.NoError(t, err)
	assert.Equal(t, data, result)
	assert.Equal(t, int64(len(data)), pw.written)
}

func TestProgressWriter_ZeroTotal(t *testing.T) {
	pw := NewProgressWriter(0, "Empty")
	result, err := io.ReadAll(pw.WrapReader(bytes.NewReader(nil)))
	require.NoError(t, err)
	assert.Empty(t, result)
}

func TestProgressWriter_WritesNothingWithoutATerminal(t *testing.T) {
	var out bytes.Buffer
	clock := &fakeClock{}
	pw := newProgressWriter(&out, 100, "Uploading", false, clock.now)
	clock.pass(time.Minute)
	pw.advance(50)
	pw.Finish()
	assert.Empty(t, out.String())
}

func TestProgressWriter_FastTransferNeverFlashes(t *testing.T) {
	withStyles(t, ModeDark, true)
	var out bytes.Buffer
	clock := &fakeClock{}
	pw := newProgressWriter(&out, 100, "Uploading", true, clock.now)
	clock.pass(149 * time.Millisecond)
	pw.advance(100)
	pw.Finish()
	assert.Empty(t, out.String())
}

func TestProgressWriter_RedrawsOnlyWhenThePercentMovesAndAFrameHasPassed(t *testing.T) {
	withStyles(t, ModeDark, true)
	var out bytes.Buffer
	clock := &fakeClock{}
	pw := newProgressWriter(&out, 1000, "Uploading", true, clock.now)
	clock.pass(loadingDelay)
	pw.advance(100)
	pw.advance(100)
	assert.Equal(t, 1, strings.Count(out.String(), "\r"), "the same frame is not drawn twice")
	clock.pass(spinnerFrameInterval)
	pw.advance(1)
	clock.pass(spinnerFrameInterval)
	pw.advance(1)
	assert.Equal(t, 2, strings.Count(out.String(), "\r"), "an unchanged percent is not drawn again")
	assert.Contains(t, out.String(), " 20%")
}

func TestProgressWriter_OnlyFinishDrawsTheFinishedBar(t *testing.T) {
	withStyles(t, ModeDark, false)
	var out bytes.Buffer
	clock := &fakeClock{}
	pw := newProgressWriter(&out, 100, "Uploading", true, clock.now)
	clock.pass(loadingDelay)
	pw.advance(100)
	finished := Success.Render(strings.Repeat("█", progressBarWidth))
	assert.NotContains(t, out.String(), finished)
	pw.Finish()
	assert.Contains(t, out.String(), finished)
	length := out.Len()
	pw.Stop()
	pw.advance(1)
	assert.Equal(t, length, out.Len(), "nothing is drawn after the end")
}

func TestProgressWriter_StopEndsTheLineWithoutSuccess(t *testing.T) {
	withStyles(t, ModeDark, true)
	var out bytes.Buffer
	clock := &fakeClock{}
	pw := newProgressWriter(&out, 100, "Uploading", true, clock.now)
	clock.pass(loadingDelay)
	pw.advance(40)
	pw.Stop()
	assert.True(t, strings.HasSuffix(out.String(), " 40%\n"), "%q", out.String())
}

func TestProgressWriter_NeverShowsAFullBarBeforeFinish(t *testing.T) {
	withStyles(t, ModeDark, true)
	var out bytes.Buffer
	clock := &fakeClock{}
	pw := newProgressWriter(&out, 100, "Uploading", true, clock.now)
	clock.pass(loadingDelay)
	pw.advance(100)
	assert.Contains(t, out.String(), " 99%")
	pw.Stop()
	assert.NotContains(t, out.String(), "100%")
}
