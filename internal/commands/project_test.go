package commands

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dilmune/dcs-cli/internal/client"
)

const projectFile = ".dcs.json"

var serverCommands = [][]string{
	{"firewall", "list"}, {"firewall", "toggle", "--disable"}, {"firewall", "add", "--port", "22"},
	{"sites", "list"}, {"db", "list"}, {"daemon", "list"}, {"cron", "list"}, {"software", "list"}, {"logs"},
}

var linkedOnlyCommands = [][]string{
	{"deploy"}, {"ssh"}, {"env", "list"}, {"env", "get", "KEY"}, {"env", "set", "KEY=1"}, {"env", "rm", "KEY"},
}

func writeProjectFile(t *testing.T, content string) string {
	t.Helper()
	require.NoError(t, os.WriteFile(projectFile, []byte(content), 0o600))
	path, err := filepath.Abs(projectFile)
	require.NoError(t, err)
	return path
}

func printed(err error) string {
	return client.Presented(err).Error()
}

func TestBrokenProjectFileStopsEveryCommandThatReadsIt(t *testing.T) {
	const pick = "\n  Or pass --server to choose a server without this file."
	for _, tt := range []struct {
		name    string
		content string
		message func(path string) string
	}{
		{"not JSON", "{broken", func(path string) string {
			return ".dcs.json is not valid JSON (line 1, column 2). Nothing was run.\n\n  File: " + path + "\n  Fix the file, or run 'dcs init' to write it again."
		}},
		{"error on a later line", "{\n  \"server_id\": \"a\",\n}", func(path string) string {
			return ".dcs.json is not valid JSON (line 3, column 1). Nothing was run.\n\n  File: " + path + "\n  Fix the file, or run 'dcs init' to write it again."
		}},
		{"empty", "", func(path string) string {
			return ".dcs.json is not valid JSON (line 1, column 1). Nothing was run.\n\n  File: " + path + "\n  Fix the file, or run 'dcs init' to write it again."
		}},
		{"wrong type", `{"server_id": 5}`, func(path string) string {
			return "server_id in .dcs.json must be text. Nothing was run.\n\n  File: " + path + "\n  Fix the file, or run 'dcs init' to write it again."
		}},
		{"not an object", `["a"]`, func(path string) string {
			return ".dcs.json must be a JSON object. Nothing was run.\n\n  File: " + path + "\n  Fix the file, or run 'dcs init' to write it again."
		}},
	} {
		for _, words := range append(append([][]string{}, serverCommands...), linkedOnlyCommands...) {
			t.Run(tt.name+"/"+words[0]+"_"+words[len(words)-1], func(t *testing.T) {
				log, _ := serveCLI(t, http.NotFoundHandler())
				want := tt.message(writeProjectFile(t, tt.content))
				root := NewRootCmd()
				cmd, _, err := root.Find(words)
				require.NoError(t, err)
				if cmd.Flags().Lookup(serverFlagName) != nil {
					want += pick
				}

				_, _, err = runCLI(t, root, words...)

				require.Error(t, err)
				assert.Equal(t, want, printed(err))
				assert.Empty(t, log.all())
			})
		}
	}
}

func TestUnreadableProjectFileStopsTheCommand(t *testing.T) {
	for _, tt := range []struct {
		name    string
		prepare func(t *testing.T)
	}{
		{"directory", func(t *testing.T) { require.NoError(t, os.Mkdir(projectFile, 0o700)) }},
		{"link to nothing", func(t *testing.T) {
			if runtime.GOOS == "windows" {
				t.Skip("symbolic links need a privilege on Windows")
			}
			require.NoError(t, os.Symlink("missing-target", projectFile))
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			log, _ := serveCLI(t, http.NotFoundHandler())
			tt.prepare(t)

			_, _, err := runCLI(t, NewRootCmd(), "firewall", "list")

			require.Error(t, err)
			assert.Contains(t, printed(err), "Cannot read .dcs.json: ")
			assert.Contains(t, printed(err), ". Nothing was run.\n\n  File: ")
			assert.Contains(t, printed(err), "\n  Check that it is a file you can read, then try again.\n  Or pass --server to choose a server without this file.")
			assert.Empty(t, log.all())
		})
	}
}

func TestExplicitServerDoesNotNeedTheProjectFile(t *testing.T) {
	log, _ := serveCLI(t, http.NotFoundHandler())
	writeProjectFile(t, "{broken")

	_, _, err := runCLI(t, NewRootCmd(), "firewall", "list", "--server", "web-1")

	require.Error(t, err)
	assert.NotContains(t, err.Error(), ".dcs.json")
	assert.Equal(t, []string{"GET " + client.PathServers}, log.all())
}

func TestMissingProjectFileUsesTheDefaultServer(t *testing.T) {
	log, _ := serveCLI(t, http.NotFoundHandler())

	_, _, err := runCLI(t, NewRootCmd(), "firewall", "list")

	require.Error(t, err)
	assert.Equal(t, []string{"GET " + client.PathFirewall("srv-default")}, log.all())
}

func TestLinkedServerStillWinsOverTheDefault(t *testing.T) {
	log, _ := serveCLI(t, http.NotFoundHandler())
	writeProjectFile(t, `{"server_id":"srv-linked"}`)

	_, _, err := runCLI(t, NewRootCmd(), "firewall", "list")

	require.Error(t, err)
	assert.Equal(t, []string{"GET " + client.PathFirewall("srv-linked")}, log.all())
}

func TestUnlinkedProjectCommandsAskForInit(t *testing.T) {
	for _, words := range [][]string{{"deploy"}, {"env", "list"}} {
		log, _ := serveCLI(t, http.NotFoundHandler())

		_, _, err := runCLI(t, NewRootCmd(), words...)

		assert.ErrorIs(t, err, client.ErrNoProjectConfig, words)
		assert.Empty(t, log.all(), words)
	}
}
