package commands

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/dilmune/dcs-cli/internal/client"
	"github.com/dilmune/dcs-cli/internal/config"
	"github.com/dilmune/dcs-cli/internal/ui"
)

func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Manage CLI configuration",
	}

	cmd.AddCommand(newConfigViewCmd())
	cmd.AddCommand(newConfigSetCmd())
	cmd.AddCommand(newConfigPathCmd())
	cmd.AddCommand(newConfigKeychainCmd())

	return cmd
}

func showsSavedUser(settings *config.Config) bool {
	return settings.User != nil && settings.IsSavedAccountActive()
}

func newConfigViewCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "view",
		Aliases: []string{"show"},
		Short:   "Show current configuration",
		Example: "  dcs config view\n  dcs config view --json",
		Args:    noArgs,
		Run: func(cmd *cobra.Command, args []string) {
			if jsonOutput {
				safe := map[string]any{
					"api_url":           cfg.ActiveAPIURL(),
					"authenticated":     cfg.IsAuthenticated(),
					"config_path":       config.FilePath(),
					"default_server_id": cfg.DefaultServerID,
					"use_keychain":      cfg.UseKeychain,
				}
				if showsSavedUser(cfg) {
					safe["user"] = cfg.User
				}
				ui.PrintJSON(safe)
				return
			}

			ui.PrintSection("Configuration")
			ui.PrintKeyValue("Config file", config.FilePath())
			ui.PrintKeyValue("API URL", cfg.ActiveAPIURL())
			if masked := ui.MaskSecret(cfg.ActiveAPIKey()); cfg.IsAuthenticated() && masked != "" {
				ui.PrintKeyValue("API key", masked)
			} else if cfg.IsAuthenticated() {
				ui.PrintKeyValue("API key", "***")
			} else {
				ui.PrintKeyValue("API key", ui.Muted.Render("not set"))
			}
			if showsSavedUser(cfg) {
				ui.PrintKeyValue("User", cfg.User.AccountLine())
			}
			if cfg.DefaultServerID != "" {
				ui.PrintKeyValue("Default server", cfg.DefaultServerID)
			}
			if cfg.UseKeychain {
				ui.PrintKeyValue("Keychain", ui.Success.Render("enabled"))
			}
			fmt.Println()
		},
	}
}

func newConfigSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "set <key> <value>",
		Short:   "Set a configuration value",
		Long:    "Available keys: api_url, default_server_id",
		Example: "  dcs config set default_server_id srv_abc123\n  dcs config set api_url http://localhost:8080",
		Args:    exactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			key, value := args[0], args[1]

			switch key {
			case "api_url":
				cfg.APIURL = value
			case "default_server_id":
				cfg.DefaultServerID = value
			default:
				return &client.CLIError{Message: fmt.Sprintf("Unknown config key: %s", key), Suggestion: "Available: api_url, default_server_id"}
			}

			if err := cfg.Save(); err != nil {
				return fmt.Errorf("save config: %w", err)
			}

			ui.PrintSuccess(fmt.Sprintf("Set %s = %s", key, value))
			return nil
		},
	}
}

func newConfigPathCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "path",
		Short:   "Show config file path",
		Example: "  dcs config path",
		Args:    noArgs,
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Println(config.FilePath())
		},
	}
}

func newConfigKeychainCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "keychain",
		Short: "Manage OS keychain integration",
	}

	cmd.AddCommand(&cobra.Command{
		Use:     "enable",
		Short:   "Store API key in OS keychain instead of config file",
		Example: "  dcs config keychain enable",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if cfg.APIKey == "" {
				return &client.CLIError{Message: messageLogin, Suggestion: hintLogin}
			}

			cfg.UseKeychain = true
			if err := cfg.Save(); err != nil {
				return fmt.Errorf("save config: %w", err)
			}

			ui.PrintSuccess("Keychain enabled. API key moved to OS keychain.")
			return nil
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:     "disable",
		Short:   "Store API key in config file instead of OS keychain",
		Example: "  dcs config keychain disable",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg.UseKeychain = false

			if err := cfg.Save(); err != nil {
				return fmt.Errorf("save config: %w", err)
			}

			_ = config.DeleteFromKeychain()

			ui.PrintSuccess("Keychain disabled. API key stored in config file.")
			return nil
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:     "status",
		Short:   "Show keychain status",
		Example: "  dcs config keychain status",
		Args:    noArgs,
		Run: func(cmd *cobra.Command, args []string) {
			if cfg.UseKeychain {
				ui.PrintKeyValue("Keychain", ui.Success.Render("enabled"))
				if _, err := config.LoadFromKeychain(); err == nil {
					ui.PrintKeyValue("Key stored", ui.Success.Render("yes"))
				} else {
					ui.PrintKeyValue("Key stored", ui.Error.Render("no"))
				}
			} else {
				ui.PrintKeyValue("Keychain", ui.Muted.Render("disabled"))
			}
			fmt.Fprintln(ui.HumanOutput())
		},
	})

	return cmd
}
