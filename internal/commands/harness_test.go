package commands

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"

	"github.com/dilmune/dcs-cli/internal/config"
	"github.com/dilmune/dcs-cli/internal/ui"
)

type requestLog struct {
	mu   sync.Mutex
	seen []string
}

func (l *requestLog) add(line string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seen = append(l.seen, line)
}

func (l *requestLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.seen...)
}

func serveCLI(t *testing.T, handler http.Handler) (*requestLog, string) {
	t.Helper()
	log := &requestLog{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.add(r.Method + " " + r.URL.Path)
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	isolateCLI(t)
	require.NoError(t, (&config.Config{APIURL: server.URL, APIKey: "test-key-123", DefaultServerID: "srv-default"}).Save())
	return log, server.URL
}

func isolateCLI(t *testing.T) {
	t.Helper()
	t.Setenv("DCS_CONFIG_DIR", t.TempDir())
	t.Chdir(t.TempDir())
	origClient, origCfg := apiClient, cfg
	t.Cleanup(func() {
		apiClient, cfg = origClient, origCfg
		jsonOutput, outputFormat, quietMode, debugMode = false, "", false, false
		ui.SetOutputFormat("")
	})
}

func runCLI(t *testing.T, root *cobra.Command, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	ui.SetOutputFormat("")
	stdout = captureStdout(t, func() {
		stderr = captureStderr(t, func() { err = Execute(root, args) })
	})
	return stdout, stderr, err
}

func runnableCommands(root *cobra.Command) []*cobra.Command {
	var found []*cobra.Command
	for _, child := range root.Commands() {
		if child.Runnable() {
			found = append(found, child)
		}
		found = append(found, runnableCommands(child)...)
	}
	return found
}

func commandWords(cmd *cobra.Command) []string {
	return strings.Fields(cmd.CommandPath())[1:]
}
