package reader

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/toddsky04-alt/noecho/internal/delta"
	"github.com/toddsky04-alt/noecho/internal/store"
	"github.com/toddsky04-alt/noecho/internal/tokens"
)

// Options controls stateful delta file reading behavior.
type Options struct {
	Full      bool // Force full file output even if previously seen
	Outline   bool // Emit compact symbol outline instead of full body
	StartLine int  // Optional 1-indexed inclusive start line
	EndLine   int  // Optional 1-indexed inclusive end line
}

// ReadResult describes the output and savings from a stateful file read.
type ReadResult struct {
	Path          string
	Mode          string // "unchanged", "delta", "outline", "slice", "full"
	Output        string
	RawTokens     int
	EmittedTokens int
	SavedTokens   int
	Flags         []string
}

// Read reads a file using session state to eliminate redundant re-reads of unchanged
// files and emit line-numbered unified diffs when a previously read file was modified.
func Read(st *store.SessionState, path string, opts Options) (*ReadResult, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = path
	}
	displayPath := path
	if rel, err := filepath.Rel(st.Workspace, absPath); err == nil && !strings.HasPrefix(rel, "..") {
		displayPath = rel
	}

	rawBytes, err := os.ReadFile(absPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	content := strings.ReplaceAll(string(rawBytes), "\r\n", "\n")
	lines := strings.Split(content, "\n")
	rawTok := tokens.Estimate(content)

	sum := sha256.Sum256(rawBytes)
	hash := hex.EncodeToString(sum[:6])

	// Mode 1: Outline mode (structural symbol map with exact line ranges).
	if opts.Outline {
		syms := ExtractOutline(absPath, content)
		var b strings.Builder
		if len(syms) == 0 {
			fmt.Fprintf(&b, "(no top-level symbols detected in %s; %d lines — use --lines 1:80 or omit --outline)\n", displayPath, len(lines))
		} else {
			for _, s := range syms {
				if s.EndLine > s.StartLine {
					fmt.Fprintf(&b, "  L%-4d-L%-4d  %-10s %s\n", s.StartLine, s.EndLine, s.Kind, s.Signature)
				} else {
					fmt.Fprintf(&b, "  L%-4d        %-10s %s\n", s.StartLine, s.Kind, s.Signature)
				}
			}
		}
		out := formatReadOutput("OUTLINE", displayPath, hash, len(lines), rawTok, b.String(), "")
		emitted := tokens.Estimate(out)
		res := &ReadResult{
			Path:          displayPath,
			Mode:          "outline",
			Output:        out,
			RawTokens:     rawTok,
			EmittedTokens: emitted,
			SavedTokens:   maxZero(rawTok - emitted),
			Flags:         []string{"outline"},
		}
		st.AddEvent(store.LedgerEvent{
			Kind:          "read",
			Key:           displayPath,
			RawTokens:     rawTok,
			EmittedTokens: emitted,
			SavedTokens:   res.SavedTokens,
			Flags:         res.Flags,
		})
		return res, nil
	}

	// Mode 2: Explicit line slice (does not overwrite full-file snapshot).
	if opts.StartLine > 0 || opts.EndLine > 0 {
		sLine := opts.StartLine
		if sLine < 1 {
			sLine = 1
		}
		eLine := opts.EndLine
		if eLine <= 0 || eLine > len(lines) {
			eLine = len(lines)
		}
		if sLine > len(lines) {
			sLine = len(lines)
		}
		if eLine < sLine {
			eLine = sLine
		}
		var b strings.Builder
		for i := sLine; i <= eLine; i++ {
			fmt.Fprintf(&b, "%4d | %s\n", i, lines[i-1])
		}
		note := fmt.Sprintf("L%d-L%d of %d", sLine, eLine, len(lines))
		out := formatReadOutput("SLICE", displayPath, hash, len(lines), rawTok, b.String(), note)
		emitted := tokens.Estimate(out)
		res := &ReadResult{
			Path:          displayPath,
			Mode:          "slice",
			Output:        out,
			RawTokens:     rawTok,
			EmittedTokens: emitted,
			SavedTokens:   maxZero(rawTok - emitted),
			Flags:         []string{"slice"},
		}
		st.AddEvent(store.LedgerEvent{
			Kind:          "read",
			Key:           displayPath,
			RawTokens:     rawTok,
			EmittedTokens: emitted,
			SavedTokens:   res.SavedTokens,
			Flags:         res.Flags,
		})
		return res, nil
	}

	prev, seen := st.Files[absPath]

	// Mode 3: Unchanged file short-circuit!
	if seen && !opts.Full && prev.SHA256 == hash {
		prev.ReadCount++
		prev.LastReadAt = time.Now().UTC()
		note := fmt.Sprintf("unchanged since turn #%d (read #%d); pass --full to re-emit", prev.LastTurn, prev.ReadCount)
		out := formatReadOutput("UNCHANGED", displayPath, hash, len(lines), rawTok, "", note)
		emitted := tokens.Estimate(out)
		res := &ReadResult{
			Path:          displayPath,
			Mode:          "unchanged",
			Output:        out,
			RawTokens:     rawTok,
			EmittedTokens: emitted,
			SavedTokens:   maxZero(rawTok - emitted),
			Flags:         []string{"unchanged_file"},
		}
		st.AddEvent(store.LedgerEvent{
			Kind:          "read",
			Key:           displayPath,
			RawTokens:     rawTok,
			EmittedTokens: emitted,
			SavedTokens:   res.SavedTokens,
			Flags:         res.Flags,
		})
		return res, nil
	}

	// Mode 4: Modified since last read -> emit compact unified diff with new line numbers!
	if seen && !opts.Full && len(prev.Lines) > 0 {
		diffText := delta.UnifiedDiff(prev.Lines, lines, 3)
		diffTok := tokens.Estimate(diffText)
		// Only emit delta if it is actually smaller than 75% of the full file.
		if diffText != "" && diffTok < (rawTok*3)/4 {
			prevTurn := prev.LastTurn
			updateFileSnap(st, absPath, hash, lines, prev.ReadCount+1)
			note := fmt.Sprintf("changed since turn #%d; showing delta with new line numbers", prevTurn)
			out := formatReadOutput("DELTA", displayPath, hash, len(lines), rawTok, diffText+"\n", note)
			emitted := tokens.Estimate(out)
			res := &ReadResult{
				Path:          displayPath,
				Mode:          "delta",
				Output:        out,
				RawTokens:     rawTok,
				EmittedTokens: emitted,
				SavedTokens:   maxZero(rawTok - emitted),
				Flags:         []string{"delta_file"},
			}
			st.AddEvent(store.LedgerEvent{
				Kind:          "read",
				Key:           displayPath,
				RawTokens:     rawTok,
				EmittedTokens: emitted,
				SavedTokens:   res.SavedTokens,
				Flags:         res.Flags,
			})
			return res, nil
		}
	}

	// Mode 5: Full numbered file output (first read, --full, or major rewrite).
	readCount := 1
	if seen {
		readCount = prev.ReadCount + 1
	}
	updateFileSnap(st, absPath, hash, lines, readCount)
	var b strings.Builder
	for i, l := range lines {
		fmt.Fprintf(&b, "%4d | %s\n", i+1, l)
	}
	out := formatReadOutput("FULL", displayPath, hash, len(lines), rawTok, b.String(), "")
	emitted := tokens.Estimate(out)
	res := &ReadResult{
		Path:          displayPath,
		Mode:          "full",
		Output:        out,
		RawTokens:     rawTok,
		EmittedTokens: emitted,
		SavedTokens:   maxZero(rawTok - emitted),
	}
	st.AddEvent(store.LedgerEvent{
		Kind:          "read",
		Key:           displayPath,
		RawTokens:     rawTok,
		EmittedTokens: emitted,
		SavedTokens:   res.SavedTokens,
	})
	return res, nil
}

func updateFileSnap(st *store.SessionState, absPath, hash string, lines []string, readCount int) {
	st.Files[absPath] = &store.FileSnapshot{
		Path:       absPath,
		SHA256:     hash,
		LineCount:  len(lines),
		Lines:      lines,
		ReadCount:  readCount,
		LastTurn:   st.Turn + 1,
		LastReadAt: time.Now().UTC(),
	}
}

func formatReadOutput(mode, path, hash string, lineCount, rawTok int, body, note string) string {
	extra := ""
	if note != "" {
		extra = " | " + note
	}
	provisional := fmt.Sprintf("[noecho read | %s | %s (%d lines, %s)%s]\n%s",
		mode, path, lineCount, hash, extra, body)
	emitted := tokens.Estimate(provisional)
	pct := tokens.SavingsPercent(rawTok, emitted)
	tokPart := fmt.Sprintf("%s tok", tokens.FormatCount(emitted))
	if rawTok > emitted {
		tokPart = fmt.Sprintf("%s -> %s tok (-%.1f%%)", tokens.FormatCount(rawTok), tokens.FormatCount(emitted), pct)
	}
	header := fmt.Sprintf("[noecho read | %s | %s (%d lines, %s)%s | %s]",
		mode, path, lineCount, hash, extra, tokPart)
	if body == "" {
		return header + "\n"
	}
	return header + "\n" + body
}

func maxZero(n int) int {
	if n < 0 {
		return 0
	}
	return n
}
