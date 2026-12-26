BINARY   := noecho
VERSION  ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "0.1.0")
COMMIT   ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "dev")
DATE     ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS  := -s -w -X main.version=$(VERSION) -X main.commit=$(COMMIT) -X main.date=$(DATE)

.PHONY: build test bench eval paper vet fmt clean install demo dist

build:
	@mkdir -p bin
	go build -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/noecho

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/noecho

test:
	go test -race -cover ./...

bench:
	go test -bench=. -benchmem ./...

eval:
	go run ./cmd/noecho-bench --out eval/results
	/usr/bin/python3 scripts/gen_figures.py eval/results/benchmark_results.json paper/figures

paper: eval
	cd paper && pdflatex -interaction=nonstopmode main.tex && bibtex main && pdflatex -interaction=nonstopmode main.tex && pdflatex -interaction=nonstopmode main.tex && cp main.pdf noecho_paper.pdf && tar -czf arxiv_bundle.tar.gz main.tex main.bbl references.bib figures/*.pdf

vet:
	go vet ./...

fmt:
	gofmt -s -w .

demo: build
	./bin/$(BINARY) demo

dist:
	@mkdir -p dist
	GOOS=linux   GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-linux-amd64 ./cmd/noecho
	GOOS=linux   GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-linux-arm64 ./cmd/noecho
	GOOS=darwin  GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-darwin-amd64 ./cmd/noecho
	GOOS=darwin  GOARCH=arm64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-darwin-arm64 ./cmd/noecho
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o dist/$(BINARY)-windows-amd64.exe ./cmd/noecho

clean:
	rm -rf bin dist coverage.out paper/*.aux paper/*.log paper/*.out paper/*.blg paper/main.pdf
