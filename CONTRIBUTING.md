# Contributing to noecho

Contributions are welcome — especially new semantic parsers, transcript formats, and benchmark corpora.

## Adding a Semantic Parser

1. Add a new file in `internal/parser/<tool>.go` implementing the `Parser` interface:
   - `Name() string`
   - `Match(command, cleaned string) int` (return 0 if unmatched, 70–95 for confident matches)
   - `Parse(command, cleaned string, exitCode int) ParseResult`
2. Register it in `AutoParse` inside `internal/parser/types.go`.
3. Add realistic multi-failure test fixtures to `internal/parser/parser_test.go`.
4. Run `make vet && make test`.

## Guidelines

- **Zero external dependencies**: Keep `go.mod` strictly on the Go standard library so cold-start stays `<5ms` and single-binary builds work offline everywhere.
- **Lossless guarantee**: Never discard raw error bodies permanently; every collapsed diagnostic must remain retrievable via `noecho drill <id>`.
