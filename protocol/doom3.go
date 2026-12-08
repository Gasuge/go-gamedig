package protocol

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Gasuge/go-gamedig/internal/binreader"
	"github.com/Gasuge/go-gamedig/internal/netutil"
)

// Doom3Protocol implements the id Tech 4 UDP query protocol (Doom 3, Quake 4,
// Prey, and Enemy Territory: Quake Wars).
//
// Wire format:
//   - Request:  0xFFFF + "getInfo\x00PiNGPoNg\x00"
//   - Response: 0xFFFF + "infoResponse\x00" + challenge ("PiNG" or "PiNGPoNg") +
//     protoVersion (uint32) + [optional size (uint32)] + KV pairs + players + osmask
type Doom3Protocol struct{}

func init() {
	Register(&Doom3Protocol{})
}

// Name returns "doom3".
func (p *Doom3Protocol) Name() string { return "doom3" }

// Query executes the Doom 3 getInfo exchange over UDP.
func (p *Doom3Protocol) Query(ctx context.Context, req *Request) (*Result, error) {
	port := req.Port
	if port == 0 {
		port = 27666
	}
	rCopy := *req
	rCopy.Port = port

	payload := []byte("\xff\xffgetInfo\x00PiNGPoNg\x00")
	var body []byte

	rtt, err := netutil.UDPExchange(ctx, rCopy.TargetAddr(), payload, rCopy.SocketTimeout, func(pkt []byte) (bool, error) {
		r := binreader.New(pkt)
		hdr, err := r.Uint16()
		if err != nil || hdr != 0xffff {
			return false, nil
		}
		respType, err := r.NullString()
		if err != nil || respType != "infoResponse" {
			return false, nil
		}
		c1, err := r.Bytes(4)
		if err != nil || string(c1) != "PiNG" {
			return false, nil
		}
		// Some implementations echo only the first 4 bytes of the challenge.
		c2, err := r.Bytes(4)
		if err == nil && string(c2) != "PoNg" {
			_ = r.Skip(-4)
		}
		body = r.Rest()
		return true, nil
	})
	if err != nil {
		return nil, err
	}

	res := NewResult()
	res.Ping = rtt.Milliseconds()

	r := binreader.New(body)
	protoVer, err := r.Uint32()
	if err != nil {
		return nil, err
	}
	verStr := fmt.Sprintf("%d.%d", protoVer>>16, protoVer&0xffff)
	res.Raw["protocolVersion"] = verStr
	res.Version = verStr

	// Detect optional 4-byte packet size (top 2 bytes are 0x0000).
	if r.Remaining() >= 4 {
		_ = r.Skip(2)
		hi, _ := r.Uint16()
		_ = r.Skip(-4)
		if hi == 0 {
			_, _ = r.Uint32()
		}
	}

	for !r.Done() {
		k, err := r.NullString()
		if err != nil || k == "" {
			break
		}
		v, err := r.NullString()
		if err != nil {
			break
		}
		val := binreader.DecodeLatin1([]byte(v))
		if !req.KeepColors {
			val = StripQuakeColors(val)
		}
		if k == "si_map" {
			val = strings.TrimPrefix(val, "maps/")
			val = strings.TrimSuffix(val, ".entities")
		}
		res.Raw[k] = val
	}

	gameName, _ := res.Raw["gamename"].(string)
	isETQW := strings.Contains(strings.ToLower(gameName), "etqw")

	rest := r.Rest()
	players, pr, ok := attemptDoom3Players(rest, isETQW, false, false, false, !req.KeepColors)
	if !ok {
		players, pr, ok = attemptDoom3Players(rest, isETQW, true, false, false, !req.KeepColors)
	}
	if !ok {
		players, pr, ok = attemptDoom3Players(rest, isETQW, true, true, true, !req.KeepColors)
	}
	if !ok {
		return nil, errors.New("doom3: unable to parse player list")
	}

	res.NumPlayers = len(players)
	if !req.SkipPlayers {
		for _, pl := range players {
			isBot := pl.Ping != nil && *pl.Ping == 0
			if tf, ok := pl.Raw["typeflag"].(uint8); ok && tf != 0 {
				isBot = true
			}
			if isBot {
				res.Bots = append(res.Bots, pl)
			} else {
				res.Players = append(res.Players, pl)
			}
		}
	}

	if pr != nil && pr.Remaining() >= 4 {
		if osMask, err := pr.Uint32(); err == nil {
			res.Raw["osmask"] = osMask
		}
	}

	if v, ok := res.Raw["si_name"].(string); ok {
		res.Name = v
	}
	if v, ok := res.Raw["si_map"].(string); ok {
		res.Map = v
	}
	if v, ok := res.Raw["si_maxplayers"].(string); ok {
		if n, err := strconv.Atoi(v); err == nil {
			res.MaxPlayers = n
		}
	}
	if v, ok := res.Raw["si_maxPlayers"].(string); ok {
		if n, err := strconv.Atoi(v); err == nil {
			res.MaxPlayers = n
		}
	}
	if v, ok := res.Raw["si_usepass"].(string); ok && v == "1" {
		res.Password = true
	}
	if v, ok := res.Raw["si_needPass"].(string); ok && v == "1" {
		res.Password = true
	}
	if port == 27733 {
		res.GamePort = 3074
	}

	return res, nil
}

func attemptDoom3Players(rest []byte, isETQW, hasClanTag, hasClanTagPos, hasTypeFlag, stripColors bool) ([]Player, *binreader.Reader, bool) {
	r := binreader.New(rest)
	lastID := -1
	var players []Player

	for {
		if r.Done() {
			return nil, nil, false
		}
		idByte, err := r.Uint8()
		if err != nil {
			return nil, nil, false
		}
		id := int(idByte)
		if id <= lastID || id > 0x20 {
			return nil, nil, false
		}
		lastID = id
		if id == 0x20 {
			break
		}

		ping, err := r.Uint16()
		if err != nil {
			return nil, nil, false
		}
		pl := Player{
			Ping: IntPtr(int(ping)),
			Raw:  map[string]any{"id": id},
		}
		if !isETQW {
			rate, err := r.Uint32()
			if err != nil {
				return nil, nil, false
			}
			pl.Raw["rate"] = rate
		}
		name, err := r.NullString()
		if err != nil {
			return nil, nil, false
		}
		name = binreader.DecodeLatin1([]byte(name))
		if stripColors {
			name = StripQuakeColors(name)
		}
		pl.Name = name

		if hasClanTag {
			if hasClanTagPos {
				if _, err := r.Uint8(); err != nil {
					return nil, nil, false
				}
			}
			clan, err := r.NullString()
			if err != nil {
				return nil, nil, false
			}
			clan = binreader.DecodeLatin1([]byte(clan))
			if stripColors {
				clan = StripQuakeColors(clan)
			}
			pl.Raw["clantag"] = clan
		}
		if hasTypeFlag {
			tf, err := r.Uint8()
			if err != nil {
				return nil, nil, false
			}
			pl.Raw["typeflag"] = tf
		}
		players = append(players, pl)
	}
	return players, r, true
}
