package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/toddsky04-alt/noecho/internal/gitdiff"
	"github.com/toddsky04-alt/noecho/internal/reader"
	"github.com/toddsky04-alt/noecho/internal/report"
	"github.com/toddsky04-alt/noecho/internal/runner"
	"github.com/toddsky04-alt/noecho/internal/store"
)

// Server implements a zero-dependency MCP stdio JSON-RPC 2.0 server exposing
// stateful delta execution, delta file reading, lossless drill-down, and session status.
type Server struct {
	Workspace string
	SessionID string
	Engine    *runner.Engine
	Version   string
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id,omitempty"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve reads newline-delimited JSON-RPC 2.0 requests from in and writes responses to out.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	if s.Engine == nil {
		s.Engine = runner.New(nil)
	}
	if s.Workspace == "" {
		ws, err := os.Getwd()
		if err != nil {
			return err
		}
		s.Workspace = ws
	}
	if s.SessionID == "" {
		s.SessionID = "mcp"
	}
	if s.Version == "" {
		s.Version = "0.1.0"
	}

	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(out)

	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			_ = enc.Encode(rpcResponse{
				JSONRPC: "2.0",
				Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
			})
			continue
		}

		resp, reply := s.HandleRequest(ctx, req)
		if reply {
			if err := enc.Encode(resp); err != nil {
				return err
			}
		}
	}
	return sc.Err()
}

// HandleRequest processes a single MCP JSON-RPC 2.0 request.
func (s *Server) HandleRequest(ctx context.Context, req rpcRequest) (rpcResponse, bool) {
	switch req.Method {
	case "initialize":
		protoVersion := "2024-11-05"
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(req.Params) > 0 && json.Unmarshal(req.Params, &p) == nil && p.ProtocolVersion != "" {
			protoVersion = p.ProtocolVersion
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": protoVersion,
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    "noecho",
					"version": s.Version,
				},
			},
		}, true

	case "notifications/initialized", "initialized":
		return rpcResponse{}, false

	case "ping":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{}}, true

	case "tools/list":
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"tools": toolSchemas(),
			},
		}, true

	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32602, Message: "invalid params: " + err.Error()},
			}, true
		}
		text, isErr := s.dispatchTool(ctx, p.Name, p.Arguments)
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result: map[string]any{
				"content": []map[string]any{
					{"type": "text", "text": text},
				},
				"isError": isErr,
			},
		}, true

	default:
		if req.ID == nil {
			return rpcResponse{}, false
		}
		return rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Error:   &rpcError{Code: -32601, Message: "method not found: " + req.Method},
		}, true
	}
}

func (s *Server) dispatchTool(ctx context.Context, name string, rawArgs json.RawMessage) (string, bool) {
	switch name {
	case "delta_run":
		var a struct {
			Command   string `json:"command"`
			Key       string `json:"key"`
			Full      bool   `json:"full"`
			CacheNoOp bool   `json:"cache_noop"`
			TimeoutS  int    `json:"timeout_seconds"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.Command == "" {
			return "delta_run requires a non-empty 'command' string", true
		}
		timeout := 120 * time.Second
		if a.TimeoutS > 0 {
			timeout = time.Duration(a.TimeoutS) * time.Second
		}
		out, err := s.Engine.Run(ctx, runner.RunOptions{
			Workspace:  s.Workspace,
			SessionID:  s.SessionID,
			CommandKey: a.Key,
			Args:       []string{a.Command},
			Shell:      true,
			Full:       a.Full,
			CacheNoOp:  a.CacheNoOp,
			Timeout:    timeout,
		})
		if err != nil {
			return "delta_run error: " + err.Error(), true
		}
		return out.Rendered, false

	case "delta_read":
		var a struct {
			Path      string `json:"path"`
			Full      bool   `json:"full"`
			Outline   bool   `json:"outline"`
			StartLine int    `json:"start_line"`
			EndLine   int    `json:"end_line"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.Path == "" {
			return "delta_read requires a non-empty 'path' string", true
		}
		st, err := s.Engine.Store.Load(s.Workspace, s.SessionID)
		if err != nil {
			return "load state error: " + err.Error(), true
		}
		res, err := reader.Read(st, a.Path, reader.Options{
			Full:      a.Full,
			Outline:   a.Outline,
			StartLine: a.StartLine,
			EndLine:   a.EndLine,
		})
		if err != nil {
			return "delta_read error: " + err.Error(), true
		}
		if err := s.Engine.Store.Save(st); err != nil {
			return "save state error: " + err.Error(), true
		}
		return res.Output, false

	case "delta_drill":
		var a struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.ID == "" {
			return "delta_drill requires a non-empty 'id' (e.g. 'r2-e1', 'raw:2', or 'latest')", true
		}
		st, err := s.Engine.Store.Load(s.Workspace, s.SessionID)
		if err != nil {
			return "load state error: " + err.Error(), true
		}
		entry, ok := st.Drill[a.ID]
		if !ok {
			return fmt.Sprintf("drill id %q not found in session %q", a.ID, s.SessionID), true
		}
		st.AddEvent(store.LedgerEvent{
			Kind:          "drill",
			Key:           a.ID,
			RawTokens:     len(entry.Content) / 4,
			EmittedTokens: len(entry.Content) / 4,
		})
		_ = s.Engine.Store.Save(st)
		return fmt.Sprintf("[noecho drill | %s | run #%d | %s]\n%s\n", entry.ID, entry.RunNumber, entry.Title, entry.Content), false

	case "delta_diff":
		var a struct {
			Base    string `json:"base"`
			Staged  bool   `json:"staged"`
			Full    bool   `json:"full"`
			Context int    `json:"context"`
		}
		_ = json.Unmarshal(rawArgs, &a)
		st, err := s.Engine.Store.Load(s.Workspace, s.SessionID)
		if err != nil {
			return "load state error: " + err.Error(), true
		}
		res, err := gitdiff.Run(ctx, st, gitdiff.Options{
			Base:    a.Base,
			Staged:  a.Staged,
			Full:    a.Full,
			Context: a.Context,
		})
		if err != nil {
			return "delta_diff error: " + err.Error(), true
		}
		if err := s.Engine.Store.Save(st); err != nil {
			return "save state error: " + err.Error(), true
		}
		return res.Output, false

	case "delta_status":
		st, err := s.Engine.Store.Load(s.Workspace, s.SessionID)
		if err != nil {
			return "load state error: " + err.Error(), true
		}
		return report.FormatTerminal(st), false

	case "delta_reset":
		if err := s.Engine.Store.Reset(s.Workspace, s.SessionID); err != nil {
			return "reset error: " + err.Error(), true
		}
		return fmt.Sprintf("Session %q reset cleanly.", s.SessionID), false

	default:
		return "unknown tool: " + name, true
	}
}

func toolSchemas() []map[string]any {
	return []map[string]any{
		{
			"name":        "delta_run",
			"description": "Execute a shell command (tests, linters, builds, etc.) and return ONLY the semantic delta vs the previous run (FIXED, NEW, CHANGED, collapsed UNCHANGED) plus anti-thrash alerts for no-op re-runs, state oscillations, and stagnation.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"command":         map[string]any{"type": "string", "description": "Shell command to execute (e.g. 'pytest', 'go test ./...', 'npm test')"},
					"key":             map[string]any{"type": "string", "description": "Optional logical key to group runs"},
					"full":            map[string]any{"type": "boolean", "description": "Set true to emit full diagnostic bodies instead of delta-collapsed unchanged items"},
					"cache_noop":      map[string]any{"type": "boolean", "description": "Skip re-executing if workspace files are identical to the previous run"},
					"timeout_seconds": map[string]any{"type": "integer", "description": "Execution timeout in seconds (default 120)"},
				},
				"required": []string{"command"},
			},
		},
		{
			"name":        "delta_read",
			"description": "Read a file with session state awareness: returns a 1-line proof if unchanged since last read, a line-numbered unified diff if edited, a structural symbol outline if outline=true, or an exact line slice.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"path":       map[string]any{"type": "string", "description": "File path to read"},
					"outline":    map[string]any{"type": "boolean", "description": "Return structural symbol outline with line ranges instead of full file"},
					"full":       map[string]any{"type": "boolean", "description": "Force full file output even if previously read"},
					"start_line": map[string]any{"type": "integer", "description": "Optional 1-indexed inclusive start line"},
					"end_line":   map[string]any{"type": "integer", "description": "Optional 1-indexed inclusive end line"},
				},
				"required": []string{"path"},
			},
		},
		{
			"name":        "delta_diff",
			"description": "Run stateful git diff that automatically collapses lockfiles/generated/minified noise and omits file diffs already seen earlier in this session.",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"base":    map[string]any{"type": "string", "description": "Optional git ref to diff against (e.g. 'HEAD', 'main')"},
					"staged":  map[string]any{"type": "boolean", "description": "Diff staged changes (--cached)"},
					"full":    map[string]any{"type": "boolean", "description": "Force full diff including previously seen files and lockfiles"},
					"context": map[string]any{"type": "integer", "description": "Unified context lines (default 3)"},
				},
			},
		},
		{
			"name":        "delta_drill",
			"description": "Losslessly retrieve the full traceback or raw output for any collapsed item ID (e.g. 'r2-e3', 'raw:2', 'diff-abc123', or 'latest').",
			"inputSchema": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"id": map[string]any{"type": "string", "description": "Drill ID printed in a delta_run or delta_diff output"},
				},
				"required": []string{"id"},
			},
		},
		{
			"name":        "delta_status",
			"description": "Show the current session's token savings ledger, anti-thrash alerts caught, and estimated API cost saved.",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			"name":        "delta_reset",
			"description": "Clear stored session snapshots to start a fresh baseline.",
			"inputSchema": map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
	}
}
