package protocol

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
)

// PalworldProtocol implements the Palworld REST API query protocol (/v1/api/*)
// using HTTP Basic authentication.
//
// Pass credentials via Extra["username"] and Extra["password"].
type PalworldProtocol struct{}

func init() {
	Register(&PalworldProtocol{})
}

// Name returns "palworld".
func (p *PalworldProtocol) Name() string { return "palworld" }

// Query fetches /v1/api/info, /v1/api/players, /v1/api/settings, and /v1/api/metrics.
func (p *PalworldProtocol) Query(ctx context.Context, req *Request) (*Result, error) {
	port := req.Port
	if port == 0 {
		port = 8212
	}
	rCopy := *req
	rCopy.Port = port

	baseURL := strings.TrimRight(req.Extra["httpBase"], "/")
	if baseURL == "" {
		baseURL = fmt.Sprintf("http://%s", rCopy.TargetAddr())
	}

	creds := req.Extra["username"] + ":" + req.Extra["password"]
	headers := map[string]string{
		"Authorization": "Basic " + base64.StdEncoding.EncodeToString([]byte(creds)),
	}

	res := NewResult()

	var serverInfo map[string]any
	rtt, err := HTTPGetJSON(ctx, baseURL+"/v1/api/info", headers, rCopy.SocketTimeout, &serverInfo)
	if err != nil {
		return nil, err
	}
	res.Ping = rtt
	res.Raw["serverInfo"] = serverInfo
	res.Version, _ = serverInfo["version"].(string)
	res.Name, _ = serverInfo["servername"].(string)

	var playersResp struct {
		Players []map[string]any `json:"players"`
	}
	if _, err := HTTPGetJSON(ctx, baseURL+"/v1/api/players", headers, rCopy.SocketTimeout, &playersResp); err == nil {
		res.Raw["players"] = playersResp.Players
		res.NumPlayers = len(playersResp.Players)
		for _, pm := range playersResp.Players {
			name, _ := pm["name"].(string)
			pl := Player{Name: name, Raw: pm}
			if pingF, ok := pm["ping"].(float64); ok {
				pl.Ping = IntPtr(int(pingF))
			}
			res.Players = append(res.Players, pl)
		}
	}

	var settings map[string]any
	if _, err := HTTPGetJSON(ctx, baseURL+"/v1/api/settings", headers, rCopy.SocketTimeout, &settings); err == nil {
		res.Raw["settings"] = settings
	}

	var metrics map[string]any
	if _, err := HTTPGetJSON(ctx, baseURL+"/v1/api/metrics", headers, rCopy.SocketTimeout, &metrics); err == nil {
		res.Raw["metrics"] = metrics
		if cp, ok := metrics["currentplayernum"].(float64); ok {
			res.NumPlayers = int(cp)
		}
		if mp, ok := metrics["maxplayernum"].(float64); ok {
			res.MaxPlayers = int(mp)
		}
	}

	return res, nil
}
