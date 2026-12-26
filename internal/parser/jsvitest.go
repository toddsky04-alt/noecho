package parser

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/toddsky04-alt/noecho/internal/store"
)

type jsVitestParser struct{}

var (
	reJSFailSuite  = regexp.MustCompile(`^FAIL\s+([^\s]+.*)$`)
	reJestBullet   = regexp.MustCompile(`^\s*[●✕×✗]\s+(.+)$`)
	reJSCountsFail = regexp.MustCompile(`Tests:\s+.*?(\d+)\s+failed`)
	reJSCountsPass = regexp.MustCompile(`Tests:\s+.*?(\d+)\s+passed`)
	reJSStackLoc   = regexp.MustCompile(`at\s+.*?\(?([^\s():]+\.(?:[jt]sx?|mjs|cjs)):(\d+):\d+\)?`)
)

func (jsVitestParser) Name() string { return "jest/vitest" }

func (jsVitestParser) Match(command, cleaned string) int {
	cmd := strings.ToLower(command)
	if strings.Contains(cmd, "jest") || strings.Contains(cmd, "vitest") || strings.Contains(cmd, "npm test") || strings.Contains(cmd, "pnpm test") || strings.Contains(cmd, "bun test") {
		if strings.Contains(cleaned, "FAIL ") || strings.Contains(cleaned, "PASS ") || strings.Contains(cleaned, "Tests:") || strings.Contains(cleaned, "Test Files") {
			return 95
		}
		return 70
	}
	if strings.Contains(cleaned, "Test Suites:") || strings.Contains(cleaned, "Test Files") {
		return 88
	}
	return 0
}

func (jsVitestParser) Parse(_ string, cleaned string, exitCode int) ParseResult {
	res := ParseResult{ParserName: "jest/vitest"}
	lines := strings.Split(cleaned, "\n")

	for _, l := range lines {
		if m := reJSCountsFail.FindStringSubmatch(l); m != nil {
			res.FailedCount, _ = strconv.Atoi(m[1])
		}
		if m := reJSCountsPass.FindStringSubmatch(l); m != nil {
			res.PassedCount, _ = strconv.Atoi(m[1])
		}
	}

	currentSuite := ""
	currentTest := ""
	var buf []string

	flush := func() {
		if currentTest == "" {
			return
		}
		body := strings.TrimSpace(strings.Join(buf, "\n"))
		file := currentSuite
		lineNo := 0
		firstReason := ""
		for _, l := range buf[1:] {
			t := strings.TrimSpace(l)
			if firstReason == "" && (strings.Contains(t, "Expected") || strings.Contains(t, "Error") || strings.Contains(t, "AssertionError")) {
				firstReason = t
			}
			if m := reJSStackLoc.FindStringSubmatch(t); m != nil && lineNo == 0 {
				file = m[1]
				lineNo, _ = strconv.Atoi(m[2])
			}
		}
		key := currentTest
		if currentSuite != "" {
			key = currentSuite + "::" + currentTest
		}
		summary := currentTest
		if firstReason != "" {
			summary = fmt.Sprintf("%s — %s", currentTest, firstReason)
		}
		res.Items = append(res.Items, store.DiagnosticItem{
			Key:     "js::" + key,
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
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "Test Suites:") || strings.HasPrefix(trimmed, "Test Files") || strings.HasPrefix(trimmed, "Ran all test suites") {
			flush()
			continue
		}
		if m := reJSFailSuite.FindStringSubmatch(trimmed); m != nil {
			flush()
			currentSuite = strings.Fields(m[1])[0]
			continue
		}
		if m := reJestBullet.FindStringSubmatch(line); m != nil {
			flush()
			currentTest = strings.TrimSpace(m[1])
			buf = []string{trimmed}
			continue
		}
		if currentTest != "" {
			buf = append(buf, line)
		}
	}
	flush()

	if res.FailedCount == 0 {
		res.FailedCount = len(res.Items)
	}
	if exitCode == 0 && res.FailedCount == 0 {
		res.SummaryLine = fmt.Sprintf("jest/vitest PASS (%d passed)", res.PassedCount)
	} else {
		res.SummaryLine = fmt.Sprintf("jest/vitest FAIL (%d failed, %d passed)", res.FailedCount, res.PassedCount)
	}
	return res
}
