package audit

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/toddsky04-alt/noecho/internal/delta"
	"github.com/toddsky04-alt/noecho/internal/parser"
	"github.com/toddsky04-alt/noecho/internal/sanitize"
	"github.com/toddsky04-alt/noecho/internal/store"
	"github.com/toddsky04-alt/noecho/internal/tokens"
)

// Finding highlights a concrete loss event discovered inside an existing agent session transcript.
type Finding struct {
	EventIndex  int    `json:"event_index"`
	Category    string `json:"category"` // "deja_vu_command", "redundant_read", "oscillation", "ansi_chatter"
	Target      string `json:"target"`
	WastedTok   int    `json:"wasted_tokens"`
	Description string `json:"description"`
}

// Report summarizes all measured losses and recoverable savings in a session transcript.
type Report struct {
	File               string    `json:"file"`
	EventsAnalyzed     int       `json:"events_analyzed"`
	CommandRuns        int       `json:"command_runs"`
	FileReads          int       `json:"file_reads"`
	TotalRawTokens     int       `json:"total_raw_tokens"`
	SimulatedNoEchoTok int       `json:"simulated_noecho_tokens"`
	RecoverableTokens  int       `json:"recoverable_tokens"`
	RecoverablePct     float64   `json:"recoverable_pct"`
	DejaVuLossTokens   int       `json:"deja_vu_loss_tokens"`
	FileReadLossTokens int       `json:"file_read_loss_tokens"`
	NoiseLossTokens    int       `json:"noise_loss_tokens"`
	OscillationsFound  int       `json:"oscillations_found"`
	RepeatedReads      int       `json:"repeated_reads"`
	RepeatedCommands   int       `json:"repeated_commands"`
	EstimatedSavedUSD  float64   `json:"estimated_saved_usd"`
	Findings           []Finding `json:"findings"`
}

type transcriptEvent struct {
	kind     string // "command", "read"
	target   string
	output   string
	exitCode int
}

// AnalyzeFile scans a JSONL session transcript (Claude Code, Codex, Antigravity, or generic)
// and simulates noecho's semantic delta + file-dedup + anti-thrash engine to quantify hidden losses.
func AnalyzeFile(path string) (*Report, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open transcript: %w", err)
	}
	defer f.Close()

	events, err := parseTranscript(f)
	if err != nil {
		return nil, err
	}

	rep := &Report{
		File:           path,
		EventsAnalyzed: len(events),
	}

	// Simulate in-memory session state.
	st := &store.SessionState{
		Commands: make(map[string]*store.CommandHistory),
		Files:    make(map[string]*store.FileSnapshot),
		Drill:    make(map[string]store.DrillEntry),
	}

	for idx, ev := range events {
		rawTok := tokens.Estimate(ev.output)
		rep.TotalRawTokens += rawTok

		switch ev.kind {
		case "command":
			rep.CommandRuns++
			cmdKey := normalizeCmd(ev.target)
			cleaned := sanitize.Clean(ev.output)
			cleanTok := tokens.Estimate(cleaned)
			if rawTok > cleanTok {
				rep.NoiseLossTokens += rawTok - cleanTok
			}

			parsed := parser.AutoParse(ev.target, cleaned, ev.exitCode)
			hist, ok := st.Commands[cmdKey]
			if !ok {
				hist = &store.CommandHistory{CommandKey: cmdKey}
				st.Commands[cmdKey] = hist
			} else {
				rep.RepeatedCommands++
			}
			var prev *store.RunSnapshot
			if len(hist.Runs) > 0 {
				p := hist.Runs[len(hist.Runs)-1]
				prev = &p
			}
			runNum := hist.TotalRuns + 1
			items, _ := delta.AssignDrillIDs(st, cmdKey, runNum, parsed.Items, cleaned)
			diagHash := delta.ComputeDiagSetHash(items)
			dRes := delta.ComputeDelta(prev, items)
			alerts := delta.AnalyzeLoopWithItems(hist, "", diagHash, parsed.FailedCount, ev.exitCode, items)

			rendered := delta.Render(dRes, alerts, delta.RenderOptions{
				RunNumber:    runNum,
				CommandKey:   cmdKey,
				ParserName:   parsed.ParserName,
				ExitCode:     ev.exitCode,
				PassedCount:  parsed.PassedCount,
				FailedCount:  parsed.FailedCount,
				WarningCount: parsed.WarningCount,
				RawTokens:    rawTok,
			})
			emittedTok := tokens.Estimate(rendered)
			if emittedTok > rawTok {
				emittedTok = rawTok
			}
			rep.SimulatedNoEchoTok += emittedTok
			saved := rawTok - emittedTok
			if prev != nil && saved > 0 {
				rep.DejaVuLossTokens += saved
				rep.Findings = append(rep.Findings, Finding{
					EventIndex:  idx + 1,
					Category:    "deja_vu_command",
					Target:      cmdKey,
					WastedTok:   saved,
					Description: fmt.Sprintf("Run #%d re-emitted %d unchanged items (%s -> %s tok)", runNum, len(dRes.Unchanged), tokens.FormatCount(rawTok), tokens.FormatCount(emittedTok)),
				})
			}

			for _, a := range alerts {
				if a.Kind == delta.AlertOscillation {
					rep.OscillationsFound++
					rep.Findings = append(rep.Findings, Finding{
						EventIndex:  idx + 1,
						Category:    "oscillation",
						Target:      cmdKey,
						WastedTok:   rawTok,
						Description: a.Title,
					})
				}
			}

			hist.TotalRuns = runNum
			hist.Runs = append(hist.Runs, store.RunSnapshot{
				RunNumber:   runNum,
				Command:     ev.target,
				Parser:      parsed.ParserName,
				ExitCode:    ev.exitCode,
				DiagSetHash: diagHash,
				FailedCount: parsed.FailedCount,
				Items:       items,
			})

		case "read":
			rep.FileReads++
			lines := strings.Split(strings.ReplaceAll(ev.output, "\r\n", "\n"), "\n")
			hash := sanitize.ShortHash(ev.output)
			prev, seen := st.Files[ev.target]
			if !seen {
				st.Files[ev.target] = &store.FileSnapshot{
					Path:      ev.target,
					SHA256:    hash,
					LineCount: len(lines),
					Lines:     lines,
					ReadCount: 1,
					LastTurn:  idx + 1,
				}
				rep.SimulatedNoEchoTok += rawTok
				continue
			}
			rep.RepeatedReads++
			if prev.SHA256 == hash {
				// Unchanged file would be 1-line header (~24 tokens).
				emitted := 24
				if emitted > rawTok {
					emitted = rawTok
				}
				rep.SimulatedNoEchoTok += emitted
				saved := rawTok - emitted
				rep.FileReadLossTokens += saved
				rep.Findings = append(rep.Findings, Finding{
					EventIndex:  idx + 1,
					Category:    "redundant_read",
					Target:      ev.target,
					WastedTok:   saved,
					Description: fmt.Sprintf("Re-read unchanged file (%d lines; already seen at event #%d)", len(lines), prev.LastTurn),
				})
			} else {
				diffText := delta.UnifiedDiff(prev.Lines, lines, 3)
				emitted := tokens.Estimate(diffText) + 24
				if emitted > rawTok {
					emitted = rawTok
				}
				rep.SimulatedNoEchoTok += emitted
				saved := rawTok - emitted
				if saved > 0 {
					rep.FileReadLossTokens += saved
					rep.Findings = append(rep.Findings, Finding{
						EventIndex:  idx + 1,
						Category:    "redundant_read",
						Target:      ev.target,
						WastedTok:   saved,
						Description: fmt.Sprintf("Full re-read of modified file where delta diff only needed %s tok", tokens.FormatCount(emitted)),
					})
				}
				prev.SHA256 = hash
				prev.Lines = lines
				prev.LineCount = len(lines)
				prev.LastTurn = idx + 1
			}
		}
	}

	rep.RecoverableTokens = rep.TotalRawTokens - rep.SimulatedNoEchoTok
	if rep.RecoverableTokens < 0 {
		rep.RecoverableTokens = 0
	}
	rep.RecoverablePct = tokens.SavingsPercent(rep.TotalRawTokens, rep.SimulatedNoEchoTok)
	rep.EstimatedSavedUSD = tokens.EstimateCostUSD(rep.RecoverableTokens, 3.00)

	sort.Slice(rep.Findings, func(i, j int) bool {
		return rep.Findings[i].WastedTok > rep.Findings[j].WastedTok
	})
	return rep, nil
}

// FormatReport renders an audit report cleanly for terminal display.
func FormatReport(r *Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "noecho Session Loss Audit — %s\n", r.File)
	b.WriteString(strings.Repeat("=", 64) + "\n")
	fmt.Fprintf(&b, "Events analyzed      : %d (%d command runs, %d file reads)\n", r.EventsAnalyzed, r.CommandRuns, r.FileReads)
	fmt.Fprintf(&b, "Raw tool tokens      : %s\n", tokens.FormatCount(r.TotalRawTokens))
	fmt.Fprintf(&b, "With noecho (sim)    : %s\n", tokens.FormatCount(r.SimulatedNoEchoTok))
	fmt.Fprintf(&b, "Recoverable loss     : %s tokens (-%.1f%%) | ~$%.4f/session (@$3/1M)\n",
		tokens.FormatCount(r.RecoverableTokens), r.RecoverablePct, r.EstimatedSavedUSD)
	b.WriteString("\nLoss Breakdown:\n")
	fmt.Fprintf(&b, "  - Deja-vu command outputs : %s tok (%d repeat runs)\n", tokens.FormatCount(r.DejaVuLossTokens), r.RepeatedCommands)
	fmt.Fprintf(&b, "  - File read amplification : %s tok (%d repeat reads)\n", tokens.FormatCount(r.FileReadLossTokens), r.RepeatedReads)
	fmt.Fprintf(&b, "  - ANSI/spinner/noise      : %s tok\n", tokens.FormatCount(r.NoiseLossTokens))
	fmt.Fprintf(&b, "  - State oscillations      : %d detected\n", r.OscillationsFound)

	if len(r.Findings) > 0 {
		b.WriteString("\nTop Loss Hotspots:\n")
		limit := 8
		if len(r.Findings) < limit {
			limit = len(r.Findings)
		}
		for i := 0; i < limit; i++ {
			f := r.Findings[i]
			fmt.Fprintf(&b, "  %d. [%-15s] -%s tok | %s — %s\n",
				i+1, f.Category, tokens.FormatCount(f.WastedTok), f.Target, f.Description)
		}
	}
	return b.String()
}

func parseTranscript(f *os.File) ([]transcriptEvent, error) {
	sc := bufio.NewScanner(f)
	// Support large tool output lines up to 8MB.
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024)

	var events []transcriptEvent
	pendingCalls := make(map[string]struct {
		kind   string
		target string
	})

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			continue
		}

		// Format A: Simple / generic JSONL event:
		// {"kind":"command","command":"pytest","output":"...","exit_code":1}
		// {"kind":"read","path":"src/app.py","output":"..."}
		if kind, ok := strField(obj, "kind"); ok {
			out, _ := strField(obj, "output")
			if out == "" {
				out, _ = strField(obj, "content")
			}
			if kind == "command" || kind == "run" || kind == "bash" {
				cmd, _ := strField(obj, "command")
				if cmd == "" {
					cmd, _ = strField(obj, "key")
				}
				exitCode := intField(obj, "exit_code")
				if out != "" {
					events = append(events, transcriptEvent{kind: "command", target: cmd, output: out, exitCode: exitCode})
				}
				continue
			}
			if kind == "read" || kind == "file_read" {
				p, _ := strField(obj, "path")
				if p == "" {
					p, _ = strField(obj, "file")
				}
				if out != "" && p != "" {
					events = append(events, transcriptEvent{kind: "read", target: p, output: out})
				}
				continue
			}
		}

		// Format B: Claude Code / Anthropic-style message transcript JSONL.
		// Record tool_use blocks and match subsequent tool_result blocks by tool_use_id.
		contentList := extractContentBlocks(obj)
		for _, blk := range contentList {
			btype, _ := strField(blk, "type")
			switch btype {
			case "tool_use":
				id, _ := strField(blk, "id")
				name, _ := strField(blk, "name")
				input, _ := blk["input"].(map[string]any)
				kind, target := classifyToolUse(name, input)
				if id != "" && kind != "" {
					pendingCalls[id] = struct {
						kind   string
						target string
					}{kind: kind, target: target}
				}
			case "tool_result":
				id, _ := strField(blk, "tool_use_id")
				call, ok := pendingCalls[id]
				if !ok {
					continue
				}
				out := extractToolResultText(blk["content"])
				isErr, _ := blk["is_error"].(bool)
				exitCode := 0
				if isErr {
					exitCode = 1
				}
				if out != "" {
					events = append(events, transcriptEvent{
						kind:     call.kind,
						target:   call.target,
						output:   out,
						exitCode: exitCode,
					})
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scan transcript: %w", err)
	}
	return events, nil
}

func extractContentBlocks(obj map[string]any) []map[string]any {
	var raw any
	if msg, ok := obj["message"].(map[string]any); ok {
		raw = msg["content"]
	} else {
		raw = obj["content"]
	}
	arr, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(arr))
	for _, it := range arr {
		if m, ok := it.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func classifyToolUse(name string, input map[string]any) (string, string) {
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "bash") || strings.Contains(lower, "command") || strings.Contains(lower, "exec") || strings.Contains(lower, "shell"):
		for _, k := range []string{"command", "CommandLine", "cmd"} {
			if v, ok := strField(input, k); ok && v != "" {
				return "command", v
			}
		}
	case strings.Contains(lower, "read") || strings.Contains(lower, "view_file"):
		for _, k := range []string{"file_path", "path", "AbsolutePath"} {
			if v, ok := strField(input, k); ok && v != "" {
				return "read", v
			}
		}
	}
	return "", ""
}

func extractToolResultText(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		var parts []string
		for _, item := range t {
			if m, ok := item.(map[string]any); ok {
				if txt, ok := strField(m, "text"); ok {
					parts = append(parts, txt)
				}
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

func strField(m map[string]any, k string) (string, bool) {
	if m == nil {
		return "", false
	}
	v, ok := m[k]
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func intField(m map[string]any, k string) int {
	if m == nil {
		return 0
	}
	if f, ok := m[k].(float64); ok {
		return int(f)
	}
	return 0
}

func normalizeCmd(cmd string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(cmd)), " ")
}
