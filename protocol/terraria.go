package protocol

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// TerrariaProtocol implements the TShock REST API status query for Terraria
// servers (/v2/server/status).
//
// Pass an optional REST API token via Extra["token"].
type TerrariaProtocol struct{}

func init() {
	Register(&TerrariaProtocol{})
}

// Name returns "terraria".
func (p *TerrariaProtocol) Name() string { return "terraria" }

// Query performs an HTTP GET request to /v2/server/status.
func (p *TerrariaProtocol) Query(ctx context.Context, req *Request) (*Result, error) {
	port := req.Port
	if port == 0 {
		port = 7878
	}
	rCopy := *req
	rCopy.Port = port

	baseURL := strings.TrimRight(req.Extra["httpBase"], "/")
	if baseURL == "" {
		baseURL = fmt.Sprintf("http://%s", rCopy.TargetAddr())
	}

	params := url.Values{}
	params.Set("players", "true")
	if tok := req.Extra["token"]; tok != "" {
		params.Set("token", tok)
	}

	var payload struct {
		Status      string `json:"status"`
		Name        string `json:"name"`
		Port        uint16 `json:"port"`
		PlayerCount int    `json:"playercount"`
		MaxPlayers  int    `json:"maxplayers"`
		World       string `json:"world"`
		ServerVer   string `json:"serverversion"`
		Password    bool   `json:"serverpassword"`
		Players     []struct {
			Nickname string `json:"nickname"`
			Team     int    `json:"team"`
		} `json:"players"`
	}

	var rawMap map[string]any
	endpoint := baseURL + "/v2/server/status?" + params.Encode()

	rtt, err := HTTPGetJSON(ctx, endpoint, nil, rCopy.SocketTimeout, &rawMap)
	if err != nil {
		return nil, err
	}

	// Re-decode cleanly from rawMap fields or perform typed parse via JSON round-trip.
	statusStr, _ := rawMap["status"].(string)
	if statusStr != "200" {
		return nil, fmt.Errorf("terraria: invalid status %q", statusStr)
	}

	res := NewResult()
	res.Ping = rtt
	res.Raw = rawMap
	res.Name, _ = rawMap["name"].(string)
	res.Map, _ = rawMap["world"].(string)
	res.Version, _ = rawMap["serverversion"].(string)
	res.Password, _ = rawMap["serverpassword"].(bool)
	if gp, ok := rawMap["port"].(float64); ok && gp > 0 {
		res.GamePort = uint16(gp)
	}
	if np, ok := rawMap["playercount"].(float64); ok {
		res.NumPlayers = int(np)
	}
	if mp, ok := rawMap["maxplayers"].(float64); ok {
		res.MaxPlayers = int(mp)
	}
	if plist, ok := rawMap["players"].([]any); ok {
		for _, item := range plist {
			pm, ok := item.(map[string]any)
			if !ok {
				continue
			}
			nick, _ := pm["nickname"].(string)
			pl := Player{Name: nick, Raw: pm}
			if team, ok := pm["team"]; ok {
				pl.Team = fmt.Sprint(team)
			}
			res.Players = append(res.Players, pl)
		}
	}
	_ = payload
	return res, nil
}
