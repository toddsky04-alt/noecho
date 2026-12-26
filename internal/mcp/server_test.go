package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/toddsky04-alt/noecho/internal/runner"
	"github.com/toddsky04-alt/noecho/internal/store"
)

func TestMCPProtocolEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	ws := filepath.Join(tmp, "ws")
	_ = os.MkdirAll(ws, 0o755)
	sample := filepath.Join(ws, "hello.py")
	_ = os.WriteFile(sample, []byte("def greet(name):\n    return f'hi {name}'\n"), 0o644)

	srv := &Server{
		Workspace: ws,
		SessionID: "test-mcp",
		Engine:    runner.New(store.New(filepath.Join(tmp, "state"))),
		Version:   "0.1.0-test",
	}

	sampleJSON, err := json.Marshal(sample)
	if err != nil {
		t.Fatal(err)
	}

	reqs := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"delta_read","arguments":{"path":` + string(sampleJSON) + `,"outline":true}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"delta_run","arguments":{"command":"echo ok"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"delta_status","arguments":{}}}`,
	}

	var out bytes.Buffer
	if err := srv.Serve(context.Background(), strings.NewReader(strings.Join(reqs, "\n")+"\n"), &out); err != nil {
		t.Fatalf("Serve failed: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("expected 5 JSON-RPC responses (notification yields no reply), got %d:\n%s", len(lines), out.String())
	}

	var listResp struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &listResp); err != nil {
		t.Fatal(err)
	}
	if len(listResp.Result.Tools) != 6 {
		t.Fatalf("expected 6 MCP tools, got %d", len(listResp.Result.Tools))
	}

	if !strings.Contains(lines[2], "greet") {
		t.Fatalf("expected outline response containing greet, got %s", lines[2])
	}
	if !strings.Contains(lines[4], "noecho Session Efficiency Ledger") {
		t.Fatalf("expected ledger in delta_status, got %s", lines[4])
	}
}
