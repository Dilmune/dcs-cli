package commands

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zalando/go-keyring"

	"github.com/dilmune/dcs-cli/internal/client"
	"github.com/dilmune/dcs-cli/internal/config"
)

const (
	savedKey    = "saved-key"
	runOnlyKey  = "run-only-key"
	savedURL    = "http://saved.invalid"
	keySuffix   = " · key from DCS_API_KEY"
	unknownLine = "Account unknown"
)

var savedUser = config.UserInfo{ID: "saved-id", Email: "saved@example.com", Name: "Saved Person"}

func savedFile(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(config.FilePath())
	require.NoError(t, err)
	var fields map[string]any
	require.NoError(t, json.Unmarshal(data, &fields))
	return fields
}

func saveAccount(t *testing.T, useKeychain bool) {
	t.Helper()
	isolateCLI(t)
	keyring.MockInit()
	user := savedUser
	require.NoError(t, (&config.Config{APIURL: savedURL, APIKey: savedKey, User: &user, UseKeychain: useKeychain}).Save())
}

func storedKey(t *testing.T, useKeychain bool) any {
	t.Helper()
	if !useKeychain {
		return savedFile(t)["api_key"]
	}
	assert.Empty(t, savedFile(t)["api_key"])
	key, err := config.LoadFromKeychain()
	require.NoError(t, err)
	return key
}

func TestSaversNeverWriteEnvironmentValues(t *testing.T) {
	for _, tt := range []struct {
		name string
		args []string
	}{
		{"config set server", []string{"config", "set", "default_server_id", "srv-9"}},
		{"keychain enable", []string{"config", "keychain", "enable"}},
		{"keychain disable", []string{"config", "keychain", "disable"}},
	} {
		for _, useKeychain := range []bool{false, true} {
			t.Run(tt.name, func(t *testing.T) {
				saveAccount(t, useKeychain)
				t.Setenv("DCS_API_KEY", runOnlyKey)
				t.Setenv("DCS_API_URL", "http://run-only.invalid")

				_, _, err := runCLI(t, NewRootCmd(), tt.args...)
				require.NoError(t, err)

				keychainNow := savedFile(t)["use_keychain"] == true
				assert.Equal(t, savedKey, storedKey(t, keychainNow))
				assert.Equal(t, savedURL, savedFile(t)["api_url"])
			})
		}
	}
}

func TestConfigSetStillWritesTheURLItWasGiven(t *testing.T) {
	saveAccount(t, false)
	t.Setenv("DCS_API_URL", "http://run-only.invalid")

	_, _, err := runCLI(t, NewRootCmd(), "config", "set", "api_url", "http://chosen.invalid")

	require.NoError(t, err)
	assert.Equal(t, "http://chosen.invalid", savedFile(t)["api_url"])
}

func TestLogoutDoesNotWriteEnvironmentValues(t *testing.T) {
	for _, useKeychain := range []bool{false, true} {
		saveAccount(t, useKeychain)
		t.Setenv("DCS_API_KEY", runOnlyKey)
		t.Setenv("DCS_API_URL", "http://run-only.invalid")
		cfg = config.Load()

		captureStdout(t, func() { require.NoError(t, clearStoredAuthentication()) })

		assert.Empty(t, savedFile(t)["api_key"])
		assert.Nil(t, savedFile(t)["user"])
		assert.Equal(t, savedURL, savedFile(t)["api_url"])
		_, err := config.LoadFromKeychain()
		assert.Error(t, err)
	}
}

func TestKeychainEnableNeedsASavedKey(t *testing.T) {
	isolateCLI(t)
	keyring.MockInit()
	t.Setenv("DCS_API_KEY", runOnlyKey)

	_, _, err := runCLI(t, NewRootCmd(), "config", "keychain", "enable")

	require.Error(t, err)
	_, statErr := os.Stat(config.FilePath())
	assert.ErrorIs(t, statErr, os.ErrNotExist)
}

func accountAPI(t *testing.T, me map[string]any) (*requestLog, string) {
	t.Helper()
	log, url := serveCLI(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == client.PathDashboardStats:
			writeContractResponse(w, sampleStats())
		case r.URL.Path == client.PathAuthMe && me != nil:
			writeContractResponse(w, map[string]any{"user": me})
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	user := savedUser
	require.NoError(t, (&config.Config{APIURL: url, APIKey: savedKey, User: &user}).Save())
	return log, url
}

func TestStatusNamesTheAccountOfTheActiveKey(t *testing.T) {
	live := map[string]any{"id": "live-id", "email": "live@example.com", "name": "Live Person"}
	long := map[string]any{"id": "live-id", "email": "a-very-long-mailbox-name-that-goes-on-and-on-and-on@long-domain.example.com"}
	for _, tt := range []struct {
		name   string
		envKey string
		me     map[string]any
		want   string
		asks   bool
	}{
		{"saved key uses the saved name", "", live, "  Saved Person\n", false},
		{"environment key asks the API", runOnlyKey, live, "  Live Person" + keySuffix + "\n", true},
		{"environment key that cannot be resolved", runOnlyKey, nil, "  " + unknownLine + keySuffix + "\n", true},
		{"long name keeps the suffix", runOnlyKey, long, "…" + keySuffix + "\n", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			log, _ := accountAPI(t, tt.me)
			t.Setenv("DCS_API_KEY", tt.envKey)

			stdout, _, err := runCLI(t, NewRootCmd(), "status")

			require.NoError(t, err)
			assert.Contains(t, stdout, tt.want)
			if tt.envKey != "" {
				assert.NotContains(t, stdout, savedUser.Name)
			}
			assert.Equal(t, tt.asks, len(log.all()) == 2, log.all())
		})
	}
}

func TestStatusDoesNotUseTheSavedNameAgainstAnotherAPI(t *testing.T) {
	_, url := accountAPI(t, nil)
	user := savedUser
	require.NoError(t, (&config.Config{APIURL: savedURL, APIKey: savedKey, User: &user}).Save())
	t.Setenv("DCS_API_URL", url)

	stdout, _, err := runCLI(t, NewRootCmd(), "status")

	require.NoError(t, err)
	assert.Contains(t, stdout, "  "+unknownLine+"\n")
	assert.NotContains(t, stdout, savedUser.Name)
	assert.NotContains(t, stdout, keySuffix)
}

func TestStatusJSONIsUnchangedByAnEnvironmentKey(t *testing.T) {
	log, _ := accountAPI(t, nil)
	t.Setenv("DCS_API_KEY", runOnlyKey)

	stdout, _, err := runCLI(t, NewRootCmd(), "status", "--json")

	require.NoError(t, err)
	assert.JSONEq(t, `{"totalServers":3,"totalSites":1,"totalDatabases":0,"totalDeployments":7}`, stdout)
	assert.Equal(t, []string{"GET " + client.PathDashboardStats}, log.all())
}

func TestConfigViewShowsTheSavedUserOnlyForTheSavedAccount(t *testing.T) {
	for _, tt := range []struct {
		name   string
		envKey string
		envURL string
		shown  bool
	}{
		{"saved key and URL", "", "", true},
		{"environment key", runOnlyKey, "", false},
		{"environment URL", "", "http://run-only.invalid", false},
		{"environment URL that is the saved one", "", savedURL, true},
	} {
		for _, args := range [][]string{{"config", "view"}, {"config", "view", "--json"}} {
			t.Run(tt.name+"/"+args[len(args)-1], func(t *testing.T) {
				saveAccount(t, false)
				t.Setenv("DCS_API_KEY", tt.envKey)
				t.Setenv("DCS_API_URL", tt.envURL)

				stdout, _, err := runCLI(t, NewRootCmd(), args...)

				require.NoError(t, err)
				assert.Equal(t, tt.shown, strings.Contains(stdout, savedUser.Email), stdout)
				assert.Contains(t, stdout, filepath.Base(config.FilePath()))
			})
		}
	}
}
