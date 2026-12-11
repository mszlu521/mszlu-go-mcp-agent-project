package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRunbookSearchReturnsVersionedEvidence(t *testing.T) {
	source, err := loadRunbook()
	if err != nil {
		t.Fatal(err)
	}
	items, err := search(source, "课程源码下载返回 503", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "RUNBOOK-ACCESS-001" || items[0].Version != "after-sales-evidence-v1" {
		t.Fatalf("unexpected evidence: %#v", items)
	}
}

func TestRunbookSearchFallsBackToHumanReview(t *testing.T) {
	source, err := loadRunbook()
	if err != nil {
		t.Fatal(err)
	}
	items, err := search(source, "火星基地失联", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "RUNBOOK-REVIEW-001" {
		t.Fatalf("unknown topic must route to human review: %#v", items)
	}
}

func TestRunbookSearchRejectsInvalidBounds(t *testing.T) {
	source, err := loadRunbook()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		query string
		limit int
		want  bool
	}{
		{"empty", " ", 1, false},
		{"120 code points", strings.Repeat("x", 120), 1, true},
		{"121 code points", strings.Repeat("x", 121), 1, false},
		{"minimum result count", "503", 1, true},
		{"zero results", "503", 0, false},
		{"above result limit", "503", 4, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := search(source, tc.query, tc.limit)
			if got := err == nil; got != tc.want {
				t.Fatalf("accepted=%v, want %v, err=%v", got, tc.want, err)
			}
		})
	}
}

func TestHostRejectsUnknownToolAndUntrustedArguments(t *testing.T) {
	available := map[string]bool{toolName: true}
	valid := map[string]any{"query": "503", "limit": float64(3)}
	if _, err := validatePlan("shell", valid, available); err == nil {
		t.Fatal("unknown tool must be rejected by the host")
	}
	if _, err := validatePlan(toolName, valid, map[string]bool{}); err == nil {
		t.Fatal("a tool absent from live discovery must be rejected")
	}
	for _, args := range []map[string]any{
		{"query": "503", "path": "C:/"},
		{"query": "503", "limit": true},
		{"query": "503", "limit": float64(3.5)},
		{"query": " ", "limit": float64(1)},
		{"query": strings.Repeat("x", 121)},
	} {
		if _, err := validatePlan(toolName, args, available); err == nil {
			t.Errorf("invalid plan should be rejected: %#v", args)
		}
	}
	validated, err := validatePlan(toolName, map[string]any{"query": " 503 "}, available)
	if err != nil || validated["query"] != "503" || validated["limit"] != maxResults {
		t.Fatalf("valid plan should normalize query and default limit: %#v, %v", validated, err)
	}
}

func TestMCPRejectsOutOfRangeInput(t *testing.T) {
	source, err := loadRunbook()
	if err != nil {
		t.Fatal(err)
	}
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := newServer(source).Connect(context.Background(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := mcp.NewClient(&mcp.Implementation{Name: "test-host", Version: "1.0.0"}, nil)
	session, err := client.Connect(context.Background(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	result, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      toolName,
		Arguments: map[string]any{"query": "503", "limit": 99},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError {
		t.Fatalf("out-of-range input should become a tool error: %#v", result)
	}
}

func TestHostRejectsResultOverByteLimit(t *testing.T) {
	encoded, err := json.Marshal(searchOutput{Items: []evidence{{
		ID: "RUNBOOK-LARGE-001", Version: "v1", Category: "test",
		Text: strings.Repeat("中", 6000),
	}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) <= 16*1024 {
		t.Fatalf("fixture is only %d bytes; expected more than 16 KiB", len(encoded))
	}
	if _, err := decodeBoundedResult(encoded); err == nil {
		t.Fatal("oversized result was accepted")
	}
}

func TestHostAcceptsSmallResultWithinByteLimit(t *testing.T) {
	encoded, err := json.Marshal(searchOutput{Items: []evidence{{
		ID: "RUNBOOK-SMALL-001", Version: "v1", Category: "test", Text: "核对服务状态",
	}}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeBoundedResult(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != 1 || got.Items[0].Text != "核对服务状态" {
		t.Fatalf("unexpected decoded result: %+v", got)
	}
}

func TestMCPStdioSubprocessRoundTrip(t *testing.T) {
	if testing.Short() {
		t.Skip("subprocess integration is excluded by -short")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	output, err := runClient(ctx, "go", "run", ".", "--server")
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			t.Fatalf("MCP stdio subprocess timed out: %v", err)
		}
		t.Fatal(err)
	}
	if len(output.Items) != 1 || output.Items[0].ID != "RUNBOOK-ACCESS-001" {
		t.Fatalf("unexpected subprocess result: %#v", output)
	}
}
