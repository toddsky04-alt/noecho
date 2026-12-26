package parser

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/toddsky04-alt/noecho/internal/store"
)

type goTestParser struct{}

var (
	reGoFailTest = regexp.MustCompile(`^\s*--- FAIL:\s+(\S+)\s+\(([^)]+)\)`)
	reGoPassTest = regexp.MustCompile(`^\s*--- PASS:\s+(\S+)`)
	reGoCompile  = regexp.MustCompile(`^([^:\s]+\.go):(\d+)(?::(\d+))?:\s+(.+)$`)
	reGoLogFile  = regexp.MustCompile(`^\s+([^:\s]+\.go):(\d+):\s+(.+)$`)
)

func (goTestParser) Name() string { return "gotest" }

func (goTestParser) Match(command, cleaned string) int {
	cmd := strings.ToLower(command)
	if strings.Contains(cmd, "go test") {
		return 95
	}
	if strings.Contains(cleaned, "--- FAIL:") || (strings.Contains(cleaned, "FAIL\t") && strings.Contains(cleaned, "go")) {
		return 85
	}
	return 0
}

func (goTestParser) Parse(_ string, cleaned string, exitCode int) ParseResult {
	res := ParseResult{ParserName: "gotest"}
	lines := strings.Split(cleaned, "\n")

	currentTest := ""
	var buf []string

	flush := func() {
		if currentTest == "" {
			return
		}
		body := strings.TrimSpace(strings.Join(buf, "\n"))
		file := ""
		lineNo := 0
		firstMsg := ""
		for _, l := range buf {
			if m := reGoLogFile.FindStringSubmatch(l); m != nil {
				if file == "" {
					file = m[1]
					lineNo, _ = strconv.Atoi(m[2])
				}
				if firstMsg == "" {
					firstMsg = m[3]
				}
			}
		}
		summary := currentTest
		if firstMsg != "" {
			summary = fmt.Sprintf("%s — %s", currentTest, firstMsg)
		}
		res.Items = append(res.Items, store.DiagnosticItem{
			Key:     "gotest::" + currentTest,
			Kind:    "test_fail",
			File:    file,
			Line:    lineNo,
			Summary: summary,
			Body:    body,
		})
		currentTest = ""
		buf = nil
	}

	for _, line := range lines {
		if reGoPassTest.MatchString(line) {
			res.PassedCount++
			continue
		}
		if m := reGoFailTest.FindStringSubmatch(line); m != nil {
			flush()
			currentTest = m[1]
			buf = []string{strings.TrimSpace(line)}
			continue
		}
		if currentTest != "" {
			if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
				buf = append(buf, line)
				continue
			}
			// End of indented test output block.
			flush()
		}

		// Capture Go compiler / build failures during `go test`.
		if m := reGoCompile.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			ln, _ := strconv.Atoi(m[2])
			res.Items = append(res.Items, store.DiagnosticItem{
				Key:     fmt.Sprintf("gotest::compile::%s:%d::%s", m[1], ln, m[4]),
				Kind:    "error",
				File:    m[1],
				Line:    ln,
				Summary: fmt.Sprintf("%s:%d: %s", m[1], ln, m[4]),
				Body:    strings.TrimSpace(line),
			})
		}

		if strings.HasPrefix(line, "ok  \t") || strings.HasPrefix(line, "ok\t") {
			res.PassedCount++
		}
	}
	flush()

	res.FailedCount = len(res.Items)
	if exitCode == 0 && res.FailedCount == 0 {
		res.SummaryLine = fmt.Sprintf("go test PASS (%d passed)", res.PassedCount)
	} else {
		res.SummaryLine = fmt.Sprintf("go test FAIL (%d failed, %d passed)", res.FailedCount, res.PassedCount)
	}
	return res
}
