package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	MaxRunsPerCommand = 40
	MaxLedgerEvents   = 500
)

// DiagnosticItem is a persisted semantic unit from a command run (e.g., one failed test or compiler error).
type DiagnosticItem struct {
	ID          string `json:"id"`   // Short drill-down handle like "e1"
	Key         string `json:"key"`  // Stable identity (e.g. "pytest::tests/test_auth.py::test_login")
	Kind        string `json:"kind"` // "test_fail", "error", "warning", "block"
	File        string `json:"file,omitempty"`
	Line        int    `json:"line,omitempty"`
	Summary     string `json:"summary"`      // Single-line compact description
	Body        string `json:"body"`         // Full traceback/context for drill-down
	ContentHash string `json:"content_hash"` // Hash of normalized Body to detect changed failure reasons
}

// RunSnapshot records one execution of a normalized command key.
type RunSnapshot struct {
	RunNumber      int              `json:"run_number"`
	Timestamp      time.Time        `json:"timestamp"`
	Command        string           `json:"command"`
	Parser         string           `json:"parser"`
	ExitCode       int              `json:"exit_code"`
	DurationMs     int64            `json:"duration_ms"`
	WorkspaceHash  string           `json:"workspace_hash"`
	DiagSetHash    string           `json:"diag_set_hash"`
	PassedCount    int              `json:"passed_count,omitempty"`
	FailedCount    int              `json:"failed_count"`
	WarningCount   int              `json:"warning_count,omitempty"`
	RawTokens      int              `json:"raw_tokens"`
	EmittedTokens  int              `json:"emitted_tokens"`
	Items          []DiagnosticItem `json:"items,omitempty"`
	RawOutput      string           `json:"raw_output,omitempty"` // Stored only on latest run to keep state compact
	RenderedOutput string           `json:"rendered_output,omitempty"`
}

// CommandHistory tracks runs of one logical command (e.g., "pytest", "go test ./...").
type CommandHistory struct {
	CommandKey string        `json:"command_key"`
	TotalRuns  int           `json:"total_runs"`
	Runs       []RunSnapshot `json:"runs"`
}

// FileSnapshot tracks the last version of a file seen by the agent in this session.
type FileSnapshot struct {
	Path       string    `json:"path"`
	SHA256     string    `json:"sha256"`
	LineCount  int       `json:"line_count"`
	Lines      []string  `json:"lines"`
	ReadCount  int       `json:"read_count"`
	LastTurn   int       `json:"last_turn"`
	LastReadAt time.Time `json:"last_read_at"`
}

// DrillEntry allows lossless on-demand retrieval of any collapsed error or raw run output.
type DrillEntry struct {
	ID         string    `json:"id"`
	CommandKey string    `json:"command_key"`
	RunNumber  int       `json:"run_number"`
	Title      string    `json:"title"`
	Content    string    `json:"content"`
	CreatedAt  time.Time `json:"created_at"`
}

// LedgerEvent records token and behavioral efficiency metrics per action.
type LedgerEvent struct {
	Seq           int       `json:"seq"`
	Timestamp     time.Time `json:"timestamp"`
	Kind          string    `json:"kind"` // "run", "ingest", "read", "drill"
	Key           string    `json:"key"`
	Parser        string    `json:"parser,omitempty"`
	RawTokens     int       `json:"raw_tokens"`
	EmittedTokens int       `json:"emitted_tokens"`
	SavedTokens   int       `json:"saved_tokens"`
	ExitCode      int       `json:"exit_code,omitempty"`
	DurationMs    int64     `json:"duration_ms,omitempty"`
	Flags         []string  `json:"flags,omitempty"` // "noop", "oscillation", "stagnation", "unchanged_file", "delta_file", "outline", "cached"
}

// SessionState holds all stateful memory for one workspace/session pair.
type SessionState struct {
	Version   int                        `json:"version"`
	SessionID string                     `json:"session_id"`
	Workspace string                     `json:"workspace"`
	Turn      int                        `json:"turn"`
	CreatedAt time.Time                  `json:"created_at"`
	UpdatedAt time.Time                  `json:"updated_at"`
	Commands  map[string]*CommandHistory `json:"commands"`
	Files     map[string]*FileSnapshot   `json:"files"`
	Drill     map[string]DrillEntry      `json:"drill"`
	Events    []LedgerEvent              `json:"events"`
}

// Store persists SessionState atomically on local disk without dirtying the target git repo.
type Store struct {
	BaseDir string
}

// DefaultBaseDir resolves the storage directory from NOECHO_STATE_DIR or the user's cache dir.
func DefaultBaseDir() string {
	if env := os.Getenv("NOECHO_STATE_DIR"); env != "" {
		return env
	}
	if cacheDir, err := os.UserCacheDir(); err == nil && cacheDir != "" {
		return filepath.Join(cacheDir, "noecho")
	}
	return filepath.Join(os.TempDir(), "noecho")
}

// New creates a Store rooted at baseDir (or DefaultBaseDir if empty).
func New(baseDir string) *Store {
	if baseDir == "" {
		baseDir = DefaultBaseDir()
	}
	return &Store{BaseDir: baseDir}
}

// SessionPath computes the deterministic JSON path for (workspace, sessionID).
func (s *Store) SessionPath(workspace, sessionID string) string {
	if sessionID == "" {
		sessionID = "default"
	}
	abs, err := filepath.Abs(workspace)
	if err != nil {
		abs = workspace
	}
	h := sha256.Sum256([]byte(abs + "::" + sessionID))
	key := hex.EncodeToString(h[:8])
	return filepath.Join(s.BaseDir, "sessions", fmt.Sprintf("%s-%s.json", sanitizeFileComponent(sessionID), key))
}

func sanitizeFileComponent(in string) string {
	out := make([]byte, 0, len(in))
	for i := 0; i < len(in); i++ {
		c := in[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			out = append(out, c)
		} else {
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "default"
	}
	if len(out) > 32 {
		return string(out[:32])
	}
	return string(out)
}

// Load reads an existing SessionState or returns a freshly initialized one.
func (s *Store) Load(workspace, sessionID string) (*SessionState, error) {
	if sessionID == "" {
		sessionID = "default"
	}
	abs, err := filepath.Abs(workspace)
	if err == nil {
		workspace = abs
	}
	p := s.SessionPath(workspace, sessionID)
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			now := time.Now().UTC()
			return &SessionState{
				Version:   1,
				SessionID: sessionID,
				Workspace: workspace,
				CreatedAt: now,
				UpdatedAt: now,
				Commands:  make(map[string]*CommandHistory),
				Files:     make(map[string]*FileSnapshot),
				Drill:     make(map[string]DrillEntry),
			}, nil
		}
		return nil, fmt.Errorf("read session state: %w", err)
	}

	var st SessionState
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("decode session state: %w", err)
	}
	if st.Commands == nil {
		st.Commands = make(map[string]*CommandHistory)
	}
	if st.Files == nil {
		st.Files = make(map[string]*FileSnapshot)
	}
	if st.Drill == nil {
		st.Drill = make(map[string]DrillEntry)
	}
	return &st, nil
}

// Save writes SessionState atomically via temp file + rename.
func (s *Store) Save(st *SessionState) error {
	st.UpdatedAt = time.Now().UTC()
	if len(st.Events) > MaxLedgerEvents {
		st.Events = st.Events[len(st.Events)-MaxLedgerEvents:]
	}
	for _, h := range st.Commands {
		if len(h.Runs) > MaxRunsPerCommand {
			h.Runs = h.Runs[len(h.Runs)-MaxRunsPerCommand:]
		}
		// Keep RawOutput only on the most recent run to bound disk size.
		for i := 0; i < len(h.Runs)-1; i++ {
			h.Runs[i].RawOutput = ""
		}
	}

	p := s.SessionPath(st.Workspace, st.SessionID)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}

	payload, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("encode session state: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(p), "noecho-*.tmp")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp state: %w", err)
	}
	if err := os.Rename(tmpPath, p); err != nil {
		return fmt.Errorf("commit state: %w", err)
	}
	cleanup = false
	return nil
}

// Reset deletes the stored session file for (workspace, sessionID).
func (s *Store) Reset(workspace, sessionID string) error {
	p := s.SessionPath(workspace, sessionID)
	err := os.Remove(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// AddEvent appends a ledger event with a monotonically increasing sequence number.
func (st *SessionState) AddEvent(ev LedgerEvent) {
	st.Turn++
	ev.Seq = st.Turn
	if ev.Timestamp.IsZero() {
		ev.Timestamp = time.Now().UTC()
	}
	if ev.SavedTokens == 0 && ev.RawTokens > ev.EmittedTokens {
		ev.SavedTokens = ev.RawTokens - ev.EmittedTokens
	}
	st.Events = append(st.Events, ev)
}
