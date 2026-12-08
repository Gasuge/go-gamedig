package protocol

import (
	"context"
	"strconv"

	"github.com/Gasuge/go-gamedig/internal/binreader"
	"github.com/Gasuge/go-gamedig/internal/netutil"
)

// ASEProtocol implements the All-Seeing Eye (ASE) UDP query protocol used by
// Multi Theft Auto, Trackmania, and classic PC titles.
//
// Wire format:
//   - Request:  "s"
//   - Response: "EYE1" followed by (len-1)-prefixed fields, KV rules, and bitmask players.
type ASEProtocol struct{}

func init() {
	Register(&ASEProtocol{})
}

// Name returns "ase".
func (p *ASEProtocol) Name() string { return "ase" }

// Query sends 's' and parses the EYE1 response.
func (p *ASEProtocol) Query(ctx context.Context, req *Request) (*Result, error) {
	port := req.Port
	if port == 0 {
		port = 22126
	}
	rCopy := *req
	rCopy.Port = port

	var body []byte
	rtt, err := netutil.UDPExchange(ctx, rCopy.TargetAddr(), []byte("s"), rCopy.SocketTimeout, func(pkt []byte) (bool, error) {
		if len(pkt) >= 4 && string(pkt[:4]) == "EYE1" {
			body = pkt[4:]
			return true, nil
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}

	r := binreader.New(body)
	readStr := func() string {
		s, err := r.PascalString(1, -1)
		if err != nil {
			return ""
		}
		return binreader.DecodeLatin1([]byte(s))
	}

	res := NewResult()
	res.Ping = rtt.Milliseconds()

	res.Raw["gamename"] = readStr()
	if gp, err := strconv.Atoi(readStr()); err == nil && gp > 0 {
		res.GamePort = uint16(gp)
	}
	res.Name = readStr()
	res.Raw["gametype"] = readStr()
	res.Map = readStr()
	res.Version = readStr()
	res.Password = readStr() == "1"
	if np, err := strconv.Atoi(readStr()); err == nil {
		res.NumPlayers = np
	}
	if mp, err := strconv.Atoi(readStr()); err == nil {
		res.MaxPlayers = mp
	}

	for !r.Done() {
		k := readStr()
		if k == "" {
			break
		}
		res.Raw[k] = readStr()
	}

	if !req.SkipPlayers {
		for !r.Done() {
			flags, err := r.Uint8()
			if err != nil {
				break
			}
			pl := Player{}
			if flags&1 != 0 {
				pl.Name = readStr()
			}
			if flags&2 != 0 {
				pl.Team = readStr()
			}
			if flags&4 != 0 {
				if pl.Raw == nil {
					pl.Raw = map[string]any{}
				}
				pl.Raw["skin"] = readStr()
			}
			if flags&8 != 0 {
				if n, err := strconv.Atoi(readStr()); err == nil {
					pl.Score = IntPtr(n)
				}
			}
			if flags&16 != 0 {
				if n, err := strconv.Atoi(readStr()); err == nil {
					pl.Ping = IntPtr(n)
				}
			}
			if flags&32 != 0 {
				if f, err := strconv.ParseFloat(readStr(), 64); err == nil {
					pl.Time = Float64Ptr(f)
				}
			}
			res.Players = append(res.Players, pl)
		}
	}

	return res, nil
}
