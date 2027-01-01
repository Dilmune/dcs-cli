package commands

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"

	"github.com/dilmune/dcs-cli/internal/client"
)

func everythingAPI() http.Handler {
	const server, site = "srv-default", "site-1"
	named := func(id, name string) []map[string]any { return []map[string]any{{"id": id, "name": name}} }
	machine := map[string]any{"id": server, "name": "web-1", "status": "active", "ipv4": "192.0.2.1"}
	deployment := map[string]any{"id": "dep-00000001", "status": "deployed"}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := "http://" + r.Host
		var data any = map[string]any{"id": "new-1", "name": "made", "status": "pending"}
		switch r.Method + " " + r.URL.Path {
		case "GET " + client.PathServers:
			data = []any{machine}
		case "GET " + client.PathServer(server), "GET " + client.PathServer("new-1"), "POST " + client.PathServers:
			data = machine
		case "GET " + client.PathSites(server):
			data = []any{map[string]any{"id": site, "domain": "example.com"}}
		case "GET " + client.PathSiteDeployments(server, site):
			data = []any{deployment}
		case "GET " + client.PathDeployment(server, site, "new-1"):
			data = deployment
		case "GET " + client.PathSiteEnv(server, site):
			data = map[string]any{"vars": map[string]string{"KEY": "value"}}
		case "GET " + client.PathDatabases(server):
			data = named("db-00000001", "shop")
		case "GET " + client.PathDatabaseBackups(server, "db-00000001"):
			data = []any{map[string]any{"id": "bak-00000001"}}
		case "GET " + client.PathCronJobs(server):
			data = named("cron-0000001", "job")
		case "GET " + client.PathDaemons(server):
			data = named("daemon-00001", "worker")
		case "GET " + client.PathSSHKeys:
			data = named("key-00000001", "laptop")
		case "GET " + client.PathAPIKeys:
			data = named("api-00000001", "ci")
		case "POST " + client.PathFirewallRules(server):
			data = map[string]any{"enabled": false, "rules": []any{}}
		case "GET " + client.PathStorageFiles:
			data = map[string]any{"files": named("file-0000001", "notes.txt")}
		case "POST " + client.PathStoragePresign:
			data = map[string]any{"url": base + "/blob", "key": "notes.txt"}
		case "GET " + client.PathStorageFileURL("file-0000001"):
			data = map[string]any{"url": base + "/blob"}
		case "GET /blob", "PUT /blob":
			_, _ = io.WriteString(w, "contents")
			return
		}
		writeContractResponse(w, data)
	})
}

const (
	printsObject  = true
	printsNothing = false
)

func TestJSONModeKeepsStdoutForJSON(t *testing.T) {
	for _, tt := range []struct {
		command string
		object  bool
	}{
		{"servers create --name web --provider hetzner --region fsn1 --sku cx22", printsObject},
		{"servers create --name web --provider hetzner --region fsn1 --sku cx22 --wait", printsObject},
		{"servers delete web-1 --force", printsObject},
		{"servers reboot web-1 --force", printsNothing},
		{"sites create --domain example.org --type html --repo git@host:a/b.git --branch main", printsObject},
		{"sites delete example.com --force", printsObject},
		{"sites deploy example.com", printsObject},
		{"sites deploy example.com --wait", printsObject},
		{"sites ssl example.com", printsNothing},
		{"sites rollback example.com dep-00000001 --force", printsObject},
		{"deploy", printsObject},
		{"env set KEY=other", printsObject},
		{"env rm KEY", printsObject},
		{"db create --name shop2 --type mysql8", printsObject},
		{"db delete shop --force", printsObject},
		{"db backup shop", printsObject},
		{"db restore shop bak-00000001 --force", printsNothing},
		{"db query shop --sql SELECT", printsObject},
		{"cron create --name n --command c --schedule s", printsObject},
		{"cron delete job --force", printsNothing},
		{"cron run job", printsNothing},
		{"daemon create --name n --command c", printsObject},
		{"daemon delete worker --force", printsNothing},
		{"daemon start worker", printsNothing},
		{"daemon stop worker", printsNothing},
		{"daemon restart worker", printsNothing},
		{"firewall add --port 22", printsObject},
		{"firewall rm 1 --force", printsNothing},
		{"firewall toggle --enable", printsNothing},
		{"software install node", printsNothing},
		{"software uninstall redis --force", printsNothing},
		{"keys add --name laptop --file id.pub", printsObject},
		{"keys rm laptop --force", printsObject},
		{"api-keys create --name ci", printsObject},
		{"api-keys delete ci --force", printsObject},
		{"storage upload notes.txt", printsNothing},
		{"storage download notes.txt -o saved.txt", printsNothing},
		{"storage rm notes.txt --force", printsNothing},
		{"config set default_server_id srv-default", printsNothing},
		{"config keychain enable", printsNothing},
		{"config keychain disable", printsNothing},
		{"config keychain status", printsNothing},
		{"docs man -d out", printsNothing},
		{"docs markdown -d out", printsNothing},
		{"open billing", printsNothing},
		{"ssh web-1", printsNothing},
	} {
		t.Run(tt.command, func(t *testing.T) {
			words := strings.Fields(tt.command)
			if words[0] == "ssh" {
				useFakeSSH(t)
			}
			keyring.MockInit()
			original := openBrowser
			openBrowser = func(string) error { return nil }
			t.Cleanup(func() { openBrowser = original })
			serveCLI(t, everythingAPI())
			writeProjectFile(t, `{"server_id":"srv-default","site_id":"site-1","site_domain":"example.com"}`)
			require.NoError(t, os.WriteFile("notes.txt", []byte("contents"), 0o600))
			require.NoError(t, os.WriteFile("id.pub", []byte("ssh-ed25519 AAAA"), 0o600))

			stdout, _, err := runCLI(t, NewRootCmd(), append(words, "--json")...)

			require.NoError(t, err)
			assertOnlyJSON(t, stdout, tt.object)
		})
	}
}

func assertOnlyJSON(t *testing.T, stdout string, object bool) {
	t.Helper()
	if !object {
		assert.Empty(t, stdout)
		return
	}
	decoder := json.NewDecoder(strings.NewReader(stdout))
	var value any
	require.NoError(t, decoder.Decode(&value), stdout)
	assert.ErrorIs(t, decoder.Decode(&value), io.EOF, stdout)
}

func useFakeSSH(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake ssh is a shell script")
	}
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "ssh"), []byte("#!/bin/sh\n"), 0o700))
	t.Setenv("PATH", dir)
}

func TestJSONModeKeepsTheLoginIntroOffStdout(t *testing.T) {
	isolateCLI(t)

	stdout, stderr, err := runCLI(t, NewRootCmd(), "login", "--json")

	require.Error(t, err)
	assert.Empty(t, stdout)
	assert.Contains(t, stderr, "API key")
}

func TestJSONModeStreamsOneObjectPerLiveEvent(t *testing.T) {
	isolateCLI(t)
	setJSONOutput()

	stdout := captureStdout(t, func() {
		handleWSMessage(&client.WSMessage{Type: client.WSTypeEvent, Topic: "server:a", Event: "status", Payload: json.RawMessage(`{"message":"ready"}`)})
	})

	assertOnlyJSON(t, stdout, printsObject)
	assert.Contains(t, stdout, "server:a")
}
