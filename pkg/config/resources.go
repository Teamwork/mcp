package config

import (
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"

	desksdk "github.com/teamwork/desksdkgo/client"
	twapi "github.com/teamwork/twapi-go-sdk"

	"github.com/teamwork/mcp/v2/pkg/usage"
)

const (
	// defaultEnvPrefix is the prefix every configuration variable is read under
	// unless WithEnvPrefix says otherwise.
	defaultEnvPrefix = "TW_MCP_"

	defaultServerName  = "Teamwork.com"
	defaultServerTitle = "Teamwork.com Model Context Protocol"
	defaultMCPURL      = "https://mcp.ai.teamwork.com"
)

// Version is the current version of the MCP server. It is set at build time
// using -ldflags "-X 'github.com/teamwork/mcp/v2/pkg/config.Version=1.0.0'".
// If not set, it defaults to "dev".
var Version = "dev"

// Resources stores all the resources loaded in the startup.
type Resources struct {
	teamworkHTTPClient *http.Client
	// invalidRestrictedInstallationIDs are the RESTRICTED_INSTALLATION_IDS entries
	// that are not installation IDs, reported by Load once a logger exists.
	invalidRestrictedInstallationIDs []string
	// invalidUsageLogAttributes are the USAGE_LOG_ATTRIBUTES entries that are
	// not key=value, reported by Load once a logger exists.
	invalidUsageLogAttributes []string
	usageRecorder             usage.Recorder
	teamworkEngine            *twapi.Engine
	deskClient                *desksdk.Client
	logger                    *slog.Logger

	// Info stores environment variables mappings.
	Info struct {
		// Name is the MCP server name reported in the initialize handshake.
		Name string
		// Title is the human-readable MCP server title reported in the initialize
		// handshake.
		Title string
		// Version is the current version of the MCP server.
		Version string
		// ServerAddress is the address of the server. This is useful for the MCP
		// server in HTTP mode.
		ServerAddress string
		// Environment is the environment this app is running in.
		Environment string
		// AWSRegion is the AWS region this app is running in.
		AWSRegion string
		// MCPURL is the base URL of the MCP server. This is useful for the MCP
		// server in HTTP mode.
		MCPURL string
		// MCPProfiles is the list of profiles to be enabled in the MCP server. This
		// is useful for the MCP server in HTTP mode, where different profiles can
		// be accessed via different URL paths (e.g. "/project-manager/endpoint" for
		// the "project-manager" profile).
		MCPProfiles []string
		// APIURL is the base URL of the Teamwork API.
		APIURL string
		// HAProxyURL is the URL of the HAProxy instance. This is useful for the MCP
		// server in HTTP mode.
		HAProxyURL string
		// BearerToken is the bearer token to be used to authenticate with Teamwork
		// API. This is useful for the MCP server in STDIO mode.
		BearerToken string
		// RestrictedInstallationIDs lists the installations whose tool responses
		// carry no personal or otherwise sensitive data (RESTRICTED_INSTALLATION_IDS,
		// comma-separated). See IsRestrictedInstallation.
		RestrictedInstallationIDs []int64
		// Usage contains the tool-call usage recording configuration.
		Usage struct {
			// LogEnabled writes one usage line per tool call (USAGE_LOG).
			LogEnabled bool
			// LogAttributes are added to every usage line (USAGE_LOG_ATTRIBUTES,
			// comma-separated key=value).
			LogAttributes []slog.Attr
			// InternalClients are the operator's own clients, whose calls are
			// recorded as internal (USAGE_INTERNAL_CLIENTS, comma-separated).
			InternalClients []string
		}
		// Log contains the logging configuration.
		Log struct {
			// Format is the format of the logs. It can be "json" or "text".
			Format string
			// Level is the log level. It can be "debug", "info", "warn", "error" or
			// "fatal".
			Level string
			// SentryDSN is the Sentry DSN to be used for error reporting.
			SentryDSN string
		}
		// DatadogAPM contains the configuration for Datadog APM. This is useful for
		// the MCP server in HTTP mode.
		DatadogAPM struct {
			// Enabled indicates if Datadog APM is enabled.
			Enabled bool
			// Service is the name of the service to be used in Datadog APM.
			Service string
			// AgentHost is the host of the Datadog Agent.
			AgentHost string
			// AgentPort is the port of the Datadog Agent.
			AgentPort string
			// StatsdPort is the port of the DogStatsD Agent.
			StatsdPort string
			// Environment is the environment to be used in Datadog APM.
			Environment string
			// Version is the version of the service to be used in Datadog APM.
			Version string
		}
	}
}

// Option adjusts what Load builds. A server built on this package uses these to
// identify itself and to read its own environment, rather than inheriting this
// server's name and TW_MCP_ variables.
type Option func(*options)

type options struct {
	envPrefix     string
	name          string
	title         string
	mcpURL        string
	profiles      []string
	usageRecorder usage.Recorder
}

// WithUsageRecorder sends every tool call to recorder, in place of the usage
// log line that USAGE_LOG turns on.
func WithUsageRecorder(recorder usage.Recorder) Option {
	return func(o *options) { o.usageRecorder = recorder }
}

// WithEnvPrefix sets the prefix every configuration variable is read under.
// Defaults to "TW_MCP_", so TW_MCP_SERVER_ADDRESS and friends. A second server
// sharing a deployment needs its own prefix to be configured independently.
func WithEnvPrefix(prefix string) Option {
	return func(o *options) { o.envPrefix = prefix }
}

// WithServerIdentity sets the name and title the MCP server reports in the
// initialize handshake. Clients key their connector UI off these, so two
// servers must not share them.
func WithServerIdentity(name, title string) Option {
	return func(o *options) {
		o.name = name
		o.title = title
	}
}

// WithDefaultMCPURL sets the base URL this server reports as its own resource
// identifier when the environment does not say. It must identify *this* server:
// it is the "resource" in the RFC 9728 protected-resource metadata and the
// resource_metadata pointer in every 401 challenge, so a server left on another
// server's URL sends clients to authorise against the wrong resource.
//
// The environment variable still wins, so a deployment can override it.
func WithDefaultMCPURL(url string) Option {
	return func(o *options) { o.mcpURL = url }
}

// WithProfiles sets the named toolset profiles this server exposes as URL path
// prefixes.
func WithProfiles(profiles ...string) Option {
	return func(o *options) { o.profiles = profiles }
}

func newOptions(opts ...Option) options {
	resolved := options{
		envPrefix: defaultEnvPrefix,
		name:      defaultServerName,
		title:     defaultServerTitle,
		mcpURL:    defaultMCPURL,
	}
	for _, opt := range opts {
		opt(&resolved)
	}
	return resolved
}

func newResources(opts options) Resources {
	// env reads this server's own configuration, under its prefix. The Datadog
	// variables below deliberately use the bare getEnv: those names come from the
	// Datadog agent's conventions, not from this server.
	env := func(key, fallback string) string {
		return getEnvWithPrefix(opts.envPrefix, key, fallback)
	}
	profiles := opts.profiles

	var resources Resources
	resources.Info.Name = env("NAME", opts.name)
	resources.Info.Title = env("TITLE", opts.title)
	resources.Info.Version = env("VERSION", Version)
	resources.Info.ServerAddress = env("SERVER_ADDRESS", ":8080")
	resources.Info.Environment = env("ENV", "dev")
	resources.Info.AWSRegion = env("AWS_REGION", "us-east-1")
	resources.Info.MCPURL = strings.TrimSuffix(env("URL", opts.mcpURL), "/")
	resources.Info.MCPProfiles = profiles
	resources.Info.APIURL = strings.TrimSuffix(env("API_URL", "https://teamwork.com"), "/")
	resources.Info.HAProxyURL = env("HAPROXY_URL", "")
	resources.Info.BearerToken = env("BEARER_TOKEN", "")
	resources.Info.RestrictedInstallationIDs, resources.invalidRestrictedInstallationIDs =
		parseInstallationIDs(env("RESTRICTED_INSTALLATION_IDS", ""))
	resources.Info.Usage.LogEnabled = strings.EqualFold(env("USAGE_LOG", "false"), "true")
	resources.Info.Usage.LogAttributes, resources.invalidUsageLogAttributes =
		parseLogAttributes(env("USAGE_LOG_ATTRIBUTES", ""))
	resources.Info.Usage.InternalClients = parseList(env("USAGE_INTERNAL_CLIENTS", ""))
	resources.usageRecorder = opts.usageRecorder
	resources.Info.Log.Format = strings.ToLower(env("LOG_FORMAT", "text"))
	resources.Info.Log.Level = strings.ToLower(env("LOG_LEVEL", "info"))
	resources.Info.Log.SentryDSN = env("SENTRY_DSN", "")

	// https://docs.datadoghq.com/containers/docker/apm/?tab=linux#docker-apm-agent-environment-variables
	resources.Info.DatadogAPM.Enabled = strings.EqualFold(getEnv("DD_APM_TRACING_ENABLED", "false"), "true")
	resources.Info.DatadogAPM.Service = getEnv("DD_SERVICE", "mcp-server")
	resources.Info.DatadogAPM.AgentHost = getEnv("DD_AGENT_HOST", "localhost")
	resources.Info.DatadogAPM.AgentPort = getEnv("DD_TRACE_AGENT_PORT", "8126")
	resources.Info.DatadogAPM.StatsdPort = getEnv("DD_DOGSTATSD_PORT", "8125")
	resources.Info.DatadogAPM.Environment = getEnv("DD_ENV", resources.Info.Environment)
	resources.Info.DatadogAPM.Version = getEnv("DD_VERSION", resources.Info.Version)

	// only append the profile to the MCP URL if there is exactly one profile, to
	// avoid confusion with multiple profiles
	var mcpURLHasProfile bool
	for _, profile := range profiles {
		if strings.HasSuffix(resources.Info.MCPURL, "/"+profile) {
			mcpURLHasProfile = true
			break
		}
	}
	if len(profiles) == 1 && !mcpURLHasProfile {
		resources.Info.MCPURL += "/" + profiles[0]
	}

	return resources
}

// parseInstallationIDs reads a comma-separated list of installation IDs,
// returning the entries that are not one separately so they can be reported
// rather than silently dropped.
func parseInstallationIDs(value string) (ids []int64, invalid []string) {
	for entry := range strings.SplitSeq(value, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		id, err := strconv.ParseInt(entry, 10, 64)
		if err != nil || id <= 0 {
			invalid = append(invalid, entry)
			continue
		}
		ids = append(ids, id)
	}
	return ids, invalid
}

// parseList reads a comma-separated list, dropping empty entries.
func parseList(value string) []string {
	var list []string
	for entry := range strings.SplitSeq(value, ",") {
		if entry = strings.TrimSpace(entry); entry != "" {
			list = append(list, entry)
		}
	}
	return list
}

// parseLogAttributes reads comma-separated key=value pairs, returning the
// entries that are not one separately so they can be reported.
func parseLogAttributes(value string) (attrs []slog.Attr, invalid []string) {
	for _, entry := range parseList(value) {
		key, val, ok := strings.Cut(entry, "=")
		if key = strings.TrimSpace(key); !ok || key == "" {
			invalid = append(invalid, entry)
			continue
		}
		attrs = append(attrs, slog.String(key, strings.TrimSpace(val)))
	}
	return attrs, invalid
}

// UsageRecorder returns where tool calls are recorded: the recorder given to
// WithUsageRecorder, else the usage log when USAGE_LOG is on, else nowhere.
func (r *Resources) UsageRecorder() usage.Recorder {
	if r.usageRecorder == nil {
		return usage.NopRecorder{}
	}
	return r.usageRecorder
}

// IsRestrictedInstallation reports whether responses for the installation must
// carry no personal or otherwise sensitive data.
func (r *Resources) IsRestrictedInstallation(installationID int64) bool {
	return installationID > 0 && slices.Contains(r.Info.RestrictedInstallationIDs, installationID)
}

// Logger returns the logger resource. A Resources that did not come from Load
// carries none, so callers get the default logger rather than dereferencing
// nil — a server built on this package may well assemble one by hand.
func (r *Resources) Logger() *slog.Logger {
	if r.logger == nil {
		return slog.Default()
	}
	return r.logger
}

// TeamworkHTTPClient returns the HTTP client to be used to make requests to
// Teamwork API.
func (r *Resources) TeamworkHTTPClient() *http.Client {
	return r.teamworkHTTPClient
}

// TeamworkEngine returns the Teamwork Engine instance to be used to make
// requests to Teamwork API.
func (r *Resources) TeamworkEngine() *twapi.Engine {
	return r.teamworkEngine
}

// DeskClient returns the Teamwork Desk Client for use.
func (r *Resources) DeskClient() *desksdk.Client {
	return r.deskClient
}

func getEnvWithPrefix(prefix, key, fallback string) string {
	if value, ok := os.LookupEnv(prefix + key); ok {
		return value
	}
	return fallback
}

// getEnv reads an unprefixed variable. Only the Datadog variables use it: those
// names are set by the Datadog agent's own conventions, not by this server.
func getEnv(key, fallback string) string {
	return getEnvWithPrefix("", key, fallback)
}
