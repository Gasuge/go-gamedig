// Package gamedig is a pure-Go, zero-dependency library for querying game
// servers, voice servers, and game services across 300+ titles and 25+
// network protocols.
//
// It is inspired by node-gamedig and rust-gamedig and exposes a unified
// QueryResult schema regardless of the underlying wire protocol.
//
// Basic usage:
//
//	res, err := gamedig.Query(gamedig.QueryOptions{
//		Type: "minecraft",
//		Host: "mc.hypixel.net",
//	})
//	if err != nil {
//		log.Fatal(err)
//	}
//	fmt.Printf("%s (%d/%d players)\n", res.Name, res.NumPlayers, res.MaxPlayers)
package gamedig

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/Gasuge/go-gamedig/internal/netutil"
	"github.com/Gasuge/go-gamedig/protocol"
)

const (
	defaultMaxAttempts    = 1
	defaultSocketTimeout  = 2 * time.Second
	defaultAttemptTimeout = 10 * time.Second
)

// QueryResult is the normalized server state returned by Query and QueryContext.
type QueryResult = protocol.Result

// Player represents an individual connected player or bot in QueryResult.
type Player = protocol.Player

// QueryOptions configures a single server or service query.
type QueryOptions struct {
	// Type is the game ID (e.g. "minecraft", "tf2", "cs2") or a direct protocol
	// selector prefixed with "protocol-" (e.g. "protocol-valve"). Required.
	Type string

	// Host is the server hostname or IP address. Required for all network
	// protocols except "discord" (which uses Extra["guildId"]).
	Host string

	// Address optionally overrides DNS resolution with a literal IP address.
	Address string

	// Port specifies the game or query port. When zero, the game's default
	// port (or query port) is used.
	Port uint16

	// MaxAttempts is the total number of attempts before returning an error.
	// Defaults to 1 when <= 0.
	MaxAttempts int

	// SocketTimeout is the per-packet/per-socket I/O timeout.
	// Defaults to 2s when <= 0.
	SocketTimeout time.Duration

	// AttemptTimeout is the maximum duration allowed for a single query attempt.
	// Defaults to 10s when <= 0.
	AttemptTimeout time.Duration

	// GivenPortOnly forces querying Port directly without applying a game's
	// PortQuery or PortQueryOffset rules.
	GivenPortOnly bool

	// SkipPlayers disables player-list sub-queries where supported.
	SkipPlayers bool

	// RequestRules enables extended rules/cvar queries where optional (e.g. Valve A2S_RULES).
	RequestRules bool

	// RequestPlayersRequired fails the query if an optional player-list request times out.
	RequestPlayersRequired bool

	// RequestRulesRequired fails the query if an optional rules request times out.
	RequestRulesRequired bool

	// KeepColors preserves engine formatting codes (e.g. Quake ^1, Minecraft §a).
	KeepColors bool

	// Extra carries protocol-specific parameters such as "token" (Terraria),
	// "guildId" (Discord), "username"/"password" (Palworld), or "queryPort" (TeamSpeak 3).
	Extra map[string]string

	// Logger receives optional structured debug diagnostics.
	Logger *slog.Logger

	// Debug enables verbose debug logging to os.Stderr when Logger is nil.
	Debug bool
}

// Query queries a game server using a background context.
// See QueryContext for cancellation and deadline propagation.
func Query(opts QueryOptions) (*QueryResult, error) {
	return QueryContext(context.Background(), opts)
}

// QueryContext queries a game server while honoring ctx cancellation and deadlines.
func QueryContext(ctx context.Context, opts QueryOptions) (*QueryResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	rawType := strings.ToLower(strings.TrimSpace(opts.Type))
	if rawType == "" {
		return nil, &QueryError{
			GameType: opts.Type,
			Host:     opts.Host,
			Port:     opts.Port,
			Attempts: 0,
			Err:      fmt.Errorf("%w: Type is required", ErrInvalidOptions),
		}
	}

	protoName, gameDef, hasGameDef, err := resolveTarget(rawType)
	if err != nil {
		return nil, &QueryError{
			GameType: opts.Type,
			Host:     opts.Host,
			Port:     opts.Port,
			Attempts: 0,
			Err:      err,
		}
	}

	proto, ok := protocol.Get(protoName)
	if !ok {
		return nil, &QueryError{
			GameType: opts.Type,
			Host:     opts.Host,
			Port:     opts.Port,
			Attempts: 0,
			Err:      fmt.Errorf("%w: %q", ErrUnknownProtocol, protoName),
		}
	}

	if opts.Host == "" && opts.Address == "" && protoName != "discord" {
		return nil, &QueryError{
			GameType: opts.Type,
			Host:     opts.Host,
			Port:     opts.Port,
			Attempts: 0,
			Err:      fmt.Errorf("%w: Host or Address is required", ErrInvalidOptions),
		}
	}

	maxAttempts := opts.MaxAttempts
	if maxAttempts <= 0 {
		maxAttempts = defaultMaxAttempts
	}
	socketTimeout := opts.SocketTimeout
	if socketTimeout <= 0 {
		socketTimeout = defaultSocketTimeout
	}
	attemptTimeout := opts.AttemptTimeout
	if attemptTimeout <= 0 {
		attemptTimeout = defaultAttemptTimeout
	}

	queryPort, gamePort := resolvePorts(opts, gameDef, hasGameDef)

	resolvedAddr := strings.TrimSpace(opts.Address)
	host := strings.TrimSpace(opts.Host)
	if host == "" {
		host = resolvedAddr
	}
	if resolvedAddr == "" && protoName != "discord" {
		resolveCtx, cancel := context.WithTimeout(ctx, attemptTimeout)
		ip, rErr := netutil.ResolveHost(resolveCtx, host)
		cancel()
		if rErr != nil {
			return nil, &QueryError{
				GameType: opts.Type,
				Host:     host,
				Port:     queryPort,
				Attempts: 0,
				Err:      rErr,
			}
		}
		resolvedAddr = ip
	}

	var logger *slog.Logger
	if opts.Logger != nil {
		logger = opts.Logger
	} else if opts.Debug {
		logger = slog.Default()
	}

	req := &protocol.Request{
		Host:                   host,
		Address:                resolvedAddr,
		Port:                   queryPort,
		GamePort:               gamePort,
		SocketTimeout:          socketTimeout,
		SkipPlayers:            opts.SkipPlayers,
		RequestRules:           opts.RequestRules,
		RequestPlayersRequired: opts.RequestPlayersRequired,
		RequestRulesRequired:   opts.RequestRulesRequired,
		KeepColors:             opts.KeepColors,
		Extra:                  opts.Extra,
		Logger:                 logger,
	}

	var lastErr error
	attempts := 0
	for i := 0; i < maxAttempts; i++ {
		if err := ctx.Err(); err != nil {
			lastErr = err
			break
		}
		attempts++

		attemptCtx, cancel := context.WithTimeout(ctx, attemptTimeout)
		res, err := proto.Query(attemptCtx, req)
		cancel()
		if err == nil {
			finalizeResult(res, host, queryPort, gamePort)
			return res, nil
		}
		lastErr = err

		// Do not retry if the parent context was canceled or timed out.
		if ctx.Err() != nil {
			break
		}
	}

	if errors.Is(lastErr, context.DeadlineExceeded) || isTimeoutErr(lastErr) {
		lastErr = fmt.Errorf("%w: %v", ErrTimeout, lastErr)
	}

	return nil, &QueryError{
		GameType: opts.Type,
		Host:     host,
		Port:     queryPort,
		Attempts: attempts,
		Err:      lastErr,
	}
}

func resolveTarget(rawType string) (protoName string, def GameDef, hasGameDef bool, err error) {
	if strings.HasPrefix(rawType, "protocol-") {
		pName := strings.TrimPrefix(rawType, "protocol-")
		if pName == "" {
			return "", GameDef{}, false, fmt.Errorf("%w: empty protocol name", ErrUnknownProtocol)
		}
		if _, ok := protocol.Get(pName); !ok {
			return "", GameDef{}, false, fmt.Errorf("%w: %q", ErrUnknownProtocol, pName)
		}
		return pName, GameDef{}, false, nil
	}

	def, ok := LookupGame(rawType)
	if !ok {
		return "", GameDef{}, false, fmt.Errorf("%w: %q", ErrUnknownGame, rawType)
	}
	return def.Protocol, def, true, nil
}

func resolvePorts(opts QueryOptions, def GameDef, hasGame bool) (queryPort uint16, gamePort uint16) {
	if !hasGame {
		return opts.Port, opts.Port
	}

	if opts.GivenPortOnly && opts.Port > 0 {
		return opts.Port, opts.Port
	}

	if opts.Port > 0 {
		gamePort = opts.Port
		if def.PortQueryOffset != 0 {
			qp := int(opts.Port) + def.PortQueryOffset
			if qp > 0 && qp <= 65535 {
				return uint16(qp), gamePort
			}
		}
		if def.PortQuery > 0 && def.Port == 0 {
			return opts.Port, opts.Port
		}
		return opts.Port, gamePort
	}

	gamePort = def.Port
	if def.PortQuery > 0 {
		queryPort = def.PortQuery
	} else if def.Port > 0 {
		if def.PortQueryOffset != 0 {
			qp := int(def.Port) + def.PortQueryOffset
			if qp > 0 && qp <= 65535 {
				queryPort = uint16(qp)
			}
		} else {
			queryPort = def.Port
		}
	}
	if gamePort == 0 {
		gamePort = queryPort
	}
	return queryPort, gamePort
}

func finalizeResult(res *QueryResult, host string, queryPort, defaultGamePort uint16) {
	if res == nil {
		return
	}
	if res.Players == nil {
		res.Players = []Player{}
	}
	if res.Bots == nil {
		res.Bots = []Player{}
	}
	if res.Raw == nil {
		res.Raw = map[string]any{}
	}
	if res.GamePort == 0 {
		if defaultGamePort > 0 {
			res.GamePort = defaultGamePort
		} else {
			res.GamePort = queryPort
		}
	}
	if res.Connect == "" && host != "" {
		connectPort := res.GamePort
		if connectPort == 0 {
			connectPort = queryPort
		}
		if connectPort > 0 {
			res.Connect = net.JoinHostPort(host, strconv.Itoa(int(connectPort)))
		} else {
			res.Connect = host
		}
	}
}

func isTimeoutErr(err error) bool {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	return false
}
