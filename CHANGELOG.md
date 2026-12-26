# Changelog

All notable changes to `noecho` are documented here.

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
