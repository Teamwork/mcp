// Package usage records which tools are called, by whom and from which kind of
// client, for product analytics. A call holds IDs and names only, never tool
// arguments or results.
package usage

import (
	"context"
	"log/slog"
	"slices"
	"strings"
)

// Where a call came from.
const (
	// SourceInternal is a call from one of the operator's own clients, named in
	// the internal client list given to Classify.
	SourceInternal = "internal"
	// SourceExternal is a call from any other client.
	SourceExternal = "external"
)

// Call is one tools/call request.
type Call struct {
	InstallationID int64
	UserID         int64
	Tool           string
	IsError        bool
	// Source is SourceInternal or SourceExternal.
	Source string
	// Feature is the internal client's feature, read from its User-Agent. It is
	// empty for external calls.
	Feature string
	// ClientVendor is the vendor of an external client, when known.
	ClientVendor string
}

// Recorder receives every recorded call. Record must not block the request for
// long: it runs inline, after the tool has answered.
type Recorder interface {
	Record(ctx context.Context, call Call)
}

// NopRecorder drops every call.
type NopRecorder struct{}

// Record does nothing.
func (NopRecorder) Record(context.Context, Call) {}

// LogMessage is the message of every usage log line.
const LogMessage = "mcp usage"

// LogRecorder writes one info-level log line per call.
type LogRecorder struct {
	logger *slog.Logger
}

// NewLogRecorder returns a recorder writing to logger. The attributes are added
// to every line, so a deployment can route the lines without a code change.
func NewLogRecorder(logger *slog.Logger, attrs ...slog.Attr) *LogRecorder {
	return &LogRecorder{logger: slog.New(logger.Handler().WithAttrs(attrs))}
}

// Record writes the call as one log line.
func (r *LogRecorder) Record(ctx context.Context, call Call) {
	r.logger.LogAttrs(ctx, slog.LevelInfo, LogMessage,
		slog.Int64("installation.id", call.InstallationID),
		slog.Int64("user.id", call.UserID),
		slog.String("mcp.tool.name", call.Tool),
		slog.Bool("mcp.tool.is_error", call.IsError),
		slog.String("usage.source", call.Source),
		slog.String("usage.feature", call.Feature),
		slog.String("mcp.client.vendor", call.ClientVendor),
	)
}

// Classify reads where a call came from. An internal client identifies itself
// with a User-Agent starting "<client>/<feature>", or with the name of its
// service in the access-service header, which carries no feature. Both are
// client-supplied: use the result for analytics, never for access decisions.
func Classify(userAgent, accessService string, internalClients []string) (source, feature string) {
	product, _, _ := strings.Cut(strings.TrimSpace(userAgent), " ")
	client, feature, _ := strings.Cut(product, "/")
	if client != "" && slices.Contains(internalClients, client) {
		return SourceInternal, feature
	}
	if accessService != "" && slices.Contains(internalClients, accessService) {
		return SourceInternal, ""
	}
	return SourceExternal, ""
}
