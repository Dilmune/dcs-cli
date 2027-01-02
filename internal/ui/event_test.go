package ui

import (
	"bytes"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEventLabelsCarryAMarkAndAWord(t *testing.T) {
	tests := map[string]string{
		"error":                      "✕ error",
		"software_install_failed":    "✕ failed",
		"server_unhealthy":           "✕ unhealthy",
		"success":                    "● success",
		"software_install_completed": "● completed",
		"server_recovered":           "● recovered",
		"provisioning_started":       "◐ started",
		"progress":                   "◐ progress",
		"deploy":                     "◐ deploy",
		"heartbeat_stale":            "◐ stale",
		"status_changed":             "· status changed",
		"bootstrap_firewall":         "· bootstrap firewall",
		"":                           "·",
	}
	for eventType, want := range tests {
		t.Run(eventType, func(t *testing.T) {
			assert.Equal(t, want, describeEvent(eventType).label())
		})
	}
}

func TestWriteEventsAlignsAndHangsLongMessages(t *testing.T) {
	withStyles(t, ModeDark, true)
	var out bytes.Buffer
	writeEvents(&out, []Event{
		{"server_recovered", "2026-11-12 07:40Z", "Server recovered"},
		{"software_install_failed", "2026-11-12 07:39Z", "SSH failed: npm error code MODULE_NOT_FOUND\nnpm error Cannot find module"},
	}, 80, 0)
	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	require.Len(t, lines, 3, out.String())
	assert.Equal(t, "  2026-11-12 07:40Z  ● recovered  Server recovered", lines[0])
	assert.True(t, strings.HasPrefix(lines[1], "  2026-11-12 07:39Z  ✕ failed     SSH failed"), lines[1])
	assert.True(t, strings.HasPrefix(lines[2], strings.Repeat(" ", 34)), "%q", lines[2])
	for _, line := range lines {
		assert.LessOrEqual(t, ansi.StringWidth(line), 80)
	}
}

func TestWriteEventsKeepsOneLinePerEventInAPipe(t *testing.T) {
	withStyles(t, ModeDark, true)
	var out bytes.Buffer
	writeEvents(&out, []Event{{"error", "now", strings.Repeat("word ", 60) + "\nend\x1b[31m"}}, 0, 0)
	assert.Equal(t, 1, strings.Count(out.String(), "\n"))
	assert.NotContains(t, out.String(), "\x1b")
}

func TestEventTextCannotBreakTheLine(t *testing.T) {
	withStyles(t, ModeDark, true)
	var out bytes.Buffer
	writeEvents(&out, []Event{{"odd\x1b[2Jtype", "now\x1b[2J", "code X\r\nnpm"}}, 0, 0)
	assert.NotContains(t, out.String(), "\x1b")
	assert.Contains(t, out.String(), "code X npm")
}

func TestLongEventNamesLeaveRoomForTheMessage(t *testing.T) {
	withStyles(t, ModeDark, true)
	var terminal, pipe bytes.Buffer
	events := []Event{{"bootstrap_system_setup", "2026-11-12 07:40Z", "Setting up"}}
	writeEvents(&terminal, events, 80, 0)
	writeEvents(&pipe, events, 0, 0)
	assert.Equal(t, "  2026-11-12 07:40Z  · bootstrap syste…  Setting up\n", terminal.String())
	assert.Contains(t, pipe.String(), "bootstrap system setup")
}
