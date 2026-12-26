<div align="center">

# NoEcho: Eliminating Quadratic Echo Amplification and Thrashing Loops in Coding Agents via Append-Only Semantic Deltas

**Zero-Dependency Stateful Semantic Delta Engine & Flake-Aware Anti-Thrash Circuit Breaker for AI Coding Agents (CLI & MCP)**

[![Research Paper (PDF)](https://img.shields.io/badge/Paper-PDF%20(10%20Pages)-b31b1b?style=for-the-badge&logo=adobeacrobatreader&logoColor=white)](paper/noecho_paper.pdf)
[![arXiv Bundle](https://img.shields.io/badge/arXiv--Ready-LaTeX%20Bundle-0072B2?style=for-the-badge&logo=latex&logoColor=white)](paper/arxiv_bundle.tar.gz)
[![CI](https://img.shields.io/github/actions/workflow/status/toddsky04-alt/noecho/ci.yml?style=for-the-badge&label=CI)](https://github.com/toddsky04-alt/noecho/actions/workflows/ci.yml)
[![Release](https://img.shields.io/badge/Release-v0.4.0-009E73?style=for-the-badge)](https://github.com/toddsky04-alt/noecho/releases)
[![Go](https://img.shields.io/badge/Go-1.24+%20(Zero%20Deps)-00ADD8?style=for-the-badge&logo=go&logoColor=white)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-334155?style=for-the-badge)](LICENSE)

[**Read the Full Paper (PDF)**](paper/noecho_paper.pdf) · [**LaTeX Source**](paper/main.tex) · [**arXiv Upload Bundle**](paper/arxiv_bundle.tar.gz) · [**Reproducible 5-Study Results**](eval/results/SUMMARY.md) · [**한국어 README**](README.ko.md) · [**한국어 논문 요약**](paper/PAPER.ko.md)

*Companion Research (Paper #2):* [**AtomPatch**](https://github.com/toddsky04-alt/atompatch) — *Atomic Transactional Code Patching with Pre-Commit AST & Cross-File Dependency Propagation Verification*

</div>

---

## Research Paper Overview

> **Abstract (Summary):** Autonomous LLM coding agents execute long multi-turn feedback loops across test suites, file reads, and `git diff` inspections. We prove that stateless CLI output compressors fail to eliminate the asymptotic $\Theta(b N^2 / k)$ **Quadratic Echo Amplification** of unchanged tracebacks ($\Theta(b N^3 / k^2)$ cumulative attention load), while history-mutating proxies invalidate commercial prefix-strict KV prompt caches and incur **strictly negative cost ROI** ($+12\%$ to $+33.5\%$ higher Anthropic API cost than raw uncompressed output). **NoEcho** introduces strictly append-only **forward semantic delta emission** coupled with a **flake-aware workspace-fingerprinted anti-thrash circuit breaker**—emitting each failure traceback at most once in full, collapsing subsequent unchanged occurrences into 100% losslessly drillable handles, and preserving 100% KV-cache prefix stability.

### Formal Theorems & Empirical Highlights (5 Reproducible Studies)

| Study | Scope | Key Verified Finding (`eval/results/benchmark_results.json`) |
|---|---|---|
| **Theorem 1–4** | Formal Theory | Proves **Quadratic Echo / Cubic Attention Law**, **Asymptotic Linearization**, **Two-Tier KV-Cache Prefix-Stability Dominance** ($H_t/L_{t-1} > r_c/w_c \Rightarrow$ negative ROI), and **Flake-Aware Cycle Soundness**. |
| **Study 1** | Scaling ($N \in [4,64], b \in [10,50]$) | Emitted tokens **-97.2%** ($b=25$) / **-98.4%** ($b=50$); Anthropic cached cost **11.2×–43.1× cheaper** (95.4–95.5% cache hit). `HistoryTrim` breaks KV cache and costs **+33.5% more than Raw** at $N=16$. |
| **Study 2** | 6 Ecosystems (incl. Live `pytest` & `go test`) | Macro mean emitted savings **-69.9%** (95% CI: `[59.4%, 80.5%]`); Anthropic cost **-45.6%**, OpenAI **-39.3%**, Gemini **-41.6%**. Ablation proves ANSI sanitization alone is only **0.9%**. |
| **Study 3** | 60 Deterministic + 10 Flaky Stress | **100.0% Precision, 100.0% Recall, 100.0% F1, 0.0% FPR** on deterministic thrashing; **0/10** false hard oscillations & **0/10** false stagnations under flaky-test stress (`5/10` advisory `FLAKE_SUSPECT`). |
| **Study 4** | Lossless Fidelity & Parsers | **49/49 (100.0%)** lossless drill-down recoverability; **100.0% F1 across all 6 parsers** (`pytest`, `gotest`, `jest/vitest`, `cargo`, `compiler/lint`, `generic`); **30.3 µs/op** core delta kernel. |
| **Study 5** | Closed-Loop Policy (30 Tasks) + ±15% Drift | Mean turns **-28.0%** (14.9→10.7), emitted tokens **-88.0%**, Anthropic cost **-79.2% (4.8× cheaper)**, thrash turns **-68.2%** (261→83), `≤60k` completion **76.7% → 100.0%**. Savings stable (**90.34–91.43%**) across ±15% tokenizer drift. |

### Paper Figures (Generated Directly from `make eval`)

<p align="center">
  <img src="paper/figures/fig_scaling.png" alt="Study 1: Quadratic Echo Linearization and Cubic Attention Reduction" width="96%" />
  <br />
  <em><b>Figure 2:</b> Empirical verification of Theorems 1 & 2 — NoEcho linearizes quadratic emitted tokens (-97.2% at N=64) and cuts cumulative attention load by 95.9% without breaking the prompt prefix.</em>
</p>

<p align="center">
  <img src="paper/figures/fig_kvcache_cost.png" alt="Study 1: Two-Tier KV-Cache Cost Dominance across Anthropic, OpenAI, and Gemini" width="96%" />
  <br />
  <em><b>Figure 3:</b> Empirical verification of Theorem 3 — History-mutating proxies break KV caches (+33.5% higher Anthropic cost than Raw at N=16), while NoEcho strictly dominates across Anthropic, OpenAI, and Gemini tiers.</em>
</p>

<p align="center">
  <img src="paper/figures/fig_ablation.png" alt="Study 2: Multi-Language Live Benchmarks and 6-Stage Component Ablation" width="96%" />
  <br />
  <em><b>Figure 4:</b> Multi-language evaluation (including live <code>pytest</code> & <code>go test</code>) and 6-stage component ablation showing stateful semantic deltas and stateful <code>git diff</code> drive real-world savings.</em>
</p>

<p align="center">
  <img src="paper/figures/fig_policy_sensitivity.png" alt="Studies 3-5: Self-Feedback Progression and 30-Task Closed-Loop Policy Simulation" width="96%" />
  <br />
  <em><b>Figure 5:</b> Self-feedback system evolution (v0.2/v0.3 → v0.4.0, lifting all three audited metrics to 100.0%) and 30-task closed-loop policy simulation (-68.2% wasted thrashing turns, 100% budget completion).</em>
</p>

### Reproduce Every Number, Figure, and the PDF in One Command

```bash
git clone https://github.com/toddsky04-alt/noecho.git
cd noecho
go test -race ./...
make paper   # runs Studies 1-5 -> generates vector PDFs/PNGs -> compiles paper/noecho_paper.pdf & arxiv_bundle.tar.gz
```

---

## Why `noecho`? (The 4 Structural Losses in Agent Loops)

Stateless CLI output compressors shrink a single command's text in isolation, leaving the dominant multi-turn losses untouched:

1. **Déjà-Vu Execution Echoes** — Fix 2 of 18 failing tests and re-run `pytest`: the agent pays for **all 16 unchanged stack traces again** on Turn 2, Turn 3, Turn 4...
2. **File Read & Diff Amplification** — Agents repeatedly re-read unchanged 400-line files or dump thousands of lines of `package-lock.json` / `go.sum` / `Cargo.lock` inside `git diff`.
3. **Thrashing Loops & State Oscillation (`A → B → A`)** — Without cross-turn workspace memory, agents silently execute no-op re-runs, oscillate between prior failed states, or stagnate across non-improving edits.
4. **The Context-vs.-Cache Paradox** — Trimming older turns destroys prefix-strict KV caches, costing *more* in API fees than raw uncompressed execution.

| Capability | Raw Shell / Read | Stateless Compressors | History-Trim Proxy | **`noecho`** |
|---|:---:|:---:|:---:|:---:|
| Strip ANSI, spinners & passing chatter | No | Yes | No | **Yes** |
| **100% KV-Cache Prefix Stability (Append-Only)** | Yes | Yes | **No (Breaks Cache)** | **Yes** |
| **Stateful semantic delta (`FIXED / NEW / CHANGED / UNCHANGED`)** | No | No | No | **Yes** |
| **100% Lossless on-demand drill-down (`noecho drill <id>`)** | N/A | No | No | **Yes** |
| **Flake-Aware Anti-Thrash (`NO-OP`, `A→B→A`, `FLAKE_SUSPECT`, `STAGNATION`)** | No | No | No | **Yes** |
| **Stateful file reads (unchanged proof + LCS diff + Go AST / outlines)** | No | No | No | **Yes** |
| **Stateful `git diff` (lockfile collapsing + seen-diff omission)** | No | No | No | **Yes** |
| **Offline JSONL transcript forensic auditor (`noecho audit`)** | No | No | No | **Yes** |
| **Zero-dependency static binary (<3.5 MB, <5ms startup)** | N/A | Varies | No | **Yes (Go stdlib)** |

---

## What It Looks Like

Run `noecho demo` for an instant 5-turn self-contained demonstration:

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

When an edit accidentally reverts to an earlier deterministic failure state:

```text
!! [OSCILLATION] OSCILLATION DETECTED (matches run #1, 2 runs ago)
   Current failure signature set reverted to run #1. Trajectory: #1(6 fail) -> #2(5 fail) -> #3(6 fail).
   Stop toggling between prior failed states; step back and inspect root cause.
```

---

## Architecture

```mermaid
flowchart LR
    Agent["AI Agent (CLI / MCP / Hook)"] --> Entry["noecho run | read | diff | ingest | mcp"]
    Entry --> FP["Workspace Fingerprint\n(git HEAD + dirty hash + causal edits)"]
    Entry --> San["Sanitizer & Volatility Norm.\n(ANSI + timestamps/hex/UUIDs)"]
    San --> Parser["6 Semantic Parsers\n(pytest, go test, jest/vitest,\ncargo, tsc/lint, generic [xN])"]
    Parser --> Delta["Semantic Delta Engine\n(FIXED / NEW / CHANGED / UNCHANGED)"]
    FP --> Guard["Flake-Aware Anti-Thrash Breaker\n(No-Op, Oscillation, FLAKE_SUSPECT, Stagnation)"]
    Store[("Local Session State\n~/.cache/noecho")] <--> Delta
    Store <--> Guard
    Delta --> Render["Strictly Append-Only Renderer\n+ Collision-Free #ID Drill Handles"]
    Guard --> Render
    Render --> Agent
```

- **Never dirties your git repo**: Session snapshots live under `~/.cache/noecho` (override via `NOECHO_STATE_DIR`).
- **100% lossless recoverability**: Full tracebacks and raw logs are indexed by monotonic session IDs (`r2-e1`, `raw:2`, `latest`) for instant `noecho drill <id>`.
- **Exact exit-code propagation**: `noecho run -- pytest` exits with the exact exit code of `pytest`.

---

## Quickstart & Agent Integration

### Install

```bash
# Build from source (Go 1.24+, zero external dependencies)
git clone https://github.com/toddsky04-alt/noecho.git
cd noecho
make build        # binary at ./bin/noecho (or `make install`)
```

Or install prebuilt binaries from [GitHub Releases](https://github.com/toddsky04-alt/noecho/releases) or via [`scripts/install.sh`](scripts/install.sh) / [`Formula/noecho.rb`](Formula/noecho.rb).

### One-Command MCP & Skill Integration

```bash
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

**Exposed MCP Tools (6):** `delta_run`, `delta_read`, `delta_diff`, `delta_drill`, `delta_status`, `delta_reset`.

### Common CLI Commands

```bash
noecho demo                                           # 5-turn self-contained demo
noecho audit --html audit.html ~/.claude/projects/    # audit past agent transcripts
noecho run --cache-noop -- pytest -q                  # semantic delta + anti-thrash wrapper
noecho diff                                           # lockfile-collapsing stateful git diff
noecho read --outline internal/delta/diff.go          # Go AST / multi-language outline
noecho drill r2-e1                                    # 100% lossless full-traceback lookup
noecho stats && noecho report --html report.html      # live efficiency ledger & dashboard
```

---

## Citation

If you use **NoEcho**, its theoretical results, or the 5-study evaluation harness in your research or engineering work, please cite:

```bibtex
@article{noecho2026,
  title   = {NoEcho: Eliminating Quadratic Echo Amplification and Thrashing Loops in Coding Agents via Append-Only Semantic Deltas},
  author  = {{toddsky04-alt (NoEcho Research)}},
  year    = {2026},
  month   = {December},
  note    = {Software and reproducible evaluation suite available at \url{https://github.com/toddsky04-alt/noecho}},
  url     = {https://github.com/toddsky04-alt/noecho}
}
```

## License

MIT — see [LICENSE](LICENSE).
