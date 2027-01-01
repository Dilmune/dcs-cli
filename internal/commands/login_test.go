package commands

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dilmune/dcs-cli/internal/config"
)

const (
	rejectedText = "That API key was rejected. Nothing was saved.\n\n  Copy the key again, or create a new one in the portal under\n  Settings, API Keys. Then run 'dcs login'."
	serverText   = "Dilmune had a server error and could not check the key. Nothing was saved.\n\n  Wait a moment and run 'dcs login' again. Status: status.dilmune.com"
	replyText    = "Could not read the reply while checking the key. Nothing was saved.\n\n  Check any proxy or Wi-Fi sign-in page and update dcs, then run 'dcs login'."
)

func connectText(url string) string {
	return "Could not connect to " + url + ". Nothing was saved.\n\n  Check your internet connection, then run 'dcs login' again."
}

func answering(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

func TestLoginSaysWhatFailed(t *testing.T) {
	slow := func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(time.Second):
		}
	}
	for _, tt := range []struct {
		name    string
		handler http.HandlerFunc
		closed  bool
		timeout string
		want    func(url string) string
	}{
		{"rejected key", answering(401, `{"error":{"message":"bad key"}}`), false, "", func(string) string { return rejectedText }},
		{"no connection", answering(200, ""), true, "", connectText},
		{"timeout", slow, false, "50ms", connectText},
		{"server error with a body", answering(500, `{"error":{"message":"boom"}}`), false, "", func(string) string { return serverText }},
		{"server error without a body", answering(502, "<html>"), false, "", func(string) string { return serverText }},
		{"not JSON", answering(200, "<html>sign in to the Wi-Fi</html>"), false, "", func(string) string { return replyText }},
		{"not found page", answering(404, "<html>"), false, "", func(string) string { return replyText }},
		{"no identity", answering(200, `{"success":true,"data":{"user":{}}}`), false, "", func(string) string { return replyText }},
		{"cut off", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100")
			_, _ = io.WriteString(w, "{")
		}, false, "", func(string) string { return replyText }},
		{"forbidden", answering(403, ""), false, "", func(string) string {
			return "Permission denied.\n\n  Your API key may not have access to this resource."
		}},
		{"rate limited", answering(429, ""), false, "", func(string) string {
			return "Too many requests.\n\n  Slow down and try again in a moment."
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			isolateCLI(t)
			server := httptest.NewServer(tt.handler)
			t.Cleanup(server.Close)
			if tt.closed {
				server.Close()
			}
			require.NoError(t, (&config.Config{APIURL: server.URL, APIKey: "kept-key"}).Save())
			before, err := os.ReadFile(config.FilePath())
			require.NoError(t, err)
			t.Setenv("DCS_TIMEOUT", tt.timeout)
			cfg = config.Load()

			var stdout, stderr string
			stdout = captureStdout(t, func() {
				stderr = captureStderr(t, func() { err = logIn(context.Background(), "typed-key") })
			})

			require.Error(t, err)
			assert.Equal(t, tt.want(server.URL), printed(err))
			assert.Empty(t, stdout)
			assert.NotContains(t, stderr, "✗", "main prints the error, so the command must not")
			after, err := os.ReadFile(config.FilePath())
			require.NoError(t, err)
			assert.Equal(t, string(before), string(after))
		})
	}
}

func TestLoginSavesAWorkingKey(t *testing.T) {
	isolateCLI(t)
	server := httptest.NewServer(answering(200, `{"success":true,"data":{"user":{"id":"u1","email":"new@example.com","name":"New Person"}}}`))
	t.Cleanup(server.Close)
	require.NoError(t, (&config.Config{APIURL: server.URL}).Save())
	t.Setenv("DCS_API_URL", server.URL+"/")
	cfg = config.Load()

	output := captureStdout(t, func() {
		captureStderr(t, func() { require.NoError(t, logIn(context.Background(), "typed-key")) })
	})

	assert.Contains(t, output, "Authenticated as")
	assert.Equal(t, "typed-key", savedFile(t)["api_key"])
	assert.Equal(t, server.URL, savedFile(t)["api_url"])
}
