# Contributing to go-gamedig

Thank you for your interest in contributing to **go-gamedig**!

## Development Requirements

- Go **1.23+**
- Standard Go tooling (`gofmt`, `go vet`, `go test`)
- No external runtime or build dependencies are allowed in `go.mod` — this repository intentionally stays **pure Go stdlib only**.

## Running Checks Locally

```bash
# Format code
make fmt

# Static analysis
make vet

# Run all unit and integration tests with the race detector
make test

# Build the CLI binary
make build
```

## Adding a New Game (Existing Protocol)

1. Open `games.go` and add a `GameDef` entry to `builtinGames` in alphabetical order:
   ```go
   {ID: "mygame", Name: "My Game", ReleaseYear: 2025, Protocol: "valve", Port: 27015},
   ```
2. Regenerate or update `GAMES.md` so the documentation table stays in sync.
3. Add or update a lookup check in `gamedig_test.go` if adding aliases or special port offsets.

## Implementing a New Protocol

1. Create `protocol/<name>.go` implementing `protocol.Protocol`:
   - `Name() string` returning the canonical lowercase protocol name.
   - `Query(ctx context.Context, req *protocol.Request) (*protocol.Result, error)` honoring `ctx` cancellation and `req.SocketTimeout`.
   - Register it in `init()` via `Register(&MyProtocol{})`.
2. Reuse `internal/binreader` for packet decoding and `internal/netutil` for UDP/TCP/DNS/RTT handling.
3. Initialize results with `protocol.NewResult()` so empty `Players`, `Bots`, and `Raw` serialize cleanly in JSON.
4. Add thorough unit tests using local mock `net.ListenPacket` / `net.Listen` / `httptest.NewServer` listeners in `protocol/`.
5. Document the protocol in `PROTOCOLS.md` and `README.md`.

## Pull Request Checklist

- All comments, GoDoc strings, error messages, and docs are in clear English.
- `gofmt -l .` produces no output.
- `go vet ./...` passes cleanly.
- `go test -race -cover ./...` passes with no data races.
