FROM golang:1.24-alpine AS builder
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -ldflags "-s -w" -o /out/noecho ./cmd/noecho

FROM scratch
COPY --from=builder /out/noecho /noecho
ENTRYPOINT ["/noecho"]
