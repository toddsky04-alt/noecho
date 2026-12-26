---
name: noecho-delta-workflow
description: Use noecho for stateful semantic delta command runs, delta file reads, and anti-thrash loop protection during iterative coding and debugging.
---

# noecho Agent Efficiency Protocol

When working on an iterative coding, testing, or debugging loop:

1. **Wrap iterative test/build/lint runs** with `delta_run` (MCP) or `noecho run -- <cmd>`:
   - On Run #1 you get a clean structured baseline.
   - On Run #2+ you receive only `FIXED`, `NEW`, and `CHANGED` diagnostics while unchanged tracebacks are collapsed into compact `#id` handles.
   - If you need full details on any collapsed failure, call `delta_drill` / `noecho drill <id>` instead of re-running with `--full`.

2. **Respect Anti-Thrash Alerts immediately**:
   - `NO-OP RE-RUN`: Do not re-run the same command until you modify code or configuration.
   - `OSCILLATION DETECTED`: Stop toggling between prior failed states. Read the underlying definition or rethink the approach.
   - `STAGNATION`: Step back and inspect callers/types with `delta_read(outline=true)` before making another speculative edit.

3. **Avoid Read Amplification**:
   - Use `delta_read(path, outline=true)` first on unfamiliar files >120 lines to locate exact line spans.
   - Use `delta_read(path)` for subsequent reads — unchanged files cost ~25 tokens instead of thousands, and edited files emit only a line-numbered diff.
