package commands

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dilmune/dcs-cli/internal/client"
	"github.com/dilmune/dcs-cli/internal/config"
)

func installAPI(t *testing.T, status int, reply map[string]any) *map[string]any {
	t.Helper()
	sent := &map[string]any{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/servers":
			_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "data": sampleServers()})
		case "POST /api/v1/servers/srv-1/install-software":
			require.NoError(t, json.NewDecoder(r.Body).Decode(sent))
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(reply)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	origClient, origCfg := apiClient, cfg
	cfg = &config.Config{APIURL: server.URL, APIKey: "test-key-123", User: &config.UserInfo{ID: "user-1"}}
	apiClient = client.New(server.URL, "test-key-123")
	t.Cleanup(func() {
		server.Close()
		apiClient, cfg = origClient, origCfg
	})
	return sent
}

func TestSoftwareInstall_WithPrerequisitesFlag(t *testing.T) {
	tests := []struct {
		name   string
		args   []string
		want   map[string]any
		output string
	}{
		{"flag unset sends no field", []string{"ollama", "--server", "prod-web"}, map[string]any{"software": "ollama"}, "Installation of ollama enqueued"},
		{"flag set sends it", []string{"ollama", "--server", "prod-web", "--with-prerequisites"}, map[string]any{"software": "ollama", "with_prerequisites": true}, "in this order, each after the one before it succeeds: docker, ollama"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			queued := []string{"ollama"}
			if len(tt.want) > 1 {
				queued = []string{"docker", "ollama"}
			}
			sent := installAPI(t, http.StatusAccepted, map[string]any{"success": true, "data": map[string]any{"queued": queued}})
			cmd := newSoftwareInstallCmd()
			cmd.SetArgs(tt.args)

			output := captureStdout(t, func() {
				_ = captureStderr(t, func() { require.NoError(t, cmd.Execute()) })
			})

			assert.Equal(t, tt.want, *sent)
			assert.Contains(t, output, tt.output)
		})
	}
}

func TestSoftwareInstall_RefusalSuggestsTheFlag(t *testing.T) {
	refusal := func(message string, plan []string) map[string]any {
		return map[string]any{"success": false, "error": map[string]any{
			"code": apiCodePrerequisiteMissing, "message": message,
			"details": map[string]any{"software": "ollama", "missing": []string{"docker"}, "plan": plan},
		}}
	}
	tests := []struct {
		name    string
		reply   map[string]any
		suggest bool
	}{
		{"docker can be queued first", refusal("Ollama needs Docker. Install Docker first.", []string{"docker", "ollama"}), true},
		{"node needs a version", refusal("PM2 needs Node.js. Install Node.js first.", []string{}), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			installAPI(t, http.StatusUnprocessableEntity, tt.reply)
			cmd := newSoftwareInstallCmd()
			cmd.SetArgs([]string{"ollama", "--server", "prod-web"})
			cmd.SilenceUsage, cmd.SilenceErrors = true, true

			var err error
			_ = captureStderr(t, func() { err = cmd.Execute() })

			require.Error(t, err)
			if tt.suggest {
				assert.Contains(t, err.Error(), "Ollama needs Docker. Install Docker first.")
				assert.Contains(t, err.Error(), "Run it again with --with-prerequisites to install docker, then ollama in that order.")
			} else {
				assert.Contains(t, err.Error(), "PM2 needs Node.js. Install Node.js first.")
				assert.NotContains(t, err.Error(), "--with-prerequisites")
			}
		})
	}
}
