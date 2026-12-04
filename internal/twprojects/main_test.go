package twprojects_test

import (
	"github.com/teamwork/mcp/v2/internal/testutil"
)

// Re-export the shared utilities for convenience
var (
	mcpServerMock                = testutil.ProjectsMCPServerMock
	mcpServerMockWithRequestBody = testutil.ProjectsMCPServerMockWithRequestBody
	mcpServerRecordingMock       = testutil.ProjectsMCPServerRecordingMock
)
