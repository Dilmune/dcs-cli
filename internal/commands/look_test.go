package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"charm.land/huh/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dilmune/dcs-cli/internal/client"
	"github.com/dilmune/dcs-cli/internal/ui"
)

func printedFailure(t *testing.T, err error) string {
	t.Helper()
	return captureStderr(t, func() { PrintFailure(err) })
}

func TestFailuresHideInternalNames(t *testing.T) {
	refused := &client.APIError{Message: "Port 22 cannot be removed."}
	needsTerminal := ui.ExplainNonInteractive(ui.ErrNonInteractive, forceHint)
	tests := map[string]struct {
		err  error
		want string
	}{
		"a CLI error keeps its next step": {fmt.Errorf("auth: %w", client.ErrNotAuthenticated), "Not authenticated.\n\n  Run 'dcs login' to get started."},
		"an API refusal stands alone":     {fmt.Errorf("remove firewall rule: %w", fmt.Errorf("delete: %w", refused)), "Port 22 cannot be removed."},
		"a prompt without a terminal":     {fmt.Errorf("confirm: %w", needsTerminal), needsTerminal.Error()},
		"a prompt the user left":          {fmt.Errorf("input: %w", huh.ErrUserAborted), "Canceled."},
		"anything else is unchanged":      {errors.New("disk full"), "disk full"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, "\n  ✗ "+tc.want+"\n\n", ansi.Strip(printedFailure(t, tc.err)))
		})
	}
}

func runRoot(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var err error
	out := captureStdout(t, func() { err = Execute(NewRootCmd(), args) })
	return out, err
}

func TestUsageMistakesSayWhatToDo(t *testing.T) {
	_, err := runRoot(t, "servers", "info")
	assert.EqualError(t, err, "An argument is missing. Nothing was run.\n\n  Usage: dcs servers info <name-or-id> [flags]")
	_, err = runRoot(t, "servers", "list", "--nope")
	assert.EqualError(t, err, "Unknown flag: --nope\n\n  Run 'dcs servers list --help' to see what it accepts.")
}

func TestHelpKeepsItsTextAndStylesOnlyColorTerminals(t *testing.T) {
	out := captureStdout(t, func() {
		root := NewRootCmd()
		root.SetOut(nil)
		require.NoError(t, Execute(root, []string{"--help"}))
	})
	assert.NotContains(t, out, "\x1b")
	for _, want := range []string{"Usage\n  dcs [flags]\n  dcs [command]", "\nServers\n  servers ", "Manage cloud servers", "\nFlags\n", `Use "dcs [command] --help" for more information about a command.`} {
		assert.Contains(t, out, want)
	}
}

func TestServerListShortensSizesOnlyForPeople(t *testing.T) {
	servers := []map[string]string{{"id": "srv-1", "name": "web", "status": "active", "provider": "digitalocean", "region": "blr1", "size": "s-1vcpu-2gb", "sizeLabel": "2 GB RAM · 1 vCPU", "ipv4": "203.0.113.100"}}
	setupContractAPI(t, func(w http.ResponseWriter, _ *http.Request) { writeContractResponse(w, servers) })

	table := executeContractCommand(t, newServersListCmd())
	assert.Contains(t, table, "2 GB/1 vCPU")
	for _, line := range strings.Split(table, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 80)
		assert.Equal(t, strings.TrimRight(line, " "), line, "no gap after the last column")
	}

	ui.SetOutputFormat(ui.FormatCSV)
	assert.Contains(t, executeContractCommand(t, newServersListCmd()), "2 GB RAM · 1 vCPU")
	ui.SetOutputFormat(ui.FormatJSON)
	assert.Contains(t, executeContractCommand(t, newServersListCmd()), "2 GB RAM · 1 vCPU")
}

func TestEventsShowTheirTypeAndTimeFromTheAPI(t *testing.T) {
	setupContractAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/events") {
			writeContractResponse(w, []map[string]string{{"id": "e1", "eventType": "software_install_failed", "message": "SSH failed", "createdAt": "2026-11-12T07:40:33.657784Z"}})
			return
		}
		writeContractResponse(w, []map[string]string{{"id": "srv-1", "name": "web"}})
	})
	const want = "  2026-11-12 07:40Z  ✕ failed  SSH failed\n"
	assert.Contains(t, executeContractCommand(t, newServersEventsCmd(), "web"), want)
	assert.Contains(t, executeContractCommand(t, newLogsCmd(), "--server", "web"), want)
}

func TestServerEventReadsTheOlderFieldNames(t *testing.T) {
	var event serverEvent
	require.NoError(t, json.Unmarshal([]byte(`{"type":"error","created_at":"yesterday","message":"m"}`), &event))
	assert.Equal(t, ui.Event{Type: "error", Time: "yesterday", Message: "m"}, event.display())
}

func TestHelpStylesHeadingsAndDescriptionsInColor(t *testing.T) {
	usages := "  -o, --output string   Output format\n      --quiet           Less output\n"
	assert.Equal(t, strings.TrimRight(usages, "\n"), ansi.Strip(describeFlags(usages)))
	for _, line := range strings.Split(describeFlags(usages), "\n") {
		assert.Contains(t, line, ui.Muted.Render(line[strings.LastIndex(line, "  ")+2:]))
	}
}

func TestUnreadableReplyToAChangeDoesNotSayTryAgain(t *testing.T) {
	setupContractAPI(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("<html>"))
	})
	_, writeErr := apiClient.Post(t.Context(), client.PathServers, map[string]string{})
	assert.EqualError(t, client.Presented(writeErr), "The request was sent, but the reply could not be read. It may have worked.\n\n  Check whether it worked before you run it again.")
	_, readErr := apiClient.Get(t.Context(), client.PathServers, nil)
	assert.ErrorContains(t, readErr, "Try again.")
}

func TestUndecodableDataFromAChangeDoesNotSayTryAgain(t *testing.T) {
	setupContractAPI(t, func(w http.ResponseWriter, _ *http.Request) { writeContractResponse(w, "text") })
	resp, err := apiClient.Post(t.Context(), client.PathServers, map[string]string{})
	require.NoError(t, err)
	_, err = client.Decode[Server](resp)
	assert.ErrorContains(t, err, "It may have worked.")
}

func TestDebugPrintsTheCause(t *testing.T) {
	t.Cleanup(setupTest(t, newMockAPI()))
	err := client.UnreadableReply(errors.New("bad byte at dcs_0123456789abcdef0123456789abcdef"))
	assert.NotContains(t, printedFailure(t, err), "bad byte")
	debugMode = true
	out := printedFailure(t, err)
	assert.Contains(t, out, "[debug] bad byte at ")
	assert.NotContains(t, out, "0123456789abcdef", "a key stays masked")
}

func TestTransferErrorsHideTheSignedAddress(t *testing.T) {
	const signed = "https://storage.invalid/file?X-Amz-Signature=secret"
	failure := transferInterrupted(messageUploadInterrupted, &url.Error{Op: "Put", URL: signed, Err: errors.New("connection refused")})
	assert.Equal(t, "The upload did not finish: connection refused\n\n  "+hintTransferFailed, failure.Error())
	assert.NotContains(t, client.Cause(failure).Error(), "secret")
}

func TestRefusedTransferShowsNoStorageReply(t *testing.T) {
	resp := &http.Response{StatusCode: http.StatusForbidden, Status: "403 Forbidden", Body: io.NopCloser(strings.NewReader("<Error><Code>AccessDenied</Code><HostId>private</HostId></Error>"))}
	failure := transferRefused(messageUploadRefused, resp)
	assert.Equal(t, "The upload failed (403).\n\n  "+hintTransferFailed, failure.Error())
	assert.EqualError(t, client.Cause(failure), "storage answered AccessDenied")
}

func TestUnconfirmedUploadKeepsTheCausesNextStep(t *testing.T) {
	assert.ErrorContains(t, uploadNotConfirmed(client.ErrNotAuthenticated), "Run 'dcs login' to get started.")
	assert.ErrorContains(t, uploadNotConfirmed(&client.APIError{Message: "No."}), hintUploadNotConfirmed)
}

func TestServerListFitsWithAServerInProgress(t *testing.T) {
	servers := []map[string]string{
		{"id": "srv-1", "name": "example-01", "status": "provisioning", "provider": "digitalocean", "region": "ap-southeast-1", "sizeLabel": "16 GB RAM · 16 vCPU", "ipv4": "203.0.113.100"},
	}
	setupContractAPI(t, func(w http.ResponseWriter, _ *http.Request) { writeContractResponse(w, servers) })
	for _, line := range strings.Split(executeContractCommand(t, newServersListCmd()), "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 80, line)
		if strings.Contains(line, "provisioning") {
			assert.Contains(t, line, "16 GB/16 vCPU   203.0.113.100", "size and address are never cut")
		}
	}
}

func TestFollowedEventsLineUpAndHideTheTopic(t *testing.T) {
	t.Cleanup(setupTest(t, newMockAPI()))
	out := captureStdout(t, func() {
		handleWSMessage(&client.WSMessage{Type: client.WSTypeEvent, Topic: "server:abc:status", Event: "status_changed", Payload: json.RawMessage(`{"old_status":"active","new_status":"rebooting"}`)})
		handleWSMessage(&client.WSMessage{Type: client.WSTypeEvent, Topic: "server:abc:events", Event: "error", Payload: json.RawMessage(`{"message":"SSH failed"}`)})
	})
	lines := strings.Split(strings.TrimSpace(out), "\n")
	require.Len(t, lines, 2)
	assert.NotContains(t, out, "server:abc")
	assert.Equal(t, ansi.StringWidth(strings.Split("  "+lines[0], "server active →")[0]), ansi.StringWidth(strings.Split(lines[1], "SSH")[0]))
}

func TestAPIKeyListKeepsItsHeadingsApart(t *testing.T) {
	const used, expires, created = "2026-12-30T09:11:13.738368Z", "2027-03-30T09:11:13.738368Z", "2026-11-21T09:11:13.738368Z"
	keys := []map[string]string{{"id": "key-1", "name": "deploy-from-github", "keyPrefix": "dcs_0123abcd", "lastUsedAt": used, "expiresAt": expires, "createdAt": created}}
	setupContractAPI(t, func(w http.ResponseWriter, _ *http.Request) { writeContractResponse(w, keys) })
	out := executeContractCommand(t, newAPIKeysListCmd())
	assert.Regexp(t, `LAST USED +EXPIRES +CREATED`, out)
	assert.Regexp(t, `2026-12…? +2027-03…? +2026-11`, out, "each date keeps its month")
	for _, line := range strings.Split(out, "\n") {
		assert.LessOrEqual(t, ansi.StringWidth(line), 80, line)
	}
}
