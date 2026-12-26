package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/toddsky04-alt/noecho/internal/audit"
	"github.com/toddsky04-alt/noecho/internal/gitdiff"
	"github.com/toddsky04-alt/noecho/internal/mcp"
	"github.com/toddsky04-alt/noecho/internal/reader"
	"github.com/toddsky04-alt/noecho/internal/report"
	"github.com/toddsky04-alt/noecho/internal/runner"
	"github.com/toddsky04-alt/noecho/internal/store"
	"github.com/toddsky04-alt/noecho/internal/tokens"
)

var (
	version = "0.3.0"
	commit  = "dev"
	date    = "unknown"
)

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func runCLI(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stdout)
		return 0
	}

	sub := args[0]
	rest := args[1:]

	switch sub {
	case "-h", "--help", "help":
		printUsage(stdout)
		return 0
	case "-v", "--version", "version":
		fmt.Fprintf(stdout, "noecho %s (commit %s, built %s)\n", version, commit, date)
		return 0
	case "run":
		return cmdRun(rest, stdout, stderr)
	case "ingest":
		return cmdIngest(rest, stdin, stdout, stderr)
	case "read":
		return cmdRead(rest, stdout, stderr)
	case "diff":
		return cmdDiff(rest, stdout, stderr)
	case "drill":
		return cmdDrill(rest, stdout, stderr)
	case "stats":
		return cmdStats(rest, stdout, stderr)
	case "report":
		return cmdReport(rest, stdout, stderr)
	case "audit":
		return cmdAudit(rest, stdout, stderr)
	case "init":
		return cmdInit(rest, stdout, stderr)
	case "mcp":
		return cmdMCP(rest, stdin, stdout, stderr)
	case "reset":
		return cmdReset(rest, stdout, stderr)
	case "demo":
		return cmdDemo(stdout, stderr)
	default:
		fmt.Fprintf(stderr, "noecho: unknown subcommand %q\n\n", sub)
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprint(w, `noecho — Stop echoing what your AI agent already saw.
Stateful Semantic Delta Engine & Anti-Thrash Circuit Breaker for AI Coding Agents.

Usage:
  noecho run [flags] -- <command...>   Execute command with semantic delta & anti-thrash alerts
  noecho ingest [flags]                Process piped command output via stdin
  noecho read [flags] <file>           Stateful delta file reader (unchanged proof, diff, outline)
  noecho diff [flags]                  Stateful git diff (collapses lockfiles & already-seen hunks)
  noecho drill [flags] <id>            Losslessly fetch full output for a collapsed ID (or --list)
  noecho stats [flags]                 Show session token savings & anti-thrash ledger
  noecho report [flags]                Generate terminal or self-contained HTML efficiency report
  noecho audit [flags] <file|dir>      Audit agent transcript(s) for hidden loss (--json / --html)
  noecho init [flags]                  Generate MCP, Claude Code hook, and SKILL.md integration files
  noecho mcp [flags]                   Start zero-dependency MCP stdio JSON-RPC 2.0 server
  noecho reset [flags]                 Clear stored state for the current session
  noecho demo                          Run an instant self-contained 5-turn demonstration
  noecho version                       Print version information

Environment:
  NOECHO_SESSION     Default session ID (default: "default")
  NOECHO_STATE_DIR   Custom directory for session state files
`)
}

func defaultSession() string {
	if s := os.Getenv("NOECHO_SESSION"); s != "" {
		return s
	}
	return "default"
}

func defaultWorkspace() string {
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}

func cmdRun(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	session := fs.String("session", defaultSession(), "Session ID")
	workspace := fs.String("workspace", defaultWorkspace(), "Workspace directory")
	key := fs.String("key", "", "Explicit logical command key")
	full := fs.Bool("full", false, "Emit full bodies instead of delta-collapsed unchanged items")
	cacheNoOp := fs.Bool("cache-noop", false, "Short-circuit re-execution when workspace fingerprint is unchanged")
	force := fs.Bool("force", false, "Force execution even when --cache-noop is enabled")
	shell := fs.Bool("shell", false, "Execute command string via sh -c")
	timeout := fs.Duration("timeout", 120*time.Second, "Execution timeout")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	cmdArgs := fs.Args()
	if len(cmdArgs) == 0 {
		fmt.Fprintln(stderr, "usage: noecho run [flags] -- <command...>")
		return 2
	}

	eng := runner.New(nil)
	out, err := eng.Run(context.Background(), runner.RunOptions{
		Workspace:  *workspace,
		SessionID:  *session,
		CommandKey: *key,
		Args:       cmdArgs,
		Shell:      *shell,
		Full:       *full,
		Force:      *force,
		CacheNoOp:  *cacheNoOp,
		Timeout:    *timeout,
	})
	if err != nil {
		fmt.Fprintf(stderr, "noecho run: %v\n", err)
		return 1
	}
	fmt.Fprint(stdout, out.Rendered)
	return out.ExitCode
}

func cmdIngest(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	fs.SetOutput(stderr)
	session := fs.String("session", defaultSession(), "Session ID")
	workspace := fs.String("workspace", defaultWorkspace(), "Workspace directory")
	key := fs.String("key", "stdin", "Logical command key")
	cmdName := fs.String("cmd", "", "Original command string for parser auto-detection")
	exitCode := fs.Int("exit-code", 0, "Exit code of the piped command")
	full := fs.Bool("full", false, "Emit full bodies")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	raw, err := io.ReadAll(stdin)
	if err != nil {
		fmt.Fprintf(stderr, "noecho ingest: %v\n", err)
		return 1
	}

	cmdStr := *cmdName
	if cmdStr == "" {
		cmdStr = *key
	}
	eng := runner.New(nil)
	out, err := eng.Ingest(runner.IngestOptions{
		Workspace:  *workspace,
		SessionID:  *session,
		CommandKey: *key,
		Command:    cmdStr,
		RawOutput:  string(raw),
		ExitCode:   *exitCode,
		Full:       *full,
	})
	if err != nil {
		fmt.Fprintf(stderr, "noecho ingest: %v\n", err)
		return 1
	}
	fmt.Fprint(stdout, out.Rendered)
	return *exitCode
}

func cmdRead(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("read", flag.ContinueOnError)
	fs.SetOutput(stderr)
	session := fs.String("session", defaultSession(), "Session ID")
	workspace := fs.String("workspace", defaultWorkspace(), "Workspace directory")
	full := fs.Bool("full", false, "Force full file output")
	outline := fs.Bool("outline", false, "Show structural symbol outline with line ranges")
	lineRange := fs.String("lines", "", "Line range START:END (1-indexed, e.g. 10:60)")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(stderr, "usage: noecho read [flags] <file>")
		return 2
	}
	var startLine, endLine int
	if *lineRange != "" {
		parts := strings.SplitN(*lineRange, ":", 2)
		var err error
		startLine, err = strconv.Atoi(parts[0])
		if err != nil {
			fmt.Fprintf(stderr, "noecho read: invalid --lines %q\n", *lineRange)
			return 2
		}
		if len(parts) == 2 && parts[1] != "" {
			endLine, err = strconv.Atoi(parts[1])
			if err != nil {
				fmt.Fprintf(stderr, "noecho read: invalid --lines %q\n", *lineRange)
				return 2
			}
		}
	}

	stStore := store.New("")
	st, err := stStore.Load(*workspace, *session)
	if err != nil {
		fmt.Fprintf(stderr, "noecho read: %v\n", err)
		return 1
	}
	res, err := reader.Read(st, fs.Arg(0), reader.Options{
		Full:      *full,
		Outline:   *outline,
		StartLine: startLine,
		EndLine:   endLine,
	})
	if err != nil {
		fmt.Fprintf(stderr, "noecho read: %v\n", err)
		return 1
	}
	if err := stStore.Save(st); err != nil {
		fmt.Fprintf(stderr, "noecho read: save state: %v\n", err)
		return 1
	}
	fmt.Fprint(stdout, res.Output)
	return 0
}

func cmdDrill(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("drill", flag.ContinueOnError)
	fs.SetOutput(stderr)
	session := fs.String("session", defaultSession(), "Session ID")
	workspace := fs.String("workspace", defaultWorkspace(), "Workspace directory")
	list := fs.Bool("list", false, "List all available drill IDs in this session")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	stStore := store.New("")
	st, err := stStore.Load(*workspace, *session)
	if err != nil {
		fmt.Fprintf(stderr, "noecho drill: %v\n", err)
		return 1
	}

	if *list {
		keys := make([]string, 0, len(st.Drill))
		for k := range st.Drill {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		if len(keys) == 0 {
			fmt.Fprintln(stdout, "(no drill entries recorded in this session)")
			return 0
		}
		for _, k := range keys {
			e := st.Drill[k]
			fmt.Fprintf(stdout, "%-10s  run #%-3d  %s\n", e.ID, e.RunNumber, e.Title)
		}
		return 0
	}

	if fs.NArg() < 1 {
		fmt.Fprintln(stderr, "usage: noecho drill [--list] <id>")
		return 2
	}
	id := fs.Arg(0)
	entry, ok := st.Drill[id]
	if !ok {
		fmt.Fprintf(stderr, "noecho drill: id %q not found (run `noecho drill --list` to see available IDs)\n", id)
		return 1
	}

	tok := tokens.Estimate(entry.Content)
	st.AddEvent(store.LedgerEvent{
		Kind:          "drill",
		Key:           id,
		RawTokens:     tok,
		EmittedTokens: tok,
	})
	_ = stStore.Save(st)
	fmt.Fprintf(stdout, "[noecho drill | %s | run #%d | %s]\n%s\n", entry.ID, entry.RunNumber, entry.Title, entry.Content)
	return 0
}

func cmdStats(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("stats", flag.ContinueOnError)
	fs.SetOutput(stderr)
	session := fs.String("session", defaultSession(), "Session ID")
	workspace := fs.String("workspace", defaultWorkspace(), "Workspace directory")
	asJSON := fs.Bool("json", false, "Emit JSON summary")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	stStore := store.New("")
	st, err := stStore.Load(*workspace, *session)
	if err != nil {
		fmt.Fprintf(stderr, "noecho stats: %v\n", err)
		return 1
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report.ComputeSummary(st))
		return 0
	}
	fmt.Fprint(stdout, report.FormatTerminal(st))
	return 0
}

func cmdReport(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	fs.SetOutput(stderr)
	session := fs.String("session", defaultSession(), "Session ID")
	workspace := fs.String("workspace", defaultWorkspace(), "Workspace directory")
	htmlPath := fs.String("html", "", "Write self-contained interactive HTML report to path")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	stStore := store.New("")
	st, err := stStore.Load(*workspace, *session)
	if err != nil {
		fmt.Fprintf(stderr, "noecho report: %v\n", err)
		return 1
	}
	if *htmlPath != "" {
		htmlStr := report.RenderHTML(st)
		if err := os.WriteFile(*htmlPath, []byte(htmlStr), 0o644); err != nil {
			fmt.Fprintf(stderr, "noecho report: write %s: %v\n", *htmlPath, err)
			return 1
		}
		fmt.Fprintf(stdout, "Wrote interactive efficiency report to %s\n", *htmlPath)
		return 0
	}
	fmt.Fprint(stdout, report.FormatTerminal(st))
	return 0
}

func cmdAudit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "Emit JSON report")
	htmlPath := fs.String("html", "", "Write self-contained HTML forensic audit dashboard to path")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(stderr, "usage: noecho audit [--json] [--html report.html] <transcript.jsonl|dir>")
		return 2
	}
	rep, err := audit.AnalyzePath(fs.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "noecho audit: %v\n", err)
		return 1
	}
	if *htmlPath != "" {
		if err := os.WriteFile(*htmlPath, []byte(audit.RenderHTML(rep)), 0o644); err != nil {
			fmt.Fprintf(stderr, "noecho audit: write %s: %v\n", *htmlPath, err)
			return 1
		}
		fmt.Fprintf(stdout, "Wrote forensic HTML audit report to %s\n", *htmlPath)
		return 0
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(rep)
		return 0
	}
	fmt.Fprint(stdout, audit.FormatReport(rep))
	return 0
}

func cmdDiff(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	fs.SetOutput(stderr)
	session := fs.String("session", defaultSession(), "Session ID")
	workspace := fs.String("workspace", defaultWorkspace(), "Workspace directory")
	base := fs.String("base", "", "Git ref to diff against (e.g. HEAD, main)")
	staged := fs.Bool("staged", false, "Diff staged changes (--cached)")
	full := fs.Bool("full", false, "Emit full diff including lockfiles and previously seen files")
	ctxLines := fs.Int("context", 3, "Unified diff context lines")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	stStore := store.New("")
	st, err := stStore.Load(*workspace, *session)
	if err != nil {
		fmt.Fprintf(stderr, "noecho diff: %v\n", err)
		return 1
	}
	res, err := gitdiff.Run(context.Background(), st, gitdiff.Options{
		Base:    *base,
		Staged:  *staged,
		Full:    *full,
		Context: *ctxLines,
	})
	if err != nil {
		fmt.Fprintf(stderr, "noecho diff: %v\n", err)
		return 1
	}
	if err := stStore.Save(st); err != nil {
		fmt.Fprintf(stderr, "noecho diff: save state: %v\n", err)
		return 1
	}
	fmt.Fprint(stdout, res.Output)
	return 0
}

func cmdInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	workspace := fs.String("workspace", defaultWorkspace(), "Target project directory")
	write := fs.Bool("write", false, "Write .mcp.json and .agents/skills/noecho/SKILL.md into workspace (default: preview)")
	session := fs.String("session", "default", "Default MCP session ID")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	mcpJSON := fmt.Sprintf(`{
  "mcpServers": {
    "noecho": {
      "command": "noecho",
      "args": ["mcp", "--session", %q]
    }
  }
}
`, *session)

	skillMD := `---
name: noecho-delta-workflow
description: Use noecho for stateful semantic delta command runs, delta file reads, delta git diffs, and anti-thrash loop protection.
---

# noecho Agent Efficiency Protocol
1. Run iterative test/lint/build commands via ` + "`delta_run`" + ` (or ` + "`noecho run -- <cmd>`" + `).
2. Inspect collapsed errors losslessly via ` + "`delta_drill`" + ` instead of re-running with ` + "`--full`" + `.
3. Stop immediately on ` + "`NO-OP`" + `, ` + "`OSCILLATION`" + `, or ` + "`STAGNATION`" + ` alerts and inspect root cause.
4. Use ` + "`delta_read(outline=true)`" + ` before reading large files and ` + "`delta_diff`" + ` instead of raw ` + "`git diff`" + `.
`

	if !*write {
		fmt.Fprintln(stdout, "noecho init (preview — pass --write to create files in workspace)")
		fmt.Fprintln(stdout, "\n--- .mcp.json ---")
		fmt.Fprint(stdout, mcpJSON)
		fmt.Fprintln(stdout, "\n--- .agents/skills/noecho/SKILL.md ---")
		fmt.Fprint(stdout, skillMD)
		return 0
	}

	mcpPath := filepath.Join(*workspace, ".mcp.json")
	skillPath := filepath.Join(*workspace, ".agents", "skills", "noecho", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(skillPath), 0o755); err != nil {
		fmt.Fprintf(stderr, "noecho init: %v\n", err)
		return 1
	}
	if err := os.WriteFile(mcpPath, []byte(mcpJSON), 0o644); err != nil {
		fmt.Fprintf(stderr, "noecho init: write %s: %v\n", mcpPath, err)
		return 1
	}
	if err := os.WriteFile(skillPath, []byte(skillMD), 0o644); err != nil {
		fmt.Fprintf(stderr, "noecho init: write %s: %v\n", skillPath, err)
		return 1
	}
	fmt.Fprintf(stdout, "Initialized noecho integrations:\n  - %s\n  - %s\n", mcpPath, skillPath)
	return 0
}

func cmdMCP(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(stderr)
	session := fs.String("session", "mcp", "Session ID")
	workspace := fs.String("workspace", defaultWorkspace(), "Workspace directory")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	srv := &mcp.Server{
		Workspace: *workspace,
		SessionID: *session,
		Engine:    runner.New(nil),
		Version:   version,
	}
	if err := srv.Serve(context.Background(), stdin, stdout); err != nil {
		fmt.Fprintf(stderr, "noecho mcp: %v\n", err)
		return 1
	}
	return 0
}

func cmdReset(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("reset", flag.ContinueOnError)
	fs.SetOutput(stderr)
	session := fs.String("session", defaultSession(), "Session ID")
	workspace := fs.String("workspace", defaultWorkspace(), "Workspace directory")

	if err := fs.Parse(args); err != nil {
		return 2
	}
	stStore := store.New("")
	if err := stStore.Reset(*workspace, *session); err != nil {
		fmt.Fprintf(stderr, "noecho reset: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Reset noecho session %q for %s\n", *session, *workspace)
	return 0
}

func cmdDemo(stdout, stderr io.Writer) int {
	tmpDir, err := os.MkdirTemp("", "noecho-demo-*")
	if err != nil {
		fmt.Fprintf(stderr, "noecho demo: %v\n", err)
		return 1
	}
	defer os.RemoveAll(tmpDir)

	stStore := store.New(filepath.Join(tmpDir, "state"))
	eng := runner.New(stStore)
	ws := filepath.Join(tmpDir, "repo")
	_ = os.MkdirAll(ws, 0o755)
	sampleFile := filepath.Join(ws, "billing.py")

	v1Code := strings.Join([]string{
		"class InvoiceCalculator:",
		"    def __init__(self, tax_rate: float = 0.1):",
		"        self.tax_rate = tax_rate",
		"",
		"    def subtotal(self, items: list[float]) -> float:",
		"        return sum(items)",
		"",
		"    def apply_discount(self, amount: float, pct: float) -> float:",
		"        # BUG: subtracts pct instead of percentage",
		"        return amount - pct",
		"",
		"    def total(self, items: list[float], discount_pct: float = 0.0) -> float:",
		"        sub = self.subtotal(items)",
		"        after = self.apply_discount(sub, discount_pct)",
		"        return round(after * (1 + self.tax_rate), 2)",
		"",
		"def format_currency(amount: float, currency: str = 'USD') -> str:",
		"    return f'{currency} {amount:.2f}'",
	}, "\n") + "\n"
	_ = os.WriteFile(sampleFile, []byte(v1Code), 0o644)

	run1Raw := `============================= test session starts ==============================
platform linux -- Python 3.12.0, pytest-8.3.0
collected 48 items

tests/test_billing.py ..........................................FFFFFF   [100%]

=================================== FAILURES ===================================
_____________________________ test_discount_percent ____________________________
tests/test_billing.py:14: in test_discount_percent
    assert calc.apply_discount(100.0, 20.0) == 80.0
E   AssertionError: assert 80.0 == 80.0
tests/test_billing.py:15: in test_discount_percent
    assert calc.apply_discount(200.0, 10.0) == 180.0
E   AssertionError: assert 190.0 == 180.0
_____________________________ test_total_with_tax ______________________________
tests/test_billing.py:22: in test_total_with_tax
    assert calc.total([200.0], discount_pct=10.0) == 198.0
E   AssertionError: assert 209.0 == 198.0
_____________________________ test_zero_items __________________________________
tests/test_billing.py:30: in test_zero_items
    assert calc.total([]) == 0.0
E   AssertionError: assert 0.01 == 0.0
_____________________________ test_negative_discount ___________________________
tests/test_billing.py:38: in test_negative_discount
    with pytest.raises(ValueError):
        calc.apply_discount(100.0, -5.0)
E   Failed: DID NOT RAISE <class 'ValueError'>
_____________________________ test_currency_eur ________________________________
tests/test_billing.py:45: in test_currency_eur
    assert format_currency(9.5, 'EUR') == '€9.50'
E   AssertionError: assert 'EUR 9.50' == '€9.50'
_____________________________ test_rounding_half_up ____________________________
tests/test_billing.py:52: in test_rounding_half_up
    assert calc.total([10.005]) == 11.01
E   AssertionError: assert 11.0 == 11.01
=========================== short test summary info ============================
FAILED tests/test_billing.py::test_discount_percent - AssertionError: assert 190.0 == 180.0
FAILED tests/test_billing.py::test_total_with_tax - AssertionError: assert 209.0 == 198.0
FAILED tests/test_billing.py::test_zero_items - AssertionError: assert 0.01 == 0.0
FAILED tests/test_billing.py::test_negative_discount - Failed: DID NOT RAISE <class 'ValueError'>
FAILED tests/test_billing.py::test_currency_eur - AssertionError: assert 'EUR 9.50' == '€9.50'
FAILED tests/test_billing.py::test_rounding_half_up - AssertionError: assert 11.0 == 11.01
========================= 6 failed, 42 passed in 1.14s =========================`

	run2Raw := `============================= test session starts ==============================
platform linux -- Python 3.12.0, pytest-8.3.0
collected 48 items

tests/test_billing.py ...........................................FFFFF   [100%]

=================================== FAILURES ===================================
_____________________________ test_zero_items __________________________________
tests/test_billing.py:30: in test_zero_items
    assert calc.total([]) == 0.0
E   AssertionError: assert 0.01 == 0.0
_____________________________ test_negative_discount ___________________________
tests/test_billing.py:38: in test_negative_discount
    with pytest.raises(ValueError):
        calc.apply_discount(100.0, -5.0)
E   Failed: DID NOT RAISE <class 'ValueError'>
_____________________________ test_currency_eur ________________________________
tests/test_billing.py:45: in test_currency_eur
    assert format_currency(9.5, 'EUR') == '€9.50'
E   AssertionError: assert 'EUR 9.50' == '€9.50'
_____________________________ test_rounding_half_up ____________________________
tests/test_billing.py:52: in test_rounding_half_up
    assert calc.total([10.005]) == 11.01
E   AssertionError: assert 11.0 == 11.01
_____________________________ test_discount_100_percent ________________________
tests/test_billing.py:60: in test_discount_100_percent
    assert calc.apply_discount(50.0, 100.0) == 0.0
E   ZeroDivisionError: division by zero
=========================== short test summary info ============================
FAILED tests/test_billing.py::test_zero_items - AssertionError: assert 0.01 == 0.0
FAILED tests/test_billing.py::test_negative_discount - Failed: DID NOT RAISE <class 'ValueError'>
FAILED tests/test_billing.py::test_currency_eur - AssertionError: assert 'EUR 9.50' == '€9.50'
FAILED tests/test_billing.py::test_rounding_half_up - AssertionError: assert 11.0 == 11.01
FAILED tests/test_billing.py::test_discount_100_percent - ZeroDivisionError: division by zero
========================= 5 failed, 43 passed in 1.09s =========================`

	fmt.Fprintln(stdout, "=== TURN 1: Baseline pytest run (6 failures) ===")
	o1, _ := eng.Ingest(runner.IngestOptions{Workspace: ws, SessionID: "demo", CommandKey: "pytest", Command: "pytest", RawOutput: run1Raw, ExitCode: 1})
	fmt.Fprintln(stdout, o1.Rendered)

	// Simulate an edit to billing.py before Turn 2.
	v2Code := strings.Replace(v1Code, "return amount - pct", "return amount * (1.0 - pct / 100.0)", 1)
	_ = os.WriteFile(sampleFile, []byte(v2Code), 0o644)

	fmt.Fprintln(stdout, "=== TURN 2: After editing discount formula (2 fixed, 1 new regression, 4 unchanged collapsed) ===")
	o2, _ := eng.Ingest(runner.IngestOptions{Workspace: ws, SessionID: "demo", CommandKey: "pytest", Command: "pytest", RawOutput: run2Raw, ExitCode: 1})
	fmt.Fprintln(stdout, o2.Rendered)

	// Simulate reverting back to v1Code (oscillation A -> B -> A!).
	_ = os.WriteFile(sampleFile, []byte(v1Code), 0o644)
	fmt.Fprintln(stdout, "=== TURN 3: Accidental revert triggers OSCILLATION anti-thrash alert ===")
	o3, _ := eng.Ingest(runner.IngestOptions{Workspace: ws, SessionID: "demo", CommandKey: "pytest", Command: "pytest", RawOutput: run1Raw, ExitCode: 1})
	fmt.Fprintln(stdout, o3.Rendered)

	// Stateful file reading demo.
	st, _ := stStore.Load(ws, "demo")
	fmt.Fprintln(stdout, "=== TURN 4: Stateful file reads (Outline -> Full -> Unchanged -> Delta) ===")
	rOutline, _ := reader.Read(st, sampleFile, reader.Options{Outline: true})
	fmt.Fprintln(stdout, rOutline.Output)
	_, _ = reader.Read(st, sampleFile, reader.Options{})
	rSame, _ := reader.Read(st, sampleFile, reader.Options{})
	fmt.Fprintln(stdout, rSame.Output)
	_ = os.WriteFile(sampleFile, []byte(v2Code), 0o644)
	rDelta, _ := reader.Read(st, sampleFile, reader.Options{})
	fmt.Fprintln(stdout, rDelta.Output)
	_ = stStore.Save(st)

	fmt.Fprintln(stdout, "=== SESSION EFFICIENCY LEDGER ===")
	fmt.Fprint(stdout, report.FormatTerminal(st))
	return 0
}
