package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLIDemoAndAudit(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := runCLI([]string{"demo"}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("demo exited %d: %s", code, errBuf.String())
	}
	for _, want := range []string{"FIXED (-2):", "NEW (+1):", "OSCILLATION DETECTED", "UNCHANGED", "noecho Session Efficiency Ledger"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("demo output missing %q:\n%s", want, out.String())
		}
	}

	// Test single-file audit, directory audit, JSON audit, and HTML audit.
	sampleDir := filepath.Join("..", "..", "examples")
	sample := filepath.Join(sampleDir, "sample-session.jsonl")
	out.Reset()
	errBuf.Reset()
	if code := runCLI([]string{"audit", sample}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("audit exited %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "Recoverable loss") {
		t.Fatalf("unexpected audit output:\n%s", out.String())
	}

	htmlOut := filepath.Join(t.TempDir(), "audit.html")
	out.Reset()
	errBuf.Reset()
	if code := runCLI([]string{"audit", "--html", htmlOut, sampleDir}, strings.NewReader(""), &out, &errBuf); code != 0 {
		t.Fatalf("audit --html dir exited %d: %s", code, errBuf.String())
	}
	htmlBytes, err := os.ReadFile(htmlOut)
	if err != nil || !strings.Contains(string(htmlBytes), "noecho Forensic Session Loss Audit") {
		t.Fatalf("invalid audit HTML output: err=%v", err)
	}
}

func TestCLIFullWorkflow(t *testing.T) {
	tmp := t.TempDir()
	stateDir := filepath.Join(tmp, "state")
	t.Setenv("NOECHO_STATE_DIR", stateDir)

	ws := filepath.Join(tmp, "repo")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	// Initialize a real git repo for `noecho diff` testing.
	runGit := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = ws
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, string(b))
		}
	}
	runGit("init", "-b", "main")
	appPath := filepath.Join(ws, "app.py")
	_ = os.WriteFile(appPath, []byte("def add(a, b):\n    return a + b\n"), 0o644)
	runGit("add", ".")
	runGit("commit", "-m", "init")

	// 1. version & help
	var out, errBuf bytes.Buffer
	if code := runCLI([]string{"version"}, nil, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "noecho ") {
		t.Fatalf("version failed: code=%d out=%s", code, out.String())
	}
	out.Reset()
	if code := runCLI([]string{"--help"}, nil, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "noecho diff") {
		t.Fatalf("help failed: code=%d", code)
	}

	// 2. ingest + drill
	out.Reset()
	rawErr := "src/a.ts(5,1): error TS2322: type mismatch\n"
	if code := runCLI([]string{"ingest", "--workspace", ws, "--session", "wf", "--key", "tsc", "--exit-code", "2"}, strings.NewReader(rawErr), &out, &errBuf); code != 2 {
		t.Fatalf("ingest expected exit 2, got %d (%s)", code, errBuf.String())
	}
	out.Reset()
	if code := runCLI([]string{"drill", "--workspace", ws, "--session", "wf", "--list"}, nil, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "r1-e1") {
		t.Fatalf("drill --list failed: code=%d out=%s", code, out.String())
	}
	out.Reset()
	if code := runCLI([]string{"drill", "--workspace", ws, "--session", "wf", "r1-e1"}, nil, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "TS2322") {
		t.Fatalf("drill r1-e1 failed: code=%d out=%s", code, out.String())
	}

	// 3. read outline + slice + unchanged
	out.Reset()
	if code := runCLI([]string{"read", "--workspace", ws, "--session", "wf", "--outline", appPath}, nil, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "def add") {
		t.Fatalf("read outline failed: code=%d out=%s", code, out.String())
	}
	out.Reset()
	if code := runCLI([]string{"read", "--workspace", ws, "--session", "wf", "--lines", "1:2", appPath}, nil, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "return a + b") {
		t.Fatalf("read slice failed: code=%d out=%s", code, out.String())
	}

	// 4. git diff (turn 1 shows hunk, turn 2 echoes/omits it!)
	_ = os.WriteFile(appPath, []byte("def add(a, b):\n    return a + b + 0\n"), 0o644)
	out.Reset()
	if code := runCLI([]string{"diff", "--workspace", ws, "--session", "wf"}, nil, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "return a + b + 0") {
		t.Fatalf("diff #1 failed: code=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
	out.Reset()
	if code := runCLI([]string{"diff", "--workspace", ws, "--session", "wf"}, nil, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "UNCHANGED SINCE LAST DIFF") {
		t.Fatalf("diff #2 should collapse echoed hunk: code=%d out=%s", code, out.String())
	}

	// 5. stats, report --html, init --write, reset
	out.Reset()
	if code := runCLI([]string{"stats", "--workspace", ws, "--session", "wf", "--json"}, nil, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "TotalRawTok") {
		t.Fatalf("stats --json failed: code=%d out=%s", code, out.String())
	}
	repHTML := filepath.Join(tmp, "rep.html")
	out.Reset()
	if code := runCLI([]string{"report", "--workspace", ws, "--session", "wf", "--html", repHTML}, nil, &out, &errBuf); code != 0 {
		t.Fatalf("report --html failed: code=%d err=%s", code, errBuf.String())
	}
	out.Reset()
	if code := runCLI([]string{"init", "--workspace", ws, "--write"}, nil, &out, &errBuf); code != 0 {
		t.Fatalf("init --write failed: code=%d err=%s", code, errBuf.String())
	}
	if _, err := os.Stat(filepath.Join(ws, ".mcp.json")); err != nil {
		t.Fatalf("expected .mcp.json to be created: %v", err)
	}
	out.Reset()
	if code := runCLI([]string{"reset", "--workspace", ws, "--session", "wf"}, nil, &out, &errBuf); code != 0 {
		t.Fatalf("reset failed: code=%d err=%s", code, errBuf.String())
	}
}
