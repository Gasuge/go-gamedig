package protocol

import (
	"context"
	"fmt"
	"strings"
)

// FiveMProtocol implements the CitizenFX / FiveM (and RedM) query protocol,
// combining the UDP Quake-derived "getinfo xxx" exchange with HTTP /info.json
// and /players.json endpoints.
type FiveMProtocol struct{}

func init() {
	Register(&FiveMProtocol{})
}

// Name returns "fivem".
func (p *FiveMProtocol) Name() string { return "fivem" }

// Query performs the UDP getinfo exchange and enriches the result with HTTP
// info.json and players.json endpoints when reachable.
func (p *FiveMProtocol) Query(ctx context.Context, req *Request) (*Result, error) {
	port := req.Port
	if port == 0 {
		port = 30120
	}
	rCopy := *req
	rCopy.Port = port

	q := &QuakeProtocol{
		name:           "fivem",
		sendHeader:     "getinfo xxx",
		responseHeader: "infoResponse",
		stripColors:    true,
		defaultPort:    30120,
	}
	res, err := q.Query(ctx, &rCopy)
	if err != nil {
		return nil, err
	}

	baseURL := strings.TrimRight(req.Extra["httpBase"], "/")
	if baseURL == "" {
		baseURL = fmt.Sprintf("http://%s", rCopy.TargetAddr())
	}

	var info map[string]any
	if _, err := HTTPGetJSON(ctx, baseURL+"/info.json", nil, rCopy.SocketTimeout, &info); err == nil {
		res.Raw["info"] = info
		if ver, ok := info["version"].(string); ok && ver != "" {
			res.Version = ver
		}
	}

	if !req.SkipPlayers {
		var players []map[string]any
		if _, err := HTTPGetJSON(ctx, baseURL+"/players.json", nil, rCopy.SocketTimeout, &players); err == nil {
			res.Raw["players"] = players
			res.Players = make([]Player, 0, len(players))
			for _, pm := range players {
				name, _ := pm["name"].(string)
				if !req.KeepColors {
					name = StripQuakeColors(name)
				}
				pl := Player{
					Name: name,
					Raw:  pm,
				}
				if pingF, ok := pm["ping"].(float64); ok {
					pl.Ping = IntPtr(int(pingF))
				}
				res.Players = append(res.Players, pl)
			}
		}
	}

	return res, nil
}
