package runner

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/toddsky04-alt/noecho/internal/delta"
	"github.com/toddsky04-alt/noecho/internal/parser"
	"github.com/toddsky04-alt/noecho/internal/sanitize"
	"github.com/toddsky04-alt/noecho/internal/store"
	"github.com/toddsky04-alt/noecho/internal/tokens"
)

// RunOptions controls command execution and delta rendering.
type RunOptions struct {
	Workspace  string
	SessionID  string
	CommandKey string   // Optional explicit logical key; defaults to normalized command
	Args       []string // Command and arguments (or single shell string if Shell=true)
	Shell      bool     // Execute Args[0] via sh -c
	Full       bool     // Show full output / all unchanged items
	Force      bool     // Never short-circuit cached no-op runs
	CacheNoOp  bool     // Skip re-executing when workspace fingerprint is identical to previous run
	Timeout    time.Duration
}

// IngestOptions controls piping already-captured command output into the delta engine.
type IngestOptions struct {
	Workspace  string
	SessionID  string
	CommandKey string
	Command    string
	RawOutput  string
	ExitCode   int
	DurationMs int64
	Full       bool
}

// Outcome is the full result of running or ingesting a command through noecho.
type Outcome struct {
	RunNumber     int
	CommandKey    string
	ParserName    string
	ExitCode      int
	DurationMs    int64
	Cached        bool
	RawTokens     int
	EmittedTokens int
	SavedTokens   int
	Rendered      string
	Alerts        []delta.Alert
	Delta         delta.Result
	Metrics       delta.TrajectoryMetrics
}

// Engine coordinates Store, execution, workspace fingerprinting, parsing, and delta rendering.
type Engine struct {
	Store *store.Store
}

// New creates an Engine backed by st (or a default Store if nil).
func New(st *store.Store) *Engine {
	if st == nil {
		st = store.New("")
	}
	return &Engine{Store: st}
}

// Run executes a command, computes workspace fingerprint, applies semantic delta + anti-thrash, and persists state.
func (e *Engine) Run(ctx context.Context, opts RunOptions) (*Outcome, error) {
	if len(opts.Args) == 0 {
		return nil, errors.New("no command specified")
	}
	ws := opts.Workspace
	if ws == "" {
		var err error
		ws, err = os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("getwd: %w", err)
		}
	}
	cmdStr := strings.Join(opts.Args, " ")
	cmdKey := opts.CommandKey
	if cmdKey == "" {
		cmdKey = NormalizeCommandKey(cmdStr)
	}

	st, err := e.Store.Load(ws, opts.SessionID)
	if err != nil {
		return nil, err
	}

	wsHash := WorkspaceFingerprint(ws)
	hist := st.Commands[cmdKey]

	// Optional No-Op short-circuit: skip redundant re-execution when nothing in the workspace changed.
	if opts.CacheNoOp && !opts.Force && !opts.Full && hist != nil && len(hist.Runs) > 0 {
		prev := hist.Runs[len(hist.Runs)-1]
		if wsHash != "" && prev.WorkspaceHash == wsHash {
			runNum := hist.TotalRuns + 1
			dRes := delta.Result{Unchanged: prev.Items}
			alerts := delta.AnalyzeLoop(hist, wsHash, prev.DiagSetHash, prev.FailedCount, prev.ExitCode)
			rendered := delta.Render(dRes, alerts, delta.RenderOptions{
				RunNumber:    runNum,
				CommandKey:   cmdKey,
				ParserName:   prev.Parser,
				ExitCode:     prev.ExitCode,
				PassedCount:  prev.PassedCount,
				FailedCount:  prev.FailedCount,
				WarningCount: prev.WarningCount,
				RawTokens:    prev.RawTokens,
				Cached:       true,
			})
			emittedTok := tokens.Estimate(rendered)
			savedTok := maxZero(prev.RawTokens - emittedTok)
			flags := alertFlags(alerts)
			flags = append(flags, "cached")
			st.AddEvent(store.LedgerEvent{
				Kind:          "run",
				Key:           cmdKey,
				Parser:        prev.Parser,
				RawTokens:     prev.RawTokens,
				EmittedTokens: emittedTok,
				SavedTokens:   savedTok,
				ExitCode:      prev.ExitCode,
				Flags:         flags,
			})
			if err := e.Store.Save(st); err != nil {
				return nil, err
			}
			return &Outcome{
				RunNumber:     runNum,
				CommandKey:    cmdKey,
				ParserName:    prev.Parser,
				ExitCode:      prev.ExitCode,
				Cached:        true,
				RawTokens:     prev.RawTokens,
				EmittedTokens: emittedTok,
				SavedTokens:   savedTok,
				Rendered:      rendered,
				Alerts:        alerts,
				Delta:         dRes,
			}, nil
		}
	}

	if opts.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Timeout)
		defer cancel()
	}

	var cmd *exec.Cmd
	if opts.Shell {
		if runtime.GOOS == "windows" {
			cmd = exec.CommandContext(ctx, "cmd", "/C", opts.Args[0])
		} else {
			cmd = exec.CommandContext(ctx, "sh", "-c", opts.Args[0])
		}
	} else {
		cmd = exec.CommandContext(ctx, opts.Args[0], opts.Args[1:]...)
	}
	cmd.Dir = ws

	var combined bytes.Buffer
	cmd.Stdout = &combined
	cmd.Stderr = &combined

	start := time.Now()
	runErr := cmd.Run()
	durMs := time.Since(start).Milliseconds()

	exitCode := 0
	if runErr != nil {
		var exitErr *exec.ExitError
		if errors.As(runErr, &exitErr) {
			exitCode = exitErr.ExitCode()
		} else {
			// Command failed to start or timed out.
			if combined.Len() > 0 {
				combined.WriteByte('\n')
			}
			combined.WriteString(runErr.Error())
			exitCode = 127
		}
	}

	return e.process(st, wsHash, IngestOptions{
		Workspace:  ws,
		SessionID:  opts.SessionID,
		CommandKey: cmdKey,
		Command:    cmdStr,
		RawOutput:  combined.String(),
		ExitCode:   exitCode,
		DurationMs: durMs,
		Full:       opts.Full,
	}, "run")
}

// Ingest processes externally captured command output through the stateful delta engine.
func (e *Engine) Ingest(opts IngestOptions) (*Outcome, error) {
	ws := opts.Workspace
	if ws == "" {
		var err error
		ws, err = os.Getwd()
		if err != nil {
			return nil, fmt.Errorf("getwd: %w", err)
		}
	}
	cmdKey := opts.CommandKey
	if cmdKey == "" {
		cmdKey = NormalizeCommandKey(opts.Command)
	}
	if cmdKey == "" {
		cmdKey = "stdin"
	}
	opts.CommandKey = cmdKey
	if opts.Command == "" {
		opts.Command = cmdKey
	}

	st, err := e.Store.Load(ws, opts.SessionID)
	if err != nil {
		return nil, err
	}
	wsHash := WorkspaceFingerprint(ws)
	return e.process(st, wsHash, opts, "ingest")
}

func (e *Engine) process(st *store.SessionState, wsHash string, opts IngestOptions, eventKind string) (*Outcome, error) {
	rawTok := tokens.Estimate(opts.RawOutput)
	cleaned := sanitize.Clean(opts.RawOutput)
	parsed := parser.AutoParse(opts.Command, cleaned, opts.ExitCode)

	hist, ok := st.Commands[opts.CommandKey]
	if !ok {
		hist = &store.CommandHistory{CommandKey: opts.CommandKey}
		st.Commands[opts.CommandKey] = hist
	}

	var prev *store.RunSnapshot
	if len(hist.Runs) > 0 {
		p := hist.Runs[len(hist.Runs)-1]
		prev = &p
	}

	runNum := hist.TotalRuns + 1
	items, rawDrillID := delta.AssignDrillIDs(st, opts.CommandKey, runNum, parsed.Items, cleaned)
	diagHash := delta.ComputeDiagSetHash(items)
	dRes := delta.ComputeDelta(prev, items)
	alerts := delta.AnalyzeLoopWithItems(hist, wsHash, diagHash, parsed.FailedCount, opts.ExitCode, items)
	changedFiles := DirtyWorkspaceFiles(opts.Workspace)
	metrics := delta.ComputeMetrics(prev, items, dRes, changedFiles)

	rendered := delta.Render(dRes, alerts, delta.RenderOptions{
		RunNumber:    runNum,
		CommandKey:   opts.CommandKey,
		ParserName:   parsed.ParserName,
		ExitCode:     opts.ExitCode,
		PassedCount:  parsed.PassedCount,
		FailedCount:  parsed.FailedCount,
		WarningCount: parsed.WarningCount,
		RawTokens:    rawTok,
		Full:         opts.Full,
		ChangedFiles: changedFiles,
		RawDrillID:   rawDrillID,
	})
	emittedTok := tokens.Estimate(rendered)
	savedTok := maxZero(rawTok - emittedTok)

	snap := store.RunSnapshot{
		RunNumber:      runNum,
		Timestamp:      time.Now().UTC(),
		Command:        opts.Command,
		Parser:         parsed.ParserName,
		ExitCode:       opts.ExitCode,
		DurationMs:     opts.DurationMs,
		WorkspaceHash:  wsHash,
		DiagSetHash:    diagHash,
		PassedCount:    parsed.PassedCount,
		FailedCount:    parsed.FailedCount,
		WarningCount:   parsed.WarningCount,
		RawTokens:      rawTok,
		EmittedTokens:  emittedTok,
		Items:          items,
		RawOutput:      cleaned,
		RenderedOutput: rendered,
	}
	hist.TotalRuns = runNum
	hist.Runs = append(hist.Runs, snap)

	st.AddEvent(store.LedgerEvent{
		Kind:          eventKind,
		Key:           opts.CommandKey,
		Parser:        parsed.ParserName,
		RawTokens:     rawTok,
		EmittedTokens: emittedTok,
		SavedTokens:   savedTok,
		ExitCode:      opts.ExitCode,
		DurationMs:    opts.DurationMs,
		Flags:         alertFlags(alerts),
	})

	if err := e.Store.Save(st); err != nil {
		return nil, err
	}

	return &Outcome{
		RunNumber:     runNum,
		CommandKey:    opts.CommandKey,
		ParserName:    parsed.ParserName,
		ExitCode:      opts.ExitCode,
		DurationMs:    opts.DurationMs,
		RawTokens:     rawTok,
		EmittedTokens: emittedTok,
		SavedTokens:   savedTok,
		Rendered:      rendered,
		Alerts:        alerts,
		Delta:         dRes,
		Metrics:       metrics,
	}, nil
}

// DirtyWorkspaceFiles returns the list of modified/untracked files in a git workspace
// for causal edit-to-failure attribution. Returns nil for non-git workspaces.
func DirtyWorkspaceFiles(dir string) []string {
	if dir == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 1000*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "status", "--porcelain=v1", "-uall")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var files []string
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if len(line) < 4 {
			continue
		}
		rel := strings.TrimSpace(line[3:])
		if idx := strings.Index(rel, " -> "); idx >= 0 {
			rel = rel[idx+4:]
		}
		rel = strings.Trim(rel, `"`)
		if rel != "" {
			files = append(files, rel)
		}
	}
	return files
}

// NormalizeCommandKey collapses whitespace so equivalent invocations share state.
func NormalizeCommandKey(cmd string) string {
	fields := strings.Fields(strings.TrimSpace(cmd))
	return strings.Join(fields, " ")
}

// WorkspaceFingerprint computes a fast, deterministic fingerprint of the workspace's
// current file state to detect no-op re-runs and state oscillations.
func WorkspaceFingerprint(dir string) string {
	// Fast path: git working tree fingerprint (HEAD + staged/unstaged diff + untracked stat).
	if fp, ok := gitWorkspaceFingerprint(dir); ok {
		return fp
	}
	// Fallback: bounded filesystem walk hashing relative path, size, and mtime.
	return walkWorkspaceFingerprint(dir)
}

func gitWorkspaceFingerprint(dir string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	headCmd := exec.CommandContext(ctx, "git", "rev-parse", "--verify", "HEAD")
	headCmd.Dir = dir
	headOut, err := headCmd.Output()
	if err != nil {
		// Might be an empty git repo without commits yet; check --is-inside-work-tree.
		chk := exec.CommandContext(ctx, "git", "rev-parse", "--is-inside-work-tree")
		chk.Dir = dir
		if out, err2 := chk.Output(); err2 != nil || strings.TrimSpace(string(out)) != "true" {
			return "", false
		}
		headOut = []byte("unborn")
	}

	statusCmd := exec.CommandContext(ctx, "git", "status", "--porcelain=v1", "-uall")
	statusCmd.Dir = dir
	statusOut, err := statusCmd.Output()
	if err != nil {
		return "", false
	}

	h := sha256.New()
	h.Write([]byte("git:"))
	h.Write(bytes.TrimSpace(headOut))
	h.Write([]byte("\n"))
	h.Write(statusOut)
	h.Write([]byte("\n"))

	// Hash the content of dirty/untracked files (bounded per file for speed).
	lines := strings.Split(strings.TrimRight(string(statusOut), "\n"), "\n")
	for _, line := range lines {
		if len(line) < 4 {
			continue
		}
		rel := strings.TrimSpace(line[3:])
		if idx := strings.Index(rel, " -> "); idx >= 0 {
			rel = rel[idx+4:]
		}
		rel = strings.Trim(rel, `"`)
		full := filepath.Join(dir, rel)
		info, statErr := os.Stat(full)
		if statErr != nil || info.IsDir() {
			h.Write([]byte("deleted:" + rel + "\n"))
			continue
		}
		if info.Size() <= 256*1024 {
			if data, readErr := os.ReadFile(full); readErr == nil {
				h.Write([]byte("file:" + rel + ":"))
				h.Write(data)
				h.Write([]byte("\n"))
				continue
			}
		}
		fmt.Fprintf(h, "stat:%s:%d:%d\n", rel, info.Size(), info.ModTime().UnixNano())
	}

	return hex.EncodeToString(h.Sum(nil)[:8]), true
}

var skipDirs = map[string]bool{
	".git":         true,
	"node_modules": true,
	"vendor":       true,
	"target":       true,
	".venv":        true,
	"venv":         true,
	"__pycache__":  true,
	".noecho":      true,
	"dist":         true,
	"build":        true,
	".next":        true,
	".cache":       true,
}

func walkWorkspaceFingerprint(dir string) string {
	var entries []string
	const maxFiles = 3000
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != dir && skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		if len(entries) >= maxFiles {
			return filepath.SkipAll
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			rel = path
		}
		entries = append(entries, fmt.Sprintf("%s|%d|%d", rel, info.Size(), info.ModTime().UnixNano()))
		return nil
	})
	sort.Strings(entries)
	h := sha256.Sum256([]byte("fs:" + strings.Join(entries, "\n")))
	return hex.EncodeToString(h[:8])
}

func alertFlags(alerts []delta.Alert) []string {
	if len(alerts) == 0 {
		return nil
	}
	flags := make([]string, 0, len(alerts))
	for _, a := range alerts {
		flags = append(flags, string(a.Kind))
	}
	return flags
}

func maxZero(n int) int {
	if n < 0 {
		return 0
	}
	return n
}
