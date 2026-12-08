// Command gamedig queries game servers and voice servers from the command line
// and prints normalized JSON output to stdout.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"time"

	"github.com/Gasuge/go-gamedig"
)

// version is overridden at build time via -ldflags "-X main.version=...".
var version = "0.1.0-dev"

type extraFlags map[string]string

func (e extraFlags) String() string {
	return fmt.Sprintf("%v", map[string]string(e))
}

func (e extraFlags) Set(v string) error {
	idx := strings.IndexByte(v, '=')
	if idx <= 0 {
		return fmt.Errorf("expected key=value, got %q", v)
	}
	e[strings.TrimSpace(v[:idx])] = v[idx+1:]
	return nil
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gamedig", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		gameType       string
		host           string
		port           uint
		address        string
		maxAttempts    int
		socketTimeout  time.Duration
		attemptTimeout time.Duration
		givenPortOnly  bool
		requestRules   bool
		skipPlayers    bool
		keepColors     bool
		pretty         bool
		debug          bool
		listGames      bool
		listProtocols  bool
		showVersion    bool
		extras         = extraFlags{}
	)

	fs.StringVar(&gameType, "type", "", "Game ID (e.g. minecraft, tf2, cs2) or protocol-<name>")
	fs.StringVar(&gameType, "t", "", "Shorthand for --type")
	fs.StringVar(&host, "host", "", "Target server hostname or IP address")
	fs.UintVar(&port, "port", 0, "Target server port (defaults to the game's standard port)")
	fs.UintVar(&port, "p", 0, "Shorthand for --port")
	fs.StringVar(&address, "address", "", "Literal IP address to skip DNS resolution")
	fs.IntVar(&maxAttempts, "max-attempts", 1, "Maximum query attempts before failing")
	fs.DurationVar(&socketTimeout, "socket-timeout", 2*time.Second, "Per-packet socket I/O timeout")
	fs.DurationVar(&attemptTimeout, "attempt-timeout", 10*time.Second, "Total timeout per query attempt")
	fs.BoolVar(&givenPortOnly, "given-port-only", false, "Query the exact provided port without query-port offsets")
	fs.BoolVar(&requestRules, "request-rules", false, "Request extended server rules/cvars where supported")
	fs.BoolVar(&skipPlayers, "skip-players", false, "Skip querying the player list where supported")
	fs.BoolVar(&keepColors, "keep-colors", false, "Preserve engine color codes in server/player names")
	fs.BoolVar(&pretty, "pretty", false, "Pretty-print JSON output")
	fs.BoolVar(&debug, "debug", false, "Enable debug logging to stderr")
	fs.BoolVar(&listGames, "list-games", false, "List all built-in supported game IDs and exit")
	fs.BoolVar(&listProtocols, "list-protocols", false, "List all supported protocol names and exit")
	fs.BoolVar(&showVersion, "version", false, "Print version information and exit")
	fs.Var(extras, "extra", "Protocol-specific key=value option (repeatable, e.g. --extra guildId=123)")

	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: gamedig --type <game|protocol-name> [options] [host[:port]]\n\nOptions:\n")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return 2
	}

	if showVersion {
		fmt.Fprintf(stdout, "go-gamedig %s\n", version)
		return 0
	}

	if listProtocols {
		for _, p := range gamedig.Protocols() {
			fmt.Fprintln(stdout, p)
		}
		return 0
	}

	if listGames {
		for _, g := range gamedig.Games() {
			fmt.Fprintf(stdout, "%-24s %-16s %s\n", g.ID, g.Protocol, g.Name)
		}
		return 0
	}

	// Support positional "host" or "host:port" argument matching node-gamedig CLI.
	if pos := fs.Args(); len(pos) > 0 && host == "" {
		rawHost := pos[0]
		if h, pStr, err := net.SplitHostPort(rawHost); err == nil {
			host = h
			if port == 0 {
				if parsedPort, err := strconv.Atoi(pStr); err == nil && parsedPort > 0 && parsedPort <= 65535 {
					port = uint(parsedPort)
				}
			}
		} else {
			host = rawHost
		}
	}

	if gameType == "" {
		fmt.Fprintln(stderr, "error: --type is required (or use --list-games / --list-protocols)")
		fs.Usage()
		return 2
	}

	if port > 65535 {
		fmt.Fprintf(stderr, "error: invalid port %d\n", port)
		return 2
	}

	var logger *slog.Logger
	if debug {
		logger = slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: slog.LevelDebug}))
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	res, err := gamedig.QueryContext(ctx, gamedig.QueryOptions{
		Type:           gameType,
		Host:           host,
		Address:        address,
		Port:           uint16(port),
		MaxAttempts:    maxAttempts,
		SocketTimeout:  socketTimeout,
		AttemptTimeout: attemptTimeout,
		GivenPortOnly:  givenPortOnly,
		RequestRules:   requestRules,
		SkipPlayers:    skipPlayers,
		KeepColors:     keepColors,
		Extra:          extras,
		Logger:         logger,
	})
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	enc := json.NewEncoder(stdout)
	if pretty {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(res); err != nil {
		fmt.Fprintf(stderr, "error: encode json: %v\n", err)
		return 1
	}
	return 0
}
