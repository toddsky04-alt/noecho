package parser

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/toddsky04-alt/noecho/internal/store"
)

type cargoParser struct{}

var (
	reCargoTestHeader = regexp.MustCompile(`^----\s+(\S+)\s+stdout\s+----$`)
	reCargoTestResult = regexp.MustCompile(`test result:\s+\w+\.\s+(\d+)\s+passed;\s+(\d+)\s+failed`)
	reCargoDiagStart  = regexp.MustCompile(`^(error(?:\[E\d+\])?|warning(?:\[[^\]]+\])?):\s+(.+)$`)
	reCargoLoc        = regexp.MustCompile(`^\s*-->\s+([^:\s]+):(\d+):(\d+)`)
)

func (cargoParser) Name() string { return "cargo" }

func (cargoParser) Match(command, cleaned string) int {
	cmd := strings.ToLower(command)
	if strings.Contains(cmd, "cargo ") || cmd == "cargo" || strings.Contains(cmd, "rustc") {
		return 95
	}
	if strings.Contains(cleaned, "test result:") || (strings.Contains(cleaned, "error[E") && strings.Contains(cleaned, "--> ")) {
		return 88
	}
	return 0
}

func (cargoParser) Parse(_ string, cleaned string, exitCode int) ParseResult {
	res := ParseResult{ParserName: "cargo"}
	lines := strings.Split(cleaned, "\n")

	for _, l := range lines {
		if m := reCargoTestResult.FindStringSubmatch(l); m != nil {
			p, _ := strconv.Atoi(m[1])
			f, _ := strconv.Atoi(m[2])
			res.PassedCount += p
			res.FailedCount += f
		}
	}

	// Pass 1: parse `cargo test` failure blocks.
	currentTest := ""
	var testBuf []string
	flushTest := func() {
		if currentTest == "" {
			return
		}
		body := strings.TrimSpace(strings.Join(testBuf, "\n"))
		firstLine := currentTest
		for _, l := range testBuf {
			t := strings.TrimSpace(l)
			if strings.Contains(t, "panicked at") || strings.Contains(t, "assertion") {
				firstLine = fmt.Sprintf("%s — %s", currentTest, t)
				break
			}
		}
		res.Items = append(res.Items, store.DiagnosticItem{
			Key:     "cargo::test::" + currentTest,
			Kind:    "test_fail",
			Summary: firstLine,
			Body:    body,
		})
		currentTest = ""
		testBuf = nil
	}

	// Pass 2: parse rustc/clippy compiler diagnostics.
	inDiag := false
	diagKind := ""
	diagMsg := ""
	diagFile := ""
	diagLine := 0
	var diagBuf []string
	flushDiag := func() {
		if !inDiag {
			return
		}
		body := strings.TrimSpace(strings.Join(diagBuf, "\n"))
		kind := "error"
		if strings.HasPrefix(diagKind, "warning") {
			kind = "warning"
			res.WarningCount++
		}
		key := fmt.Sprintf("cargo::%s::%s:%d::%s", diagKind, diagFile, diagLine, diagMsg)
		summary := fmt.Sprintf("%s: %s", diagKind, diagMsg)
		if diagFile != "" {
			summary = fmt.Sprintf("%s:%d %s: %s", diagFile, diagLine, diagKind, diagMsg)
		}
		res.Items = append(res.Items, store.DiagnosticItem{
			Key:     key,
			Kind:    kind,
			File:    diagFile,
			Line:    diagLine,
			Summary: summary,
			Body:    body,
		})
		inDiag = false
		diagKind = ""
		diagMsg = ""
		diagFile = ""
		diagLine = 0
		diagBuf = nil
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		if m := reCargoTestHeader.FindStringSubmatch(trimmed); m != nil {
			flushDiag()
			flushTest()
			currentTest = m[1]
			continue
		}
		if currentTest != "" {
			if trimmed == "failures:" || strings.HasPrefix(trimmed, "test result:") {
				flushTest()
			} else {
				testBuf = append(testBuf, line)
				continue
			}
		}

		if m := reCargoDiagStart.FindStringSubmatch(line); m != nil {
			// Skip aggregate summary lines like "error: could not compile `foo`" or "warning: `foo` generated 3 warnings".
			if strings.HasPrefix(m[2], "could not compile") || strings.Contains(m[2], "generated ") || strings.HasPrefix(m[2], "aborting due to") {
				flushDiag()
				continue
			}
			flushDiag()
			inDiag = true
			diagKind = m[1]
			diagMsg = m[2]
			diagBuf = []string{line}
			continue
		}
		if inDiag {
			if trimmed == "" {
				flushDiag()
				continue
			}
			if m := reCargoLoc.FindStringSubmatch(line); m != nil && diagFile == "" {
				diagFile = m[1]
				diagLine, _ = strconv.Atoi(m[2])
			}
			diagBuf = append(diagBuf, line)
		}
	}
	flushTest()
	flushDiag()

	if res.FailedCount == 0 {
		for _, it := range res.Items {
			if it.Kind != "warning" {
				res.FailedCount++
			}
		}
	}
	if exitCode == 0 && res.FailedCount == 0 {
		res.SummaryLine = fmt.Sprintf("cargo PASS (%d passed, %d warnings)", res.PassedCount, res.WarningCount)
	} else {
		res.SummaryLine = fmt.Sprintf("cargo FAIL (%d errors/failures, %d warnings)", res.FailedCount, res.WarningCount)
	}
	return res
}
