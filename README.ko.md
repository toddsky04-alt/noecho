# noecho

**AI 코딩 에이전트가 이미 본 에러와 파일을 다시 에코(반복 출력)하지 마세요.**

`noecho`는 AI 코딩 에이전트(Claude Code, Cursor, Codex, Antigravity, Windsurf, OpenCode 및 모든 MCP 클라이언트)를 위한 **의존성 0개의 상태 기반 시맨틱 델타 엔진 & 안티-스래싱(Anti-Thrash) 회로 차단기**입니다.

[English README](README.md) · [영문 논문 PDF](paper/noecho_paper.pdf) · [한국어 논문 요약 & arXiv 제출 가이드](paper/PAPER.ko.md) · [재현 실험 요약](eval/results/SUMMARY.md)

---

## 왜 `noecho`인가? (AI 에이전트 루프의 4가지 숨겨진 로스)

기존 CLI 압축 도구들은 매 명령의 출력을 **단발성(stateless)**으로만 줄입니다. 하지만 실제 코딩 에이전트 세션에서 발생하는 가장 큰 토큰·시간·품질 손실은 **여러 턴에 걸쳐 누적되는 반복**에서 나옵니다.

1. **데자뷰 실행 출력 (Déjà-Vu Execution Loss)** — 실패한 테스트 18개 중 2개를 고치고 `pytest`를 다시 돌리면, **변하지 않은 나머지 16개의 스택트레이스가 컨텍스트에 통째로 또 들어옵니다.**
2. **파일 재읽기 증폭 (File Read Amplification)** — 에이전트가 바뀌지 않은 400줄짜리 파일을 턴마다 다시 읽거나, 2줄 고친 뒤 전체 파일을 다시 불러옵니다.
3. **루프 스래싱 & 상태 진동 (`A → B → A`)** — 코드를 수정했다가 에러가 나고, 다시 수정하면서 3턴 전의 실패 상태로 되돌아가거나(핑퐁), 파일을 하나도 안 바꾼 상태에서 같은 테스트를 반복 실행합니다.
4. **블라인드 로스 회계** — 정작 세션에서 몇 %의 토큰이 낭비되고 얼마나 절감됐는지 정량적으로 확인할 도구가 없습니다.

---

## 핵심 기능

- **시맨틱 델타 실행 (`noecho run`, `noecho ingest`)**
  - `pytest`, `go test`, `jest`/`vitest`, `cargo`, `tsc`/`eslint`/`ruff`/`mypy`/`gcc` 및 범용 에러 클러스터링 파서 내장
  - 2번째 실행부터는 `FIXED`(해결됨), `NEW`(새 회귀/에러), `CHANGED`(에러 내용 변화 diff)만 자세히 보여주고, **변화 없는 에러(`UNCHANGED`)는 1줄 + `#ID` 핸들로 접어 토큰을 60~95% 절감**
- **100% 무손실 드릴다운 (`noecho drill <id>`)**
  - 접힌 어떤 에러든 `noecho drill r2-e1` 또는 `noecho drill latest`로 원본 스택트레이스를 즉시 복원
- **워크스페이스 지문 기반 안티-스래싱 회로 차단기**
  - `NO-OP RE-RUN`: 파일 변경 없이 동일 명령 재실행 감지 (`--cache-noop` 옵션 시 0ms 캐시 단축)
  - `OSCILLATION DETECTED`: `A → B → A` 형태로 과거 실패 상태로 되돌아간 순간 즉시 경고 및 궤적 표시
  - `STAGNATION` / `REGRESSION SPIKE`: 연속 정체 및 급격한 회귀 감지
- **상태 기반 델타 파일 리더 (`noecho read`)**
  - 변경 없는 파일 재읽기 시 1줄 증명으로 단축, 수정된 파일은 새 줄 번호가 포함된 compact unified diff 출력
  - `--outline`: Go AST + Python/TS/JS/Rust/Markdown 구조 심볼 맵(줄 범위 포함) 추출
- **기존 세션 로그 손실 감사 (`noecho audit <transcript.jsonl>`)**
  - 도입 전에 기존 에이전트 JSONL 로그를 분석해 데자뷰 로스·중복 읽기·상태 진동 횟수와 절감 가능 토큰을 수치화
- **제로 의존성 MCP 서버 (`noecho mcp`)**
  - Go 표준 라이브러리만으로 구현된 stdio JSON-RPC 2.0 서버 (`delta_run`, `delta_read`, `delta_drill`, `delta_status`, `delta_reset`)
- **터미널 대시보드 & 단일 파일 HTML 리포트 (`noecho stats`, `noecho report --html`)**

---

## 실측 벤치마크

Go 1.24 환경에서 직접 측정한 결과 (`go test -bench=. ./internal/delta`, `TestRealisticTenTurnSavingsBenchmark`):

| 측정 항목 | 실측 결과 |
|---|---|
| 실패 테스트 100개(각 20줄 트레이스백) 시맨틱 델타 연산 | **30.3 µs/op (0.03 ms)** |
| 10턴 실전 디버깅 세션 (pytest 6회 + 파일 읽기 4회) | **15,534 → 4,965 토큰 (-68.0%)** |
| 50줄 Go 파일 1줄 수정 후 재읽기 | **827 → 144 토큰 (-82.6%)** |
| 샘플 세션 감사 (`examples/sample-session.jsonl`) | **-49.3% 절감 가능 + 상태 진동 1회 탐지** |
| 정적 단일 바이너리 크기 (외부 의존성 0개) | **3.2~3.5 MB** (Linux / macOS / Windows) |

---

## 빠른 시작

```bash
# 빌드 (Go 1.24+, 외부 패키지 다운로드 불필요)
make build

# 1) 5턴 내장 데모 바로 실행
./bin/noecho demo

# 2) 세션 로그 손실 분석 (단일 파일 또는 폴더 전체 + HTML 대시보드)
./bin/noecho audit examples/sample-session.jsonl
./bin/noecho audit --html audit-report.html examples/

# 3) 원커맨드 MCP & 스킬 설정 생성
./bin/noecho init --write

# 4) 명령 래핑 실행 & 상태 기반 git diff
./bin/noecho run -- pytest -q
./bin/noecho run --cache-noop -- go test ./...
./bin/noecho diff

# 5) 접힌 에러/diff 원본 복원
./bin/noecho drill r2-e1

# 6) 델타 파일 읽기 & 아웃라인
./bin/noecho read --outline internal/delta/diff.go
./bin/noecho read internal/delta/diff.go

# 7) 세션 효율 리포트 생성
./bin/noecho stats
./bin/noecho report --html efficiency-report.html
```

### AI 에이전트 연동
- **MCP 설정:** [`integrations/mcp-config.json`](integrations/mcp-config.json)
- **Claude Code Hook:** [`integrations/claude-code-hooks.json`](integrations/claude-code-hooks.json)
- **에이전트 스킬:** [`integrations/SKILL.md`](integrations/SKILL.md)

---

## 라이선스

MIT License ([LICENSE](LICENSE))
