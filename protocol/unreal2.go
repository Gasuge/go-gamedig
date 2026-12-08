package protocol

import (
	"bytes"
	"context"
	"strings"
	"time"

	"github.com/Gasuge/go-gamedig/internal/binreader"
	"github.com/Gasuge/go-gamedig/internal/netutil"
)

// Unreal2Protocol implements the Unreal Engine 2 UDP query protocol (used by
// UT2003, UT2004, Killing Floor, Red Orchestra, etc.).
//
// Wire format:
//   - Request:  [0x79, 0x00, 0x00, 0x00, packetType] where 0=info, 1=rules, 2=players
//   - Response: [4B header, packetType, payload...]
type Unreal2Protocol struct{}

func init() {
	Register(&Unreal2Protocol{})
}

// Name returns "unreal2".
func (p *Unreal2Protocol) Name() string { return "unreal2" }

// Query queries server info, rules, and players over UDP.
func (p *Unreal2Protocol) Query(ctx context.Context, req *Request) (*Result, error) {
	port := req.Port
	if port == 0 {
		port = 7778
	}
	rCopy := *req
	rCopy.Port = port

	sess, err := netutil.DialUDP(ctx, rCopy.TargetAddr())
	if err != nil {
		return nil, err
	}
	defer sess.Close()

	res := NewResult()
	var maxRTT int64

	sendU2 := func(pktType byte, required bool) ([]byte, error) {
		var buf bytes.Buffer
		var packetErr error
		// Note: Unreal 2 servers may send multiple response packets without a
		// terminator byte, so we collect packets until a short silence window
		// or timeout when !required.
		readTimeout := rCopy.SocketTimeout
		rtt, err := sess.Exchange(ctx, []byte{0x79, 0x00, 0x00, 0x00, pktType}, readTimeout, func(pkt []byte) (bool, error) {
			r := binreader.New(pkt)
			if err := r.Skip(4); err != nil {
				return false, nil
			}
			t, err := r.Uint8()
			if err != nil || t != pktType {
				return false, nil
			}
			buf.Write(r.Rest())
			// For info (0), a single packet always suffices; for rules/players,
			// return immediately when packet is complete or wait briefly on timeout.
			if pktType == 0 {
				return true, nil
			}
			// If buffer ends cleanly or size < typical MTU, finish immediately to avoid waiting.
			if len(pkt) < 1024 {
				return true, nil
			}
			return false, nil
		})
		if rtt.Milliseconds() > maxRTT {
			maxRTT = rtt.Milliseconds()
		}
		if err != nil && buf.Len() == 0 && required {
			return nil, err
		}
		return buf.Bytes(), packetErr
	}

	// 1. Server info (required)
	infoBytes, err := sendU2(0, true)
	if err != nil {
		return nil, err
	}
	ir := binreader.New(infoBytes)
	if v, err := ir.Uint32(); err == nil {
		res.Raw["serverid"] = v
	}
	if v, err := ir.NullString(); err == nil {
		res.Raw["ip"] = v
	}
	if gp, err := ir.Uint32(); err == nil {
		res.GamePort = uint16(gp)
	}
	if qp, err := ir.Uint32(); err == nil {
		res.Raw["queryport"] = qp
	}
	res.Name = readUnrealString(ir, !req.KeepColors)
	res.Map = readUnrealString(ir, !req.KeepColors)
	res.Raw["gametype"] = readUnrealString(ir, !req.KeepColors)
	if np, err := ir.Uint32(); err == nil {
		res.NumPlayers = int(np)
	}
	if mp, err := ir.Uint32(); err == nil {
		res.MaxPlayers = int(mp)
	}
	extraRest := ir.Rest()

	// 2. Rules (optional)
	rules := map[string]string{}
	if rulesBytes, err := sendU2(1, false); err == nil && len(rulesBytes) > 0 {
		rr := binreader.New(rulesBytes)
		// Skip optional mutator/rule preamble if needed; pairs are key/value Unreal strings.
		for !rr.Done() {
			k := readUnrealString(rr, !req.KeepColors)
			if k == "" && rr.Done() {
				break
			}
			v := readUnrealString(rr, !req.KeepColors)
			if strings.EqualFold(k, "ServerVersion") || strings.EqualFold(k, "Version") {
				res.Version = v
			}
			if _, exists := rules[k]; !exists {
				rules[k] = v
			}
		}
	}
	res.Raw["rules"] = rules
	if pw, ok := rules["Password"]; ok {
		res.Password = ParseBool(pw)
	} else if pw, ok := rules["GamePassword"]; ok {
		res.Password = ParseBool(pw)
	}

	// Parse trailing info fields (Killing Floor vs standard Unreal 2).
	if len(extraRest) > 0 {
		er := binreader.New(extraRest)
		_, isKF := rules["Requirements"]
		if !isKF {
			_, isKF = rules["Server Version"]
		}
		if isKF {
			if v, err := er.Uint32(); err == nil {
				res.Raw["wavecurrent"] = v
			}
			if v, err := er.Uint32(); err == nil {
				res.Raw["wavetotal"] = v
			}
			if v, err := er.Uint32(); err == nil {
				res.Raw["ping"] = v
			}
			if v, err := er.Uint32(); err == nil {
				res.Raw["flags"] = v
			}
			res.Raw["skillLevel"] = readUnrealString(er, !req.KeepColors)
		} else {
			if v, err := er.Uint32(); err == nil {
				res.Raw["ping"] = v
			}
			if er.Remaining() >= 8 {
				if v, err := er.Uint32(); err == nil {
					res.Raw["flags"] = v
				}
				res.Raw["skill"] = readUnrealString(er, !req.KeepColors)
			}
		}
	}

	// 3. Players (optional)
	if !req.SkipPlayers {
		if playerBytes, err := sendU2(2, false); err == nil && len(playerBytes) > 0 {
			pr := binreader.New(playerBytes)
			scoreboard := map[string]int{}
			for !pr.Done() {
				id, err := pr.Uint32()
				if err != nil {
					break
				}
				name := readUnrealString(pr, !req.KeepColors)
				ping, err := pr.Uint32()
				if err != nil {
					break
				}
				score, err := pr.Int32()
				if err != nil {
					break
				}
				statsID, err := pr.Uint32()
				if err != nil {
					break
				}
				pl := Player{
					Name:  name,
					Ping:  IntPtr(int(ping)),
					Score: IntPtr(int(score)),
					Raw:   map[string]any{"id": id, "statsId": statsID},
				}
				if id == 0 {
					scoreboard[name] = int(score)
				} else if ping == 0 {
					res.Bots = append(res.Bots, pl)
				} else {
					res.Players = append(res.Players, pl)
				}
			}
			if len(scoreboard) > 0 {
				res.Raw["scoreboard"] = scoreboard
			}
		}
	}

	res.Ping = maxRTT
	return res, nil
}

// readUnrealString decodes Unreal Engine 2 length-prefixed ASCII or UCS-2 strings.
func readUnrealString(r *binreader.Reader, stripColor bool) string {
	rawLen, err := r.Uint8()
	if err != nil || rawLen == 0 {
		return ""
	}
	var out string
	if rawLen >= 0x80 {
		// High bit indicates UCS-2 (UTF-16LE); length is low 7 bits * 2 bytes.
		byteLen := int(rawLen&0x7f) * 2
		// Some Unreal 2 builds insert an uncounted 0x01 marker byte before UCS-2 data.
		if peek, err := r.Uint8(); err == nil && peek != 1 {
			_ = r.Skip(-1)
		}
		b, err := r.Bytes(byteLen)
		if err != nil {
			return ""
		}
		out = binreader.DecodeUTF16LE(b)
	} else {
		s, err := r.NullString()
		if err != nil {
			return ""
		}
		out = binreader.DecodeLatin1([]byte(s))
	}
	out = strings.TrimRight(out, "\x00")
	if stripColor {
		out = StripUnrealColors(out)
	}
	return out
}

var _ = time.Millisecond
