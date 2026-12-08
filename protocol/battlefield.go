package protocol

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/Gasuge/go-gamedig/internal/binreader"
	"github.com/Gasuge/go-gamedig/internal/netutil"
)

// BattlefieldProtocol implements the EA/DICE Frostbite RCON query protocol over
// TCP (used by Bad Company 2, Battlefield 3, Battlefield 4, and Battlefield Hardline).
//
// Wire format:
//   - Packet header: [uint32 LE sequence/flags] [uint32 LE totalLength] [uint32 LE wordCount]
//   - Each word:     [uint32 LE wordLength] [UTF-8/Latin-1 bytes] [0x00]
//   - Responses have bit 0x40000000 set in the sequence header.
type BattlefieldProtocol struct{}

func init() {
	Register(&BattlefieldProtocol{})
}

// Name returns "battlefield".
func (p *BattlefieldProtocol) Name() string { return "battlefield" }

// Query executes serverInfo, version, and listPlayers all over TCP.
func (p *BattlefieldProtocol) Query(ctx context.Context, req *Request) (*Result, error) {
	port := req.Port
	if port == 0 {
		port = 47200
	}
	rCopy := *req
	rCopy.Port = port

	conn, rtt, err := netutil.TCPDial(ctx, rCopy.TargetAddr(), rCopy.SocketTimeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	stopWatch := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now())
	})
	defer stopWatch()

	res := NewResult()
	res.Ping = rtt.Milliseconds()

	// 1. serverInfo
	infoWords, err := bfQueryWords(conn, "serverInfo")
	if err != nil {
		return nil, err
	}
	shift := func(words *[]string) string {
		if len(*words) == 0 {
			return ""
		}
		v := (*words)[0]
		*words = (*words)[1:]
		return v
	}

	res.Name = shift(&infoWords)
	if np, err := strconv.Atoi(shift(&infoWords)); err == nil {
		res.NumPlayers = np
	}
	if mp, err := strconv.Atoi(shift(&infoWords)); err == nil {
		res.MaxPlayers = mp
	}
	res.Raw["gametype"] = shift(&infoWords)
	res.Map = shift(&infoWords)
	if rp, err := strconv.Atoi(shift(&infoWords)); err == nil {
		res.Raw["roundsplayed"] = rp
	}
	if rt, err := strconv.Atoi(shift(&infoWords)); err == nil {
		res.Raw["roundstotal"] = rt
	}
	if teamCount, err := strconv.Atoi(shift(&infoWords)); err == nil && teamCount >= 0 {
		teams := make([]map[string]any, 0, teamCount)
		for i := 0; i < teamCount; i++ {
			tickets, _ := strconv.ParseFloat(shift(&infoWords), 64)
			teams = append(teams, map[string]any{"tickets": tickets})
		}
		res.Raw["teams"] = teams
	}
	if ts, err := strconv.Atoi(shift(&infoWords)); err == nil {
		res.Raw["targetscore"] = ts
	}
	res.Raw["status"] = shift(&infoWords)

	if len(infoWords) > 0 {
		res.Raw["ranked"] = shift(&infoWords) == "true"
	}
	if len(infoWords) > 0 {
		res.Raw["punkbuster"] = shift(&infoWords) == "true"
	}
	if len(infoWords) > 0 {
		res.Password = shift(&infoWords) == "true"
	}
	if len(infoWords) > 0 {
		if ut, err := strconv.Atoi(shift(&infoWords)); err == nil {
			res.Raw["uptime"] = ut
		}
	}
	if len(infoWords) > 0 {
		if rt, err := strconv.Atoi(shift(&infoWords)); err == nil {
			res.Raw["roundtime"] = rt
		}
	}
	if len(infoWords) > 0 && (infoWords[0] == "BC2" || infoWords[0] == "VIETNAM") {
		shift(&infoWords)
		if len(infoWords) > 0 {
			shift(&infoWords)
		}
	}
	if len(infoWords) > 0 {
		ipPort := shift(&infoWords)
		res.Raw["ip"] = ipPort
		if parts := strings.SplitN(ipPort, ":", 2); len(parts) == 2 {
			if gp, err := strconv.Atoi(parts[1]); err == nil && gp > 0 {
				res.GamePort = uint16(gp)
			}
		}
	} else {
		switch port {
		case 48888:
			res.GamePort = 7673
		case 22000:
			res.GamePort = 25200
		}
	}
	if len(infoWords) > 0 {
		res.Raw["punkbusterversion"] = shift(&infoWords)
	}
	if len(infoWords) > 0 {
		res.Raw["joinqueue"] = shift(&infoWords) == "true"
	}
	if len(infoWords) > 0 {
		res.Raw["region"] = shift(&infoWords)
	}
	if len(infoWords) > 0 {
		res.Raw["pingsite"] = shift(&infoWords)
	}
	if len(infoWords) > 0 {
		res.Raw["country"] = shift(&infoWords)
	}
	if len(infoWords) > 0 {
		res.Raw["quickmatch"] = shift(&infoWords) == "true"
	}

	// 2. version
	if verWords, err := bfQueryWords(conn, "version"); err == nil && len(verWords) >= 2 {
		res.Version = verWords[1]
	}

	// 3. listPlayers all
	if !req.SkipPlayers {
		if pWords, err := bfQueryWords(conn, "listPlayers", "all"); err == nil && len(pWords) > 0 {
			fieldCount, _ := strconv.Atoi(shift(&pWords))
			fields := make([]string, 0, fieldCount)
			for i := 0; i < fieldCount && len(pWords) > 0; i++ {
				fields = append(fields, shift(&pWords))
			}
			playerCount, _ := strconv.Atoi(shift(&pWords))
			for i := 0; i < playerCount && len(pWords) > 0; i++ {
				pl := Player{Raw: map[string]any{}}
				for _, f := range fields {
					val := shift(&pWords)
					key := f
					switch key {
					case "teamId":
						key = "team"
					case "squadId":
						key = "squad"
					}
					switch key {
					case "name":
						pl.Name = val
					case "score":
						if n, err := strconv.Atoi(val); err == nil {
							pl.Score = IntPtr(n)
						}
					case "ping":
						if n, err := strconv.Atoi(val); err == nil {
							pl.Ping = IntPtr(n)
						}
					case "team":
						pl.Team = val
					default:
						if n, err := strconv.Atoi(val); err == nil && (key == "kills" || key == "deaths" || key == "rank" || key == "squad" || key == "type") {
							pl.Raw[key] = n
						} else {
							pl.Raw[key] = val
						}
					}
				}
				res.Players = append(res.Players, pl)
			}
		}
	}

	return res, nil
}

func bfQueryWords(conn net.Conn, words ...string) ([]string, error) {
	pkt := bfBuildPacket(words)
	if _, err := conn.Write(pkt); err != nil {
		return nil, fmt.Errorf("battlefield: write %v: %w", words, err)
	}

	for {
		hdr := make([]byte, 8)
		if _, err := io.ReadFull(conn, hdr); err != nil {
			return nil, fmt.Errorf("battlefield: read header: %w", err)
		}
		seq := binary.LittleEndian.Uint32(hdr[0:4])
		totalLen := binary.LittleEndian.Uint32(hdr[4:8])
		if totalLen < 12 || totalLen > 1024*1024 {
			return nil, fmt.Errorf("battlefield: invalid packet length %d", totalLen)
		}
		body := make([]byte, totalLen-8)
		if _, err := io.ReadFull(conn, body); err != nil {
			return nil, fmt.Errorf("battlefield: read body: %w", err)
		}
		// Skip broadcast events (which do not have bit 0x40000000 set).
		if seq&0x40000000 == 0 {
			continue
		}

		r := binreader.New(body)
		wordCount, err := r.Uint32()
		if err != nil {
			return nil, err
		}
		decoded := make([]string, 0, wordCount)
		for i := uint32(0); i < wordCount; i++ {
			w, err := r.PascalString(4, 0)
			if err != nil {
				return nil, err
			}
			_, _ = r.Uint8() // trailing NUL byte
			decoded = append(decoded, binreader.DecodeLatin1([]byte(w)))
		}
		if len(decoded) == 0 || decoded[0] != "OK" {
			return nil, errors.New("battlefield: server did not respond with OK")
		}
		return decoded[1:], nil
	}
}

func bfBuildPacket(words []string) []byte {
	totalLen := uint32(12)
	for _, w := range words {
		totalLen += 4 + uint32(len(w)) + 1
	}
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))
	_ = binary.Write(&buf, binary.LittleEndian, totalLen)
	_ = binary.Write(&buf, binary.LittleEndian, uint32(len(words)))
	for _, w := range words {
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(w)))
		buf.WriteString(w)
		buf.WriteByte(0)
	}
	return buf.Bytes()
}
