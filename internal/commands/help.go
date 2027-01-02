package commands

import (
	"regexp"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dilmune/dcs-cli/internal/ui"
)

const usageTemplate = `{{heading "Usage"}}{{if .Runnable}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} [command]{{end}}{{if gt (len .Aliases) 0}}

{{heading "Aliases"}}
  {{.NameAndAliases}}{{end}}{{if .HasExample}}

{{heading "Examples"}}
{{.Example}}{{end}}{{if .HasAvailableSubCommands}}{{$cmds := .Commands}}{{if eq (len .Groups) 0}}

{{heading "Available Commands"}}{{range $cmds}}{{if (or .IsAvailableCommand (eq .Name "help"))}}
  {{rpad .Name .NamePadding }} {{describe .Short}}{{end}}{{end}}{{else}}{{range $group := .Groups}}

{{heading .Title}}{{range $cmds}}{{if (and (eq .GroupID $group.ID) (or .IsAvailableCommand (eq .Name "help")))}}
  {{rpad .Name .NamePadding }} {{describe .Short}}{{end}}{{end}}{{end}}{{if not .AllChildCommandsHaveGroup}}

{{heading "Additional Commands"}}{{range $cmds}}{{if (and (eq .GroupID "") (or .IsAvailableCommand (eq .Name "help")))}}
  {{rpad .Name .NamePadding }} {{describe .Short}}{{end}}{{end}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

{{heading "Flags"}}
{{flags .LocalFlags.FlagUsages}}{{end}}{{if .HasAvailableInheritedFlags}}

{{heading "Global Flags"}}
{{flags .InheritedFlags.FlagUsages}}{{end}}{{if .HasHelpSubCommands}}

{{heading "Additional help topics"}}{{range .Commands}}{{if .IsAdditionalHelpTopicCommand}}
  {{rpad .CommandPath .CommandPathPadding}} {{describe .Short}}{{end}}{{end}}{{end}}{{if .HasAvailableSubCommands}}

{{describe (printf "Use \"%s [command] --help\" for more information about a command." .CommandPath)}}{{end}}
`

var flagUsage = regexp.MustCompile(`^( +(?:-\S, )?--\S+(?: \S+)?)( {2,})(\S.*)$`)

func describeFlags(usages string) string {
	lines := strings.Split(strings.TrimRight(usages, " \n"), "\n")
	for i, line := range lines {
		if parts := flagUsage.FindStringSubmatch(line); parts != nil {
			lines[i] = parts[1] + parts[2] + ui.Muted.Render(parts[3])
		}
	}
	return strings.Join(lines, "\n")
}

func styleHelp(root *cobra.Command, startUI func()) {
	cobra.AddTemplateFunc("heading", func(text string) string { return ui.Bold.Render(text) })
	cobra.AddTemplateFunc("describe", func(text string) string { return ui.Muted.Render(text) })
	cobra.AddTemplateFunc("flags", describeFlags)
	root.SetUsageTemplate(usageTemplate)
	printHelp := root.HelpFunc()
	root.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		startUI()
		printHelp(cmd, args)
	})
}

func helpTheme(theme string) string {
	if validateTheme(theme) != nil {
		return string(ui.ModeAuto)
	}
	return theme
}
