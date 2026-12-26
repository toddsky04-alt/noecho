package delta

import (
	"fmt"
	"strings"

	"github.com/toddsky04-alt/noecho/internal/store"
)

// AlertKind identifies a detected agent loop/thrashing failure mode.
type AlertKind string

const (
	AlertNoOp            AlertKind = "noop"
	AlertOscillation     AlertKind = "oscillation"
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

// AnalyzeLoop inspects command history and current state to detect dead repeats,
// state ping-pong oscillations (A -> B -> A), stagnation streaks, and regression spikes.
func AnalyzeLoop(
	history *store.CommandHistory,
	workspaceHash string,
	diagSetHash string,
	failedCount int,
	exitCode int,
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

	// 2. STATE OSCILLATION (A -> B -> A): Current failure set or workspace matches a run BEFORE prev.
	if len(history.Runs) >= 2 && (exitCode != 0 || failedCount > 0) {
		for i := len(history.Runs) - 2; i >= 0; i-- {
			r := history.Runs[i]
			diagMatch := diagSetHash != "clean" && r.DiagSetHash == diagSetHash && prev.DiagSetHash != diagSetHash
			wsMatch := workspaceHash != "" && r.WorkspaceHash == workspaceHash && prev.WorkspaceHash != workspaceHash
			if diagMatch || wsMatch {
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
	}

	// 3. STAGNATION: 3+ consecutive failing runs (including current) without reducing failure count.
	if (exitCode != 0 || failedCount > 0) && len(history.Runs) >= 2 {
		streak := 1
		minFail := failedCount
		for i := len(history.Runs) - 1; i >= 0; i-- {
			r := history.Runs[i]
			if r.ExitCode == 0 && r.FailedCount == 0 {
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
