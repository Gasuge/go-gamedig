<h1 align="center">go-gamedig</h1>

<p align="center">
  <strong>A pure-Go, zero-dependency library and CLI for querying game servers, voice servers, and game services.</strong>
</p>

<p align="center">
  <a href="https://github.com/Gasuge/go-gamedig/actions/workflows/ci.yml">
    <img src="https://github.com/Gasuge/go-gamedig/actions/workflows/ci.yml/badge.svg" alt="CI">
  </a>
  <a href="https://pkg.go.dev/github.com/Gasuge/go-gamedig">
    <img src="https://pkg.go.dev/badge/github.com/Gasuge/go-gamedig.svg" alt="Go Reference">
  </a>
  <a href="https://goreportcard.com/report/github.com/Gasuge/go-gamedig">
    <img src="https://goreportcard.com/badge/github.com/Gasuge/go-gamedig" alt="Go Report Card">
  </a>
  <a href="LICENSE">
    <img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License">
  </a>
</p>

<p align="center">
  Inspired by <a href="https://github.com/gamedig/node-gamedig">node-gamedig</a> and <a href="https://github.com/gamedig/rust-gamedig">rust-gamedig</a> — rebuilt from the ground up in idiomatic Go.
</p>

> [!NOTE]
> **go-gamedig** is an independent, community-maintained Go port inspired by [node-gamedig](https://github.com/gamedig/node-gamedig) and [rust-gamedig](https://github.com/gamedig/rust-gamedig). It is not officially affiliated with the GameDig organization.

---

## Features

- **Zero external dependencies** — built exclusively on the Go 1.23+ standard library (`net`, `encoding/binary`, `compress/bzip2`, `net/http`, `context`, `log/slog`).
- **300+ supported games & services** — Counter-Strike 2, Team Fortress 2, Minecraft (Java, Bedrock, SRV, GameSpy3), Rust, FiveM, Ark: Survival Evolved, Palworld, Terraria, TeamSpeak 3, Mumble, Discord Widgets, Battlefield, Quake, Unreal 2, SA-MP, and [many more](GAMES.md).
- **25+ wire protocols** — Valve A2S (with challenge retries, split-packet assembly, bzip2 decompression, and GoldSrc support), Minecraft SLP & RakNet, GameSpy 1/2/3, Quake 1/2/3, Unreal 2, ASE, FiveM, SA-MP/VC-MP/open.mp, Frostbite, Doom 3, TeamSpeak 3 ServerQuery, Mumble Ping, and HTTP REST protocols.
- **Unified JSON-friendly schema** — every protocol normalizes into a consistent `QueryResult` struct (`name`, `map`, `password`, `maxplayers`, `numplayers`, `players`, `bots`, `connect`, `ping`, `version`, `gamePort`, `raw`).
- **Context-first & concurrency-safe** — native `context.Context` cancellation, per-socket and per-attempt deadlines, automatic retries, and thread-safe game/protocol registries.
- **Extensible** — register custom `protocol.Protocol` implementations and `GameDef` entries at runtime.
- **Cross-platform CLI** — single static binary with JSON output, `--pretty`, `--extra`, `--list-games`, and `--list-protocols`.

---

## Installation

### Library

```bash
go get github.com/Gasuge/go-gamedig
```

### CLI

```bash
go install github.com/Gasuge/go-gamedig/cmd/gamedig@latest
```

Or build locally with Make:

```bash
make build
./bin/gamedig --version
```

---

## Go Library Usage

### Basic Query

```go
package main

import (
	"fmt"
	"log"
	"time"

	"github.com/Gasuge/go-gamedig"
)

func main() {
	res, err := gamedig.Query(gamedig.QueryOptions{
		Type:          "minecraft",
		Host:          "mc.hypixel.net",
		SocketTimeout: 3 * time.Second,
		MaxAttempts:   2,
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("%s (%d/%d players, %dms)\n", res.Name, res.NumPlayers, res.MaxPlayers, res.Ping)
}
```

### Context, Rules, and Direct Protocol Queries

```go
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

// Query a Valve/Source server directly by protocol and fetch A2S_RULES:
res, err := gamedig.QueryContext(ctx, gamedig.QueryOptions{
	Type:         "protocol-valve",
	Host:         "192.0.2.10",
	Port:         27015,
	RequestRules: true,
})
```

### Concurrent Queries

See [`examples/concurrent/main.go`](examples/concurrent/main.go) for fanning out across multiple servers with a shared `context.Context`.

### Custom Protocol Registration

Implement `protocol.Protocol` and register it with `gamedig.RegisterProtocol` and `gamedig.RegisterGame`. See [`examples/custom_protocol/main.go`](examples/custom_protocol/main.go) for a complete runnable example.

---

## CLI Usage

```bash
# Query a Minecraft server (uses default port 25565 + SRV lookup)
gamedig --type minecraft mc.hypixel.net

# Query a Team Fortress 2 server with pretty JSON and server rules
gamedig --type tf2 --pretty --request-rules 127.0.0.1:27015

# Force a specific wire protocol
gamedig --type protocol-valve --host 127.0.0.1 --port 27015

# Query a Discord Guild Widget
gamedig --type discord --extra guildId=123456789012345678 --pretty

# Query a TeamSpeak 3 server with a custom ServerQuery port
gamedig --type teamspeak3 --extra queryPort=10011 127.0.0.1:9987

# List all supported games or protocols
gamedig --list-games
gamedig --list-protocols
```

---

## Query Options (`QueryOptions`)

| Field | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `Type` | `string` | *(required)* | Game ID (e.g. `"tf2"`, `"minecraft"`) or `"protocol-<name>"`. |
| `Host` | `string` | *(required\*)* | Target hostname or IP address (\*not required for `"discord"`). |
| `Address` | `string` | `""` | Literal IP override to skip DNS resolution. |
| `Port` | `uint16` | game default | Target game or query port. |
| `MaxAttempts` | `int` | `1` | Maximum number of attempts before failing. |
| `SocketTimeout` | `time.Duration` | `2s` | Per-packet/per-socket I/O timeout. |
| `AttemptTimeout` | `time.Duration` | `10s` | Maximum total duration for a single query attempt. |
| `GivenPortOnly` | `bool` | `false` | Query `Port` directly without applying `PortQueryOffset`. |
| `SkipPlayers` | `bool` | `false` | Skip player-list queries where supported. |
| `RequestRules` | `bool` | `false` | Fetch extended server rules/cvars where optional (e.g. Valve). |
| `RequestPlayersRequired` | `bool` | `false` | Fail if an optional player-list query times out. |
| `RequestRulesRequired` | `bool` | `false` | Fail if an optional rules query times out. |
| `KeepColors` | `bool` | `false` | Preserve engine formatting codes (`^1`, `§a`, etc.). |
| `Extra` | `map[string]string` | `nil` | Protocol-specific options (`guildId`, `token`, `username`, `password`, `queryPort`). |
| `Logger` | `*slog.Logger` | `nil` | Optional structured logger for debug diagnostics. |
| `Debug` | `bool` | `false` | Enables debug logging via `slog.Default()` when `Logger` is nil. |

---

## Response Schema (`QueryResult`)

```json
{
  "name": "Team Fortress 2 Server",
  "map": "ctf_2fort",
  "password": false,
  "maxplayers": 24,
  "numplayers": 2,
  "players": [
    {
      "name": "Scout",
      "score": 14,
      "time": 420.5
    }
  ],
  "bots": [],
  "connect": "127.0.0.1:27015",
  "ping": 12,
  "version": "8945102",
  "gamePort": 27015,
  "raw": {
    "appId": 440,
    "folder": "tf",
    "secure": true
  }
}
```

---

## Architecture

```text
go-gamedig/
├── gamedig.go               # Public Query / QueryContext API, port resolution, retries
├── games.go                 # 308 built-in GameDef entries, aliases, thread-safe registry
├── errors.go                # Sentinel errors and structured QueryError
├── cmd/gamedig/             # Cross-platform CLI binary
├── protocol/                # All 25+ query protocol implementations + unified Result schema
├── internal/
│   ├── binreader/           # Bounds-checked binary cursor, VarInt, Latin-1 & UTF-16LE helpers
│   └── netutil/             # Context-aware UDP session, TCP dial, DNS/SRV, RTT measurement
└── examples/                # Runnable library examples (basic, concurrent, custom_protocol)
```

---

## Documentation

- [GAMES.md](GAMES.md) — Complete table of all 308 supported games, ports, and aliases.
- [PROTOCOLS.md](PROTOCOLS.md) — Supported wire protocols, transports, and extra options.
- [CONTRIBUTING.md](CONTRIBUTING.md) — Guide for adding games, protocols, and tests.

---

## Testing & Verification

```bash
go fmt ./...
go vet ./...
go test -race -cover ./...
```

---

## Credits

- [gamedig/node-gamedig](https://github.com/gamedig/node-gamedig) — original Node.js implementation, game database, and protocol quirks documentation.
- [gamedig/rust-gamedig](https://github.com/gamedig/rust-gamedig) — Rust port architecture and response normalization inspiration.

## License

Licensed under the [MIT License](LICENSE).
