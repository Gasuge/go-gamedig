package protocol

import (
	"bytes"
	"compress/bzip2"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"strconv"
	"strings"

	"github.com/Gasuge/go-gamedig/internal/binreader"
	"github.com/Gasuge/go-gamedig/internal/netutil"
)

// Notable Steam AppIDs that require special handling in Valve A2S responses.
const (
	appIDSourceSDK2006 = 215
	appIDCSSource      = 240
	appIDCSGO          = 730
	appIDTheShip       = 2400
	appIDEternalSil    = 17550
	appIDInsurgencyMIC = 17700
	appIDRust          = 252490
	appIDSquad         = 393380
	appIDBat1944       = 489940
)

// ValveProtocol implements the Valve Source / GoldSrc Server Query Protocol (A2S).
//
// Wire format reference: https://developer.valvesoftware.com/wiki/Server_queries
//   - Single packet: [0xFFFFFFFF (int32 LE)] [header byte] [payload...]
//   - Split packet:  [0xFFFFFFFE (int32 LE)] [requestID (uint32)] ...
//   - Challenge:     Server responds with 0x41 + 4-byte challenge; client retries
//     with the 4-byte challenge appended.
type ValveProtocol struct {
	name        string
	goldSrcInfo bool
}

func init() {
	Register(&ValveProtocol{name: "valve", goldSrcInfo: false})
	Register(&ValveProtocol{name: "goldsrc", goldSrcInfo: true})
}

// Name returns the protocol identifier ("valve" or "goldsrc").
func (p *ValveProtocol) Name() string {
	return p.name
}

type valveState struct {
	proto                 *ValveProtocol
	req                   *Request
	sess                  *netutil.UDPSession
	goldSrcSplits         bool
	skipSizeInSplitHeader bool
	challenge             []byte
	maxRTT                int64
}

// Query executes A2S_INFO, A2S_PLAYER (unless SkipPlayers), and optional A2S_RULES
// over a single UDP socket so challenge tokens remain valid across requests.
func (p *ValveProtocol) Query(ctx context.Context, req *Request) (*Result, error) {
	port := req.Port
	if port == 0 {
		port = 27015
	}
	targetReq := *req
	targetReq.Port = port

	sess, err := netutil.DialUDP(ctx, targetReq.TargetAddr())
	if err != nil {
		return nil, err
	}
	defer sess.Close()

	st := &valveState{
		proto: p,
		req:   &targetReq,
		sess:  sess,
	}

	res := NewResult()

	if err := st.queryInfo(ctx, res); err != nil {
		return nil, err
	}
	if err := st.queryPlayers(ctx, res); err != nil {
		return nil, err
	}
	if err := st.queryRules(ctx, res); err != nil {
		return nil, err
	}
	st.cleanup(res)

	res.Ping = st.maxRTT
	return res, nil
}

func (st *valveState) queryInfo(ctx context.Context, res *Result) error {
	var (
		sendType byte = 0x54
		payload       = []byte("Source Engine Query\x00")
		expect   byte = 0x49
	)
	if st.proto.goldSrcInfo {
		sendType = 0
		payload = []byte("details")
		expect = 0x6D
	}

	body, err := st.sendPacket(ctx, sendType, payload, expect, false)
	if err != nil {
		return err
	}

	r := binreader.New(body)

	if st.proto.goldSrcInfo {
		addr, err := r.NullString()
		if err != nil {
			return err
		}
		res.Raw["address"] = addr
	} else {
		protoVer, err := r.Uint8()
		if err != nil {
			return err
		}
		res.Raw["protocol"] = protoVer
	}

	name, err := r.NullString()
	if err != nil {
		return err
	}
	res.Name = name

	mapName, err := r.NullString()
	if err != nil {
		return err
	}
	res.Map = mapName

	folder, err := r.NullString()
	if err != nil {
		return err
	}
	res.Raw["folder"] = folder

	game, err := r.NullString()
	if err != nil {
		return err
	}
	res.Raw["game"] = game

	var appID uint16
	if !st.proto.goldSrcInfo {
		appID, err = r.Uint16()
		if err != nil {
			return err
		}
		res.Raw["appId"] = int(appID)
	}

	numPlayers, err := r.Uint8()
	if err != nil {
		return err
	}
	res.NumPlayers = int(numPlayers)

	maxPlayers, err := r.Uint8()
	if err != nil {
		return err
	}
	res.MaxPlayers = int(maxPlayers)

	if st.proto.goldSrcInfo {
		protoVer, err := r.Uint8()
		if err != nil {
			return err
		}
		res.Raw["protocol"] = protoVer
	} else {
		numBots, err := r.Uint8()
		if err != nil {
			return err
		}
		res.Raw["numbots"] = int(numBots)
	}

	listenType, err := r.Uint8()
	if err != nil {
		return err
	}
	res.Raw["listentype"] = string(listenType)

	env, err := r.Uint8()
	if err != nil {
		return err
	}
	res.Raw["environment"] = string(env)

	pw, err := r.Uint8()
	if err != nil {
		return err
	}
	res.Password = pw != 0

	if st.proto.goldSrcInfo {
		isMod, err := r.Uint8()
		if err != nil {
			return err
		}
		res.Raw["ismod"] = int(isMod)
		if isMod != 0 {
			if v, err := r.NullString(); err == nil {
				res.Raw["modlink"] = v
			}
			if v, err := r.NullString(); err == nil {
				res.Raw["moddownload"] = v
			}
			_ = r.Skip(1)
			if v, err := r.Uint32(); err == nil {
				res.Raw["modversion"] = v
			}
			if v, err := r.Uint32(); err == nil {
				res.Raw["modsize"] = v
			}
			if v, err := r.Uint8(); err == nil {
				res.Raw["modtype"] = v
			}
			if v, err := r.Uint8(); err == nil {
				res.Raw["moddll"] = v
			}
		}
	} else {
		secure, err := r.Uint8()
		if err != nil {
			return err
		}
		res.Raw["secure"] = secure != 0

		if int(appID) == appIDTheShip {
			if v, err := r.Uint8(); err == nil {
				res.Raw["shipmode"] = v
			}
			if v, err := r.Uint8(); err == nil {
				res.Raw["shipwitnesses"] = v
			}
			if v, err := r.Uint8(); err == nil {
				res.Raw["shipduration"] = v
			}
		}

		version, err := r.NullString()
		if err != nil {
			return err
		}
		res.Version = version

		if !r.Done() {
			edf, err := r.Uint8()
			if err != nil {
				return err
			}
			if edf&0x80 != 0 {
				if gp, err := r.Uint16(); err == nil {
					res.GamePort = gp
				}
			}
			if edf&0x10 != 0 {
				if sid, err := r.Uint64(); err == nil {
					res.Raw["steamid"] = strconv.FormatUint(sid, 10)
				}
			}
			if edf&0x40 != 0 {
				if tvPort, err := r.Uint16(); err == nil {
					res.Raw["sourcetvport"] = tvPort
				}
				if tvName, err := r.NullString(); err == nil {
					res.Raw["sourcetvname"] = tvName
				}
			}
			if edf&0x20 != 0 {
				if tagsStr, err := r.NullString(); err == nil && tagsStr != "" {
					res.Raw["tags"] = strings.Split(tagsStr, ",")
				}
			}
			if edf&0x01 != 0 {
				if gameID, err := r.Uint64(); err == nil {
					betterAppID := int(gameID & 0xffffff)
					if betterAppID != 0 {
						res.Raw["appId"] = betterAppID
					}
				}
			}
		}
	}

	resolvedAppID, _ := res.Raw["appId"].(int)
	protoNum, _ := res.Raw["protocol"].(uint8)
	if protoNum == 7 && (resolvedAppID == appIDSourceSDK2006 ||
		resolvedAppID == appIDEternalSil ||
		resolvedAppID == appIDInsurgencyMIC ||
		resolvedAppID == appIDCSSource) {
		st.skipSizeInSplitHeader = true
	}
	if protoNum == 48 {
		st.goldSrcSplits = true
	}

	// Rust encodes accurate player/slot counts in server tags (mp<max>, cp<cur>)
	// because A2S uint8 fields cap at 255.
	if resolvedAppID == appIDRust {
		if tags, ok := res.Raw["tags"].([]string); ok {
			for _, tag := range tags {
				if strings.HasPrefix(tag, "mp") {
					if v, err := strconv.Atoi(strings.TrimPrefix(tag, "mp")); err == nil {
						res.MaxPlayers = v
					}
				} else if strings.HasPrefix(tag, "cp") {
					if v, err := strconv.Atoi(strings.TrimPrefix(tag, "cp")); err == nil {
						res.NumPlayers = v
					}
				}
			}
		}
	}

	return nil
}

func (st *valveState) queryPlayers(ctx context.Context, res *Result) error {
	if st.req.SkipPlayers {
		return nil
	}

	var (
		sendType byte = 0x55
		payload  []byte
	)
	if st.proto.goldSrcInfo {
		sendType = 0
		payload = []byte("players")
	}

	body, err := st.sendPacket(ctx, sendType, payload, 0x44, true)
	if err != nil {
		if !st.req.RequestPlayersRequired {
			return nil
		}
		return err
	}

	r := binreader.New(body)
	count, err := r.Uint8()
	if err != nil {
		return err
	}

	resolvedAppID, _ := res.Raw["appId"].(int)
	rawPlayers := make([]Player, 0, count)
	for i := 0; i < int(count); i++ {
		if _, err := r.Uint8(); err != nil {
			break
		}
		name, err := r.NullString()
		if err != nil {
			break
		}
		score, err := r.Int32()
		if err != nil {
			break
		}
		duration, err := r.Float32()
		if err != nil {
			break
		}
		if resolvedAppID == appIDCSGO && name == "Max Players" {
			continue
		}
		rawPlayers = append(rawPlayers, Player{
			Name:  name,
			Score: IntPtr(int(score)),
			Time:  Float64Ptr(float64(duration)),
		})
	}
	res.Raw["players"] = rawPlayers
	return nil
}

func (st *valveState) queryRules(ctx context.Context, res *Result) error {
	resolvedAppID, _ := res.Raw["appId"].(int)
	if !st.req.RequestRules && resolvedAppID != appIDSquad && resolvedAppID != appIDBat1944 {
		return nil
	}

	body, err := st.sendPacket(ctx, 0x56, nil, 0x45, true)
	if err != nil {
		if !st.req.RequestRulesRequired {
			return nil
		}
		return err
	}

	r := binreader.New(body)
	rules := map[string]string{}
	count, err := r.Uint16()
	if err != nil {
		return err
	}
	for i := 0; i < int(count); i++ {
		k, err := r.NullString()
		if err != nil {
			break
		}
		v, err := r.NullString()
		if err != nil {
			break
		}
		rules[k] = v
	}
	res.Raw["rules"] = rules

	// Battalion 1944 stores accurate server metadata in A2S_RULES fields.
	if resolvedAppID == appIDBat1944 {
		if v, ok := rules["bat_name_s"]; ok {
			res.Name = v
			delete(rules, "bat_name_s")
			if pc, ok := rules["bat_player_count_s"]; ok {
				if n, err := strconv.Atoi(pc); err == nil {
					res.NumPlayers = n
				}
				delete(rules, "bat_player_count_s")
			}
			if mp, ok := rules["bat_max_players_i"]; ok {
				if n, err := strconv.Atoi(mp); err == nil {
					res.MaxPlayers = n
				}
				delete(rules, "bat_max_players_i")
			}
			if pw, ok := rules["bat_has_password_s"]; ok {
				res.Password = pw == "Y"
				delete(rules, "bat_has_password_s")
			}
			delete(rules, "bat_map_s")
		}
	}

	// Squad stores its password flag in the "Flags_I" rule.
	if resolvedAppID == appIDSquad {
		if flagsStr, ok := rules["Flags_I"]; ok {
			if flags, err := strconv.Atoi(flagsStr); err == nil {
				res.Password = flags&1 != 0
			}
		}
	}

	return nil
}

func (st *valveState) cleanup(res *Result) {
	rawPlayers, _ := res.Raw["players"].([]Player)
	numBots, _ := res.Raw["numbots"].(int)

	botCount := numBots
	for _, p := range rawPlayers {
		if botCount > 0 && p.Time != nil && *p.Time > 0 && int(*p.Time) == 0 {
			// Fallback handled below; Valve servers normally include bots at the tail.
		}
		_ = p
	}

	// Separate real players and bots following node-gamedig's reconciliation rules.
	if len(rawPlayers) > 0 {
		for _, p := range rawPlayers {
			if p.Name == "" && res.NumPlayers > 0 {
				res.Players = append(res.Players, p)
				continue
			}
			res.Players = append(res.Players, p)
		}
		// Move trailing botCount entries to Bots if the server reported bots.
		if botCount > 0 && len(res.Players) >= botCount {
			split := len(res.Players) - botCount
			res.Bots = append(res.Bots, res.Players[split:]...)
			res.Players = res.Players[:split]
		}
	}
}

// sendPacket sends an A2S request, transparently handles S2C_CHALLENGE (0x41)
// retries, and reassembles split (and optionally bzip2-compressed) responses.
func (st *valveState) sendPacket(ctx context.Context, sendType byte, payload []byte, expect byte, appendChallenge bool) ([]byte, error) {
	for attempt := 0; attempt < 3; attempt++ {
		var buf bytes.Buffer
		_ = binary.Write(&buf, binary.LittleEndian, int32(-1))
		if sendType != 0 {
			buf.WriteByte(sendType)
		}
		if len(payload) > 0 {
			buf.Write(payload)
		}
		if appendChallenge {
			if len(st.challenge) == 4 {
				buf.Write(st.challenge)
			} else {
				_ = binary.Write(&buf, binary.LittleEndian, int32(-1))
			}
		}

		respType, respBody, err := st.exchangeSplitOrSingle(ctx, buf.Bytes())
		if err != nil {
			return nil, err
		}

		if respType == 0x41 && len(respBody) >= 4 {
			st.challenge = make([]byte, 4)
			copy(st.challenge, respBody[:4])
			appendChallenge = true
			continue
		}

		if expect != 0 && respType != expect {
			return nil, fmt.Errorf("valve: unexpected response type 0x%02x (expected 0x%02x)", respType, expect)
		}
		return respBody, nil
	}
	return nil, errors.New("valve: exceeded challenge retry limit")
}

func (st *valveState) exchangeSplitOrSingle(ctx context.Context, reqBytes []byte) (byte, []byte, error) {
	var (
		splitPackets  = map[int][]byte{}
		expectedTotal = 0
		compressed    = false
		expectedCRC   uint32
		resultType    byte
		resultBody    []byte
	)

	rtt, err := st.sess.Exchange(ctx, reqBytes, st.req.SocketTimeout, func(pkt []byte) (bool, error) {
		r := binreader.New(pkt)
		header, err := r.Int32()
		if err != nil {
			return false, nil
		}

		switch header {
		case -1: // Single packet
			t, err := r.Uint8()
			if err != nil {
				return false, err
			}
			resultType = t
			resultBody = r.Rest()
			return true, nil

		case -2: // Split packet
			reqID, err := r.Uint32()
			if err != nil {
				return false, err
			}

			var pktNum, pktTotal int
			if st.goldSrcSplits {
				b, err := r.Uint8()
				if err != nil {
					return false, err
				}
				pktNum = int(b >> 4)
				pktTotal = int(b & 0x0f)
			} else {
				total, err := r.Uint8()
				if err != nil {
					return false, err
				}
				num, err := r.Uint8()
				if err != nil {
					return false, err
				}
				pktTotal = int(total)
				pktNum = int(num)
				if !st.skipSizeInSplitHeader {
					_, _ = r.Uint16() // split packet size
				}
				if pktNum == 0 && (reqID&0x80000000) != 0 {
					compressed = true
					if _, err := r.Uint32(); err != nil { // uncompressed size
						return false, err
					}
					crc, err := r.Uint32()
					if err != nil {
						return false, err
					}
					expectedCRC = crc
				}
			}

			if pktTotal <= 0 {
				return false, errors.New("valve: invalid split packet total")
			}
			expectedTotal = pktTotal
			splitPackets[pktNum] = r.Rest()

			if len(splitPackets) < expectedTotal {
				return false, nil
			}

			var assembled bytes.Buffer
			for i := 0; i < expectedTotal; i++ {
				part, ok := splitPackets[i]
				if !ok {
					return false, fmt.Errorf("valve: missing split packet #%d", i)
				}
				assembled.Write(part)
			}

			rawData := assembled.Bytes()
			if compressed {
				decompressed, err := io.ReadAll(bzip2.NewReader(bytes.NewReader(rawData)))
				if err != nil {
					return false, fmt.Errorf("valve: bzip2 decompress: %w", err)
				}
				if crc32.ChecksumIEEE(decompressed) != expectedCRC {
					return false, errors.New("valve: bzip2 crc32 mismatch")
				}
				rawData = decompressed
			}

			ar := binreader.New(rawData)
			innerHdr, err := ar.Int32()
			if err != nil || innerHdr != -1 {
				return false, errors.New("valve: invalid reassembled split packet header")
			}
			t, err := ar.Uint8()
			if err != nil {
				return false, err
			}
			resultType = t
			resultBody = ar.Rest()
			return true, nil

		default:
			return false, nil
		}
	})

	if rtt.Milliseconds() > st.maxRTT {
		st.maxRTT = rtt.Milliseconds()
	}
	if err != nil {
		return 0, nil, err
	}
	return resultType, resultBody, nil
}
