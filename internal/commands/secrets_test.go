package commands

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dilmune/dcs-cli/internal/config"
)

func differentServerText(url string) string {
	return "DCS_API_URL is set to a different server. Nothing was saved.\n\n  To log in to your saved server, unset DCS_API_URL.\n  To use the new one, save it first, then run 'dcs login':\n  dcs config set api_url " + url
}

func TestLoginRefusesAnotherAPIURLBeforeAnything(t *testing.T) {
	fixed := func(url string) func(string) string { return func(string) string { return url } }
	for _, tt := range []struct {
		name   string
		saved  bool
		envURL func(savedURL string) string
		shown  string
	}{
		{"saved config", true, fixed("http://other.invalid"), "http://other.invalid"},
		{"fresh install", false, fixed("http://other.invalid"), "http://other.invalid"},
		{"url needing quotes", true, fixed("http://other.invalid/a(b)"), "'http://other.invalid/a(b)'"},
		{"url with a username", true, fixed("http://someone@other.invalid"), "<url>"},
		{"url with a password", true, fixed("http://user:hunter2@other.invalid"), "<url>"},
		{"url with a query", true, fixed("http://other.invalid?token=hunter2"), "<url>"},
		{"url with a bare query mark", true, fixed("http://other.invalid?"), "<url>"},
		{"url with a fragment", true, fixed("http://other.invalid#hunter2"), "<url>"},
		{"longer path", true, func(saved string) string { return saved + "/v2" }, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			log, url := serveCLI(t, http.NotFoundHandler())
			if !tt.saved {
				require.NoError(t, os.Remove(config.FilePath()))
			}
			before, readErr := os.ReadFile(config.FilePath())
			envURL := tt.envURL(url)
			t.Setenv("DCS_API_URL", envURL)
			shown := tt.shown
			if shown == "" {
				shown = envURL
			}

			stdout, _, err := runCLI(t, NewRootCmd(), "login")

			require.Error(t, err)
			assert.Equal(t, differentServerText(shown), printed(err))
			assert.Empty(t, stdout, "the refusal comes before the prompts")
			assert.Empty(t, log.all())
			after, afterErr := os.ReadFile(config.FilePath())
			assert.Equal(t, before, after)
			assert.Equal(t, readErr == nil, afterErr == nil)
		})
	}
}

func TestLoginGoesOnForTheSavedAPIURL(t *testing.T) {
	for _, suffix := range []string{"", "/"} {
		_, url := serveCLI(t, http.NotFoundHandler())
		t.Setenv("DCS_API_URL", url+suffix)

		_, _, err := runCLI(t, NewRootCmd(), "login")

		require.Error(t, err)
		assert.Contains(t, err.Error(), "select an authentication method", suffix)
	}
}

func TestLoginWorksAfterSavingTheNewAPIURL(t *testing.T) {
	isolateCLI(t)
	t.Setenv("DCS_API_URL", "http://new.invalid")

	_, _, err := runCLI(t, NewRootCmd(), "login")
	require.Error(t, err)
	assert.Equal(t, differentServerText("http://new.invalid"), printed(err))

	_, _, err = runCLI(t, NewRootCmd(), "config", "set", "api_url", "http://new.invalid")
	require.NoError(t, err)

	_, _, err = runCLI(t, NewRootCmd(), "login")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "select an authentication method")
}

const fakeSecret = "hunter2"

func TestNoErrorTextCarriesASecret(t *testing.T) {
	for _, args := range [][]string{
		{"deploy", "dcs_FAKEkey"},
		{"deploy", "--json", "dcs_FAKEkey"},
		{"cron", "create", "--command", "curl -H " + fakeSecret, "web-1"},
		{"cron", "create", "--command=curl -H " + fakeSecret, "web-1"},
		{"daemon", "create", "web-1", "--command", fakeSecret},
		{"sites", "create", "--repo", "https://user:" + fakeSecret + "@host/x", "web-1"},
		{"sites", "create", "--repo=https://user:" + fakeSecret + "@host/x", "web-1"},
		{"db", "query", "--sql", "SELECT '" + fakeSecret + "'", "shop", "extra"},
		{"db", "query", "--sql=SELECT '" + fakeSecret + "'", "shop", "extra"},
		{"firewall", "list", "--theme", "dcs_FAKEkey", "web-1"},
		{"firewall", "list", "--output=dcs_FAKEkey", "web-1"},
		{"firewall", "list", "x=dcs_FAKEkey"},
		{"firewall", "list", "--server", "dcs_FAKEkey", "web-1"},
		{"firewall", "list", "--server", "dcs_FAKEkey"},
		{"dcs_FAKEkey"},
		{"firewall", "dcs_FAKEkey"},
		{"help", "dcs_FAKEkey"},
		{"help", "firewall", "dcs_FAKEkey"},
		{"--dcs_FAKEkey"},
		{"firewall", "list", "--dcs_FAKEkey"},
		{"servers", "info", "https://x/dcs_FAKEkey"},
		{"open", "a", "Bearer:dcs_FAKEkey"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			serveCLI(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				writeContractResponse(w, []any{})
			}))

			_, _, err := runCLI(t, NewRootCmd(), args...)
			require.Error(t, err)
			shown := captureStderr(t, func() { PrintFailure(err) })

			assert.NotContains(t, shown, fakeSecret)
			assert.NotContains(t, shown, "FAKEkey")
		})
	}
}

func TestAWithheldSuggestionFallsBackToHelp(t *testing.T) {
	serveCLI(t, http.NotFoundHandler())

	_, _, err := runCLI(t, NewRootCmd(), "cron", "create", "--command", fakeSecret, "web-1")

	assert.EqualError(t, err, "Unexpected argument \"web-1\". Nothing was run.\n\n  Run 'dcs cron create --help' to see what it accepts.")
}

func TestLoginConnectionErrorNamesOnlySchemeAndHost(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	host := strings.TrimPrefix(server.URL, "http://")
	isolateCLI(t)
	require.NoError(t, (&config.Config{APIURL: "http://someone:" + fakeSecret + "@" + host + "/base?token=" + fakeSecret}).Save())
	cfg = config.Load()

	var err error
	captureStderr(t, func() { err = logIn(t.Context(), "typed-key") })

	require.Error(t, err)
	assert.Equal(t, connectText("http://"+host), printed(err))
}
