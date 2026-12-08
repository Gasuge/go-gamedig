package protocol

import (
	"bytes"
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/Gasuge/go-gamedig/internal/binreader"
	"github.com/Gasuge/go-gamedig/internal/netutil"
)

// QuakeProtocol implements the Quake-family out-of-band UDP status query
// protocol (Quake 1, Quake 2, Quake 3, Warsow, and Xonotic).
//
// Wire format:
//   - Request:  0xFFFFFFFF + <sendHeader> + 0x00
//   - Response: 0xFFFFFFFF + <responseHeader> [+ '\n'] + \key\value... + '\n' + player lines
type QuakeProtocol struct {
	name           string
	sendHeader     string
	responseHeader string
	isQuake1       bool
	stripColors    bool
	defaultPort    uint16
}

func init() {
	Register(&QuakeProtocol{name: "quake1", sendHeader: "status", responseHeader: "n", isQuake1: true, defaultPort: 27500})
	Register(&QuakeProtocol{name: "quake2", sendHeader: "status", responseHeader: "print", defaultPort: 27910})
	Register(&QuakeProtocol{name: "quake3", sendHeader: "getstatus", responseHeader: "statusResponse", stripColors: true, defaultPort: 27960})
	Register(&QuakeProtocol{name: "warsow", sendHeader: "getstatus", responseHeader: "statusResponse", stripColors: true, defaultPort: 44400})
	Register(&QuakeProtocol{name: "xonotic", sendHeader: "getstatus", responseHeader: "statusResponse", stripColors: true, defaultPort: 26000})
}

// Name returns the protocol identifier.
func (p *QuakeProtocol) Name() string {
	return p.name
}

// Query executes the Quake status query and normalizes server info and players.
func (p *QuakeProtocol) Query(ctx context.Context, req *Request) (*Result, error) {
	port := req.Port
	if port == 0 {
		port = p.defaultPort
	}
	rCopy := *req
	rCopy.Port = port

	payload := append([]byte{0xff, 0xff, 0xff, 0xff}, []byte(p.sendHeader)...)
	payload = append(payload, 0x00)

	var body []byte
	rtt, err := netutil.UDPExchange(ctx, rCopy.TargetAddr(), payload, rCopy.SocketTimeout, func(pkt []byte) (bool, error) {
		if len(pkt) < 4 || !bytes.Equal(pkt[:4], []byte{0xff, 0xff, 0xff, 0xff}) {
			return false, nil
		}
		r := binreader.New(pkt[4:])
		var respType string
		var err error
		if p.isQuake1 {
			b, err := r.Bytes(len(p.responseHeader))
			if err != nil {
				return false, nil
			}
			respType = string(b)
		} else {
			respType, err = r.Line()
			if err != nil {
				return false, nil
			}
		}
		if respType != p.responseHeader {
			return false, nil
		}
		body = r.Rest()
		return true, nil
	})
	if err != nil {
		return nil, err
	}

	res := NewResult()
	res.Ping = rtt.Milliseconds()

	if err := p.parseBody(body, req, res); err != nil {
		return nil, err
	}
	return res, nil
}

func (p *QuakeProtocol) parseBody(body []byte, req *Request, res *Result) error {
	r := binreader.New(body)
	infoLine, err := r.Line()
	if err != nil {
		return fmt.Errorf("%s: missing info line: %w", p.name, err)
	}

	infoLine = binreader.DecodeLatin1([]byte(infoLine))
	parts := strings.Split(infoLine, `\`)
	if len(parts) > 0 && parts[0] == "" {
		parts = parts[1:]
	}
	for i := 0; i+1 < len(parts); i += 2 {
		val := parts[i+1]
		if p.stripColors && !req.KeepColors {
			val = StripQuakeColors(val)
		}
		res.Raw[parts[i]] = val
	}

	if !req.SkipPlayers {
		for !r.Done() {
			line, err := r.Line()
			if err != nil {
				break
			}
			line = strings.TrimRight(line, "\x00")
			if line == "" {
				break
			}
			line = binreader.DecodeLatin1([]byte(line))
			args := splitQuakeArgs(line)
			if len(args) < 2 {
				continue
			}

			var pl Player
			var pingVal int
			if p.isQuake1 {
				if id, err := strconv.Atoi(shiftArg(&args)); err == nil {
					pl.Raw = map[string]any{"id": id}
				}
				if score, err := strconv.Atoi(shiftArg(&args)); err == nil {
					pl.Score = IntPtr(score)
				}
				if t, err := strconv.ParseFloat(shiftArg(&args), 64); err == nil {
					pl.Time = Float64Ptr(t)
				}
				if ping, err := strconv.Atoi(shiftArg(&args)); err == nil {
					pingVal = ping
					pl.Ping = IntPtr(ping)
				}
				pl.Name = shiftArg(&args)
				if skin := shiftArg(&args); skin != "" {
					if pl.Raw == nil {
						pl.Raw = map[string]any{}
					}
					pl.Raw["skin"] = skin
				}
			} else {
				if frags, err := strconv.Atoi(shiftArg(&args)); err == nil {
					pl.Score = IntPtr(frags)
				}
				if ping, err := strconv.Atoi(shiftArg(&args)); err == nil {
					pingVal = ping
					pl.Ping = IntPtr(ping)
				}
				pl.Name = shiftArg(&args)
				if addr := shiftArg(&args); addr != "" {
					pl.Raw = map[string]any{"address": addr}
				}
			}

			if p.stripColors && !req.KeepColors {
				pl.Name = StripQuakeColors(pl.Name)
			}

			if pingVal == 0 {
				res.Bots = append(res.Bots, pl)
			} else {
				res.Players = append(res.Players, pl)
			}
		}
	}

	if v, ok := res.Raw["g_needpass"].(string); ok {
		res.Password = ParseBool(v)
	}
	if v, ok := res.Raw["mapname"].(string); ok {
		res.Map = v
	}
	if v, ok := res.Raw["sv_maxclients"].(string); ok {
		if n, err := strconv.Atoi(v); err == nil {
			res.MaxPlayers = n
		}
	}
	if v, ok := res.Raw["maxclients"].(string); ok {
		if n, err := strconv.Atoi(v); err == nil {
			res.MaxPlayers = n
		}
	}
	if v, ok := res.Raw["sv_hostname"].(string); ok {
		res.Name = v
	}
	if v, ok := res.Raw["hostname"].(string); ok {
		res.Name = v
	}
	if v, ok := res.Raw["version"].(string); ok {
		res.Version = v
	}
	if v, ok := res.Raw["iv"].(string); ok {
		res.Version = v
	}
	if p.isQuake1 {
		if v, ok := res.Raw["*version"].(string); ok {
			res.Version = v
		}
	}

	if v, ok := res.Raw["clients"].(string); ok {
		if n, err := strconv.Atoi(v); err == nil {
			res.NumPlayers = n
		}
	} else {
		res.NumPlayers = len(res.Players) + len(res.Bots)
	}

	return nil
}

func splitQuakeArgs(line string) []string {
	var args []string
	parts := strings.Split(line, `"`)
	for i, part := range parts {
		if i%2 == 1 {
			args = append(args, part)
		} else {
			for _, field := range strings.Fields(part) {
				if field != "" {
					args = append(args, field)
				}
			}
		}
	}
	return args
}

func shiftArg(args *[]string) string {
	if len(*args) == 0 {
		return ""
	}
	v := (*args)[0]
	*args = (*args)[1:]
	return v
}
