package mcp

import (
	"strings"
	"testing"
)

// TestFileToolsAreHiddenFromMCP pins that the path-level file tools, including
// shred and age encryption, stay outside the exposed tool domains. The allowlist
// is prefix-based and intentionally excludes tool.files.*.
func TestFileToolsAreHiddenFromMCP(t *testing.T) {
	for _, toolID := range []string{
		"tool.files.shred",
		"tool.files.encrypt",
		"tool.files.decrypt",
		"tool.files.checksum",
		"tool.files.rename",
		"tool.files.split",
		"tool.files.join",
	} {
		if !isExcludedTool(toolID) {
			t.Fatalf("%s must be excluded from MCP", toolID)
		}
	}
	if isExcludedTool("tool.pdf.merge") {
		t.Fatal("tool.pdf.merge must stay exposed")
	}

	server, _ := newIntegrationServer(t, nil)
	for _, toolID := range []string{"tool.files.shred", "tool.files.encrypt", "tool.files.decrypt", "tool.files.split", "tool.files.join"} {
		payload, isError := callIntegrationTool(t, server, "run_job", map[string]any{
			"toolId":     toolID,
			"inputPaths": []string{"/tmp/whatever.txt"},
		})
		if !isError {
			t.Fatalf("%s run should be refused, got %#v", toolID, payload)
		}
		if code := payloadErrorCode(payload); code != "TOOL_NOT_FOUND" {
			t.Fatalf("%s error code = %q, want TOOL_NOT_FOUND", toolID, code)
		}
		if message := payloadErrorMessage(payload); !strings.Contains(message, "not available over MCP") {
			t.Fatalf("%s message = %q, want the MCP exclusion explanation", toolID, message)
		}
	}
}
