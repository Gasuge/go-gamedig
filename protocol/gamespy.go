package protocol

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Gasuge/go-gamedig/internal/binreader"
	"github.com/Gasuge/go-gamedig/internal/netutil"
)

func init() {
	Register(&GameSpy1Protocol{})
	Register(&GameSpy2Protocol{})
	Register(&GameSpy3Protocol{})
}

// GameSpy1Protocol implements the legacy GameSpy v1 UDP text query protocol
// (\status\xserverquery) with multi-packet \queryid\ reassembly.
type GameSpy1Protocol struct{}

// Name returns "gamespy1".
func (p *GameSpy1Protocol) Name() string { return "gamespy1" }

// Query sends \status\xserverquery and normalizes server metadata, teams, and players.
func (p *GameSpy1Protocol) Query(ctx context.Context, req *Request) (*Result, error) {
	port := req.Port
	if port == 0 {
		port = 23000
	}
	rCopy := *req
	rCopy.Port = port

	var (
		receivedQueryID string
		parts           = map[int]bool{}
		maxPartNum      int
		rawKV           = map[string]string{}
	)

	rtt, err := netutil.UDPExchange(ctx, rCopy.TargetAddr(), []byte(`\status\xserverquery`), rCopy.SocketTimeout, func(pkt []byte) (bool, error) {
		text := binreader.DecodeLatin1(pkt)
		tokens := strings.Split(text, `\`)
		if len(tokens) > 0 && tokens[0] == "" {
			tokens = tokens[1:]
		}

		var partQueryID string
		var partNum int
		hasQueryID := false
		isFinal := false

		for i := 0; i < len(tokens); i += 2 {
			key := tokens[i]
			val := ""
			if i+1 < len(tokens) {
				val = tokens[i+1]
			}
			switch strings.ToLower(key) {
			case "queryid":
				if idx := strings.IndexByte(val, '.'); idx >= 0 {
					partQueryID = val[:idx]
					if n, err := strconv.Atoi(val[idx+1:]); err == nil {
						partNum = n
						hasQueryID = true
					}
				} else {
					partQueryID = val
					partNum = 1
					hasQueryID = true
				}
			case "final":
				isFinal = true
				if val == "" {
					// \final\ has no value when terminating a packet
					i--
				}
			default:
				if key != "" {
					rawKV[key] = val
				}
			}
		}

		if !hasQueryID {
			return true, nil
		}
		if receivedQueryID == "" {
			receivedQueryID = partQueryID
		} else if receivedQueryID != partQueryID {
			return false, nil
		}

		parts[partNum] = true
		if isFinal {
			maxPartNum = partNum
		}
		if maxPartNum > 0 {
			for i := 1; i <= maxPartNum; i++ {
				if !parts[i] {
					return false, nil
				}
			}
			return true, nil
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}

	res := NewResult()
	res.Ping = rtt.Milliseconds()

	data := map[string]any{}
	for k, v := range rawKV {
		lk, nv := normalizeGS1Entry(k, v)
		data[lk] = nv
	}

	if v, ok := data["hostname"].(string); ok {
		res.Name = v
	}
	if v, ok := data["mapname"].(string); ok {
		res.Map = v
	}
	if v, ok := data["password"]; ok {
		res.Password = ParseBool(v)
	}
	if n, ok := asInt(data["maxplayers"]); ok {
		res.MaxPlayers = n
	}
	if n, ok := asInt(data["hostport"]); ok && n > 0 {
		res.GamePort = uint16(n)
	}
	if v, ok := data["gamever"].(string); ok {
		res.Version = v
	}

	gamename, _ := data["gamename"].(string)
	teamOffByOne := gamename == "bfield1942"

	playersByID := map[int]map[string]any{}
	teamNamesByID := map[int]string{}

	for ident, val := range data {
		idx := strings.LastIndexByte(ident, '_')
		if idx <= 0 {
			continue
		}
		key := ident[:idx]
		id, err := strconv.Atoi(ident[idx+1:])
		if err != nil {
			continue
		}
		delete(data, ident)

		if key != "team" && strings.HasPrefix(key, "team") {
			if key == "teamname" {
				teamNamesByID[id] = fmt.Sprint(val)
			}
			continue
		}

		if playersByID[id] == nil {
			playersByID[id] = map[string]any{}
		}
		if key == "playername" || key == "player" {
			key = "name"
		}
		if key == "team" {
			if tID, ok := asInt(val); ok {
				if teamOffByOne {
					tID--
				}
				playersByID[id]["teamId"] = tID
				continue
			}
		}
		playersByID[id][key] = val
	}

	data["teams"] = teamNamesByID
	res.Raw = data

	ids := make([]int, 0, len(playersByID))
	for id := range playersByID {
		ids = append(ids, id)
	}
	sort.Ints(ids)

	for _, id := range ids {
		pm := playersByID[id]
		pl := Player{}
		if n, ok := pm["name"].(string); ok {
			pl.Name = n
		}
		if s, ok := asInt(pm["score"]); ok {
			pl.Score = IntPtr(s)
		} else if f, ok := asInt(pm["frags"]); ok {
			pl.Score = IntPtr(f)
		}
		if pVal, ok := asInt(pm["ping"]); ok {
			pl.Ping = IntPtr(pVal)
		}
		if tID, ok := pm["teamId"].(int); ok {
			if len(teamNamesByID) > 0 {
				pl.Team = teamNamesByID[tID]
			} else {
				pl.Team = strconv.Itoa(tID)
			}
		}
		res.Players = append(res.Players, pl)
	}

	if declared, ok := asInt(data["numplayers"]); ok && len(res.Players) > declared {
		res.Players = res.Players[:declared]
	}
	res.NumPlayers = len(res.Players)
	return res, nil
}

func normalizeGS1Entry(key, value string) (string, any) {
	key = strings.ToLower(key)
	stringKeys := map[string]bool{
		"website":  true,
		"gametype": true,
		"gamemode": true,
		"player":   true,
	}

	keyType := key
	if parts := strings.SplitN(key, "_", 2); len(parts) == 2 {
		if _, err := strconv.Atoi(parts[1]); err == nil {
			keyType = parts[0]
		}
	}

	if !stringKeys[keyType] && !strings.Contains(keyType, "name") {
		lv := strings.ToLower(value)
		if lv == "true" {
			return key, true
		}
		if lv == "false" {
			return key, false
		}
		if value != "" {
			if n, err := strconv.Atoi(value); err == nil {
				return key, n
			}
			if f, err := strconv.ParseFloat(value, 64); err == nil {
				return key, f
			}
		}
	}
	return key, value
}

// GameSpy2Protocol implements the binary GameSpy v2 UDP query protocol.
type GameSpy2Protocol struct{}

// Name returns "gamespy2".
func (p *GameSpy2Protocol) Name() string { return "gamespy2" }

// Query queries server info, players, and teams via GameSpy v2 packets.
func (p *GameSpy2Protocol) Query(ctx context.Context, req *Request) (*Result, error) {
	port := req.Port
	if port == 0 {
		port = 23000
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

	sendGS2 := func(flags [3]byte) ([]byte, error) {
		pkt := []byte{0xfe, 0xfd, 0x00, 0x00, 0x00, 0x00, 0x01, flags[0], flags[1], flags[2]}
		var body []byte
		rtt, err := sess.Exchange(ctx, pkt, rCopy.SocketTimeout, func(resp []byte) (bool, error) {
			r := binreader.New(resp)
			r.SetOrder(binary.BigEndian)
			hdr, err := r.Uint8()
			if err != nil || hdr != 0 {
				return false, nil
			}
			pingID, err := r.Uint32()
			if err != nil || pingID != 1 {
				return false, nil
			}
			body = r.Rest()
			return true, nil
		})
		if rtt.Milliseconds() > maxRTT {
			maxRTT = rtt.Milliseconds()
		}
		return body, err
	}

	// Info
	infoBody, err := sendGS2([3]byte{0xff, 0x00, 0x00})
	if err != nil {
		return nil, err
	}
	ir := binreader.New(infoBody)
	for !ir.Done() {
		k, err := ir.NullString()
		if err != nil || k == "" {
			break
		}
		v, err := ir.NullString()
		if err != nil {
			break
		}
		res.Raw[k] = binreader.DecodeLatin1([]byte(v))
	}
	applyGSCommonFields(res)

	// Players
	if !req.SkipPlayers {
		if playerBody, err := sendGS2([3]byte{0x00, 0xff, 0x00}); err == nil {
			units := parseGSFieldData(binreader.New(playerBody))
			for _, u := range units {
				res.Players = append(res.Players, mapToPlayer(u))
			}
		}
	}
	if n, ok := asInt(res.Raw["numplayers"]); ok {
		res.NumPlayers = n
	} else {
		res.NumPlayers = len(res.Players)
	}

	// Teams
	if teamBody, err := sendGS2([3]byte{0x00, 0x00, 0xff}); err == nil {
		res.Raw["teams"] = parseGSFieldData(binreader.New(teamBody))
	}

	// America's Army 1 & 2 embed Unreal 2 color codes.
	if res.Raw["gamename"] == "armygame" && !req.KeepColors {
		res.Name = StripUnrealColors(res.Name)
		res.Map = StripUnrealColors(res.Map)
		for k, v := range res.Raw {
			if s, ok := v.(string); ok {
				res.Raw[k] = StripUnrealColors(s)
			}
		}
		for i := range res.Players {
			res.Players[i].Name = StripUnrealColors(res.Players[i].Name)
		}
	}

	res.Ping = maxRTT
	return res, nil
}

// GameSpy3Protocol implements the GameSpy v3 UDP query protocol, including
// challenge negotiation and splitnum\0 multi-packet assembly.
type GameSpy3Protocol struct{}

// Name returns "gamespy3".
func (p *GameSpy3Protocol) Name() string { return "gamespy3" }

// Query executes the GameSpy v3 challenge and full-status exchange.
func (p *GameSpy3Protocol) Query(ctx context.Context, req *Request) (*Result, error) {
	port := req.Port
	if port == 0 {
		port = 25565
	}
	rCopy := *req
	rCopy.Port = port

	sess, err := netutil.DialUDP(ctx, rCopy.TargetAddr())
	if err != nil {
		return nil, err
	}
	defer sess.Close()

	const sessionID uint32 = 1

	// Step 1: Challenge request (0x09)
	chalPkt := make([]byte, 7)
	chalPkt[0] = 0xfe
	chalPkt[1] = 0xfd
	chalPkt[2] = 0x09
	binary.BigEndian.PutUint32(chalPkt[3:7], sessionID)

	var (
		hasChallenge bool
		challengeVal int32
		maxRTT       int64
	)

	rtt, err := sess.Exchange(ctx, chalPkt, rCopy.SocketTimeout, func(resp []byte) (bool, error) {
		r := binreader.New(resp)
		r.SetOrder(binary.BigEndian)
		t, err := r.Uint8()
		if err != nil || t != 0x09 {
			return false, nil
		}
		sid, err := r.Uint32()
		if err != nil || sid != sessionID {
			return false, nil
		}
		chalStr, _ := r.NullString()
		chalStr = strings.TrimSpace(chalStr)
		if chalStr != "" {
			if n, err := strconv.ParseInt(chalStr, 10, 32); err == nil {
				challengeVal = int32(n)
				hasChallenge = true
			}
		}
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	maxRTT = rtt.Milliseconds()

	// Step 2: Status request (0x00) with optional challenge and full info/player/team flags.
	var statusReq bytes.Buffer
	statusReq.Write([]byte{0xfe, 0xfd, 0x00})
	_ = binary.Write(&statusReq, binary.BigEndian, sessionID)
	if hasChallenge {
		_ = binary.Write(&statusReq, binary.BigEndian, challengeVal)
	}
	statusReq.Write([]byte{0xff, 0xff, 0xff, 0x01})

	packets := map[int][]byte{}
	numPackets := 0

	rtt2, err := sess.Exchange(ctx, statusReq.Bytes(), rCopy.SocketTimeout, func(resp []byte) (bool, error) {
		r := binreader.New(resp)
		r.SetOrder(binary.BigEndian)
		t, err := r.Uint8()
		if err != nil || t != 0x00 {
			return false, nil
		}
		sid, err := r.Uint32()
		if err != nil || sid != sessionID {
			return false, nil
		}

		// Skip "splitnum\0" (9 bytes)
		if err := r.Skip(9); err != nil {
			return false, err
		}
		pktIDByte, err := r.Uint8()
		if err != nil {
			return false, err
		}
		last := (pktIDByte & 0x80) != 0
		pktID := int(pktIDByte & 0x7f)
		if last {
			numPackets = pktID + 1
		}
		// Secondary sub-packet byte
		if err := r.Skip(1); err != nil {
			return false, err
		}

		packets[pktID] = r.Rest()
		if numPackets == 0 || len(packets) < numPackets {
			return false, nil
		}
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	if rtt2.Milliseconds() > maxRTT {
		maxRTT = rtt2.Milliseconds()
	}

	var assembled bytes.Buffer
	for i := 0; i < numPackets; i++ {
		part, ok := packets[i]
		if !ok {
			return nil, fmt.Errorf("gamespy3: missing split packet #%d", i)
		}
		assembled.Write(part)
	}

	res := NewResult()
	res.Ping = maxRTT

	r := binreader.New(assembled.Bytes())
	for !r.Done() {
		k, err := r.NullString()
		if err != nil || k == "" {
			break
		}
		v, err := r.NullString()
		if err != nil {
			break
		}
		res.Raw[k] = binreader.DecodeLatin1([]byte(v))
	}
	applyGSCommonFields(res)

	// Field blocks (players, teams)
	if !r.Done() {
		players := parseGS3FieldBlock(r)
		for _, u := range players {
			res.Players = append(res.Players, mapToPlayer(u))
		}
	}
	if !r.Done() {
		res.Raw["teams"] = parseGS3FieldBlock(r)
	}

	if n, ok := asInt(res.Raw["numplayers"]); ok {
		res.NumPlayers = n
	} else {
		res.NumPlayers = len(res.Players)
	}

	return res, nil
}

func applyGSCommonFields(res *Result) {
	if v, ok := res.Raw["hostname"].(string); ok {
		res.Name = v
	}
	if v, ok := res.Raw["mapname"].(string); ok {
		res.Map = v
	}
	if v, ok := res.Raw["password"]; ok {
		res.Password = ParseBool(v)
	}
	if n, ok := asInt(res.Raw["maxplayers"]); ok {
		res.MaxPlayers = n
	}
	if n, ok := asInt(res.Raw["hostport"]); ok && n > 0 {
		res.GamePort = uint16(n)
	}
	if v, ok := res.Raw["gamever"].(string); ok {
		res.Version = v
	}
	if v, ok := res.Raw["version"].(string); ok && res.Version == "" {
		res.Version = v
	}
}

func parseGSFieldData(r *binreader.Reader) []map[string]string {
	if _, err := r.Uint8(); err != nil {
		return nil
	}
	count, err := r.Uint8()
	if err != nil {
		return nil
	}
	// Some servers omit the row count byte; ASCII field names start > 64.
	if count > 64 {
		_ = r.Skip(-1)
	}

	var fields []string
	for !r.Done() {
		f, err := r.NullString()
		if err != nil || f == "" {
			break
		}
		fields = append(fields, f)
	}
	if len(fields) == 0 {
		return nil
	}

	var units []map[string]string
	for !r.Done() {
		unit := map[string]string{}
		for i, rawKey := range fields {
			val, err := r.NullString()
			if err != nil || (val == "" && i == 0) {
				return units
			}
			key := strings.TrimSuffix(rawKey, "_")
			if key == "player" {
				key = "name"
			}
			unit[key] = binreader.DecodeLatin1([]byte(val))
		}
		units = append(units, unit)
	}
	return units
}

func parseGS3FieldBlock(r *binreader.Reader) []map[string]string {
	// Skip leading 0x00 or 0x01 marker if present.
	if b, err := r.Uint8(); err != nil {
		return nil
	} else if b > 1 {
		_ = r.Skip(-1)
	}

	var units []map[string]string
	for !r.Done() {
		fieldHeader, err := r.NullString()
		if err != nil || fieldHeader == "" {
			break
		}
		key := strings.TrimSuffix(fieldHeader, "_")
		if key == "player" {
			key = "name"
		}
		// Null byte before offset index
		offset, err := r.Uint8()
		if err != nil {
			break
		}
		idx := int(offset)
		for !r.Done() {
			val, err := r.NullString()
			if err != nil || val == "" {
				break
			}
			for len(units) <= idx {
				units = append(units, map[string]string{})
			}
			units[idx][key] = binreader.DecodeLatin1([]byte(val))
			idx++
		}
	}
	return units
}

func mapToPlayer(m map[string]string) Player {
	pl := Player{Name: m["name"]}
	if s, ok := m["score"]; ok {
		if n, err := strconv.Atoi(s); err == nil {
			pl.Score = IntPtr(n)
		}
	}
	if pStr, ok := m["ping"]; ok {
		if n, err := strconv.Atoi(pStr); err == nil {
			pl.Ping = IntPtr(n)
		}
	}
	if t, ok := m["team"]; ok && t != "" {
		pl.Team = t
	}
	return pl
}

func asInt(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int32:
		return int(x), true
	case uint16:
		return int(x), true
	case uint32:
		return int(x), true
	case float64:
		return int(x), true
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(x))
		return n, err == nil
	default:
		return 0, false
	}
}

var _ = errors.New
