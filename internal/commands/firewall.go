package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/dilmune/dcs-cli/internal/client"
	"github.com/dilmune/dcs-cli/internal/ui"
)

type FirewallStatus struct {
	Enabled bool           `json:"enabled"`
	Rules   []FirewallRule `json:"rules"`
	Partial bool           `json:"partial,omitempty"`
}

type FirewallRule struct {
	Number    int    `json:"number"`
	Action    string `json:"action"`
	Direction string `json:"direction"`
	To        string `json:"to"`
	From      string `json:"from"`
	Comment   string `json:"comment"`
	Protected bool   `json:"protected"`
}

type createFirewallRuleRequest struct {
	Action   string `json:"action"`
	Port     string `json:"port"`
	Protocol string `json:"protocol"`
	FromIP   string `json:"fromIp,omitempty"`
	Comment  string `json:"comment,omitempty"`
}

const (
	firewallProtocolBoth     = "both"
	firewallDirectionInbound = "IN"
	firewallSourceAnywhere   = "Anywhere"
	firewallActionAllow      = "ALLOW"
	firewallActionLimit      = "LIMIT"
	firewallActionDeny       = "DENY"
	firewallIPv6Marker       = "(v6)"
)

func (r createFirewallRuleRequest) destination() string {
	if r.Protocol == firewallProtocolBoth {
		return r.Port
	}
	return r.Port + "/" + r.Protocol
}

func (r createFirewallRuleRequest) isSavedAs(rule FirewallRule) bool {
	return strings.EqualFold(rule.Direction, firewallDirectionInbound) &&
		strings.EqualFold(rule.Action, r.Action) &&
		rule.To == r.destination() &&
		isSameFirewallSource(r.FromIP, rule.From)
}

func (r createFirewallRuleRequest) findIn(status FirewallStatus) (FirewallRule, error) {
	for _, rule := range status.Rules {
		if r.isSavedAs(rule) {
			return rule, nil
		}
	}
	return FirewallRule{}, &client.CLIError{
		Message:    "The server accepted the rule, but the rules it sent back do not show it with the source you asked for.",
		Suggestion: "Run 'dcs firewall list' and check the From column before you rely on this rule.",
	}
}

func (r createFirewallRuleRequest) isBypassedBy(rule FirewallRule) bool {
	return r.FromIP != "" &&
		strings.EqualFold(rule.Direction, firewallDirectionInbound) &&
		rule.letsTrafficIn() &&
		strings.HasPrefix(rule.From, firewallSourceAnywhere) &&
		r.sharesPortWith(rule) &&
		!r.blocksOnlyIPv4Beside(rule)
}

func (r createFirewallRuleRequest) isDeny() bool {
	return strings.EqualFold(r.Action, firewallActionDeny)
}

func (r createFirewallRuleRequest) blocksOnlyIPv4Beside(rule FirewallRule) bool {
	return r.isDeny() && !strings.Contains(r.FromIP, ":") && strings.HasSuffix(rule.From, firewallIPv6Marker)
}

func (r createFirewallRuleRequest) sharesPortWith(rule FirewallRule) bool {
	ports, protocol, hasProtocol := strings.Cut(rule.To, "/")
	if hasProtocol && r.Protocol != firewallProtocolBoth && protocol != r.Protocol {
		return false
	}
	return ports == firewallSourceAnywhere || slices.ContainsFunc(strings.Split(ports, ","), func(port string) bool {
		return portRangesOverlap(port, r.Port)
	})
}

func portRangesOverlap(a, b string) bool {
	firstA, lastA, errA := parsePortRange(a)
	firstB, lastB, errB := parsePortRange(b)
	return errA == nil && errB == nil && firstA <= lastB && firstB <= lastA
}

func parsePortRange(ports string) (first, last int, err error) {
	from, to, isRange := strings.Cut(ports, ":")
	if !isRange {
		to = from
	}
	if first, err = strconv.Atoi(from); err != nil {
		return 0, 0, fmt.Errorf("parse first port: %w", err)
	}
	if last, err = strconv.Atoi(to); err != nil {
		return 0, 0, fmt.Errorf("parse last port: %w", err)
	}
	return first, last, nil
}

func (r FirewallRule) letsTrafficIn() bool {
	return strings.EqualFold(r.Action, firewallActionAllow) || strings.EqualFold(r.Action, firewallActionLimit)
}

func (r FirewallRule) describe() string {
	description := fmt.Sprintf("rule %d (%s %s from %s)", r.Number, r.Action, r.To, r.From)
	if r.Protected {
		return description + ", which keeps SSH open and cannot be removed"
	}
	return description
}

func (s FirewallStatus) listsEveryRule() bool {
	return s.Enabled && !s.Partial
}

func (r createFirewallRuleRequest) warningsAbout(status FirewallStatus) []string {
	var warnings []string
	switch {
	case status.Partial:
		warnings = append(warnings, "The server could not read its rules back, so the saved source is not confirmed. Check it with 'dcs firewall list'.")
	case !status.Enabled:
		warnings = append(warnings, "The firewall is off, so every port is open and the server does not list this rule. Turn it on with 'dcs firewall toggle --enable', then check 'dcs firewall list'.")
	}
	var open []string
	for _, rule := range status.Rules {
		if r.isBypassedBy(rule) {
			open = append(open, rule.describe())
		}
	}
	if len(open) == 0 {
		return warnings
	}
	return append(warnings, r.openRulesWarning(strings.Join(open, "; ")))
}

func (r createFirewallRuleRequest) openRulesWarning(openRules string) string {
	if r.isDeny() {
		return fmt.Sprintf("%s is not fully blocked on port %s. An earlier rule that lets every address in is checked first: %s. The block only works if it comes before every rule listed. Removing a rule closes every port it covers until you add it again.", r.FromIP, r.Port, openRules)
	}
	return fmt.Sprintf("Port %s is still open beyond %s: %s. Adding a limited rule does not close an open one. If you remove a rule, run 'dcs firewall list' again before the next one, because the numbers change.", r.Port, r.FromIP, openRules)
}

func printAddedFirewallRule(req createFirewallRuleRequest, status FirewallStatus) error {
	var saved FirewallRule
	if status.listsEveryRule() {
		var err error
		if saved, err = req.findIn(status); err != nil {
			return err
		}
	}
	ui.PrintSuccess(fmt.Sprintf("Firewall rule added: %s %s/%s", req.Action, req.Port, req.Protocol))
	if status.listsEveryRule() {
		ui.PrintKeyValue("From", saved.From)
		fmt.Println()
	}
	for _, warning := range req.warningsAbout(status) {
		ui.PrintWarningToStderr(warning)
	}
	return nil
}

func printAddedFirewallRuleAsJSON(req createFirewallRuleRequest, status FirewallStatus, answer json.RawMessage) error {
	ui.PrintJSONRaw(answer)
	for _, warning := range req.warningsAbout(status) {
		ui.PrintWarningToStderr(warning)
	}
	if !status.listsEveryRule() {
		return nil
	}
	_, err := req.findIn(status)
	return err
}

func isSameFirewallSource(requested, saved string) bool {
	if requested == "" {
		return strings.HasPrefix(saved, firewallSourceAnywhere)
	}
	want, wantErr := parseFirewallSource(requested)
	got, gotErr := parseFirewallSource(saved)
	return wantErr == nil && gotErr == nil && want == got
}

func parseFirewallSource(source string) (netip.Prefix, error) {
	if addr, err := netip.ParseAddr(source); err == nil {
		return netip.PrefixFrom(addr, addr.BitLen()), nil
	}
	prefix, err := netip.ParsePrefix(source)
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("parse firewall source: %w", err)
	}
	return prefix.Masked(), nil
}

func newFirewallCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "firewall",
		Aliases: []string{"fw"},
		Short:   "Manage server firewall",
	}

	cmd.AddCommand(newFirewallListCmd())
	cmd.AddCommand(newFirewallAddCmd())
	cmd.AddCommand(newFirewallRemoveCmd())
	cmd.AddCommand(newFirewallToggleCmd())

	return cmd
}

func newFirewallListCmd() *cobra.Command {
	var serverFlag string
	cmd := &cobra.Command{
		Use:     "list",
		Aliases: []string{"ls"},
		Short:   "List firewall rules",
		Example: "  dcs firewall list\n  dcs firewall list --server web-1",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireAuth(); err != nil {
				return fmt.Errorf("auth: %w", err)
			}

			serverID, err := getServerID(serverFlag)
			if err != nil {
				return fmt.Errorf("find server: %w", err)
			}

			resp, err := apiClient.Get(context.Background(), client.PathFirewall(serverID), nil)
			if err != nil {
				return fmt.Errorf("fetch: %w", err)
			}

			if jsonOutput {
				ui.PrintJSONRaw(resp.Data)
				return nil
			}

			status, err := client.Decode[FirewallStatus](resp)
			if err != nil {
				return fmt.Errorf("decode response: %w", err)
			}

			fmt.Println()
			firewall := ui.StatusDisabled
			if status.Enabled {
				firewall = ui.StatusEnabled
			}
			ui.PrintKeyValue("Firewall", ui.Status(firewall))

			if len(status.Rules) == 0 {
				fmt.Println()
				ui.PrintInfo("No firewall rules configured.")
				fmt.Println()
				return nil
			}

			headers := []string{"Number", "Action", "To", "From", "Comment"}
			rows := make([][]string, len(status.Rules))
			for i, r := range status.Rules {
				rows[i] = []string{
					strconv.Itoa(r.Number),
					r.Action,
					r.To,
					r.From,
					r.Comment,
				}
			}

			fmt.Println()
			ui.PrintTable(headers, rows)
			return nil
		},
	}
	addServerFlag(cmd, &serverFlag)
	return cmd
}

func newFirewallAddCmd() *cobra.Command {
	var (
		serverFlag string
		port       string
		protocol   string
		action     string
		from       string
		comment    string
	)

	cmd := &cobra.Command{
		Use:     "add",
		Aliases: []string{"create"},
		Short:   "Add a firewall rule",
		Example: "  dcs firewall add --port 443\n  dcs firewall add --port 3306 --from 10.0.0.0/8 --comment 'DB access'",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireAuth(); err != nil {
				return fmt.Errorf("auth: %w", err)
			}

			serverID, err := getServerID(serverFlag)
			if err != nil {
				return fmt.Errorf("find server: %w", err)
			}

			req := createFirewallRuleRequest{
				Action:   action,
				Port:     port,
				Protocol: protocol,
				FromIP:   from,
				Comment:  comment,
			}

			var status FirewallStatus
			var answer json.RawMessage
			err = ui.RunWithSpinner("Adding firewall rule...", func() error {
				resp, err := apiClient.Post(context.Background(), client.PathFirewallRules(serverID), req)
				if err != nil {
					return fmt.Errorf("create: %w", err)
				}
				answer = resp.Data
				status, err = client.Decode[FirewallStatus](resp)
				if err != nil {
					return fmt.Errorf("decode response: %w", err)
				}
				return nil
			})
			if err != nil {
				return fmt.Errorf("add firewall rule: %w", err)
			}

			if jsonOutput {
				if err := printAddedFirewallRuleAsJSON(req, status, answer); err != nil {
					return fmt.Errorf("add firewall rule: %w", err)
				}
				return nil
			}
			if err := printAddedFirewallRule(req, status); err != nil {
				return fmt.Errorf("add firewall rule: %w", err)
			}
			return nil
		},
	}

	addServerFlag(cmd, &serverFlag)
	cmd.Flags().StringVar(&port, "port", "", "Port number or range (e.g. 80, 8080:8090)")
	cmd.Flags().StringVar(&protocol, "protocol", "tcp", "Protocol (tcp, udp)")
	cmd.Flags().StringVar(&action, "action", "allow", "Action (allow, deny)")
	cmd.Flags().Var(&requiredValue{target: &from, wanted: "source IP or CIDR"}, "from", "Source IP or CIDR")
	cmd.Flags().StringVar(&comment, "comment", "", "Rule comment")
	_ = cmd.MarkFlagRequired("port")
	return cmd
}

func newFirewallRemoveCmd() *cobra.Command {
	var (
		serverFlag string
		force      bool
	)

	cmd := &cobra.Command{
		Use:     "rm <rule-number>",
		Aliases: []string{"remove", "delete"},
		Short:   "Remove a firewall rule",
		Example: "  dcs firewall rm 3\n  dcs firewall rm 3 --force",
		Args:    exactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireAuth(); err != nil {
				return fmt.Errorf("auth: %w", err)
			}

			ruleNumber, err := strconv.Atoi(args[0])
			if err != nil {
				return &client.CLIError{Message: fmt.Sprintf(messageRuleNumber, args[0]), Suggestion: hintRuleNumber, Err: err}
			}

			serverID, err := getServerID(serverFlag)
			if err != nil {
				return fmt.Errorf("find server: %w", err)
			}

			if !force {
				confirmed, err := confirmForceable(fmt.Sprintf("Delete firewall rule %d?", ruleNumber))
				if err != nil {
					return fmt.Errorf("confirm: %w", err)
				}
				if !confirmed {
					return nil
				}
			}

			err = ui.RunWithSpinner("Removing firewall rule...", func() error {
				_, err := apiClient.Delete(context.Background(), client.PathFirewallRule(serverID, ruleNumber))
				if err != nil {
					return fmt.Errorf("delete: %w", err)
				}
				return nil
			})
			if err != nil {
				return fmt.Errorf("remove firewall rule: %w", err)
			}

			ui.PrintSuccess(fmt.Sprintf("Firewall rule %d removed.", ruleNumber))
			return nil
		},
	}
	addServerFlag(cmd, &serverFlag)
	cmd.Flags().BoolVarP(&force, "force", "f", false, "Skip confirmation")
	return cmd
}

func newFirewallToggleCmd() *cobra.Command {
	var (
		serverFlag string
		enable     bool
		disable    bool
	)

	cmd := &cobra.Command{
		Use:     "toggle",
		Short:   "Enable or disable the firewall",
		Example: "  dcs firewall toggle\n  dcs firewall toggle --enable\n  dcs firewall toggle --disable",
		Args:    noArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireAuth(); err != nil {
				return fmt.Errorf("auth: %w", err)
			}

			serverID, err := getServerID(serverFlag)
			if err != nil {
				return fmt.Errorf("find server: %w", err)
			}

			var enabled bool
			if enable {
				enabled = true
			} else if disable {
				enabled = false
			} else {
				resp, err := apiClient.Get(context.Background(), client.PathFirewall(serverID), nil)
				if err != nil {
					return fmt.Errorf("fetch: %w", err)
				}
				status, err := client.Decode[FirewallStatus](resp)
				if err != nil {
					return fmt.Errorf("decode response: %w", err)
				}

				action := "enable"
				if status.Enabled {
					action = "disable"
				}

				confirmed, err := ui.Confirm(fmt.Sprintf("Firewall is currently %s. %s it?",
					formatFirewallState(status.Enabled), action))
				if err != nil {
					return fmt.Errorf("confirm: %w", ui.ExplainNonInteractive(err, "Pass --enable or --disable."))
				}
				if !confirmed {
					return nil
				}
				enabled = !status.Enabled
			}

			err = ui.RunWithSpinner("Updating firewall...", func() error {
				_, err := apiClient.Put(context.Background(), client.PathFirewallToggle(serverID), map[string]bool{
					"enabled": enabled,
				})
				if err != nil {
					return fmt.Errorf("update: %w", err)
				}
				return nil
			})
			if err != nil {
				return fmt.Errorf("update firewall: %w", err)
			}

			if enabled {
				ui.PrintSuccess("Firewall enabled.")
			} else {
				ui.PrintSuccess("Firewall disabled.")
			}
			return nil
		},
	}
	addServerFlag(cmd, &serverFlag)
	cmd.Flags().BoolVar(&enable, "enable", false, "Enable the firewall")
	cmd.Flags().BoolVar(&disable, "disable", false, "Disable the firewall")
	cmd.MarkFlagsMutuallyExclusive("enable", "disable")
	return cmd
}

func formatFirewallState(enabled bool) string {
	if enabled {
		return "enabled"
	}
	return "disabled"
}
