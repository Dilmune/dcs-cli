package commands

import (
	"net/http"
	"strings"
	"testing"
	"unicode"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dilmune/dcs-cli/internal/config"
)

func helpOnly(shown, path string) string {
	return "Unexpected argument " + shown + ". Nothing was run.\n\n  Run '" + path + " --help' to see what it accepts."
}

func serverHint(word, command string) string {
	return "Unexpected argument \"" + word + "\". Nothing was run.\n\n  If " + word + " is a server name or ID, run:\n  " + command
}

func TestWhatASuggestionIsBuiltFrom(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{"empty deploy word", []string{"deploy", ""}, helpOnly(`""`, "dcs deploy")},
		{"empty server word", []string{"firewall", "toggle", "", "--disable"}, helpOnly(`""`, "dcs firewall toggle")},
		{"escape sequence", []string{"firewall", "list", "a\x1b[2J"}, helpOnly(`"a\x1b[2J"`, "dcs firewall list")},
		{"newline", []string{"deploy", "a\nrm"}, helpOnly(`"a\nrm"`, "dcs deploy")},
		{"right to left override", []string{"firewall", "list", "a\u202Eb"}, helpOnly(`"a\u202eb"`, "dcs firewall list")},
		{"control character in a flag value", []string{"firewall", "list", "--theme", "a\x07", "web-1"}, helpOnly(`"web-1"`, "dcs firewall list")},
		{"the command from the issue", []string{"firewall", "add", "--port", "22", "web-1"}, serverHint("web-1", "dcs firewall add --port 22 --server web-1")},
		{"every firewall rule flag", []string{"firewall", "add", "--port=22", "--protocol", "udp", "--action", "deny", "--from", "10.0.0.0/8", "web-1"}, serverHint("web-1", "dcs firewall add --port=22 --protocol udp --action deny --from 10.0.0.0/8 --server web-1")},
		{"number flag", []string{"daemon", "create", "--procs", "2", "web-1"}, serverHint("web-1", "dcs daemon create --procs 2 --server web-1")},
		{"comment stays out", []string{"firewall", "add", "--port", "22", "--comment", "x", "web-1"}, helpOnly(`"web-1"`, "dcs firewall add")},
		{"word starting with equals", []string{"firewall", "list", "=ls"}, serverHint("=ls", "dcs firewall list --server '=ls'")},
		{"value starting with equals", []string{"firewall", "list", "--output", "=ls", "web-1"}, serverHint("web-1", "dcs firewall list --output '=ls' --server web-1")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			serveCLI(t, http.NotFoundHandler())

			_, _, err := runCLI(t, NewRootCmd(), tt.args...)

			assert.EqualError(t, err, tt.want)
		})
	}
}

func TestPrintedFailuresHoldNoControlCharacters(t *testing.T) {
	for _, args := range [][]string{
		{"--a\x1b]0;title\x07"},
		{"firewall", "list", "--a\x1b[2J"},
		{"servers", "info", "a\x1b[2J"},
		{"firewall", "list", "a\u202Eb"},
	} {
		serveCLI(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			writeContractResponse(w, []any{})
		}))
		_, _, err := runCLI(t, NewRootCmd(), args...)
		require.Error(t, err)

		shown := captureStderr(t, func() { PrintFailure(err) })

		assert.False(t, strings.ContainsFunc(shown, func(r rune) bool {
			return r != '\n' && (unicode.IsControl(r) || r == '\u202E')
		}), "%q", shown)
	}
}

func TestLoginNamesAnInvalidAPIURL(t *testing.T) {
	const (
		fromEnvironment = "DCS_API_URL is not a valid API URL. Nothing was saved.\n\n  Unset it, or set it to a full address such as https://api.dilmune.com.\n  Then run 'dcs login'."
		fromFile        = "The saved API URL is not valid. Nothing was saved.\n\n  Set it again, then run 'dcs login':\n  dcs config set api_url https://api.dilmune.com"
	)
	for _, invalid := range []string{"localhost:8080", "api.dilmune.com", "http://[broken", "ftp://api.invalid", "http://", "user:hunter2@api.invalid", "http://exa mple.invalid"} {
		for _, source := range []struct {
			name  string
			saved string
			env   string
			want  string
		}{
			{"environment", "https://saved.invalid", invalid, fromEnvironment},
			{"saved file", invalid, "", fromFile},
		} {
			t.Run(source.name+" "+invalid, func(t *testing.T) {
				isolateCLI(t)
				require.NoError(t, (&config.Config{APIURL: source.saved}).Save())
				t.Setenv("DCS_API_URL", source.env)

				stdout, _, err := runCLI(t, NewRootCmd(), "login")

				require.Error(t, err)
				assert.Equal(t, source.want, printed(err))
				assert.Empty(t, stdout)
			})
		}
	}
}
