package delta

import (
	"fmt"
	"strings"

	"github.com/toddsky04-alt/noecho/internal/store"
	"github.com/toddsky04-alt/noecho/internal/tokens"
)

// RenderOptions configures how compact delta output is formatted for LLM consumption.
type RenderOptions struct {
	RunNumber       int
	CommandKey      string
	ParserName      string
	ExitCode        int
	PassedCount     int
	FailedCount     int
	WarningCount    int
	RawTokens       int
	Full            bool
	Cached          bool
	ChangedFiles    []string // Files modified since previous run for causal attribution
	RawDrillID      string   // Session-unique raw output drill handle
	MaxFullNew      int      // Max NEW items rendered with full body (default 6)
	MaxUnchangedRow int      // Max UNCHANGED items listed as 1-line summaries (default 8)
	MaxBodyLines    int      // Cap lines per item body (default 28; full body always in drill store)
}

// Render formats the semantic delta + anti-thrash alerts into an LLM-optimized compact payload.
func Render(res Result, alerts []Alert, opts RenderOptions) string {
	if opts.MaxFullNew <= 0 {
		opts.MaxFullNew = 6
	}
	if opts.MaxUnchangedRow <= 0 {
		opts.MaxUnchangedRow = 8
	}
	if opts.MaxBodyLines <= 0 {
		opts.MaxBodyLines = 28
	}

	var body strings.Builder

	// 1. Anti-thrash alerts at the very top for maximum LLM attention salience.
	for _, a := range alerts {
		fmt.Fprintf(&body, "!! [%s] %s\n   %s\n", strings.ToUpper(string(a.Kind)), a.Title, a.Detail)
	}
	if len(alerts) > 0 {
		body.WriteString("\n")
	}

	// 2. Passing run fast-path.
	if opts.ExitCode == 0 && len(res.New) == 0 && len(res.Changed) == 0 && len(res.Unchanged) == 0 {
		if len(res.Fixed) > 0 {
			fmt.Fprintf(&body, "FIXED (%d):\n", len(res.Fixed))
			for _, it := range res.Fixed {
				fmt.Fprintf(&body, "  - %s\n", it.Summary)
			}
			body.WriteString("\n")
		}
		if opts.PassedCount > 0 {
			fmt.Fprintf(&body, "ALL PASS (%d passed, 0 failed)\n", opts.PassedCount)
		} else {
			body.WriteString("OK (exit 0, 0 errors)\n")
		}
		return finalizeRender(body.String(), res, opts)
	}

	// 3. FIXED section (concise confirmation of progress).
	if len(res.Fixed) > 0 {
		fmt.Fprintf(&body, "FIXED (-%d):\n", len(res.Fixed))
		for _, it := range res.Fixed {
			fmt.Fprintf(&body, "  ✓ %s\n", it.Summary)
		}
		body.WriteString("\n")
	}

	// 4. NEW / INITIAL failures (full diagnostic bodies up to budget).
	if len(res.New) > 0 {
		label := fmt.Sprintf("NEW (+%d)", len(res.New))
		if res.IsFirstRun {
			label = fmt.Sprintf("FAILURES/DIAGNOSTICS (%d)", len(res.New))
		}
		fmt.Fprintf(&body, "%s:\n", label)
		limit := opts.MaxFullNew
		if opts.Full {
			limit = len(res.New)
		}
		for i, it := range res.New {
			causalTag := ""
			if !res.IsFirstRun && MatchesChangedFile(it.File, opts.ChangedFiles) {
				causalTag = " [CAUSAL: edited]"
			}
			fmt.Fprintf(&body, "  [%s] %s%s\n", it.ID, it.Summary, causalTag)
			if i < limit && it.Body != "" && it.Body != it.Summary {
				body.WriteString(indentAndClip(it.Body, "      ", opts.MaxBodyLines, it.ID, opts.Full))
				body.WriteString("\n")
			}
		}
		if len(res.New) > limit {
			fmt.Fprintf(&body, "  ... %d more item bodies collapsed; inspect any item with `noecho drill <id>`\n", len(res.New)-limit)
		}
		body.WriteString("\n")
	}

	// 5. CHANGED failures (show exact diff vs previous run).
	if len(res.Changed) > 0 {
		fmt.Fprintf(&body, "CHANGED (~%d):\n", len(res.Changed))
		for _, ch := range res.Changed {
			causalTag := ""
			if MatchesChangedFile(ch.Current.File, opts.ChangedFiles) {
				causalTag = " [CAUSAL: edited]"
			}
			fmt.Fprintf(&body, "  [%s] %s%s\n", ch.Current.ID, ch.Current.Summary, causalTag)
			if ch.Diff != "" {
				body.WriteString(indentAndClip(ch.Diff, "      ", opts.MaxBodyLines, ch.Current.ID, opts.Full))
				body.WriteString("\n")
			}
		}
		body.WriteString("\n")
	}

	// 6. UNCHANGED failures (the core token killer — collapse tracebacks to 1-line handles).
	if len(res.Unchanged) > 0 {
		fmt.Fprintf(&body, "UNCHANGED (=%d, tracebacks omitted):\n", len(res.Unchanged))
		limit := opts.MaxUnchangedRow
		if opts.Full {
			limit = len(res.Unchanged)
		}
		for i, it := range res.Unchanged {
			if i >= limit {
				break
			}
			fmt.Fprintf(&body, "  [%s] %s\n", it.ID, it.Summary)
			if opts.Full && it.Body != "" && it.Body != it.Summary {
				body.WriteString(indentAndClip(it.Body, "      ", opts.MaxBodyLines, it.ID, true))
				body.WriteString("\n")
			}
		}
		if len(res.Unchanged) > limit {
			extra := res.Unchanged[limit:]
			ids := make([]string, 0, len(extra))
			for _, it := range extra {
				ids = append(ids, it.ID)
			}
			fmt.Fprintf(&body, "  ... +%d more unchanged [%s]; run `noecho drill <id>` or re-run with `--full`\n",
				len(extra), strings.Join(ids, ","))
		} else {
			rawHandle := opts.RawDrillID
			if rawHandle == "" {
				rawHandle = fmt.Sprintf("raw:%d", opts.RunNumber)
			}
			fmt.Fprintf(&body, "  (inspect full output via `noecho drill <id>` or `noecho drill %s`)\n", rawHandle)
		}
	}

	return finalizeRender(body.String(), res, opts)
}

func finalizeRender(content string, res Result, opts RenderOptions) string {
	status := "PASS"
	if opts.ExitCode != 0 || opts.FailedCount > 0 {
		status = fmt.Sprintf("FAIL exit=%d", opts.ExitCode)
	}
	cacheTag := ""
	if opts.Cached {
		cacheTag = " CACHED"
	}

	deltaSummary := ""
	if res.IsFirstRun {
		deltaSummary = fmt.Sprintf("baseline %d items", len(res.New))
	} else {
		deltaSummary = fmt.Sprintf("-%d fixed, +%d new, ~%d changed, =%d unchanged",
			len(res.Fixed), len(res.New), len(res.Changed), len(res.Unchanged))
	}

	// Two-pass header so emitted token estimate includes the header itself.
	content = strings.TrimRight(content, "\n")
	provisional := fmt.Sprintf("[noecho #%d | %s | %s%s | %s]\n%s\n",
		opts.RunNumber, opts.ParserName, status, cacheTag, deltaSummary, content)
	emittedTok := tokens.Estimate(provisional)
	pct := tokens.SavingsPercent(opts.RawTokens, emittedTok)

	tokNote := fmt.Sprintf("%s -> %s tok (-%.1f%%)",
		tokens.FormatCount(opts.RawTokens), tokens.FormatCount(emittedTok), pct)
	if opts.RawTokens <= emittedTok {
		tokNote = fmt.Sprintf("%s tok", tokens.FormatCount(emittedTok))
	}

	header := fmt.Sprintf("[noecho #%d | %s | %s%s | %s | %s]",
		opts.RunNumber, opts.ParserName, status, cacheTag, deltaSummary, tokNote)
	if content == "" {
		return header + "\n"
	}
	return header + "\n" + content + "\n"
}

func indentAndClip(text, prefix string, maxLines int, drillID string, full bool) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	clipped := 0
	if !full && len(lines) > maxLines {
		clipped = len(lines) - maxLines
		lines = lines[:maxLines]
	}
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(prefix)
		b.WriteString(l)
		b.WriteByte('\n')
	}
	if clipped > 0 {
		fmt.Fprintf(&b, "%s... (%d more lines omitted; `noecho drill %s`)\n", prefix, clipped, drillID)
	}
	return strings.TrimRight(b.String(), "\n")
}

// AssignDrillIDs assigns session-unique short IDs (r<seq>-e<i>) and registers them
// in the session drill store so distinct commands in the same session never collide.
func AssignDrillIDs(st *store.SessionState, cmdKey string, runNum int, items []store.DiagnosticItem, rawOutput string) ([]store.DiagnosticItem, string) {
	seq := st.Turn + 1
	out := make([]store.DiagnosticItem, len(items))
	for i, it := range items {
		id := fmt.Sprintf("r%d-e%d", seq, i+1)
		it.ID = id
		out[i] = it
		st.Drill[id] = store.DrillEntry{
			ID:         id,
			CommandKey: cmdKey,
			RunNumber:  runNum,
			Title:      it.Summary,
			Content:    it.Body,
		}
	}
	rawID := fmt.Sprintf("raw:%d", seq)
	st.Drill[rawID] = store.DrillEntry{
		ID:         rawID,
		CommandKey: cmdKey,
		RunNumber:  runNum,
		Title:      fmt.Sprintf("Raw output of run #%d (%s)", runNum, cmdKey),
		Content:    rawOutput,
	}
	// Also keep alias "latest" pointing to latest raw output.
	st.Drill["latest"] = st.Drill[rawID]
	return out, rawID
}
