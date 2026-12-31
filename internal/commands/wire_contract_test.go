package commands

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dilmune/dcs-cli/internal/client"
)

const (
	wireContractFile      = "testdata/wire-contract.json"
	wireContractUpdateEnv = "UPDATE_WIRE_CONTRACT"
	wireObjectStorePath   = "/object-store"
	wireFixedExpiry       = "2026-01-02T03:04:05Z"
)

var flagsThatSendNoField = []string{serverFlagName, "wait", "force", "disable"}

type wireCall struct {
	Method string          `json:"method"`
	Path   string          `json:"path"`
	Body   json.RawMessage `json:"body"`
}

type wireCommand struct {
	Name  string     `json:"name"`
	Calls []wireCall `json:"calls"`
}

type wireContract struct {
	Commands []wireCommand `json:"commands"`
}

type wireCase struct {
	name   string
	covers []string
	cmd    func() *cobra.Command
	args   []string
}

func wireCases(t *testing.T) []wireCase {
	t.Helper()
	upload := filepath.Join(t.TempDir(), "notes.txt")
	require.NoError(t, os.WriteFile(upload, []byte("notes"), 0o600))
	publicKey := filepath.Join(t.TempDir(), "id.pub")
	require.NoError(t, os.WriteFile(publicKey, []byte("ssh-ed25519 fixture"), 0o600))

	return []wireCase{
		{"api-keys create", []string{"newAPIKeysCreateCmd"}, newAPIKeysCreateCmd, []string{"--name", "ci", "--expires", "30d"}},
		{"cron create", []string{"newCronCreateCmd"}, newCronCreateCmd, []string{"--name", "nightly", "--command", "backup", "--schedule", "0 2 * * *", "--user", "deploy"}},
		{"daemons create", []string{"newDaemonCreateCmd"}, newDaemonCreateCmd, []string{"--name", "worker", "--command", "work", "--directory", "/srv", "--user", "deploy", "--procs", "2"}},
		{"db create", []string{"newDBCreateCmd"}, newDBCreateCmd, []string{"--name", "app", "--type", "postgres16"}},
		{"db query", []string{"newDBQueryCmd"}, newDBQueryCmd, []string{"app", "--sql", "SELECT 1"}},
		{"deploy", []string{"newDeployCmd"}, newDeployCmd, []string{"--branch", "main"}},
		{"env rm", []string{"newEnvRmCmd"}, newEnvRmCmd, []string{"OLD"}},
		{"env set", []string{"newEnvSetCmd"}, newEnvSetCmd, []string{"NEW=1"}},
		{"firewall add", []string{"newFirewallAddCmd"}, newFirewallAddCmd, []string{"--action", "allow", "--port", "5432", "--protocol", "tcp", "--from", "10.0.0.0/8", "--comment", "database"}},
		{"firewall toggle", []string{"newFirewallToggleCmd"}, newFirewallToggleCmd, []string{"--enable"}},
		{"keys add", []string{"newKeysAddCmd"}, newKeysAddCmd, []string{"--name", "laptop", "--file", publicKey}},
		{"servers create with a size", []string{"provisionServer"}, newServersCreateCmd, []string{"--name", "web", "--provider", "hetzner", "--region", "fsn1", "--sku", "cx22"}},
		{"servers create with a tier", []string{"provisionServer"}, newServersCreateCmd, []string{"--name", "web", "--provider", "hetzner", "--region", "fsn1", "--tier", "starter"}},
		{"sites create", []string{"createSite"}, newSitesCreateCmd, []string{"--domain", "example.test", "--type", "node", "--repo", "https://example.test/app.git", "--branch", "main"}},
		{"sites deploy", []string{"newSitesDeployCmd"}, newSitesDeployCmd, []string{"example.test", "--branch", "main"}},
		{"sites ssl", []string{"newSitesSSLCmd"}, newSitesSSLCmd, []string{"example.test"}},
		{"software install", []string{"newSoftwareInstallCmd"}, newSoftwareInstallCmd, []string{"node", "--version", "22", "--with-prerequisites"}},
		{"software uninstall", []string{"newSoftwareUninstallCmd"}, newSoftwareUninstallCmd, []string{"node", "--force"}},
		{"storage upload", []string{"prepareStorageUpload", "confirmStorageUpload"}, newStorageUploadCmd, []string{upload, "--path", "docs"}},
		{"storage upload to a bucket", []string{"prepareStorageUpload", "confirmStorageUpload"}, newStorageUploadCmd, []string{upload, "--path", "docs", "--bucket", "media"}},
	}
}

func wireReplies(host string) map[string]any {
	site := map[string]any{"id": "site-1", "domain": "example.test"}
	rule := FirewallRule{Number: 1, Action: "ALLOW", Direction: "IN", To: "5432/tcp", From: "10.0.0.0/8"}
	uploadURL := map[string]string{"url": "http://" + host + wireObjectStorePath, "key": "docs/notes.txt"}
	return map[string]any{
		"GET " + client.PathSites("srv-1"):                  []any{site},
		"GET " + client.PathDatabases("srv-1"):              []any{map[string]string{"id": "db-1", "name": "app"}},
		"GET " + client.PathSiteEnv("srv-1", "site-1"):      map[string]any{"vars": map[string]string{"OLD": "1"}},
		"GET " + client.PathBuckets:                         []any{map[string]string{"id": "bucket-1", "name": "media"}},
		"POST " + client.PathFirewallRules("srv-1"):         FirewallStatus{Enabled: true, Rules: []FirewallRule{rule}},
		"POST " + client.PathStoragePresign:                 uploadURL,
		"POST " + client.PathBucketUploadURL("bucket-1"):    uploadURL,
		"POST " + client.PathDatabaseQuery("srv-1", "db-1"): map[string]any{"columns": []string{}, "rows": []any{}},
	}
}

func recordWireCommand(t *testing.T, c wireCase) wireCommand {
	t.Helper()
	var (
		mu    sync.Mutex
		calls []wireCall
	)
	setupContractAPI(t, func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		if r.URL.Path == wireObjectStorePath {
			return
		}
		if len(body) > 0 {
			mu.Lock()
			calls = append(calls, wireCall{Method: r.Method, Path: r.URL.Path, Body: withFixedExpiry(t, body)})
			mu.Unlock()
		}
		reply, ok := wireReplies(r.Host)[r.Method+" "+r.URL.Path]
		if !ok {
			reply = map[string]any{}
		}
		writeContractResponse(w, reply)
	})
	linkContractProject(t)
	executeContractCommand(t, c.cmd(), c.args...)

	mu.Lock()
	defer mu.Unlock()
	return wireCommand{Name: c.name, Calls: slices.Clone(calls)}
}

func withFixedExpiry(t *testing.T, body []byte) json.RawMessage {
	t.Helper()
	var fields map[string]json.RawMessage
	assert.NoError(t, json.Unmarshal(body, &fields))
	if _, sent := fields["expiresAt"]; !sent {
		return body
	}
	fields["expiresAt"] = json.RawMessage(`"` + wireFixedExpiry + `"`)
	fixed, err := json.Marshal(fields)
	assert.NoError(t, err)
	return fixed
}

func TestWireContractIsCurrent(t *testing.T) {
	var contract wireContract
	for _, c := range wireCases(t) {
		t.Run(c.name, func(t *testing.T) {
			recorded := recordWireCommand(t, c)
			require.NotEmpty(t, recorded.Calls, "the command sent no request body, so the contract cannot see it")
			contract.Commands = append(contract.Commands, recorded)
		})
	}
	got, err := json.MarshalIndent(contract, "", "  ")
	require.NoError(t, err)
	got = append(got, '\n')

	if os.Getenv(wireContractUpdateEnv) != "" {
		require.NoError(t, os.WriteFile(wireContractFile, got, 0o644))
		return
	}
	want, err := os.ReadFile(wireContractFile)
	require.NoError(t, err)
	require.JSONEq(t, string(want), string(got),
		"what the CLI sends changed. Run %s=1 go test ./internal/commands -run TestWireContractIsCurrent, then the server's TestCLIWireContract", wireContractUpdateEnv)
}

func TestEveryCommandThatSendsABodyIsInTheWireContract(t *testing.T) {
	covered := map[string]bool{}
	for _, c := range wireCases(t) {
		for _, name := range c.covers {
			covered[name] = true
		}
	}
	senders := functionsSendingABody(t)
	require.NotEmpty(t, senders)
	for _, name := range senders {
		assert.True(t, covered[name], "%s sends a request body and has no case in wireCases", name)
		delete(covered, name)
	}
	assert.Empty(t, covered, "wireCases names functions that send no body")
}

func TestTheWireContractSetsEveryFlag(t *testing.T) {
	unset := map[string]map[string]bool{}
	for _, c := range wireCases(t) {
		cmd := c.cmd()
		require.NoError(t, cmd.ParseFlags(c.args))
		sender := c.covers[0]
		seen, counted := unset[sender]
		if !counted {
			seen = map[string]bool{}
			unset[sender] = seen
		}
		cmd.LocalFlags().VisitAll(func(flag *pflag.Flag) {
			stillUnset, known := seen[flag.Name]
			seen[flag.Name] = !flag.Changed && (stillUnset || !known)
		})
	}
	for sender, flags := range unset {
		for flag, missing := range flags {
			if missing && !slices.Contains(flagsThatSendNoField, flag) {
				t.Errorf("%s: no case in wireCases sets --%s, so the contract cannot see the field it sends", sender, flag)
			}
		}
	}
}

func functionsSendingABody(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	var senders []string
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		require.NoError(t, err)
		for _, decl := range parsed.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && sendsABody(fn) {
				senders = append(senders, fn.Name.Name)
			}
		}
	}
	return senders
}

func sendsABody(fn *ast.FuncDecl) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if ok && isRequestWithABody(call) {
			found = true
		}
		return !found
	})
	return found
}

func isRequestWithABody(call *ast.CallExpr) bool {
	method, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || !slices.Contains([]string{"Post", "Put", "Patch"}, method.Sel.Name) || len(call.Args) != 3 {
		return false
	}
	body, isName := call.Args[2].(*ast.Ident)
	return !isName || body.Name != "nil"
}
