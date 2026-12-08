package protocol

import (
	"context"
	"errors"
	"strings"
)

// DiscordProtocol queries public Discord guild server widgets via the Discord
// Guild Widget JSON API.
//
// Requires Extra["guildId"] (as a decimal string, e.g. "123456789012345678").
type DiscordProtocol struct{}

func init() {
	Register(&DiscordProtocol{})
}

// Name returns "discord".
func (p *DiscordProtocol) Name() string { return "discord" }

// Query fetches https://discord.com/api/guilds/<guildId>/widget.json.
func (p *DiscordProtocol) Query(ctx context.Context, req *Request) (*Result, error) {
	guildID := strings.TrimSpace(req.Extra["guildId"])
	if guildID == "" {
		return nil, errors.New("discord: Extra[\"guildId\"] is required")
	}

	apiBase := strings.TrimRight(req.Extra["apiBase"], "/")
	if apiBase == "" {
		apiBase = "https://discord.com/api"
	}

	var widget map[string]any
	url := apiBase + "/guilds/" + guildID + "/widget.json"
	rtt, err := HTTPGetJSON(ctx, url, nil, req.SocketTimeout, &widget)
	if err != nil {
		return nil, err
	}

	res := NewResult()
	res.Ping = rtt
	res.Name, _ = widget["name"].(string)
	res.MaxPlayers = 500000

	if invite, ok := widget["instant_invite"].(string); ok && invite != "" {
		res.Connect = invite
	} else {
		res.Connect = "https://discord.com/channels/" + guildID
	}

	if members, ok := widget["members"].([]any); ok {
		for _, m := range members {
			mm, ok := m.(map[string]any)
			if !ok {
				continue
			}
			username, _ := mm["username"].(string)
			extra := make(map[string]any, len(mm))
			for k, v := range mm {
				if k != "username" {
					extra[k] = v
				}
			}
			res.Players = append(res.Players, Player{
				Name: username,
				Raw:  extra,
			})
		}
		res.NumPlayers = len(res.Players)
	}
	delete(widget, "members")
	res.Raw = widget
	return res, nil
}
