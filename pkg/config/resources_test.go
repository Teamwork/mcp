package config

import (
	"io"
	"testing"

	"github.com/teamwork/mcp/v2/pkg/usage"
)

// TestNewResourcesEnvPrefix pins that every setting this server owns is read
// under a configurable prefix. A second MCP server sharing a deployment
// configures itself with its own prefix; if any lookup stayed hardcoded to
// TW_MCP_ it would silently inherit this server's value.
func TestNewResourcesEnvPrefix(t *testing.T) {
	t.Setenv("TW_MCP_SERVER_ADDRESS", ":1111")
	t.Setenv("TW_MCP_API_URL", "https://default.example.com")
	t.Setenv("TW_MCP_PRO_SERVER_ADDRESS", ":2222")
	t.Setenv("TW_MCP_PRO_API_URL", "https://pro.example.com")

	t.Run("default prefix", func(t *testing.T) {
		resources := newResources(newOptions())
		if got := resources.Info.ServerAddress; got != ":1111" {
			t.Errorf("ServerAddress = %q, want %q", got, ":1111")
		}
		if got := resources.Info.APIURL; got != "https://default.example.com" {
			t.Errorf("APIURL = %q, want %q", got, "https://default.example.com")
		}
	})

	t.Run("custom prefix does not fall back to the default one", func(t *testing.T) {
		resources := newResources(newOptions(WithEnvPrefix("TW_MCP_PRO_")))
		if got := resources.Info.ServerAddress; got != ":2222" {
			t.Errorf("ServerAddress = %q, want %q", got, ":2222")
		}
		if got := resources.Info.APIURL; got != "https://pro.example.com" {
			t.Errorf("APIURL = %q, want %q", got, "https://pro.example.com")
		}
	})

	t.Run("an unset custom prefix uses the built-in defaults", func(t *testing.T) {
		resources := newResources(newOptions(WithEnvPrefix("TW_MCP_UNSET_")))
		if got := resources.Info.ServerAddress; got != ":8080" {
			t.Errorf("ServerAddress = %q, want the built-in default %q", got, ":8080")
		}
	})
}

// TestNewResourcesDatadogEnvIsNotPrefixed guards the one group of variables
// that must stay bare: DD_SERVICE and friends are set by the Datadog agent's
// own conventions, so prefixing them would leave tracing unconfigured.
func TestNewResourcesDatadogEnvIsNotPrefixed(t *testing.T) {
	t.Setenv("DD_SERVICE", "from-the-agent")
	t.Setenv("TW_MCP_PRO_DD_SERVICE", "should-be-ignored")

	resources := newResources(newOptions(WithEnvPrefix("TW_MCP_PRO_")))
	if got := resources.Info.DatadogAPM.Service; got != "from-the-agent" {
		t.Errorf("DatadogAPM.Service = %q, want %q", got, "from-the-agent")
	}
}

// TestNewResourcesServerIdentity covers the name and title reported in the
// initialize handshake. Clients key their connector UI off these, so a server
// built on this package must be able to set its own.
func TestNewResourcesServerIdentity(t *testing.T) {
	t.Run("defaults to this server", func(t *testing.T) {
		resources := newResources(newOptions())
		if got := resources.Info.Name; got != defaultServerName {
			t.Errorf("Name = %q, want %q", got, defaultServerName)
		}
		if got := resources.Info.Title; got != defaultServerTitle {
			t.Errorf("Title = %q, want %q", got, defaultServerTitle)
		}
	})

	t.Run("overridden by option", func(t *testing.T) {
		resources := newResources(newOptions(WithServerIdentity("Teamwork.com Pro", "Pro MCP")))
		if got := resources.Info.Name; got != "Teamwork.com Pro" {
			t.Errorf("Name = %q, want %q", got, "Teamwork.com Pro")
		}
		if got := resources.Info.Title; got != "Pro MCP" {
			t.Errorf("Title = %q, want %q", got, "Pro MCP")
		}
	})

	t.Run("environment wins over the option", func(t *testing.T) {
		t.Setenv("TW_MCP_NAME", "From The Environment")
		resources := newResources(newOptions(WithServerIdentity("Teamwork.com Pro", "Pro MCP")))
		if got := resources.Info.Name; got != "From The Environment" {
			t.Errorf("Name = %q, want %q", got, "From The Environment")
		}
	})
}

// TestNewResourcesProfilesAppendToTheURL pins the single-profile URL rule that
// the OAuth protected-resource metadata depends on.
func TestNewResourcesProfilesAppendToTheURL(t *testing.T) {
	t.Setenv("TW_MCP_URL", "https://mcp.example.com")

	tests := []struct {
		name     string
		profiles []string
		want     string
	}{
		{name: "no profile", profiles: nil, want: "https://mcp.example.com"},
		{name: "one profile", profiles: []string{"support"}, want: "https://mcp.example.com/support"},
		{name: "several profiles", profiles: []string{"support", "pm"}, want: "https://mcp.example.com"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resources := newResources(newOptions(WithProfiles(tt.profiles...)))
			if got := resources.Info.MCPURL; got != tt.want {
				t.Errorf("MCPURL = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestNewResourcesDefaultMCPURL pins that a server can set its own resource
// identifier. It is the "resource" in the RFC 9728 metadata and the
// resource_metadata pointer in every 401 challenge, so a second server left on
// the default would tell clients to authorise against the first one.
func TestNewResourcesDefaultMCPURL(t *testing.T) {
	t.Run("defaults to this server", func(t *testing.T) {
		resources := newResources(newOptions())
		if got := resources.Info.MCPURL; got != defaultMCPURL {
			t.Errorf("MCPURL = %q, want %q", got, defaultMCPURL)
		}
	})

	t.Run("overridden by option", func(t *testing.T) {
		resources := newResources(newOptions(WithDefaultMCPURL("https://pro.example.com")))
		if got := resources.Info.MCPURL; got != "https://pro.example.com" {
			t.Errorf("MCPURL = %q, want %q", got, "https://pro.example.com")
		}
	})

	t.Run("environment wins over the option", func(t *testing.T) {
		t.Setenv("TW_MCP_URL", "https://from-the-environment.example.com/")
		resources := newResources(newOptions(WithDefaultMCPURL("https://pro.example.com")))
		if got := resources.Info.MCPURL; got != "https://from-the-environment.example.com" {
			t.Errorf("MCPURL = %q, want the environment value with its slash trimmed", got)
		}
	})
}

func TestNewResourcesRestrictedInstallationIDs(t *testing.T) {
	t.Setenv("TW_MCP_RESTRICTED_INSTALLATION_IDS", " 777, 12345,,abc,-1 ")
	resources := newResources(newOptions())
	if got := resources.Info.RestrictedInstallationIDs; len(got) != 2 || got[0] != 777 || got[1] != 12345 {
		t.Errorf("RestrictedInstallationIDs = %v, want [777 12345]", got)
	}
	if got := resources.invalidRestrictedInstallationIDs; len(got) != 2 || got[0] != "abc" || got[1] != "-1" {
		t.Errorf("invalid entries = %v, want [abc -1]", got)
	}
	if !resources.IsRestrictedInstallation(777) || resources.IsRestrictedInstallation(1) ||
		resources.IsRestrictedInstallation(0) {
		t.Error("IsRestrictedInstallation does not follow the list")
	}
}

func TestNewResourcesUsage(t *testing.T) {
	t.Setenv("TW_MCP_USAGE_LOG", "TRUE")
	t.Setenv("TW_MCP_USAGE_LOG_ATTRIBUTES", " retention = usage ,,bad,=x")
	t.Setenv("TW_MCP_USAGE_INTERNAL_CLIENTS", " example-assistant,, other ")
	resources := newResources(newOptions())

	cfg := resources.Info.Usage
	if !cfg.LogEnabled {
		t.Error("LogEnabled = false, want true")
	}
	if got := cfg.LogAttributes; len(got) != 1 || got[0].Key != "retention" || got[0].Value.String() != "usage" {
		t.Errorf("LogAttributes = %v, want [retention=usage]", got)
	}
	if got := resources.invalidUsageLogAttributes; len(got) != 2 || got[0] != "bad" || got[1] != "=x" {
		t.Errorf("invalid entries = %v, want [bad =x]", got)
	}
	if got := cfg.InternalClients; len(got) != 2 || got[0] != "example-assistant" || got[1] != "other" {
		t.Errorf("InternalClients = %v, want [example-assistant other]", got)
	}
}

// TestUsageRecorderIsOffByDefault pins that a server records nothing unless
// USAGE_LOG or WithUsageRecorder says so.
func TestUsageRecorderIsOffByDefault(t *testing.T) {
	resources, cleanup := Load(io.Discard)
	defer cleanup()
	if _, ok := resources.UsageRecorder().(usage.NopRecorder); !ok {
		t.Errorf("UsageRecorder() = %T, want usage.NopRecorder", resources.UsageRecorder())
	}

	t.Setenv("TW_MCP_USAGE_LOG", "true")
	resources, cleanup = Load(io.Discard)
	defer cleanup()
	if _, ok := resources.UsageRecorder().(*usage.LogRecorder); !ok {
		t.Errorf("UsageRecorder() = %T, want *usage.LogRecorder", resources.UsageRecorder())
	}
}
