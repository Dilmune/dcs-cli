package commands

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dilmune/dcs-cli/internal/client"
	"github.com/dilmune/dcs-cli/internal/ui"
)

func TestFirewallList(t *testing.T) {
	api := newMockAPI()
	api.on(http.MethodGet, client.PathServers, http.StatusOK, sampleServers())
	api.on(http.MethodGet, client.PathFirewall("srv-1"), http.StatusOK, FirewallStatus{
		Enabled: true,
		Rules: []FirewallRule{
			{Number: 1, Action: "allow", To: "22/tcp", From: "anywhere", Comment: "SSH"},
		},
	})
	cleanup := setupTest(t, api)
	defer cleanup()

	cmd := newFirewallListCmd()
	cmd.SetArgs([]string{"--server", "prod-web"})

	output := captureStdout(t, func() {
		err := cmd.Execute()
		require.NoError(t, err)
	})

	assert.Contains(t, output, "enabled")
	assert.Contains(t, output, "allow")
	assert.Contains(t, output, "SSH")
}

func TestFirewallListEmpty(t *testing.T) {
	api := newMockAPI()
	api.on(http.MethodGet, client.PathServers, http.StatusOK, sampleServers())
	api.on(http.MethodGet, client.PathFirewall("srv-1"), http.StatusOK, FirewallStatus{
		Enabled: false,
		Rules:   nil,
	})
	cleanup := setupTest(t, api)
	defer cleanup()

	cmd := newFirewallListCmd()
	cmd.SetArgs([]string{"--server", "prod-web"})

	output := captureStdout(t, func() {
		err := cmd.Execute()
		require.NoError(t, err)
	})

	assert.Contains(t, output, "disabled")
}

func firewallAddAPI(t *testing.T, rules ...FirewallRule) {
	t.Helper()
	firewallAddStatusAPI(t, FirewallStatus{Enabled: true, Rules: rules})
}

func firewallAddStatusAPI(t *testing.T, status FirewallStatus) {
	t.Helper()
	api := newMockAPI()
	api.on(http.MethodGet, client.PathServers, http.StatusOK, sampleServers())
	api.on(http.MethodPost, client.PathFirewallRules("srv-1"), http.StatusCreated, status)
	t.Cleanup(setupTest(t, api))
}

func inboundRule(action, to, from string) FirewallRule {
	return FirewallRule{Number: 1, Action: action, Direction: "IN", To: to, From: from}
}

func TestFirewallAddPrintsTheSourceTheServerSaved(t *testing.T) {
	tests := []struct {
		name  string
		args  []string
		saved FirewallRule
	}{
		{"no source", []string{"--port", "443"}, inboundRule("ALLOW", "443/tcp", "Anywhere")},
		{"network", []string{"--port", "5432", "--from", "10.0.0.0/8"}, inboundRule("ALLOW", "5432/tcp", "10.0.0.0/8")},
		{"network written with host bits", []string{"--port", "5432", "--from", "10.1.2.3/8"}, inboundRule("ALLOW", "5432/tcp", "10.0.0.0/8")},
		{"address written with a host mask", []string{"--port", "5432", "--from", "10.0.0.1/32"}, inboundRule("ALLOW", "5432/tcp", "10.0.0.1")},
		{"long IPv6 address", []string{"--port", "5432", "--from", "2a02:0:0::1"}, inboundRule("ALLOW", "5432/tcp", "2a02::1")},
		{"both protocols", []string{"--port", "53", "--protocol", "both", "--from", "10.0.0.1"}, inboundRule("ALLOW", "53", "10.0.0.1")},
		{"deny", []string{"--port", "25", "--action", "deny", "--from", "10.0.0.1"}, inboundRule("DENY", "25/tcp", "10.0.0.1")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			firewallAddAPI(t, inboundRule("ALLOW", "22/tcp", "Anywhere"), tt.saved)

			output := executeContractCommand(t, newFirewallAddCmd(), append([]string{"--server", "prod-web"}, tt.args...)...)

			assert.Contains(t, output, "Firewall rule added")
			assert.Contains(t, lineContaining(t, output, "From"), tt.saved.From)
		})
	}
}

func TestFirewallAddPrintsTheServersAnswerAsJSON(t *testing.T) {
	tests := []struct {
		name   string
		status FirewallStatus
	}{
		{"saved", FirewallStatus{Enabled: true, Rules: []FirewallRule{inboundRule("ALLOW", "5432/tcp", "10.0.0.0/8")}}},
		{"firewall off", FirewallStatus{Rules: []FirewallRule{}}},
		{"list not read back", FirewallStatus{Enabled: true, Rules: []FirewallRule{}, Partial: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			firewallAddStatusAPI(t, tt.status)
			setJSONOutput()

			output := executeContractCommand(t, newFirewallAddCmd(), "--server", "prod-web", "--port", "5432", "--from", "10.0.0.0/8")

			var printed FirewallStatus
			require.NoError(t, json.Unmarshal([]byte(output), &printed))
			assert.Equal(t, tt.status, printed)
		})
	}
}

func addFirewallRuleWithWarnings(t *testing.T, args ...string) string {
	t.Helper()
	var output string
	warnings := captureStderr(t, func() {
		output = executeContractCommand(t, newFirewallAddCmd(), append([]string{"--server", "prod-web"}, args...)...)
	})
	return output + warnings
}

func TestFirewallAddWarnsAboutAnOpenPortInQuietMode(t *testing.T) {
	firewallAddAPI(t, inboundRule("ALLOW", "5432/tcp", "Anywhere"), inboundRule("ALLOW", "5432/tcp", "10.0.0.0/8"))
	ui.SetQuiet(true)
	t.Cleanup(func() { ui.SetQuiet(false) })

	output := addFirewallRuleWithWarnings(t, "--port", "5432", "--from", "10.0.0.0/8")

	assert.NotContains(t, output, "Firewall rule added")
	assert.Contains(t, output, "Port 5432 is still open beyond 10.0.0.0/8")
}

func TestFirewallAddSaysWhenTheSourceCannotBeShown(t *testing.T) {
	tests := []struct {
		name   string
		status FirewallStatus
		want   string
	}{
		{"firewall off", FirewallStatus{}, "The firewall is off, so every port is open"},
		{"list not read back", FirewallStatus{Enabled: true, Partial: true, Rules: []FirewallRule{inboundRule("ALLOW", "22/tcp", "Anywhere")}}, "the saved source is not confirmed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			firewallAddStatusAPI(t, tt.status)

			output := addFirewallRuleWithWarnings(t, "--port", "5432", "--from", "10.0.0.0/8")

			assert.Contains(t, output, "Firewall rule added")
			assert.Contains(t, output, tt.want)
		})
	}
}

func TestFirewallAddWarnsWhenAnOlderRuleStillLetsEveryoneIn(t *testing.T) {
	restricted := inboundRule("ALLOW", "5432/tcp", "10.0.0.0/8")
	outbound := inboundRule("ALLOW", "5432/tcp", "Anywhere")
	outbound.Direction = "OUT"
	tests := []struct {
		name  string
		older FirewallRule
		warns bool
	}{
		{"same port open to everyone", inboundRule("ALLOW", "5432/tcp", "Anywhere"), true},
		{"open on every protocol", inboundRule("ALLOW", "5432", "Anywhere"), true},
		{"open to every IPv6 address", inboundRule("ALLOW", "5432/tcp", "Anywhere (v6)"), true},
		{"every port open", inboundRule("ALLOW", "Anywhere", "Anywhere"), true},
		{"a range that covers the port", inboundRule("ALLOW", "5000:6000/tcp", "Anywhere"), true},
		{"a list that has the port", inboundRule("ALLOW", "80,5432/tcp", "Anywhere"), true},
		{"a range beside the port", inboundRule("ALLOW", "5433:6000/tcp", "Anywhere"), false},
		{"rate limited for everyone", inboundRule("LIMIT", "5432/tcp", "Anywhere"), true},
		{"denied for everyone", inboundRule("DENY", "5432/tcp", "Anywhere"), false},
		{"another protocol", inboundRule("ALLOW", "5432/udp", "Anywhere"), false},
		{"another port", inboundRule("ALLOW", "443/tcp", "Anywhere"), false},
		{"another limited source", inboundRule("ALLOW", "5432/tcp", "192.168.0.0/16"), false},
		{"outbound", outbound, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.older.Number = 7
			firewallAddAPI(t, tt.older, restricted)

			output := addFirewallRuleWithWarnings(t, "--port", "5432", "--from", "10.0.0.0/8")

			assert.Equal(t, tt.warns, strings.Contains(output, "Port 5432 is still open beyond 10.0.0.0/8: rule 7 "), output)
			assert.NotContains(t, output, "firewall rm")
		})
	}
}

func TestFirewallAddListsEveryOpenRuleInOneWarning(t *testing.T) {
	tcp := inboundRule("ALLOW", "53/tcp", "Anywhere")
	tcp.Number = 2
	udp := inboundRule("ALLOW", "53/udp", "Anywhere")
	udp.Number = 3
	firewallAddAPI(t, tcp, udp, inboundRule("ALLOW", "53", "10.0.0.0/8"))

	output := addFirewallRuleWithWarnings(t, "--port", "53", "--protocol", "both", "--from", "10.0.0.0/8")

	assert.Equal(t, 1, strings.Count(output, "is still open beyond"), output)
	assert.Contains(t, output, "rule 2 (ALLOW 53/tcp from Anywhere); rule 3 (ALLOW 53/udp from Anywhere)")
	assert.Contains(t, output, "the numbers change")
}

func TestFirewallAddSaysWhenAnOpenRuleIsProtected(t *testing.T) {
	ssh := inboundRule("ALLOW", "22/tcp", "Anywhere")
	ssh.Protected = true
	firewallAddAPI(t, ssh, inboundRule("ALLOW", "22/tcp", "10.0.0.0/8"))

	output := addFirewallRuleWithWarnings(t, "--port", "22", "--from", "10.0.0.0/8")

	assert.Contains(t, output, "which keeps SSH open and cannot be removed")
}

func TestFirewallAddWarnsWhenADenyComesAfterAnOpenRule(t *testing.T) {
	tests := []struct {
		name   string
		source string
		open   string
		warns  bool
	}{
		{"IPv4 behind an open rule", "203.0.113.9", "Anywhere", true},
		{"IPv6 behind an open rule", "2001:db8::9", "Anywhere", true},
		{"IPv6 behind an open IPv6 rule", "2001:db8::9", "Anywhere (v6)", true},
		{"IPv4 beside an open IPv6 rule", "203.0.113.9", "Anywhere (v6)", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			firewallAddAPI(t, inboundRule("ALLOW", "443/tcp", tt.open), inboundRule("DENY", "443/tcp", tt.source))

			output := addFirewallRuleWithWarnings(t, "--port", "443", "--action", "deny", "--from", tt.source)

			assert.Equal(t, tt.warns, strings.Contains(output, tt.source+" is not fully blocked on port 443"), output)
			assert.Equal(t, tt.warns, strings.Contains(output, "closes every port it covers until you add it again"), output)
			assert.NotContains(t, output, "firewall rm")
		})
	}
}

func TestFirewallAddAsJSONKeepsWarningsOutOfTheJSON(t *testing.T) {
	open := inboundRule("ALLOW", "5432/tcp", "Anywhere")
	restricted := inboundRule("ALLOW", "5432/tcp", "10.0.0.0/8")
	tests := []struct {
		name   string
		status FirewallStatus
		want   string
	}{
		{"open rule", FirewallStatus{Enabled: true, Rules: []FirewallRule{open, restricted}}, "still open beyond 10.0.0.0/8"},
		{"firewall off", FirewallStatus{Rules: []FirewallRule{}}, "The firewall is off"},
		{"list not read back", FirewallStatus{Enabled: true, Partial: true, Rules: []FirewallRule{open}}, "still open beyond 10.0.0.0/8"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			firewallAddStatusAPI(t, tt.status)
			setJSONOutput()

			var output string
			warnings := captureStderr(t, func() {
				output = executeContractCommand(t, newFirewallAddCmd(), "--server", "prod-web", "--port", "5432", "--from", "10.0.0.0/8")
			})

			assert.Contains(t, warnings, tt.want)
			assert.True(t, json.Valid([]byte(output)), output)
		})
	}
}

func TestFirewallAddRefusesAnEmptySource(t *testing.T) {
	firewallAddAPI(t, inboundRule("ALLOW", "5432/tcp", "Anywhere"))
	cmd := newFirewallAddCmd()
	cmd.SetArgs([]string{"--server", "prod-web", "--port", "5432", "--from", ""})

	var err error
	output := captureStdout(t, func() { err = cmd.Execute() })

	require.ErrorContains(t, err, "source IP or CIDR must not be empty")
	assert.NotContains(t, output, "Firewall rule added")
}

func TestFirewallAddFailsWhenTheServerDidNotSaveTheSource(t *testing.T) {
	outbound := inboundRule("ALLOW", "5432/tcp", "10.0.0.0/8")
	outbound.Direction = "OUT"
	tests := []struct {
		name  string
		rules []FirewallRule
	}{
		{"open to everyone", []FirewallRule{inboundRule("ALLOW", "5432/tcp", "Anywhere")}},
		{"another source", []FirewallRule{inboundRule("ALLOW", "5432/tcp", "10.0.0.0/16")}},
		{"another port", []FirewallRule{inboundRule("ALLOW", "5433/tcp", "10.0.0.0/8")}},
		{"another action", []FirewallRule{inboundRule("DENY", "5432/tcp", "10.0.0.0/8")}},
		{"another direction", []FirewallRule{outbound}},
		{"no rules", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			firewallAddAPI(t, tt.rules...)
			cmd := newFirewallAddCmd()
			cmd.SetArgs([]string{"--server", "prod-web", "--port", "5432", "--from", "10.0.0.0/8"})

			var err error
			output := captureStdout(t, func() { err = cmd.Execute() })

			require.ErrorContains(t, err, "dcs firewall list")
			assert.NotContains(t, output, "Firewall rule added")
		})
	}
}

func TestFirewallAddAsJSONFailsWhenTheServerDidNotSaveTheSource(t *testing.T) {
	open := inboundRule("ALLOW", "5432/tcp", "Anywhere")
	firewallAddAPI(t, open)
	setJSONOutput()
	cmd := newFirewallAddCmd()
	cmd.SetArgs([]string{"--server", "prod-web", "--port", "5432", "--from", "10.0.0.0/8"})

	var err error
	output := captureStdout(t, func() { err = cmd.Execute() })

	require.ErrorContains(t, err, "dcs firewall list")
	var printed FirewallStatus
	require.NoError(t, json.Unmarshal([]byte(output), &printed))
	assert.Equal(t, []FirewallRule{open}, printed.Rules)
}

func TestFirewallRemoveForce(t *testing.T) {
	api := newMockAPI()
	api.on(http.MethodGet, client.PathServers, http.StatusOK, sampleServers())
	api.on(http.MethodDelete, client.PathFirewallRule("srv-1", 1), http.StatusOK, nil)
	cleanup := setupTest(t, api)
	defer cleanup()

	cmd := newFirewallRemoveCmd()
	cmd.SetArgs([]string{"1", "--server", "prod-web", "--force"})

	err := cmd.Execute()
	require.NoError(t, err)
}

func TestFirewallListJSON(t *testing.T) {
	api := newMockAPI()
	api.on(http.MethodGet, client.PathServers, http.StatusOK, sampleServers())
	api.on(http.MethodGet, client.PathFirewall("srv-1"), http.StatusOK, FirewallStatus{
		Enabled: true,
		Rules: []FirewallRule{
			{Number: 1, Action: "allow", To: "22/tcp", From: "anywhere", Comment: "SSH"},
		},
	})
	cleanup := setupTest(t, api)
	defer cleanup()

	setJSONOutput()
	cmd := newFirewallListCmd()
	cmd.SetArgs([]string{"--server", "prod-web"})

	output := captureStdout(t, func() {
		err := cmd.Execute()
		require.NoError(t, err)
	})

	assert.True(t, json.Valid([]byte(output)), "expected valid JSON output")
}
