// Package protocol defines the wire-protocol interface, unified query result
// schemas, shared parsing utilities, and the built-in protocol registry for
// go-gamedig.
package protocol

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Gasuge/go-gamedig/internal/netutil"
)

var (
	quakeColorRE     = regexp.MustCompile(`\^(X.{6}|.)`)
	minecraftColorRE = regexp.MustCompile(`§.`)
	unrealColorRE    = regexp.MustCompile(`\x1b...|[\x00-\x1a]`)
)

// Protocol represents a game server or service query protocol implementation.
type Protocol interface {
	// Name returns the canonical lowercase identifier of the protocol (e.g. "valve").
	Name() string
	// Query executes the protocol against the target described in req.
	Query(ctx context.Context, req *Request) (*Result, error)
}

// Request carries all parameters required by a Protocol implementation to query
// a single target server.
type Request struct {
	// Host is the original hostname or IP string supplied by the caller.
	Host string
	// Address is the resolved IP address to connect to.
	Address string
	// Port is the target query port.
	Port uint16
	// GamePort is the game connection port when known ahead of time.
	GamePort uint16
	// SocketTimeout is the maximum duration to wait for a single socket operation.
	SocketTimeout time.Duration
	// SkipPlayers disables sending player-list queries when supported by the protocol.
	SkipPlayers bool
	// RequestRules enables fetching extended server rules/cvars where optional.
	RequestRules bool
	// RequestPlayersRequired treats a timeout during player-list fetching as fatal.
	RequestPlayersRequired bool
	// RequestRulesRequired treats a timeout during rules fetching as fatal.
	RequestRulesRequired bool
	// KeepColors preserves engine color codes in server names, maps, and player names.
	KeepColors bool
	// Extra contains protocol-specific options (e.g. "token", "guildId", "username").
	Extra map[string]string
	// Logger receives optional structured debug logs. May be nil.
	Logger *slog.Logger
}

// TargetAddr returns the "Address:Port" string (using Host if Address is empty).
func (r *Request) TargetAddr() string {
	host := r.Address
	if host == "" {
		host = r.Host
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return fmt.Sprintf("%s:%d", host, r.Port)
}

// Debug logs a message if Logger is configured.
func (r *Request) Debug(msg string, args ...any) {
	if r.Logger != nil {
		r.Logger.Debug(msg, args...)
	}
}

// Result holds the normalized response produced by any Protocol implementation.
type Result struct {
	// Name is the server title or MOTD.
	Name string `json:"name"`
	// Map is the currently loaded map or world name.
	Map string `json:"map"`
	// Password reports whether joining requires a password.
	Password bool `json:"password"`
	// MaxPlayers is the maximum number of player slots.
	MaxPlayers int `json:"maxplayers"`
	// NumPlayers is the reported active player count.
	NumPlayers int `json:"numplayers"`
	// Players lists connected human players.
	Players []Player `json:"players"`
	// Bots lists connected bots or AI players when distinguished by the protocol.
	Bots []Player `json:"bots"`
	// Connect is the connection string (typically host:port or an invite URL).
	Connect string `json:"connect"`
	// Ping is the measured round-trip latency in milliseconds.
	Ping int64 `json:"ping"`
	// Version is the server software or game version string when reported.
	Version string `json:"version,omitempty"`
	// GamePort is the game connection port if different from the query port.
	GamePort uint16 `json:"gamePort,omitempty"`
	// Raw contains unnormalized protocol-specific fields.
	Raw map[string]any `json:"raw"`
}

// Player represents an individual connected player or bot entry.
type Player struct {
	// Name is the player's display name.
	Name string `json:"name"`
	// Score is the player's score or frags, if reported.
	Score *int `json:"score,omitempty"`
	// Time is the player's session duration in seconds, if reported.
	Time *float64 `json:"time,omitempty"`
	// Ping is the player's latency in milliseconds, if reported.
	Ping *int `json:"ping,omitempty"`
	// Team is the player's team name or identifier, if reported.
	Team string `json:"team,omitempty"`
	// Raw holds any extra protocol-specific per-player fields.
	Raw map[string]any `json:"raw,omitempty"`
}

// NewResult allocates a Result with initialized non-nil slices and maps so JSON
// marshaling produces [] and {} instead of null.
func NewResult() *Result {
	return &Result{
		Players: []Player{},
		Bots:    []Player{},
		Raw:     map[string]any{},
	}
}

// IntPtr returns a pointer to a copy of v.
func IntPtr(v int) *int {
	return &v
}

// Float64Ptr returns a pointer to a copy of v.
func Float64Ptr(v float64) *float64 {
	return &v
}

// ParseBool interprets common string, boolean, and numeric truthy representations
// matching node-gamedig's trueTest behavior.
func ParseBool(v any) bool {
	switch val := v.(type) {
	case bool:
		return val
	case int:
		return val != 0
	case int64:
		return val != 0
	case uint16:
		return val != 0
	case float64:
		return val != 0
	case string:
		s := strings.TrimSpace(strings.ToLower(val))
		switch s {
		case "1", "true", "yes", "on", "y":
			return true
		}
		if n, err := strconv.ParseFloat(s, 64); err == nil {
			return n != 0
		}
		return false
	default:
		return false
	}
}

// StripQuakeColors removes Quake 3 / Doom 3 style color codes (^1, ^XRRGGBB).
func StripQuakeColors(s string) string {
	return quakeColorRE.ReplaceAllString(s, "")
}

// StripMinecraftColors removes Minecraft section-sign formatting codes (§a, §l, etc.).
func StripMinecraftColors(s string) string {
	return minecraftColorRE.ReplaceAllString(s, "")
}

// StripUnrealColors removes Unreal Engine 2 escape color codes (\x1bRGB and control bytes).
func StripUnrealColors(s string) string {
	return unrealColorRE.ReplaceAllString(s, "")
}

// HTTPGetJSON performs a context-aware HTTP GET request with optional headers,
// measures the request RTT, and decodes the JSON response into dst.
func HTTPGetJSON(ctx context.Context, url string, headers map[string]string, timeout time.Duration, dst any) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, fmt.Errorf("build http request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	client := netutil.HTTPClient(timeout)
	start := time.Now()
	resp, err := client.Do(req)
	rtt := time.Since(start).Milliseconds()
	if err != nil {
		return rtt, fmt.Errorf("http get %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return rtt, fmt.Errorf("http %s returned status %d: %s", url, resp.StatusCode, strings.TrimSpace(string(body)))
	}

	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		return rtt, fmt.Errorf("decode json from %s: %w", url, err)
	}
	return rtt, nil
}

var (
	registryMu sync.RWMutex
	registry   = map[string]Protocol{}
)

// Register registers a Protocol implementation under its canonical Name().
// Existing registrations with the same name are replaced.
func Register(p Protocol) {
	if p == nil {
		return
	}
	RegisterAs(p.Name(), p)
}

// RegisterAs registers a Protocol implementation under an explicit name.
func RegisterAs(name string, p Protocol) {
	if p == nil || name == "" {
		return
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	registry[strings.ToLower(name)] = p
}

// Get returns the registered Protocol for name (case-insensitive).
func Get(name string) (Protocol, bool) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	p, ok := registry[strings.ToLower(name)]
	return p, ok
}

// Names returns a sorted slice of all registered protocol names.
func Names() []string {
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]string, 0, len(registry))
	for k := range registry {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
