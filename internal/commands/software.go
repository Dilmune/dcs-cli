package commands

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"

	"github.com/dilmune/dcs-cli/internal/client"
	"github.com/dilmune/dcs-cli/internal/ui"
)

func newSoftwareCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "software",
		Aliases: []string{"sw"},
		Short:   "Manage server software",
	}

	cmd.AddCommand(newSoftwareInstallCmd())
	cmd.AddCommand(newSoftwareUninstallCmd())
	cmd.AddCommand(newSoftwareListCmd())

	return cmd
}

const apiCodePrerequisiteMissing = "SOFTWARE_PREREQUISITE_MISSING"

type installSoftwareResult struct {
	Queued []string `json:"queued"`
}

func newSoftwareInstallCmd() *cobra.Command {
	var (
		serverFlag        string
		version           string
		withPrerequisites bool
	)

	cmd := &cobra.Command{
		Use:     "install [software]",
		Short:   "Install software on a server",
		Example: "  dcs software install\n  dcs software install node --version 20\n  dcs software install redis --server web-1",
		Args:    maxArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireAuth(); err != nil {
				return fmt.Errorf("auth: %w", err)
			}

			serverID, err := getServerID(serverFlag)
			if err != nil {
				return fmt.Errorf("getServerID: %w", err)
			}

			var name string
			if len(args) > 0 {
				name = args[0]
			} else {
				softwareOptions := []huh.Option[string]{
					huh.NewOption("Node.js", "node"),
					huh.NewOption("PHP", "php"),
					huh.NewOption("Python", "python"),
					huh.NewOption("Go", "go"),
					huh.NewOption("Ruby", "ruby"),
					huh.NewOption("Java", "java"),
					huh.NewOption("Rust", "rust"),
					huh.NewOption("Deno", "deno"),
					huh.NewOption(".NET", "dotnet"),
					huh.NewOption("Bun", "bun"),
					huh.NewOption("MySQL", "mysql"),
					huh.NewOption("PostgreSQL", "postgres"),
					huh.NewOption("Redis", "redis"),
					huh.NewOption("MariaDB", "mariadb"),
					huh.NewOption("MongoDB", "mongodb"),
					huh.NewOption("SQLite", "sqlite"),
					huh.NewOption("Memcached", "memcached"),
					huh.NewOption("Docker", "docker"),
					huh.NewOption("Composer", "composer"),
					huh.NewOption("NPM", "npm"),
					huh.NewOption("Supervisor", "supervisor"),
					huh.NewOption("Certbot (Let's Encrypt)", "certbot"),
					huh.NewOption("Fail2Ban", "fail2ban"),
					huh.NewOption("PM2", "pm2"),
					huh.NewOption("Nginx (web server for sites)", "nginx"),
				}

				name, err = ui.SelectOption("Select software to install", softwareOptions)
				if err != nil {
					return fmt.Errorf("SelectOption: %w", ui.ExplainNonInteractive(err, "Name the software to install, for example 'dcs software install node'."))
				}
			}

			body := map[string]any{"software": name}
			if version != "" {
				body["version"] = version
			}
			if withPrerequisites {
				body["with_prerequisites"] = true
			}

			var result installSoftwareResult
			err = ui.RunWithSpinner(fmt.Sprintf("Installing %s...", name), func() error {
				resp, err := apiClient.Post(context.Background(), client.PathServerInstallSoftware(serverID), body)
				if err != nil {
					return fmt.Errorf("install: %w", withPrerequisitesSuggestion(err))
				}
				if len(resp.Data) > 0 {
					if result, err = client.Decode[installSoftwareResult](resp); err != nil {
						return fmt.Errorf("install: %w", err)
					}
				}
				return nil
			})
			if err != nil {
				return fmt.Errorf("Errorf: %w", err)
			}

			if len(result.Queued) > 1 {
				ui.PrintSuccess(fmt.Sprintf("Installs enqueued in this order, each after the one before it succeeds: %s. Run 'dcs servers events' to track progress.",
					strings.Join(result.Queued, ", ")))
				return nil
			}
			ui.PrintSuccess(fmt.Sprintf("Installation of %s enqueued. Run 'dcs servers events' to track progress.", name))
			return nil
		},
	}

	addServerFlag(cmd, &serverFlag)
	cmd.Flags().StringVar(&version, "version", "", "Software version to install")
	cmd.Flags().BoolVar(&withPrerequisites, "with-prerequisites", false,
		"Also install the software it needs and the server lacks, first and in order (for example Docker before Ollama). Node.js and PHP need a version, so install those yourself")
	return cmd
}

func withPrerequisitesSuggestion(err error) error {
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != apiCodePrerequisiteMissing {
		return err
	}
	details, _ := apiErr.Details.(map[string]any)
	items, _ := details["plan"].([]any)
	plan := make([]string, 0, len(items))
	for _, item := range items {
		if software, ok := item.(string); ok {
			plan = append(plan, software)
		}
	}
	if len(plan) == 0 {
		return err
	}
	return &client.CLIError{
		Message:    apiErr.Message,
		Suggestion: fmt.Sprintf("Run it again with --with-prerequisites to install %s in that order.", strings.Join(plan, ", then ")),
		Err:        err,
	}
}

func newSoftwareUninstallCmd() *cobra.Command {
	var (
		serverFlag string
		force      bool
	)

	cmd := &cobra.Command{
		Use:     "uninstall <software>",
		Aliases: []string{"remove"},
		Short:   "Uninstall software from a server",
		Example: "  dcs software uninstall redis\n  dcs software uninstall redis --force",
		Args:    exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireAuth(); err != nil {
				return fmt.Errorf("auth: %w", err)
			}

			name := args[0]

			serverID, err := getServerID(serverFlag)
			if err != nil {
				return fmt.Errorf("getServerID: %w", err)
			}

			if !force {
				confirmed, err := confirmForceable(fmt.Sprintf("Uninstall %s from this server?", ui.Bold.Render(name)))
				if err != nil {
					return fmt.Errorf("confirm: %w", err)
				}
				if !confirmed {
					return nil
				}
			}

			err = ui.RunWithSpinner(fmt.Sprintf("Uninstalling %s...", name), func() error {
				_, err := apiClient.Post(context.Background(), client.PathServerUninstallSoftware(serverID), map[string]string{
					"software": name,
				})
				if err != nil {
					return fmt.Errorf("uninstall: %w", err)
				}
				return nil
			})
			if err != nil {
				return fmt.Errorf("Errorf: %w", err)
			}

			ui.PrintSuccess(fmt.Sprintf("Uninstall of %s enqueued.", name))
			return nil
		},
	}

	addServerFlag(cmd, &serverFlag)
	cmd.Flags().BoolVarP(&force, "force", "f", false, "Skip confirmation")
	return cmd
}

func newSoftwareListCmd() *cobra.Command {
	var serverFlag string

	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List installed software on a server",
		Example: "  dcs software list\n  dcs software list --server web-1",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireAuth(); err != nil {
				return fmt.Errorf("auth: %w", err)
			}

			serverID, err := getServerID(serverFlag)
			if err != nil {
				return fmt.Errorf("getServerID: %w", err)
			}

			resp, err := apiClient.Get(context.Background(), client.PathServer(serverID), nil)
			if err != nil {
				return fmt.Errorf("fetch: %w", err)
			}

			software, err := client.Decode[serverSoftware](resp)
			if err != nil {
				return fmt.Errorf("decode response: %w", err)
			}

			if jsonOutput {
				ui.PrintJSON(software.names())
				return nil
			}

			packages := software.packages()
			if len(packages) == 0 {
				fmt.Println()
				ui.PrintInfo("No software installed. Run 'dcs software install' to add some.")
				fmt.Println()
				return nil
			}

			fmt.Println()
			for _, pkg := range packages {
				fmt.Printf("  %s %s\n", ui.Success.Render("*"), pkg.label())
			}
			fmt.Println()
			return nil
		},
	}

	addServerFlag(cmd, &serverFlag)
	return cmd
}

const (
	softwarePHP      = "php"
	softwareNode     = "node"
	softwareMySQL    = "mysql"
	softwarePostgres = "postgres"
	softwareRedis    = "redis"
)

type serverSoftware struct {
	Installed       map[string]any `json:"installedSoftware"`
	PHPVersions     []string       `json:"phpVersions"`
	NodeVersion     string         `json:"nodeVersion"`
	InstallMySQL    bool           `json:"installMySQL"`
	InstallPostgres bool           `json:"installPostgres"`
	InstallRedis    bool           `json:"installRedis"`
}

type installedPackage struct {
	name    string
	version string
}

func (p installedPackage) label() string {
	return strings.TrimSpace(p.name + " " + p.version)
}

func (s serverSoftware) packages() []installedPackage {
	var packages []installedPackage
	for _, version := range s.PHPVersions {
		packages = append(packages, installedPackage{name: softwarePHP, version: version})
	}
	if s.NodeVersion != "" {
		packages = append(packages, installedPackage{name: softwareNode, version: s.NodeVersion})
	}
	for name, installed := range map[string]bool{softwareMySQL: s.InstallMySQL, softwarePostgres: s.InstallPostgres, softwareRedis: s.InstallRedis} {
		if installed {
			packages = append(packages, installedPackage{name: name})
		}
	}
	for name, value := range s.Installed {
		switch value := value.(type) {
		case bool:
			if value {
				packages = append(packages, installedPackage{name: name})
			}
		case string:
			if value != "" {
				packages = append(packages, installedPackage{name: name, version: value})
			}
		}
	}
	slices.SortFunc(packages, func(a, b installedPackage) int {
		return strings.Compare(a.label(), b.label())
	})
	return packages
}

func (s serverSoftware) names() []string {
	names := []string{}
	for _, pkg := range s.packages() {
		if !slices.Contains(names, pkg.name) {
			names = append(names, pkg.name)
		}
	}
	return names
}
