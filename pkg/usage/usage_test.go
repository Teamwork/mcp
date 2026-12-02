package usage

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestClassify(t *testing.T) {
	internal := []string{"example-assistant"}
	tests := []struct {
		name          string
		userAgent     string
		accessService string
		source        string
		feature       string
	}{
		{"feature from user agent", "example-assistant/chat ai-sdk/5.0 node.js/22", "", SourceInternal, "chat"},
		{"user agent without feature", "example-assistant", "", SourceInternal, ""},
		{"access service header", "node", "example-assistant", SourceInternal, ""},
		{"user agent wins over header", "example-assistant/agents", "example-assistant", SourceInternal, "agents"},
		{"external client", "claude-user", "", SourceExternal, ""},
		{"prefix is not a match", "example-assistant-fake/chat", "", SourceExternal, ""},
		{"unknown access service", "", "other-service", SourceExternal, ""},
		{"empty", "", "", SourceExternal, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			source, feature := Classify(tt.userAgent, tt.accessService, internal)
			if source != tt.source || feature != tt.feature {
				t.Errorf("got (%q, %q), want (%q, %q)", source, feature, tt.source, tt.feature)
			}
		})
	}

	if source, _ := Classify("example-assistant/chat", "", nil); source != SourceExternal {
		t.Errorf("no internal clients configured: got %q", source)
	}
}

// TestLogRecorderWritesTheContract pins the field names the analytics pipeline
// reads, and that the deployment's attributes reach every line.
func TestLogRecorderWritesTheContract(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	recorder := NewLogRecorder(logger, slog.String("retention", "usage"))

	recorder.Record(context.Background(), Call{
		InstallationID: 12345,
		UserID:         777,
		Tool:           "twprojects-list_tasks",
		IsError:        true,
		Source:         SourceInternal,
		Feature:        "chat",
		ClientVendor:   "anthropic",
	})

	var line map[string]any
	if err := json.Unmarshal(buf.Bytes(), &line); err != nil {
		t.Fatalf("not one JSON line: %v: %s", err, buf.String())
	}
	want := map[string]any{
		"level":             "INFO",
		"msg":               LogMessage,
		"installation.id":   float64(12345),
		"user.id":           float64(777),
		"mcp.tool.name":     "twprojects-list_tasks",
		"mcp.tool.is_error": true,
		"usage.source":      SourceInternal,
		"usage.feature":     "chat",
		"mcp.client.vendor": "anthropic",
		"retention":         "usage",
	}
	for key, value := range want {
		if line[key] != value {
			t.Errorf("%s: got %v, want %v", key, line[key], value)
		}
	}
	delete(line, "time")
	if len(line) != len(want) {
		t.Errorf("unexpected fields in the line: %v", line)
	}
}
