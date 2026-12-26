package gitdiff

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/toddsky04-alt/noecho/internal/sanitize"
	"github.com/toddsky04-alt/noecho/internal/store"
	"github.com/toddsky04-alt/noecho/internal/tokens"
)

// Options configures stateful semantic git diff behavior.
type Options struct {
	Base    string // Optional git ref (e.g. "HEAD", "main", "HEAD~1")
	Staged  bool   // Diff staged changes (--cached)
	Full    bool   // Force full diff including unchanged-since-last-turn files
	Context int    // Unified context lines (default 3)
}

// FileDiff represents one parsed file section of a unified git diff.
type FileDiff struct {
	Path      string
	Status    string // "modified", "added", "deleted", "renamed", "binary"
	Added     int
	Removed   int
	Body      string
	Hash      string
	NoiseKind string // "lockfile", "generated", "minified", "snapshot", "binary", ""
}

// Result contains the rendered diff and token accounting metrics.
type Result struct {
	Output        string
	RawTokens     int
	EmittedTokens int
	SavedTokens   int
	FilesTotal    int
	FilesNew      int
	FilesUpdated  int
	FilesEchoed   int
	FilesNoise    int
	Flags         []string
}

// Run executes `git diff` in workspace, filters lockfiles/generated noise, diffs
// against previously seen file diffs in the session, and updates SessionState.
func Run(ctx context.Context, st *store.SessionState, opts Options) (*Result, error) {
	if opts.Context <= 0 {
		opts.Context = 3
	}
	args := []string{"diff", fmt.Sprintf("-U%d", opts.Context), "--no-color"}
	if opts.Staged {
		args = append(args, "--cached")
	}
	if opts.Base != "" {
		args = append(args, opts.Base)
	}

	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	cmd := exec.CommandContext(cctx, "git", args...)
	cmd.Dir = st.Workspace
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}

	return ProcessRaw(st, out.String(), opts), nil
}

// ProcessRaw parses raw unified `git diff` output and applies noise collapsing and
// stateful cross-turn file-diff deduplication.
func ProcessRaw(st *store.SessionState, rawDiff string, opts Options) *Result {
	rawTok := tokens.Estimate(rawDiff)
	diffKey := "gitdiff"
	if opts.Staged {
		diffKey += ":staged"
	}
	if opts.Base != "" {
		diffKey += ":" + opts.Base
	}

	files := ParseUnified(rawDiff)
	res := &Result{
		RawTokens:  rawTok,
		FilesTotal: len(files),
	}

	if len(files) == 0 {
		res.Output = fmt.Sprintf("[noecho diff | CLEAN | 0 changed files | %s]\n", diffKey)
		res.EmittedTokens = tokens.Estimate(res.Output)
		return res
	}

	// Track previously seen file-diff hashes inside st.Files using a dedicated namespace prefix.
	var shown []FileDiff
	var echoed []FileDiff
	var noise []FileDiff

	for _, f := range files {
		if f.NoiseKind != "" && !opts.Full {
			noise = append(noise, f)
			res.FilesNoise++
			continue
		}
		stateKey := "__gitdiff__::" + diffKey + "::" + f.Path
		prev, seen := st.Files[stateKey]
		if seen && !opts.Full && prev.SHA256 == f.Hash {
			echoed = append(echoed, f)
			res.FilesEchoed++
			continue
		}
		if seen {
			res.FilesUpdated++
		} else {
			res.FilesNew++
		}
		shown = append(shown, f)
		st.Files[stateKey] = &store.FileSnapshot{
			Path:       stateKey,
			SHA256:     f.Hash,
			LineCount:  f.Added + f.Removed,
			ReadCount:  1,
			LastTurn:   st.Turn + 1,
			LastReadAt: time.Now().UTC(),
		}
		// Register lossless drill handle for full file diff.
		drillID := fmt.Sprintf("diff-%s", sanitize.ShortHash(f.Path)[:6])
		st.Drill[drillID] = store.DrillEntry{
			ID:         drillID,
			CommandKey: diffKey,
			RunNumber:  st.Turn + 1,
			Title:      fmt.Sprintf("git diff %s (+%d/-%d)", f.Path, f.Added, f.Removed),
			Content:    f.Body,
			CreatedAt:  time.Now().UTC(),
		}
	}

	// Also register drill handles for noise-collapsed files so nothing is ever lost.
	for _, f := range noise {
		drillID := fmt.Sprintf("diff-%s", sanitize.ShortHash(f.Path)[:6])
		st.Drill[drillID] = store.DrillEntry{
			ID:         drillID,
			CommandKey: diffKey,
			RunNumber:  st.Turn + 1,
			Title:      fmt.Sprintf("git diff %s [%s] (+%d/-%d)", f.Path, f.NoiseKind, f.Added, f.Removed),
			Content:    f.Body,
			CreatedAt:  time.Now().UTC(),
		}
	}

	var b strings.Builder
	if len(shown) > 0 {
		fmt.Fprintf(&b, "CHANGED DIFFS (%d files):\n", len(shown))
		for _, f := range shown {
			fmt.Fprintf(&b, "--- %s (%s, +%d/-%d) ---\n", f.Path, f.Status, f.Added, f.Removed)
			b.WriteString(compactFileDiffBody(f.Body))
			b.WriteString("\n\n")
		}
	}

	if len(echoed) > 0 {
		fmt.Fprintf(&b, "UNCHANGED SINCE LAST DIFF (=%d files, omitted):\n", len(echoed))
		for _, f := range echoed {
			id := fmt.Sprintf("diff-%s", sanitize.ShortHash(f.Path)[:6])
			fmt.Fprintf(&b, "  [%s] %s (+%d/-%d)\n", id, f.Path, f.Added, f.Removed)
		}
		b.WriteString("\n")
		res.Flags = append(res.Flags, "delta_diff")
	}

	if len(noise) > 0 {
		fmt.Fprintf(&b, "COLLAPSED NOISE (%d lockfiles/generated/minified):\n", len(noise))
		for _, f := range noise {
			id := fmt.Sprintf("diff-%s", sanitize.ShortHash(f.Path)[:6])
			fmt.Fprintf(&b, "  [%s] %s [%s] (+%d/-%d) — `noecho drill %s`\n", id, f.Path, f.NoiseKind, f.Added, f.Removed, id)
		}
		b.WriteString("\n")
		res.Flags = append(res.Flags, "noise_collapsed")
	}

	bodyStr := strings.TrimRight(b.String(), "\n")
	summary := fmt.Sprintf("%d shown, %d echoed, %d noise", len(shown), len(echoed), len(noise))
	provisional := fmt.Sprintf("[noecho diff | %s | %s]\n%s\n", diffKey, summary, bodyStr)
	emitted := tokens.Estimate(provisional)
	pct := tokens.SavingsPercent(rawTok, emitted)
	tokPart := fmt.Sprintf("%s tok", tokens.FormatCount(emitted))
	if rawTok > emitted {
		tokPart = fmt.Sprintf("%s -> %s tok (-%.1f%%)", tokens.FormatCount(rawTok), tokens.FormatCount(emitted), pct)
	}
	res.Output = fmt.Sprintf("[noecho diff | %s | %s | %s]\n%s\n", diffKey, summary, tokPart, bodyStr)
	res.EmittedTokens = tokens.Estimate(res.Output)
	if rawTok > res.EmittedTokens {
		res.SavedTokens = rawTok - res.EmittedTokens
	}

	st.AddEvent(store.LedgerEvent{
		Kind:          "diff",
		Key:           diffKey,
		RawTokens:     rawTok,
		EmittedTokens: res.EmittedTokens,
		SavedTokens:   res.SavedTokens,
		Flags:         res.Flags,
	})

	return res
}

// ParseUnified splits a raw `git diff` string into per-file FileDiff records.
func ParseUnified(raw string) []FileDiff {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	lines := strings.Split(raw, "\n")
	var files []FileDiff
	var cur *FileDiff
	var buf []string

	flush := func() {
		if cur == nil {
			return
		}
		cur.Body = strings.TrimRight(strings.Join(buf, "\n"), "\n")
		cur.Hash = sanitize.ShortHash(cur.Body)
		if cur.NoiseKind == "" {
			cur.NoiseKind = classifyNoise(cur.Path, cur.Body)
		}
		files = append(files, *cur)
		cur = nil
		buf = nil
	}

	for _, line := range lines {
		if strings.HasPrefix(line, "diff --git ") {
			flush()
			p := extractDiffPath(line)
			cur = &FileDiff{Path: p, Status: "modified"}
			buf = []string{line}
			continue
		}
		if cur == nil {
			continue
		}
		buf = append(buf, line)
		switch {
		case strings.HasPrefix(line, "new file mode"):
			cur.Status = "added"
		case strings.HasPrefix(line, "deleted file mode"):
			cur.Status = "deleted"
		case strings.HasPrefix(line, "rename to "):
			cur.Status = "renamed"
			cur.Path = strings.TrimSpace(strings.TrimPrefix(line, "rename to "))
		case strings.HasPrefix(line, "Binary files "):
			cur.Status = "binary"
			cur.NoiseKind = "binary"
		case strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++"):
			cur.Added++
		case strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---"):
			cur.Removed++
		}
	}
	flush()
	return files
}

func extractDiffPath(header string) string {
	// Format: diff --git a/foo/bar b/foo/bar
	rest := strings.TrimPrefix(header, "diff --git ")
	parts := strings.SplitN(rest, " b/", 2)
	if len(parts) == 2 {
		return strings.Trim(parts[1], `"`)
	}
	fields := strings.Fields(rest)
	if len(fields) >= 2 {
		return strings.TrimPrefix(strings.Trim(fields[len(fields)-1], `"`), "b/")
	}
	return rest
}

var lockfileNames = map[string]bool{
	"package-lock.json": true,
	"pnpm-lock.yaml":    true,
	"yarn.lock":         true,
	"bun.lockb":         true,
	"bun.lock":          true,
	"cargo.lock":        true,
	"go.sum":            true,
	"poetry.lock":       true,
	"uv.lock":           true,
	"pipfile.lock":      true,
	"composer.lock":     true,
	"gemfile.lock":      true,
	"flake.lock":        true,
}

func classifyNoise(path, body string) string {
	base := strings.ToLower(filepath.Base(path))
	if lockfileNames[base] {
		return "lockfile"
	}
	if strings.HasSuffix(base, ".min.js") || strings.HasSuffix(base, ".min.css") || strings.HasSuffix(base, ".map") {
		return "minified"
	}
	if strings.HasSuffix(base, ".snap") || strings.HasSuffix(base, ".pb.go") || strings.HasSuffix(base, "_generated.go") || strings.HasSuffix(base, ".g.dart") {
		return "generated"
	}
	if strings.Contains(body, "Code generated ") && strings.Contains(body, "DO NOT EDIT") {
		return "generated"
	}
	return ""
}

func compactFileDiffBody(body string) string {
	lines := strings.Split(body, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		// Drop redundant git plumbing headers to save tokens while keeping hunks intact.
		if strings.HasPrefix(l, "diff --git ") ||
			strings.HasPrefix(l, "index ") ||
			strings.HasPrefix(l, "--- a/") ||
			strings.HasPrefix(l, "+++ b/") {
			continue
		}
		out = append(out, l)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
