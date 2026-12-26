package parser

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/toddsky04-alt/noecho/internal/store"
)

type compilerParser struct{}

var (
	// TypeScript: src/app.ts(12,5): error TS2322: Type 'string' is not assignable...
	reTSC = regexp.MustCompile(`^([^(\s]+)\((\d+),(\d+)\):\s+(error|warning)\s+(TS\d+):\s+(.+)$`)
	// Standard file:line:col: severity: message (gcc, clang, mypy, ruff, flake8, tsc --pretty=false, go vet)
	reFileLineCol = regexp.MustCompile(`^([^\s:][^:]*\.[a-zA-Z0-9]{1,8}):(\d+)(?::(\d+))?:\s*(?:(error|warning|note|E\d+|W\d+|F\d+)(?:\[[^\]]+\])?:?\s+)?(.+)$`)
)

func (compilerParser) Name() string { return "compiler/lint" }

func (compilerParser) Match(command, cleaned string) int {
	cmd := strings.ToLower(command)
	for _, tool := range []string{"tsc", "eslint", "ruff", "flake8", "mypy", "pyright", "gcc", "g++", "clang", "go build", "go vet", "golangci-lint"} {
		if strings.Contains(cmd, tool) {
			return 85
		}
	}
	// Content-based detection if at least 1 line matches TSC or 2 lines match file:line:col.
	matches := 0
	for _, l := range strings.Split(cleaned, "\n") {
		t := strings.TrimSpace(l)
		if reTSC.MatchString(t) {
			return 82
		}
		if reFileLineCol.MatchString(t) {
			matches++
			if matches >= 2 {
				return 75
			}
		}
	}
	return 0
}

func (compilerParser) Parse(_ string, cleaned string, exitCode int) ParseResult {
	res := ParseResult{ParserName: "compiler/lint"}
	lines := strings.Split(cleaned, "\n")

	var cur *store.DiagnosticItem
	var curBuf []string

	flush := func() {
		if cur == nil {
			return
		}
		cur.Body = strings.TrimSpace(strings.Join(curBuf, "\n"))
		res.Items = append(res.Items, *cur)
		cur = nil
		curBuf = nil
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			flush()
			continue
		}

		if m := reTSC.FindStringSubmatch(trimmed); m != nil {
			flush()
			ln, _ := strconv.Atoi(m[2])
			kind := "error"
			if m[4] == "warning" {
				kind = "warning"
				res.WarningCount++
			}
			item := store.DiagnosticItem{
				Key:     fmt.Sprintf("tsc::%s:%d::%s", m[1], ln, m[5]),
				Kind:    kind,
				File:    m[1],
				Line:    ln,
				Summary: fmt.Sprintf("%s:%d %s: %s", m[1], ln, m[5], m[6]),
			}
			cur = &item
			curBuf = []string{trimmed}
			continue
		}

		if m := reFileLineCol.FindStringSubmatch(trimmed); m != nil {
			flush()
			ln, _ := strconv.Atoi(m[2])
			sev := strings.ToLower(m[4])
			kind := "error"
			if sev == "warning" || sev == "note" || strings.HasPrefix(sev, "w") {
				kind = "warning"
				res.WarningCount++
			}
			msg := strings.TrimSpace(m[5])
			code := strings.TrimSpace(m[4])
			summary := fmt.Sprintf("%s:%d: %s", m[1], ln, msg)
			if code != "" {
				summary = fmt.Sprintf("%s:%d [%s]: %s", m[1], ln, code, msg)
			}
			item := store.DiagnosticItem{
				Key:     fmt.Sprintf("diag::%s:%d::%s::%s", m[1], ln, code, msg),
				Kind:    kind,
				File:    m[1],
				Line:    ln,
				Summary: summary,
			}
			cur = &item
			curBuf = []string{trimmed}
			continue
		}

		// Indented continuation line (e.g. TypeScript indented type mismatch details or caret lines).
		if cur != nil && (strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "\t") || strings.HasPrefix(trimmed, "|") || strings.HasPrefix(trimmed, "^")) {
			curBuf = append(curBuf, line)
		}
	}
	flush()

	for _, it := range res.Items {
		if it.Kind != "warning" {
			res.FailedCount++
		}
	}
	if exitCode == 0 && res.FailedCount == 0 {
		res.SummaryLine = fmt.Sprintf("compiler/lint PASS (%d warnings)", res.WarningCount)
	} else {
		res.SummaryLine = fmt.Sprintf("compiler/lint FAIL (%d errors, %d warnings)", res.FailedCount, res.WarningCount)
	}
	return res
}
