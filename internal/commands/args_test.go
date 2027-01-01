package commands

import (
	"net/http"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var strayWords = []string{"stray-one", "stray-two", "stray-three"}

func TestEveryRunnableCommandHasAnArgsRule(t *testing.T) {
	root := NewRootCmd()
	root.InitDefaultHelpCmd()
	commands := runnableCommands(root)
	require.GreaterOrEqual(t, len(commands), 80, "the walk must reach the whole tree")

	for _, cmd := range commands {
		t.Run(cmd.CommandPath(), func(t *testing.T) {
			require.NotNil(t, cmd.Args, "set Args on this command")
			assert.Error(t, cmd.ValidateArgs(strayWords), "the rule accepts words the command does not use")
		})
	}

	_, _, err := root.Find([]string{strayWords[0]})
	assert.Error(t, err, "the root command relies on cobra's own unknown command rule")
}

func TestStrayArgumentSendsNoRequest(t *testing.T) {
	root := NewRootCmd()
	root.InitDefaultHelpCmd()
	for _, cmd := range runnableCommands(root) {
		words := commandWords(cmd)
		t.Run(cmd.CommandPath(), func(t *testing.T) {
			log, _ := serveCLI(t, http.NotFoundHandler())
			fresh := NewRootCmd()
			var prepared bool
			watch := func(c *cobra.Command) {
				if inner := c.PersistentPreRunE; inner != nil {
					c.PersistentPreRunE = func(c *cobra.Command, args []string) error {
						prepared = true
						return inner(c, args)
					}
				}
			}
			watch(fresh)
			for _, child := range fresh.Commands() {
				watch(child)
			}

			_, _, err := runCLI(t, fresh, append(words, strayWords...)...)

			assert.Error(t, err)
			assert.Empty(t, log.all())
			assert.False(t, prepared, "the version check starts before the run, so the rule must reject first")
		})
	}
}

func TestStrayArgumentMessage(t *testing.T) {
	const ran = "Nothing was run.\n\n  "
	server := func(word, command string) string {
		return `Unexpected argument "` + word + `". ` + ran + "If " + word + " is a server name or ID, run:\n  " + command
	}
	help := func(word, path string) string {
		return `Unexpected argument "` + word + `". ` + ran + "Run '" + path + " --help' to see what it accepts."
	}
	branch := func(word, command string) string {
		return `Unexpected argument "` + word + `". Nothing was deployed.` + "\n\n  To deploy the " + word + " branch, run:\n  " + command
	}
	for _, tt := range []struct {
		name string
		args []string
		want string
	}{
		{"word only", []string{"firewall", "list", "web-1"}, server("web-1", "dcs firewall list --server web-1")},
		{"flag after the word", []string{"firewall", "toggle", "web-1", "--disable"}, server("web-1", "dcs firewall toggle --server web-1 --disable")},
		{"flag before the word", []string{"firewall", "toggle", "--disable", "web-1"}, server("web-1", "dcs firewall toggle --disable --server web-1")},
		{"global flag before the command", []string{"--no-color", "firewall", "list", "web-1"}, server("web-1", "dcs --no-color firewall list --server web-1")},
		{"alias kept as typed", []string{"fw", "ls", "web-1"}, server("web-1", "dcs fw ls --server web-1")},
		{"flags on both sides", []string{"firewall", "toggle", "--enable", "web-1", "--no-color"}, server("web-1", "dcs firewall toggle --enable --server web-1 --no-color")},
		{"flag with equals", []string{"firewall", "list", "--theme=dark", "web-1"}, server("web-1", "dcs firewall list --theme=dark --server web-1")},
		{"word equal to a flag value", []string{"firewall", "list", "--theme", "dark", "dark"}, server("dark", "dcs firewall list --theme dark --server dark")},
		{"word equal to an equals value", []string{"firewall", "list", "--output=json", "json"}, server("json", "dcs firewall list --output=json --server json")},
		{"word equal to a shorthand value", []string{"logs", "-o", "json", "json", "-f"}, server("json", "dcs logs -o json --server json -f")},
		{"word needs quoting", []string{"firewall", "list", "my server"}, server("my server", "dcs firewall list --server 'my server'")},
		{"word with a quote", []string{"firewall", "list", "bob's"}, server("bob's", `dcs firewall list --server 'bob'\''s'`)},
		{"word with shell syntax", []string{"firewall", "list", "$(reboot)"}, server("$(reboot)", `dcs firewall list --server '$(reboot)'`)},
		{"flag values keep their quoting", []string{"firewall", "list", "--output=a b", "web-1"}, server("web-1", "dcs firewall list --output='a b' --server web-1")},
		{"flag that could hold a secret", []string{"firewall", "add", "--comment", "x", "web-1"}, help("web-1", "dcs firewall add")},
		{"equals form of a withheld flag", []string{"cron", "create", "--schedule=* * * * *", "web-1"}, help("web-1", "dcs cron create")},
		{"after a used argument", []string{"firewall", "rm", "3", "web-1"}, server("web-1", "dcs firewall rm 3 --server web-1")},
		{"stray repeats the used argument", []string{"software", "install", "node", "node"}, server("node", "dcs software install node --server node")},
		{"server already given", []string{"firewall", "list", "--server", "web-1", "web-2"}, help("web-2", "dcs firewall list")},
		{"several extras name the first", []string{"firewall", "list", "web-1", "web-2"}, help("web-1", "dcs firewall list")},
		{"word after the terminator", []string{"firewall", "list", "--", "web-1"}, help("web-1", "dcs firewall list")},
		{"no server flag", []string{"logout", "staging"}, help("staging", "dcs logout")},
		{"api key is not echoed", []string{"login", "dcs_fixture_value"}, help("dcs_…", "dcs login")},
		{"api key is not offered as a server", []string{"firewall", "list", "dcs_fixture_value"}, help("dcs_…", "dcs firewall list")},
		{"exact count", []string{"db", "delete", "shop", "web-1"}, server("web-1", "dcs db delete shop --server web-1")},
		{"group help with more words", []string{"firewall", "help", "toggle"}, help("toggle", "dcs firewall")},
		{"help topic with more words", []string{"help", "firewall", "stray"}, help("stray", "dcs help")},
		{"deploy", []string{"deploy", "staging"}, branch("staging", "dcs deploy --branch staging")},
		{"deploy keeps flags", []string{"deploy", "--json", "staging"}, branch("staging", "dcs deploy --json --branch staging")},
		{"deploy with a branch already", []string{"deploy", "--branch", "main", "staging"}, help("staging", "dcs deploy")},
		{"deploy with two words", []string{"deploy", "staging", "now"}, help("staging", "dcs deploy")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			log, _ := serveCLI(t, http.NotFoundHandler())

			stdout, _, err := runCLI(t, NewRootCmd(), tt.args...)

			require.EqualError(t, err, tt.want)
			assert.Empty(t, stdout)
			assert.Empty(t, log.all())
		})
	}
}

func TestRulesStillAcceptWhatCommandsUse(t *testing.T) {
	root := NewRootCmd()
	root.InitDefaultHelpCmd()
	for _, words := range [][]string{
		{"ssh", "web-1"}, {"open", "billing"}, {"storage", "ls", "uploads/"}, {"software", "install", "node"},
		{"config", "set", "api_url", "http://localhost"}, {"env", "set", "A=1", "B="}, {"completion", "zsh"},
		{"help", "firewall", "toggle"}, {"sites", "rollback", "example.com", "abc"},
	} {
		cmd, rest, err := root.Find(words)
		require.NoError(t, err, words)
		assert.NoError(t, cmd.ValidateArgs(rest), words)
	}
}
