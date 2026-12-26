# noecho

**Stop echoing what your AI coding agent already saw.**

`noecho` is a **zero-dependency, stateful semantic delta engine & anti-thrash circuit breaker** for AI coding agents (Claude Code, Cursor, Codex, Antigravity, Windsurf, OpenCode, and any MCP client).

[한국어 README](README.ko.md) · [Research Paper (PDF)](paper/noecho_paper.pdf) · [논문 요약 & arXiv 가이드](paper/PAPER.ko.md) · [Reproducible Evaluation Results](eval/results/SUMMARY.md)

> **Research Paper:** *"NoEcho: Eliminating Quadratic Echo Amplification and Thrashing Loops in Coding Agents via Append-Only Semantic Deltas"* — includes formal theorems & proofs (Quadratic Echo Amplification Law, Two-Tier KV-Cache Prefix-Stability Dominance), 4 reproducible empirical studies (`make eval`), publication vector figures (`paper/figures/`), and an upload-ready arXiv bundle (`paper/arxiv_bundle.tar.gz`).

---

## Why `noecho`? (The 4 Hidden Losses in Every Agent Loop)

Stateless CLI compressors only shrink a single command's output in isolation. They miss the biggest compound losses that happen **across turns** inside an AI coding agent's inner loop:

1. **Déjà-Vu Execution Output** — You fix 2 of 18 failing tests and re-run `pytest`. The agent pays for **all 16 unchanged stack traces again** on Run #2, Run #3, Run #4...
2. **File Read Amplification** — Agents repeatedly re-read entire 400-line files that never changed, or re-read an entire file after editing 2 lines.
3. **Thrashing & State Oscillation (`A → B → A`)** — An agent edits code, breaks something else, edits again, and silently reverts to a failed state it already hit 3 turns ago—or re-runs tests without changing a single file.
4. **Blind Loss Accounting** — Neither the human nor the agent can see how many tokens were burned on echoes and retry loops vs. actual forward progress.

| Capability | Raw Shell / Read | Stateless Output Compressors | **`noecho`** |
|---|:---:|:---:|:---:|
| Strip ANSI, spinners & passing chatter | No | Yes | **Yes** |
| **Stateful semantic delta across runs (`FIXED / NEW / CHANGED / UNCHANGED`)** | No | No | **Yes** |
| **Lossless on-demand drill-down (`noecho drill <id>`)** | N/A | No | **Yes** |
| **Workspace-fingerprinted No-Op & `A→B→A` Oscillation alerts** | No | No | **Yes** |
| **Stateful file reads (unchanged proof + line-numbered diff + AST outline)** | No | No | **Yes** |
| **Offline transcript loss auditor (`noecho audit`)** | No | No | **Yes** |
| **Zero-dependency single static binary (<3.5 MB, <5ms startup)** | N/A | Varies | **Yes (Go stdlib)** |

---

## What It Looks Like

Run `noecho demo` for an instant self-contained demonstration:

```text
=== TURN 2: After editing discount formula (2 fixed, 1 new regression, 4 unchanged collapsed) ===
[noecho #2 | pytest | FAIL exit=1 | -2 fixed, +1 new, ~0 changed, =4 unchanged | 912 -> 336 tok (-63.2%)]
FIXED (-2):
  ✓ tests/test_billing.py::test_discount_percent — AssertionError: assert 190.0 == 180.0
  ✓ tests/test_billing.py::test_total_with_tax — AssertionError: assert 209.0 == 198.0

NEW (+1):
  [r2-e5] tests/test_billing.py::test_discount_100_percent — ZeroDivisionError: division by zero
      tests/test_billing.py:60: in test_discount_100_percent
          assert calc.apply_discount(50.0, 100.0) == 0.0
      E   ZeroDivisionError: division by zero

UNCHANGED (=4, tracebacks omitted):
  [r2-e1] tests/test_billing.py::test_zero_items — AssertionError: assert 0.01 == 0.0
  [r2-e2] tests/test_billing.py::test_negative_discount — Failed: DID NOT RAISE <class 'ValueError'>
  [r2-e3] tests/test_billing.py::test_currency_eur — AssertionError: assert 'EUR 9.50' == '€9.50'
  [r2-e4] tests/test_billing.py::test_rounding_half_up — AssertionError: assert 11.0 == 11.01
  (inspect full output via `noecho drill <id>` or `noecho drill raw:2`)
```

When an edit accidentally reverts to an earlier failure state:

```text
!! [OSCILLATION] OSCILLATION DETECTED (matches run #1, 2 runs ago)
   Current failure signature set reverted to run #1. Trajectory: #1(6 fail) -> #2(5 fail) -> #3(6 fail).
   Stop toggling between prior failed states; step back and inspect root cause.
```

And on stateful file reads:

```text
# Unchanged file re-read:
[noecho read | UNCHANGED | billing.py (19 lines, 8f0f8750701f) | unchanged since turn #5 (read #2) | 208 -> 45 tok (-78.4%)]

# 1-line edit to a 50-line file:
[noecho read | DELTA | calc.go (50 lines, 81bbbafbfa85) | changed since turn #2 | 827 -> 144 tok (-82.6%)]
@@ -45,6 +45,6 @@
   45 | // filler documentation line...
   47 | func (e *Engine) Apply(v float64) float64 {
-  48 | 	return v * e.Rate
+  48 | 	return v * e.Rate + 1.0
   49 | }
```

---

## Architecture

```mermaid
flowchart LR
    Agent["AI Agent (CLI / MCP / Hook)"] --> Entry["noecho run | read | ingest | mcp"]
    Entry --> FP["Workspace Fingerprint\n(git status+diff / fs stat)"]
    Entry --> San["Sanitizer\n(ANSI + spinner collapse)"]
    San --> Parser["Semantic Parsers\n(pytest, go test, jest/vitest,\ncargo, tsc/lint, generic)"]
    Parser --> Delta["Semantic Delta Engine\n(FIXED / NEW / CHANGED / UNCHANGED)"]
    FP --> Guard["Anti-Thrash Circuit Breaker\n(No-Op, Oscillation, Stagnation)"]
    Store[("Local Session State\n~/.cache/noecho")] <--> Delta
    Store <--> Guard
    Delta --> Render["Compact LLM Renderer\n+ Lossless #ID Drill Handles"]
    Guard --> Render
    Render --> Agent
```

- **Never dirties your git repo**: Session snapshots live under `~/.cache/noecho` (override via `NOECHO_STATE_DIR`).
- **100% lossless recoverability**: Full tracebacks and raw logs are indexed by short IDs (`r2-e1`, `raw:2`, `latest`) for instant `noecho drill <id>` lookup.
- **Exact exit-code propagation**: `noecho run -- pytest` exits with the exact exit code of `pytest`.

---

## Verified Benchmarks

Measured locally on Go 1.24 (`go test -bench=. -benchmem ./internal/delta` & `TestRealisticTenTurnSavingsBenchmark`):

| Metric | Measured Result |
|---|---|
| Semantic delta over 100 failed tests (20-line tracebacks each) | **30.3 µs/op** (`0.03 ms`) |
| 10-turn iterative session (6 `pytest` runs + 4 file reads) | **15,534 → 4,965 tokens (-68.0%)** |
| Single-line edit delta read (50-line Go file) | **827 → 144 tokens (-82.6%)** |
| Sample transcript audit (`examples/sample-session.jsonl`) | **-49.3% recoverable tokens + 1 oscillation caught** |
| Static binary size (`CGO_ENABLED=0`, zero external deps) | **3.2–3.5 MB** (Linux / macOS / Windows) |

---

## Quickstart

### Install

```bash
# Build from source (Go 1.24+, zero external dependencies)
git clone https://github.com/toddsky04-alt/noecho.git
cd noecho
make build
# Binary is at ./bin/noecho (or `make install` to put it on $PATH)
```

### 1. Try the 5-turn demo immediately

```bash
noecho demo
```

### 2. Audit existing AI session transcripts (single file or entire folder + HTML report)

```bash
noecho audit examples/sample-session.jsonl
# Audit an entire folder of Claude Code / Codex transcripts & generate a shareable HTML dashboard
noecho audit --html audit-report.html ~/.claude/projects/
```

### 3. One-Command Agent Integration (`noecho init`)

```bash
# Preview generated .mcp.json and SKILL.md
noecho init
# Write integration files directly into your repository
noecho init --write
```

Or add [`integrations/mcp-config.json`](integrations/mcp-config.json) manually:

```json
{
  "mcpServers": {
    "noecho": {
      "command": "noecho",
      "args": ["mcp", "--session", "default"]
    }
  }
}
```

Exposed MCP tools (6):
- `delta_run` — Run shell commands with semantic delta & anti-thrash alerts
- `delta_read` — Stateful delta file reader (`outline`, `start_line`/`end_line`, unchanged proof, unified diff)
- `delta_diff` — Stateful `git diff` that collapses lockfiles/generated noise and omits already-seen file diffs
- `delta_drill` — Lossless retrieval of any collapsed `#id`, `diff-<hash>`, `raw:<run>`, or `latest`
- `delta_status` — Live session efficiency ledger
- `delta_reset` — Clear session baseline

### 4. Use directly from CLI, Pipes, or Hooks

```bash
# Wrap iterative test / lint / build commands
noecho run -- pytest -q
noecho run --cache-noop -- go test ./...
noecho run -- npx tsc --noEmit

# Stateful git diff (auto-collapses package-lock.json, go.sum, *.min.js, and already-seen diffs)
noecho diff
noecho diff --staged

# Pipe output from any existing script or CI wrapper
pytest 2>&1 | noecho ingest --key pytest --exit-code ${PIPESTATUS[0]}

# Lossless drill-down into any collapsed failure or diff
noecho drill --list
noecho drill r2-e1
noecho drill latest

# Stateful file reading & AST/structural outline
noecho read --outline internal/delta/diff.go
noecho read --lines 40:95 internal/delta/diff.go
noecho read internal/delta/diff.go

# View efficiency ledger & generate self-contained HTML report
noecho stats
noecho report --html efficiency-report.html
```

See also:
- [`integrations/claude-code-hooks.json`](integrations/claude-code-hooks.json) — Automatic `PreToolUse` wrapping for Claude Code
- [`integrations/SKILL.md`](integrations/SKILL.md) — Portable Agent Skill teaching any coding agent the `noecho` protocol

---

## Supported Semantic Parsers

- **Python**: `pytest` (failures, collection errors, short summaries, counts)
- **Go**: `go test` (`--- FAIL:` blocks, compiler errors, package pass/fail)
- **JavaScript / TypeScript**: `jest`, `vitest`, `tsc`, `eslint`
- **Rust**: `cargo test`, `cargo check`, `cargo clippy`, `rustc`
- **Compilers & Linters**: `ruff`, `flake8`, `mypy`, `pyright`, `gcc`, `clang`, `go vet`
- **Universal Fallback**: Error-block clustering + timestamp/address-normalized line folding for any arbitrary command (`docker`, `make`, `kubectl`, `terraform`, custom scripts)

---

## License

MIT — see [LICENSE](LICENSE).
