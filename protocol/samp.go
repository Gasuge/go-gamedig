package protocol

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"net"

	"github.com/Gasuge/go-gamedig/internal/binreader"
	"github.com/Gasuge/go-gamedig/internal/netutil"
)

// SAMPProtocol implements the San Andreas Multiplayer (SA-MP), Vice City
// Multiplayer (VC-MP), and open.mp UDP query protocols.
//
// Wire format:
//   - Request (11 bytes): [4B magic ("SAMP"/"VCMP")] [4B IPv4] [uint16 LE port] [opcode]
//   - Opcodes: 'i' (info), 'r' (rules), 'd' (SA-MP players), 'c' (VC-MP/open.mp players)
type SAMPProtocol struct {
	name          string
	magic         string
	responseMagic string
	isVCMP        bool
	isOMP         bool
	defaultPort   uint16
}

func init() {
	Register(&SAMPProtocol{name: "samp", magic: "SAMP", defaultPort: 7777})
	Register(&SAMPProtocol{name: "vcmp", magic: "VCMP", responseMagic: "MP04", isVCMP: true, defaultPort: 8192})
	Register(&SAMPProtocol{name: "omp", magic: "SAMP", isOMP: true, defaultPort: 7777})
}

// Name returns the protocol identifier ("samp", "vcmp", or "omp").
func (p *SAMPProtocol) Name() string { return p.name }

// Query fetches server info, rules (for SA-MP/open.mp), and players over UDP.
func (p *SAMPProtocol) Query(ctx context.Context, req *Request) (*Result, error) {
	port := req.Port
	if port == 0 {
		port = p.defaultPort
	}
	rCopy := *req
	rCopy.Port = port

	ip := net.ParseIP(rCopy.Address).To4()
	if ip == nil {
		ip = net.ParseIP(rCopy.Host).To4()
	}
	if ip == nil {
		return nil, errors.New("samp: IPv4 address required")
	}

	sess, err := netutil.DialUDP(ctx, rCopy.TargetAddr())
	if err != nil {
		return nil, err
	}
	defer sess.Close()

	res := NewResult()
	var maxRTT int64

	sendSAMP := func(opcode byte) (*binreader.Reader, error) {
		pkt := make([]byte, 11)
		copy(pkt[0:4], p.magic)
		copy(pkt[4:8], ip)
		binary.LittleEndian.PutUint16(pkt[8:10], port)
		pkt[10] = opcode

		expected := make([]byte, 11)
		copy(expected, pkt)
		if p.responseMagic != "" {
			copy(expected[0:4], p.responseMagic)
		}

		var reader *binreader.Reader
		rtt, err := sess.Exchange(ctx, pkt, rCopy.SocketTimeout, func(resp []byte) (bool, error) {
			if len(resp) < 11 || !bytes.Equal(resp[:11], expected) {
				return false, nil
			}
			reader = binreader.New(resp[11:])
			return true, nil
		})
		if rtt.Milliseconds() > maxRTT {
			maxRTT = rtt.Milliseconds()
		}
		return reader, err
	}

	// 1. Info ('i')
	ir, err := sendSAMP('i')
	if err != nil {
		return nil, err
	}
	if p.isVCMP {
		if verBytes, err := ir.Bytes(12); err == nil {
			res.Version = string(bytes.TrimRight(verBytes, "\x00"))
		}
	}
	if pw, err := ir.Uint8(); err == nil {
		res.Password = pw != 0
	}
	if np, err := ir.Uint16(); err == nil {
		res.NumPlayers = int(np)
	}
	if mp, err := ir.Uint16(); err == nil {
		res.MaxPlayers = int(mp)
	}
	if name, err := ir.PascalString(4, 0); err == nil {
		res.Name = binreader.DecodeLatin1([]byte(name))
	}
	if gm, err := ir.PascalString(4, 0); err == nil {
		res.Raw["gamemode"] = binreader.DecodeLatin1([]byte(gm))
	}
	if m, err := ir.PascalString(4, 0); err == nil {
		mStr := binreader.DecodeLatin1([]byte(m))
		res.Raw["map"] = mStr
		res.Map = mStr
	}

	// 2. Rules ('r')
	if !p.isVCMP {
		if rr, err := sendSAMP('r'); err == nil && rr != nil {
			rules := map[string]string{}
			if count, err := rr.Uint16(); err == nil {
				for i := 0; i < int(count); i++ {
					k, err := rr.PascalString(1, 0)
					if err != nil {
						break
					}
					v, err := rr.PascalString(1, 0)
					if err != nil {
						break
					}
					rules[binreader.DecodeLatin1([]byte(k))] = binreader.DecodeLatin1([]byte(v))
				}
			}
			res.Raw["rules"] = rules
			if ver, ok := rules["version"]; ok && ver != "" {
				res.Version = ver
			}
			if m, ok := rules["mapname"]; ok && m != "" {
				res.Map = m
			}
		}
	}

	// 3. Players ('d' or 'c'); SA-MP servers do not answer when numplayers >= 100.
	if !req.SkipPlayers && res.NumPlayers < 100 {
		op := byte('d')
		if p.isVCMP || p.isOMP {
			op = 'c'
		}
		if pr, err := sendSAMP(op); err == nil && pr != nil {
			if count, err := pr.Uint16(); err == nil {
				for i := 0; i < int(count); i++ {
					if p.isVCMP || p.isOMP {
						name, err := pr.PascalString(1, 0)
						if err != nil {
							break
						}
						score, err := pr.Int32()
						if err != nil {
							break
						}
						res.Players = append(res.Players, Player{
							Name:  binreader.DecodeLatin1([]byte(name)),
							Score: IntPtr(int(score)),
						})
					} else {
						id, err := pr.Uint8()
						if err != nil {
							break
						}
						name, err := pr.PascalString(1, 0)
						if err != nil {
							break
						}
						score, err := pr.Int32()
						if err != nil {
							break
						}
						ping, err := pr.Uint32()
						if err != nil {
							break
						}
						res.Players = append(res.Players, Player{
							Name:  binreader.DecodeLatin1([]byte(name)),
							Score: IntPtr(int(score)),
							Ping:  IntPtr(int(ping)),
							Raw:   map[string]any{"id": int(id)},
						})
					}
				}
			}
		}
	}

	res.Ping = maxRTT
	return res, nil
}
