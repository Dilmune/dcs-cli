package commands

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dilmune/dcs-cli/internal/client"
	"github.com/dilmune/dcs-cli/internal/ui"
)

func newEnvCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "env",
		Short: "Manage environment variables",
	}

	cmd.AddCommand(newEnvListCmd())
	cmd.AddCommand(newEnvGetCmd())
	cmd.AddCommand(newEnvSetCmd())
	cmd.AddCommand(newEnvRmCmd())

	return cmd
}

func getProjectContext() (serverID, siteID string, err error) {
	pc, err := linkedProject()
	if err != nil {
		return "", "", err
	}
	if pc.ServerID == "" || pc.SiteID == "" {
		return "", "", client.ErrNoProjectConfig
	}
	return pc.ServerID, pc.SiteID, nil
}

func variableNotFound(name string) error {
	return &client.CLIError{Message: fmt.Sprintf(messageVariableNotFound, name), Suggestion: hintVariableNotFound}
}

func decodeEnvironment(resp *client.APIResponse) (map[string]string, error) {
	result, err := client.Decode[struct {
		Vars map[string]*string `json:"vars"`
	}](resp)
	if err != nil {
		return nil, fmt.Errorf("decode environment: %w", err)
	}
	if result.Vars == nil {
		return nil, client.UnreadableReply(errors.New("environment response is missing vars"))
	}
	vars := make(map[string]string, len(result.Vars))
	for key, value := range result.Vars {
		if value == nil {
			return nil, client.UnreadableReply(errors.New("environment response contains a null value"))
		}
		vars[key] = *value
	}
	return vars, nil
}

func fetchEnvironment(ctx context.Context, serverID, siteID string) (map[string]string, error) {
	resp, err := apiClient.Get(ctx, client.PathSiteEnv(serverID, siteID), nil)
	if err != nil {
		return nil, fmt.Errorf("fetch environment: %w", err)
	}
	return decodeEnvironment(resp)
}

func newEnvListCmd() *cobra.Command {
	var showValues bool
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List environment variables",
		Example: "  dcs env list\n  dcs env list --show-values",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireAuth(); err != nil {
				return fmt.Errorf("auth: %w", err)
			}

			serverID, siteID, err := getProjectContext()
			if err != nil {
				return fmt.Errorf("read project: %w", err)
			}

			resp, err := apiClient.Get(context.Background(), client.PathSiteEnv(serverID, siteID), nil)
			if err != nil {
				return fmt.Errorf("fetch: %w", err)
			}

			if jsonOutput {
				ui.PrintJSONRaw(resp.Data)
				return nil
			}

			envVars, err := decodeEnvironment(resp)
			if err != nil {
				return fmt.Errorf("decode response: %w", err)
			}

			if len(envVars) == 0 {
				ui.PrintInfo("No environment variables set.")
				return nil
			}

			fmt.Println()
			for _, k := range slices.Sorted(maps.Keys(envVars)) {
				v := envVars[k]
				if !showValues {
					v = ui.Muted.Render(concealedValue(v))
				}
				fmt.Printf("  %s=%s\n", ui.Bold.Render(k), v)
			}
			if !showValues && hasHiddenValue(envVars) {
				fmt.Printf("\n  %s\n", ui.Muted.Render(hintHiddenValues))
			}
			fmt.Println()
			return nil
		},
	}
	cmd.Flags().BoolVar(&showValues, "show-values", false, "Show full values")
	return cmd
}

func concealedValue(value string) string {
	if value == "" {
		return valueEmpty
	}
	return valueHidden
}

func hasHiddenValue(vars map[string]string) bool {
	for _, value := range vars {
		if value != "" {
			return true
		}
	}
	return false
}

func newEnvGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "get <KEY>",
		Short:   "Get a single environment variable",
		Example: "  dcs env get DATABASE_URL",
		Args:    exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireAuth(); err != nil {
				return fmt.Errorf("auth: %w", err)
			}

			serverID, siteID, err := getProjectContext()
			if err != nil {
				return fmt.Errorf("read project: %w", err)
			}

			envVars, err := fetchEnvironment(cmd.Context(), serverID, siteID)
			if err != nil {
				return fmt.Errorf("decode response: %w", err)
			}

			key := args[0]
			if val, ok := envVars[key]; ok {
				if jsonOutput {
					ui.PrintJSON(map[string]string{key: val})
					return nil
				}
				fmt.Println(val)
			} else {
				return variableNotFound(key)
			}
			return nil
		},
	}
}

func newEnvSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set KEY=VALUE [KEY2=VALUE2...]",
		Short: "Set environment variables",
		Example: `  dcs env set DATABASE_URL=postgres://localhost/mydb
  dcs env set API_KEY=secret NODE_ENV=production`,
		Args: environmentAssignments,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireAuth(); err != nil {
				return fmt.Errorf("auth: %w", err)
			}

			serverID, siteID, err := getProjectContext()
			if err != nil {
				return fmt.Errorf("read project: %w", err)
			}

			updates := make(map[string]string)
			for _, arg := range args {
				key, value, _ := strings.Cut(arg, environmentAssign)
				updates[key] = value
			}

			err = ui.RunWithSpinner("Updating environment variables...", func() error {
				vars, err := fetchEnvironment(cmd.Context(), serverID, siteID)
				if err != nil {
					return fmt.Errorf("read existing variables: %w", err)
				}
				for key, value := range updates {
					vars[key] = value
				}
				_, err = apiClient.Put(cmd.Context(), client.PathSiteEnv(serverID, siteID), map[string]map[string]string{"vars": vars})
				if err != nil {
					return fmt.Errorf("update: %w", err)
				}
				return nil
			})
			if err != nil {
				return fmt.Errorf("update environment variables: %w", err)
			}

			if jsonOutput {
				ui.PrintJSON(map[string]int{"updated": len(updates)})
				return nil
			}
			ui.PrintSuccess(fmt.Sprintf("Set %d environment variable(s).", len(updates)))
			return nil
		},
	}
}

func newEnvRmCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "rm <KEY>",
		Short:   "Remove an environment variable",
		Example: "  dcs env rm DATABASE_URL",
		Args:    exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireAuth(); err != nil {
				return fmt.Errorf("auth: %w", err)
			}

			serverID, siteID, err := getProjectContext()
			if err != nil {
				return fmt.Errorf("read project: %w", err)
			}

			err = ui.RunWithSpinner("Removing environment variable...", func() error {
				vars, err := fetchEnvironment(cmd.Context(), serverID, siteID)
				if err != nil {
					return fmt.Errorf("read existing variables: %w", err)
				}
				if _, ok := vars[args[0]]; !ok {
					return variableNotFound(args[0])
				}
				delete(vars, args[0])
				_, err = apiClient.Put(cmd.Context(), client.PathSiteEnv(serverID, siteID), map[string]map[string]string{"vars": vars})
				if err != nil {
					return fmt.Errorf("update: %w", err)
				}
				return nil
			})
			if err != nil {
				return fmt.Errorf("remove environment variable: %w", err)
			}

			if jsonOutput {
				ui.PrintJSON(map[string]string{"removed": args[0]})
				return nil
			}
			ui.PrintSuccess(fmt.Sprintf("Removed %s.", args[0]))
			return nil
		},
	}
}
