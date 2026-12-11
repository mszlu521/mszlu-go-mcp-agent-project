package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

//go:embed support_runbook-v1.json
var runbookFile embed.FS

const (
	serverName = "mszlu-after-sales-runbook"
	toolName   = "search_support_runbook"
	maxResults = 3
)

type runbook struct {
	Version string  `json:"version"`
	Entries []entry `json:"entries"`
}

type entry struct {
	ID       string   `json:"id"`
	Category string   `json:"category"`
	Keywords []string `json:"keywords"`
	Text     string   `json:"text"`
}

type searchInput struct {
	Query string `json:"query" jsonschema:"Natural-language support issue to look up"`
	Limit *int   `json:"limit,omitempty" jsonschema:"Maximum number of evidence entries, from 1 to 3"`
}

type evidence struct {
	ID       string `json:"id" jsonschema:"Stable runbook entry identifier"`
	Version  string `json:"version" jsonschema:"Version of the source runbook"`
	Category string `json:"category" jsonschema:"Business category"`
	Text     string `json:"text" jsonschema:"Approved synthetic next-step guidance"`
}

type searchOutput struct {
	Items []evidence `json:"items"`
}

func validatePlan(name string, arguments map[string]any, availableTools map[string]bool) (map[string]any, error) {
	if name != toolName || !availableTools[name] {
		return nil, fmt.Errorf("tool %q is not approved or available", name)
	}
	for key := range arguments {
		if key != "query" && key != "limit" {
			return nil, fmt.Errorf("unknown argument %q", key)
		}
	}
	query, ok := arguments["query"].(string)
	if !ok || len([]rune(strings.TrimSpace(query))) == 0 || len([]rune(strings.TrimSpace(query))) > 120 {
		return nil, errors.New("query must contain 1-120 characters")
	}
	limit := float64(maxResults)
	if raw, exists := arguments["limit"]; exists {
		switch value := raw.(type) {
		case int:
			limit = float64(value)
		case float64:
			limit = value
		default:
			return nil, errors.New("limit must be an integer from 1 to 3")
		}
	}
	if limit != float64(int(limit)) || limit < 1 || limit > maxResults {
		return nil, errors.New("limit must be an integer from 1 to 3")
	}
	return map[string]any{"query": strings.TrimSpace(query), "limit": int(limit)}, nil
}

func loadRunbook() (runbook, error) {
	data, err := runbookFile.ReadFile("support_runbook-v1.json")
	if err != nil {
		return runbook{}, err
	}
	var source runbook
	if err := json.Unmarshal(data, &source); err != nil {
		return runbook{}, err
	}
	if source.Version == "" || len(source.Entries) == 0 {
		return runbook{}, errors.New("runbook must contain a version and entries")
	}
	seen := make(map[string]struct{}, len(source.Entries))
	for _, item := range source.Entries {
		if item.ID == "" || strings.TrimSpace(item.Text) == "" {
			return runbook{}, errors.New("runbook entries require an id and text")
		}
		if _, exists := seen[item.ID]; exists {
			return runbook{}, fmt.Errorf("duplicate runbook id %q", item.ID)
		}
		seen[item.ID] = struct{}{}
	}
	return source, nil
}

func search(source runbook, query string, limit int) ([]evidence, error) {
	query = strings.TrimSpace(query)
	if len([]rune(query)) == 0 || len([]rune(query)) > 120 {
		return nil, errors.New("query must contain 1-120 characters")
	}
	if limit < 1 || limit > maxResults {
		return nil, fmt.Errorf("limit must be from 1 to %d", maxResults)
	}
	folded := strings.ToLower(query)
	matches := make([]evidence, 0, limit)
	for _, item := range source.Entries {
		matched := false
		for _, keyword := range item.Keywords {
			if strings.Contains(folded, strings.ToLower(keyword)) {
				matched = true
				break
			}
		}
		if matched {
			matches = append(matches, evidence{ID: item.ID, Version: source.Version, Category: item.Category, Text: item.Text})
		}
		if len(matches) == limit {
			break
		}
	}
	if len(matches) == 0 {
		for _, item := range source.Entries {
			if len(item.Keywords) == 0 {
				matches = append(matches, evidence{ID: item.ID, Version: source.Version, Category: item.Category, Text: item.Text})
				break
			}
		}
	}
	if len(matches) == 0 {
		return nil, errors.New("runbook has no human-review fallback")
	}
	return matches, nil
}

func newServer(source runbook) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: serverName, Version: "1.0.0"}, &mcp.ServerOptions{
		Instructions: "Read-only access to a versioned synthetic support runbook. Results are guidance, not proof of account entitlement.",
	})
	mcp.AddTool[searchInput, searchOutput](server, &mcp.Tool{
		Name:        toolName,
		Description: "Search the approved synthetic support runbook and return versioned evidence. Never treats the query as authorization or proof of purchase.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, input searchInput) (*mcp.CallToolResult, searchOutput, error) {
		limit := maxResults
		if input.Limit != nil {
			limit = *input.Limit
		}
		items, err := search(source, input.Query, limit)
		if err != nil {
			return nil, searchOutput{}, err
		}
		return nil, searchOutput{Items: items}, nil
	})
	return server
}

func runServer(ctx context.Context) error {
	source, err := loadRunbook()
	if err != nil {
		return err
	}
	return newServer(source).Run(ctx, &mcp.StdioTransport{})
}

func runClient(ctx context.Context, command string, args ...string) (searchOutput, error) {
	if command == "" {
		return searchOutput{}, errors.New("server command is required")
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "mszlu-local-host", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.CommandTransport{Command: exec.CommandContext(ctx, command, args...)}, nil)
	if err != nil {
		return searchOutput{}, fmt.Errorf("connect to MCP server: %w", err)
	}
	defer session.Close()

	listing, err := session.ListTools(ctx, nil)
	if err != nil {
		return searchOutput{}, fmt.Errorf("discover MCP tools: %w", err)
	}
	available := make(map[string]bool, len(listing.Tools))
	for _, tool := range listing.Tools {
		available[tool.Name] = true
	}
	arguments, err := validatePlan(toolName, map[string]any{"query": "课程源码下载返回 503", "limit": float64(maxResults)}, available)
	if err != nil {
		return searchOutput{}, err
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      toolName,
		Arguments: arguments,
	})
	if err != nil {
		return searchOutput{}, fmt.Errorf("call approved MCP tool: %w", err)
	}
	if result.IsError {
		return searchOutput{}, errors.New("MCP tool returned an application error")
	}
	encoded, err := json.Marshal(result.StructuredContent)
	if err != nil {
		return searchOutput{}, err
	}
	return decodeBoundedResult(encoded)
}

func decodeBoundedResult(encoded []byte) (searchOutput, error) {
	if len(encoded) > 16*1024 {
		return searchOutput{}, errors.New("MCP result exceeds 16 KiB")
	}
	var output searchOutput
	if err := json.Unmarshal(encoded, &output); err != nil {
		return searchOutput{}, fmt.Errorf("decode MCP result: %w", err)
	}
	return output, nil
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--server" {
		if err := runServer(context.Background()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := runClient(ctx, "go", "run", ".", "--server")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := json.NewEncoder(os.Stdout).Encode(output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
