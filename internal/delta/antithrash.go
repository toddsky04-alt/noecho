package delta

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/toddsky04-alt/noecho/internal/store"
)

// AlertKind identifies a detected agent loop/thrashing failure mode.
type AlertKind string

const (
	AlertNoOp            AlertKind = "noop"
	AlertOscillation     AlertKind = "oscillation"
	AlertFlakeSuspect    AlertKind = "flake_suspect"
	AlertStagnation      AlertKind = "stagnation"
	AlertRegressionSpike AlertKind = "regression_spike"
)

// Alert describes an actionable anti-thrash warning injected at the top of output.
type Alert struct {
	Kind    AlertKind
	Title   string
	Detail  string
	Matched int // Referenced earlier run number, if applicable
}

var reTransientError = regexp.MustCompile(`(?i)\b(timeouterror|timed out|deadline exceeded|econnreset|econnrefused|connection reset|connection refused|temporary failure|rate limit|503 service|deadlock|flaky)\b`)

// IsTransientDiagnostic returns true when a diagnostic exhibits non-deterministic
// infrastructure/timeout flake markers rather than deterministic code assertion failures.
func IsTransientDiagnostic(it store.DiagnosticItem) bool {
	return reTransientError.MatchString(it.Summary) || reTransientError.MatchString(it.Body)
}

func allTransient(items []store.DiagnosticItem) bool {
	if len(items) == 0 {
		return false
	}
	for _, it := range items {
		if !IsTransientDiagnostic(it) {
			return false
		}
	}
	return true
}

// AnalyzeLoop inspects command history and current state (without item-level flake metadata).
// Prefer AnalyzeLoopWithItems when parsed diagnostics are available.
func AnalyzeLoop(
	history *store.CommandHistory,
	workspaceHash string,
	diagSetHash string,
	failedCount int,
	exitCode int,
) []Alert {
	return AnalyzeLoopWithItems(history, workspaceHash, diagSetHash, failedCount, exitCode, nil)
}

// AnalyzeLoopWithItems inspects command history and current diagnostics to detect dead repeats,
// workspace-corroborated or deterministic state oscillations (A -> B -> A), advisory flaky-test
// flickers (downgraded from hard oscillation when workspace genuinely changed and only transient
// diagnostics recur), Lyapunov stagnation streaks, and regression spikes.
func AnalyzeLoopWithItems(
	history *store.CommandHistory,
	workspaceHash string,
	diagSetHash string,
	failedCount int,
	exitCode int,
	curItems []store.DiagnosticItem,
) []Alert {
	if history == nil || len(history.Runs) == 0 {
		return nil
	}

	var alerts []Alert
	prev := history.Runs[len(history.Runs)-1]
	curRunNum := history.TotalRuns + 1

	// 1. NO-OP REPEAT: Exact same workspace state as immediately previous run.
	if workspaceHash != "" && prev.WorkspaceHash == workspaceHash {
		alerts = append(alerts, Alert{
			Kind:    AlertNoOp,
			Title:   fmt.Sprintf("NO-OP RE-RUN (workspace unchanged since run #%d)", prev.RunNumber),
			Detail:  "No tracked workspace files changed since the last execution. Avoid re-running identical commands without editing code or environment.",
			Matched: prev.RunNumber,
		})
	}

	// 2. STATE OSCILLATION (A -> B -> A) vs ADVISORY FLAKE SUSPECT.
	if len(history.Runs) >= 2 && (exitCode != 0 || failedCount > 0) {
		for i := len(history.Runs) - 2; i >= 0; i-- {
			r := history.Runs[i]
			diagMatch := diagSetHash != "clean" && r.DiagSetHash == diagSetHash && prev.DiagSetHash != diagSetHash
			wsMatch := workspaceHash != "" && r.WorkspaceHash == workspaceHash && prev.WorkspaceHash != workspaceHash
			if !diagMatch && !wsMatch {
				continue
			}

			// Flake-aware guard: if workspace genuinely changed (no wsMatch) and the repeating
			// failure set consists solely of transient/timeout diagnostics, downgrade to advisory
			// FLAKE_SUSPECT instead of triggering a hard OSCILLATION alert.
			if !wsMatch && diagMatch && workspaceHash != "" && allTransient(curItems) {
				traj := formatTrajectory(history.Runs[i:], curRunNum, failedCount)
				alerts = append(alerts, Alert{
					Kind:    AlertFlakeSuspect,
					Title:   fmt.Sprintf("POSSIBLE FLAKY TEST (transient signature matches run #%d despite code changes)", r.RunNumber),
					Detail:  fmt.Sprintf("Workspace changed since run #%d, but transient diagnostic(s) recurred (%s). Verify test determinism or isolate flaky test before reverting code.", r.RunNumber, traj),
					Matched: r.RunNumber,
				})
				break
			}

			reason := "failure signature set"
			if wsMatch && !diagMatch {
				reason = "workspace state"
			} else if wsMatch && diagMatch {
				reason = "both workspace state and failure set"
			}
			traj := formatTrajectory(history.Runs[i:], curRunNum, failedCount)
			alerts = append(alerts, Alert{
				Kind:    AlertOscillation,
				Title:   fmt.Sprintf("OSCILLATION DETECTED (matches run #%d, %d runs ago)", r.RunNumber, curRunNum-r.RunNumber),
				Detail:  fmt.Sprintf("Current %s reverted to run #%d. Trajectory: %s. Stop toggling between prior failed states; step back and inspect root cause.", reason, r.RunNumber, traj),
				Matched: r.RunNumber,
			})
			break
		}
	}

	// 3. LYAPUNOV STAGNATION: 3+ consecutive failing runs without reducing failure count,
	// excluding trajectories whose current residual failure is purely transient flake noise.
	if (exitCode != 0 || failedCount > 0) && len(history.Runs) >= 2 && !allTransient(curItems) {
		streak := 1
		minFail := failedCount
		for i := len(history.Runs) - 1; i >= 0; i-- {
			r := history.Runs[i]
			if r.ExitCode == 0 && r.FailedCount == 0 {
				break
			}
			if allTransient(r.Items) {
				break
			}
			if r.FailedCount <= minFail {
				streak++
				if r.FailedCount < minFail {
					minFail = r.FailedCount
				}
			} else {
				break
			}
		}
		if streak >= 3 {
			alerts = append(alerts, Alert{
				Kind:   AlertStagnation,
				Title:  fmt.Sprintf("STAGNATION (%d consecutive runs with >=%d failures)", streak, minFail),
				Detail: "Failure count has not decreased across recent attempts. Consider reading the underlying symbol/dependency instead of incremental trial-and-error.",
			})
		}
	}

	// 4. REGRESSION SPIKE: Sudden jump in failures from previous run.
	if prev.FailedCount > 0 && failedCount >= prev.FailedCount+3 {
		alerts = append(alerts, Alert{
			Kind:   AlertRegressionSpike,
			Title:  fmt.Sprintf("REGRESSION SPIKE (%d -> %d failures, +%d)", prev.FailedCount, failedCount, failedCount-prev.FailedCount),
			Detail: "Your last change introduced multiple new failures; check the NEW section below or revert the last edit before continuing.",
		})
	}

	return alerts
}

func formatTrajectory(window []store.RunSnapshot, curRun int, curFail int) string {
	parts := make([]string, 0, len(window)+1)
	for _, r := range window {
		parts = append(parts, fmt.Sprintf("#%d(%d fail)", r.RunNumber, r.FailedCount))
	}
	parts = append(parts, fmt.Sprintf("#%d(%d fail)", curRun, curFail))
	return strings.Join(parts, " -> ")
}
