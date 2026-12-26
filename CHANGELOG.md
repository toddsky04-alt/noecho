# Changelog

All notable changes to `noecho` are documented here.

## [0.3.0] - 2026-12-26 (Research & Paper Edition)

### Added
- **arXiv-Ready Research Paper (`paper/main.tex`, `paper/noecho_paper.pdf`, `paper/arxiv_bundle.tar.gz`)**: Formalizes the Quadratic Echo Amplification Law ($\Theta(bN^2/k)$ emitted / $\Theta(bN^3/k^2)$ attention), proves asymptotic linearization via append-only forward deltas, and establishes closed-form Two-Tier KV-Cache Prefix-Stability Dominance across Anthropic, OpenAI, and Gemini pricing schedules.
- **Reproducible 4-Study Evaluation Harness (`cmd/noecho-bench`, `make eval`, `make paper`)**: Parametric scaling sweep, live `pytest`/`go test` multi-language 6-stage component ablation, 60-trajectory deterministic + 10-trajectory adversarial flaky-test anti-thrash evaluation, and lossless fidelity checks with vector Matplotlib figure generation (`scripts/gen_figures.py`).
- **Two-Tier KV-Cache Cost Simulator (`internal/tokens/costmodel.go`)** and **Formal Trajectory Metrics + Causal Edit-to-Failure Attribution (`internal/delta/metrics.go`)**: Automatically annotates `NEW`/`CHANGED` failures referencing modified workspace files with `[CAUSAL: edited]`.

### Fixed
- **Multi-Command Drill ID Collision Bug** (discovered by Study 4): Keyed drill-down handles (`r<seq>-e<i>`, `raw:<seq>`) by session-global monotonic turn counters instead of per-command run numbers, raising cross-command recoverability from 82.2% to **100.0% (49/49)**.
- **Windows CI JSON Path Escaping**: Fixed `internal/mcp/server_test.go` to properly JSON-marshal file paths on Windows.

## [0.2.0] - 2026-12-26

### Added
- **Stateful Semantic Git Diff (`noecho diff`, MCP `delta_diff`)**: Automatically collapses lockfiles (`package-lock.json`, `pnpm-lock.yaml`, `go.sum`, `Cargo.lock`, etc.), minified bundles, and generated/snapshot files into 1-line summaries with lossless drill handles, and omits file diffs already seen earlier in the session.
- **Multi-Session Directory Auditor & HTML Dashboard (`noecho audit <dir> --html report.html`)**: Recursively scans directories of `.jsonl` agent transcripts and renders a shareable, zero-dependency forensic HTML dashboard.
- **One-Command Setup Wizard (`noecho init [--write]`)**: Generates `.mcp.json` and `.agents/skills/noecho/SKILL.md` for immediate drop-in agent integration.
- **Distribution Packaging**: Added `scripts/install.sh` one-line installer and `Formula/noecho.rb` Homebrew formula.

## [0.1.0] - 2026-12-26

### Added
- **Stateful Semantic Delta Engine (`noecho run`, `noecho ingest`)**: Tracks structured test/compiler/linter failures across turns (`pytest`, `go test`, `jest`/`vitest`, `cargo`, `tsc`/`eslint`/`ruff`/`mypy`/`gcc`, plus generic error-cluster fallback) and emits only `FIXED`, `NEW`, `CHANGED`, and collapsed `UNCHANGED` handles.
- **Anti-Thrash Circuit Breaker**: Workspace-fingerprinted detection for `NO-OP` re-runs (with optional `--cache-noop` 0ms short-circuit), `OSCILLATION` (A -> B -> A state ping-pong), `STAGNATION` streaks, and `REGRESSION_SPIKE` alerts.
- **Stateful Delta File Reader (`noecho read`)**: Eliminates file read amplification via unchanged 1-line proofs, line-numbered unified diffs for edited files, exact line slicing, and Go AST + multi-language structural `--outline` mode.
- **Lossless On-Demand Drill-Down (`noecho drill`)**: Retrieves full raw tracebacks or full command logs by compact handle (`r2-e1`, `raw:2`, `latest`).
- **Zero-Dependency MCP Server (`noecho mcp`)**: Stdio JSON-RPC 2.0 server exposing `delta_run`, `delta_read`, `delta_drill`, `delta_status`, and `delta_reset`.
- **Offline Transcript Loss Auditor (`noecho audit`)**: Profiles existing JSONL agent transcripts to quantify déjà-vu command waste, file read amplification, and state oscillations.
- **Terminal & Self-Contained HTML Reports (`noecho stats`, `noecho report --html`)**.
- **Built-in 5-Turn Demo (`noecho demo`)** and agent integration recipes (`integrations/`).
