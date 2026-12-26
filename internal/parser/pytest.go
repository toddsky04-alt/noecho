package parser

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/toddsky04-alt/noecho/internal/store"
)

type pytestParser struct{}

var (
	rePytestFailHeader   = regexp.MustCompile(`^_{3,}\s+(.+?)\s+_{3,}$`)
	rePytestShortFailed  = regexp.MustCompile(`^(?:FAILED|ERROR)\s+([^\s]+)(?:\s+-\s+(.*))?$`)
	rePytestCountsPassed = regexp.MustCompile(`(\d+)\s+passed`)
	rePytestCountsFailed = regexp.MustCompile(`(\d+)\s+(?:failed|error|errors)`)
	rePytestCountsWarn   = regexp.MustCompile(`(\d+)\s+warnings?`)
	rePytestFileLine     = regexp.MustCompile(`^([^\s:]+\.py):(\d+):`)
)

func (pytestParser) Name() string { return "pytest" }

func (pytestParser) Match(command, cleaned string) int {
	cmd := strings.ToLower(command)
	if strings.Contains(cmd, "pytest") || strings.Contains(cmd, "py.test") {
		return 95
	}
	if strings.Contains(cleaned, "=== FAILURES ===") ||
		strings.Contains(cleaned, "short test summary info") ||
		strings.Contains(cleaned, "test session starts") {
		return 90
	}
	return 0
}

func (pytestParser) Parse(_ string, cleaned string, exitCode int) ParseResult {
	res := ParseResult{ParserName: "pytest"}
	lines := strings.Split(cleaned, "\n")

	// Extract summary counts from footer lines.
	for i := len(lines) - 1; i >= 0 && i >= len(lines)-15; i-- {
		line := lines[i]
		if m := rePytestCountsPassed.FindStringSubmatch(line); m != nil && res.PassedCount == 0 {
			res.PassedCount, _ = strconv.Atoi(m[1])
		}
		if m := rePytestCountsFailed.FindStringSubmatch(line); m != nil {
			n, _ := strconv.Atoi(m[1])
			res.FailedCount += n
		}
		if m := rePytestCountsWarn.FindStringSubmatch(line); m != nil && res.WarningCount == 0 {
			res.WarningCount, _ = strconv.Atoi(m[1])
		}
	}

	// Parse detailed failure blocks between `=== FAILURES ===` and next `=== ... ===`.
	blocks := make(map[string]string)
	blockOrder := make([]string, 0)
	inFailures := false
	currentName := ""
	var currentBuf []string

	flushBlock := func() {
		if currentName != "" {
			blocks[currentName] = strings.TrimSpace(strings.Join(currentBuf, "\n"))
			blockOrder = append(blockOrder, currentName)
			currentName = ""
			currentBuf = nil
		}
	}

	shortItems := make([]struct {
		nodeID string
		reason string
	}, 0)

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "=") && strings.HasSuffix(trimmed, "=") {
			upper := strings.ToUpper(trimmed)
			if strings.Contains(upper, "FAILURES") || strings.Contains(upper, "ERRORS") {
				flushBlock()
				inFailures = true
				continue
			}
			if inFailures {
				flushBlock()
				inFailures = false
			}
		}

		if inFailures {
			if m := rePytestFailHeader.FindStringSubmatch(trimmed); m != nil {
				flushBlock()
				currentName = strings.TrimSpace(m[1])
				continue
			}
			if currentName != "" {
				currentBuf = append(currentBuf, line)
			}
		}

		if m := rePytestShortFailed.FindStringSubmatch(trimmed); m != nil {
			shortItems = append(shortItems, struct {
				nodeID string
				reason string
			}{nodeID: m[1], reason: strings.TrimSpace(m[2])})
		}
	}
	flushBlock()

	usedBlocks := make(map[string]bool)

	// Build diagnostic items from short summary (canonical full node IDs) + matched tracebacks.
	for _, s := range shortItems {
		body := ""
		// Match block by suffix (pytest prints `test_foo` or `TestCls.test_foo` in FAILURES header).
		for _, name := range blockOrder {
			if usedBlocks[name] {
				continue
			}
			normalizedHeader := strings.ReplaceAll(name, ".", "::")
			if strings.HasSuffix(s.nodeID, "::"+normalizedHeader) || strings.HasSuffix(s.nodeID, "::"+name) || s.nodeID == name {
				body = blocks[name]
				usedBlocks[name] = true
				break
			}
		}
		file, lineNo := extractPytestFileLine(s.nodeID, body)
		summary := s.nodeID
		if s.reason != "" {
			summary = fmt.Sprintf("%s — %s", s.nodeID, s.reason)
		} else if eLine := firstErrorLine(body); eLine != "" {
			summary = fmt.Sprintf("%s — %s", s.nodeID, eLine)
		}
		res.Items = append(res.Items, store.DiagnosticItem{
			Key:     "pytest::" + s.nodeID,
			Kind:    "test_fail",
			File:    file,
			Line:    lineNo,
			Summary: summary,
			Body:    body,
		})
	}

	// Add any failure blocks that weren't in short summary (e.g., `--tb=short` without `-rs`/`-q`).
	for _, name := range blockOrder {
		if usedBlocks[name] {
			continue
		}
		body := blocks[name]
		file, lineNo := extractPytestFileLine(name, body)
		summary := name
		if eLine := firstErrorLine(body); eLine != "" {
			summary = fmt.Sprintf("%s — %s", name, eLine)
		}
		res.Items = append(res.Items, store.DiagnosticItem{
			Key:     "pytest::" + name,
			Kind:    "test_fail",
			File:    file,
			Line:    lineNo,
			Summary: summary,
			Body:    body,
		})
	}

	if res.FailedCount == 0 && len(res.Items) > 0 {
		res.FailedCount = len(res.Items)
	}
	if exitCode == 0 && len(res.Items) == 0 {
		res.SummaryLine = fmt.Sprintf("pytest PASS (%d passed)", res.PassedCount)
	} else {
		res.SummaryLine = fmt.Sprintf("pytest FAIL (%d failed, %d passed)", res.FailedCount, res.PassedCount)
	}
	return res
}

func extractPytestFileLine(nodeID, body string) (string, int) {
	file := ""
	if idx := strings.Index(nodeID, "::"); idx > 0 {
		file = nodeID[:idx]
	}
	lineNo := 0
	for _, l := range strings.Split(body, "\n") {
		if m := rePytestFileLine.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			file = m[1]
			lineNo, _ = strconv.Atoi(m[2])
		}
	}
	return file, lineNo
}

func firstErrorLine(body string) string {
	for _, l := range strings.Split(body, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "E ") {
			return strings.TrimSpace(strings.TrimPrefix(t, "E "))
		}
	}
	return ""
}
