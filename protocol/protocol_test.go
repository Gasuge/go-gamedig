package protocol

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Gasuge/go-gamedig/internal/binreader"
)

func startMockUDP(t *testing.T, handler func(pc net.PacketConn, addr net.Addr, pkt []byte)) uint16 {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket: %v", err)
	}
	t.Cleanup(func() { _ = pc.Close() })

	go func() {
		buf := make([]byte, 8192)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			pkt := make([]byte, n)
			copy(pkt, buf[:n])
			handler(pc, addr, pkt)
		}
	}()

	return uint16(pc.LocalAddr().(*net.UDPAddr).Port)
}

func testReq(port uint16) *Request {
	return &Request{
		Host:          "127.0.0.1",
		Address:       "127.0.0.1",
		Port:          port,
		SocketTimeout: time.Second,
	}
}

func TestValveSourceChallengePlayersRulesAndRustTags(t *testing.T) {
	challenge := []byte{0x12, 0x34, 0x56, 0x78}

	port := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		if len(pkt) < 5 {
			return
		}
		reqType := pkt[4]
		switch reqType {
		case 0x54: // A2S_INFO
			// Require challenge on first attempt.
			if len(pkt) == 25 { // header(4) + 0x54 + "Source Engine Query\0"(20)
				resp := append([]byte{0xff, 0xff, 0xff, 0xff, 0x41}, challenge...)
				_, _ = pc.WriteTo(resp, addr)
				return
			}
			var b bytes.Buffer
			_ = binary.Write(&b, binary.LittleEndian, int32(-1))
			b.WriteByte(0x49)
			b.WriteByte(17) // protocol
			b.WriteString("Rust Test Server\x00")
			b.WriteString("Procedural Map\x00")
			b.WriteString("rust\x00")
			b.WriteString("Rust\x00")
			_ = binary.Write(&b, binary.LittleEndian, uint16(0)) // AppID overridden by EDF 0x01
			b.WriteByte(5)                                       // players (overridden by cp142)
			b.WriteByte(10)                                      // maxplayers (overridden by mp200)
			b.WriteByte(0)                                       // bots
			b.WriteByte('d')                                     // dedicated
			b.WriteByte('l')                                     // linux
			b.WriteByte(0)                                       // no password
			b.WriteByte(1)                                       // VAC secure
			b.WriteString("2555\x00")
			b.WriteByte(0x80 | 0x20 | 0x01) // port + tags + gameID
			_ = binary.Write(&b, binary.LittleEndian, uint16(28015))
			b.WriteString("mp200,cp142,born170000\x00")
			_ = binary.Write(&b, binary.LittleEndian, uint64(appIDRust))
			_, _ = pc.WriteTo(b.Bytes(), addr)

		case 0x55: // A2S_PLAYER
			var b bytes.Buffer
			_ = binary.Write(&b, binary.LittleEndian, int32(-1))
			b.WriteByte(0x44)
			b.WriteByte(2) // count
			b.WriteByte(0)
			b.WriteString("Alice\x00")
			_ = binary.Write(&b, binary.LittleEndian, int32(150))
			_ = binary.Write(&b, binary.LittleEndian, float32(320.5))
			b.WriteByte(1)
			b.WriteString("Bob\x00")
			_ = binary.Write(&b, binary.LittleEndian, int32(42))
			_ = binary.Write(&b, binary.LittleEndian, float32(12.0))
			_, _ = pc.WriteTo(b.Bytes(), addr)

		case 0x56: // A2S_RULES
			var b bytes.Buffer
			_ = binary.Write(&b, binary.LittleEndian, int32(-1))
			b.WriteByte(0x45)
			_ = binary.Write(&b, binary.LittleEndian, uint16(1))
			b.WriteString("worldsize\x00")
			b.WriteString("4000\x00")
			_, _ = pc.WriteTo(b.Bytes(), addr)
		}
	})

	req := testReq(port)
	req.RequestRules = true
	p, _ := Get("valve")
	res, err := p.Query(context.Background(), req)
	if err != nil {
		t.Fatalf("valve query failed: %v", err)
	}
	if res.Name != "Rust Test Server" || res.NumPlayers != 142 || res.MaxPlayers != 200 || res.GamePort != 28015 {
		t.Fatalf("unexpected valve result: %+v", res)
	}
	if len(res.Players) != 2 || res.Players[0].Name != "Alice" || *res.Players[0].Score != 150 {
		t.Fatalf("unexpected players: %+v", res.Players)
	}
	rules, _ := res.Raw["rules"].(map[string]string)
	if rules["worldsize"] != "4000" {
		t.Fatalf("unexpected rules: %v", rules)
	}
}

func TestValveCompressedSplitPacketsAndGoldSrc(t *testing.T) {
	compBytes, err := hex.DecodeString("425a68393141592653595c49e93b000021ff88f00020404000504009200400bf07dc0000400000a0004113d50d3d2621a7a99323350a0000000194d68f75c8d445f285aad6490e5da400bd7da55b98b7db4f04a85aa8c22f87d1b9e5c17110ac1f8bb9229c28482e24f49d80")
	if err != nil {
		t.Fatalf("hex decode: %v", err)
	}

	splitPort := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		if len(pkt) < 5 {
			return
		}
		if pkt[4] == 0x54 {
			mid := len(compBytes) / 2
			// Packet 0 with compression bit 0x80000000
			var p0 bytes.Buffer
			_ = binary.Write(&p0, binary.LittleEndian, int32(-2))
			_ = binary.Write(&p0, binary.LittleEndian, uint32(0x80000001))
			p0.WriteByte(2) // total
			p0.WriteByte(0) // number
			_ = binary.Write(&p0, binary.LittleEndian, uint16(1248))
			_ = binary.Write(&p0, binary.LittleEndian, uint32(68))
			_ = binary.Write(&p0, binary.LittleEndian, uint32(0x32965027))
			p0.Write(compBytes[:mid])
			_, _ = pc.WriteTo(p0.Bytes(), addr)

			// Packet 1
			var p1 bytes.Buffer
			_ = binary.Write(&p1, binary.LittleEndian, int32(-2))
			_ = binary.Write(&p1, binary.LittleEndian, uint32(0x80000001))
			p1.WriteByte(2)
			p1.WriteByte(1)
			_ = binary.Write(&p1, binary.LittleEndian, uint16(1248))
			p1.Write(compBytes[mid:])
			_, _ = pc.WriteTo(p1.Bytes(), addr)
		}
	})

	req := testReq(splitPort)
	req.SkipPlayers = true
	p, _ := Get("valve")
	res, err := p.Query(context.Background(), req)
	if err != nil {
		t.Fatalf("compressed split valve query failed: %v", err)
	}
	if res.Name != "Compressed TF2" || res.Map != "cp_badlands" {
		t.Fatalf("unexpected compressed split result: %+v", res)
	}

	// GoldSrc 0x6D response
	gsPort := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		if strings.Contains(string(pkt), "details") {
			var b bytes.Buffer
			_ = binary.Write(&b, binary.LittleEndian, int32(-1))
			b.WriteByte(0x6D)
			b.WriteString("127.0.0.1:27015\x00")
			b.WriteString("Classic CS 1.6\x00")
			b.WriteString("de_dust2\x00")
			b.WriteString("cstrike\x00")
			b.WriteString("Counter-Strike\x00")
			b.WriteByte(14)  // players
			b.WriteByte(32)  // maxplayers
			b.WriteByte(48)  // protocol
			b.WriteByte('d') // listen type
			b.WriteByte('l') // env
			b.WriteByte(1)   // password
			b.WriteByte(0)   // ismod
			_, _ = pc.WriteTo(b.Bytes(), addr)
		}
	})
	gsReq := testReq(gsPort)
	gsReq.SkipPlayers = true
	gp, _ := Get("goldsrc")
	gsRes, err := gp.Query(context.Background(), gsReq)
	if err != nil {
		t.Fatalf("goldsrc query failed: %v", err)
	}
	if gsRes.Name != "Classic CS 1.6" || !gsRes.Password || gsRes.MaxPlayers != 32 {
		t.Fatalf("unexpected goldsrc result: %+v", gsRes)
	}
}

func TestMinecraftJavaBedrockAndMeta(t *testing.T) {
	// Mock Minecraft Java TCP server
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				// Read Handshake + Status Request
				if _, _, err := readMCPacket(c); err != nil {
					return
				}
				if _, _, err := readMCPacket(c); err != nil {
					return
				}
				statusObj := map[string]any{
					"version": map[string]any{"name": "Paper 1.21.4"},
					"players": map[string]any{
						"max":    100,
						"online": 42,
						"sample": []map[string]any{{"name": "§aSteve", "id": "123"}},
					},
					"description": map[string]any{
						"text": "§bWelcome ",
						"extra": []any{
							map[string]any{"text": "§ePlayers!"},
						},
					},
				}
				rawJSON, _ := json.Marshal(statusObj)
				var payload bytes.Buffer
				payload.Write(binreader.EncodeVarInt(int32(len(rawJSON))))
				payload.Write(rawJSON)
				_, _ = c.Write(buildMCPacket(0x00, payload.Bytes()))

				// Handle Ping (0x01)
				if pid, pingPayload, err := readMCPacket(c); err == nil && pid == 0x01 {
					_, _ = c.Write(buildMCPacket(0x01, pingPayload))
				}
			}(conn)
		}
	}()

	tcpPort := uint16(ln.Addr().(*net.TCPAddr).Port)
	javaProto, _ := Get("minecraftvanilla")
	jRes, err := javaProto.Query(context.Background(), testReq(tcpPort))
	if err != nil {
		t.Fatalf("minecraftvanilla failed: %v", err)
	}
	if jRes.Name != "Welcome Players!" || jRes.NumPlayers != 42 || jRes.MaxPlayers != 100 || jRes.Version != "Paper 1.21.4" {
		t.Fatalf("unexpected minecraftvanilla result: %+v", jRes)
	}
	if len(jRes.Players) != 1 || jRes.Players[0].Name != "Steve" {
		t.Fatalf("unexpected players: %+v", jRes.Players)
	}

	// Mock Minecraft Bedrock UDP server
	bedrockPort := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		if len(pkt) < 33 || pkt[0] != 0x01 {
			return
		}
		status := "MCPE;§6Bedrock Survival;685;1.21.2;18;50;12345;SurvivalWorld;Survival;1;19132;19133"
		var b bytes.Buffer
		b.WriteByte(0x1c)
		b.Write(bedrockPingNonce)
		b.Write(make([]byte, 8))
		b.Write(raknetMagic)
		_ = binary.Write(&b, binary.BigEndian, uint16(len(status)))
		b.WriteString(status)
		_, _ = pc.WriteTo(b.Bytes(), addr)
	})

	bedrockProto, _ := Get("minecraftbedrock")
	bRes, err := bedrockProto.Query(context.Background(), testReq(bedrockPort))
	if err != nil {
		t.Fatalf("minecraftbedrock failed: %v", err)
	}
	if bRes.Name != "Bedrock Survival" || bRes.Map != "SurvivalWorld" || bRes.NumPlayers != 18 || bRes.MaxPlayers != 50 {
		t.Fatalf("unexpected minecraftbedrock result: %+v", bRes)
	}

	// Unified "minecraft" meta-protocol on the TCP port (skipSRV)
	metaProto, _ := Get("minecraft")
	mReq := testReq(tcpPort)
	mReq.Extra = map[string]string{"skipSRV": "true"}
	mRes, err := metaProto.Query(context.Background(), mReq)
	if err != nil {
		t.Fatalf("minecraft meta failed: %v", err)
	}
	if mRes.Name != "Welcome Players!" || mRes.NumPlayers != 42 {
		t.Fatalf("unexpected minecraft meta result: %+v", mRes)
	}
}

func TestQuakeFamilyProtocols(t *testing.T) {
	// Quake 1
	q1Port := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		if bytes.HasPrefix(pkt, []byte("\xff\xff\xff\xffstatus")) {
			resp := "\xff\xff\xff\xffn\\hostname\\QuakeWorld\\mapname\\dm4\\maxclients\\16\\*version\\2.40\n1 25 120 35 \"Ranger\" \"base\" 4 13\n"
			_, _ = pc.WriteTo([]byte(resp), addr)
		}
	})
	q1, _ := Get("quake1")
	r1, err := q1.Query(context.Background(), testReq(q1Port))
	if err != nil || r1.Name != "QuakeWorld" || r1.Version != "2.40" || len(r1.Players) != 1 || r1.Players[0].Name != "Ranger" {
		t.Fatalf("quake1 failed: res=%+v err=%v", r1, err)
	}

	// Quake 2
	q2Port := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		resp := "\xff\xff\xff\xffprint\n\\hostname\\Q2 Deathmatch\\mapname\\q2dm1\\maxclients\\24\\version\\3.20\n10 50 \"Bitterman\"\n5 0 \"Bot\"\n"
		_, _ = pc.WriteTo([]byte(resp), addr)
	})
	q2, _ := Get("quake2")
	r2, err := q2.Query(context.Background(), testReq(q2Port))
	if err != nil || r2.Name != "Q2 Deathmatch" || len(r2.Players) != 1 || len(r2.Bots) != 1 {
		t.Fatalf("quake2 failed: res=%+v err=%v", r2, err)
	}

	// Quake 3 (color stripping + KeepColors)
	q3Port := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		if bytes.HasPrefix(pkt, []byte("\xff\xff\xff\xffgetstatus")) {
			resp := "\xff\xff\xff\xffstatusResponse\n\\sv_hostname\\^1Red ^2Arena\\mapname\\q3dm17\\sv_maxclients\\12\\g_needpass\\1\n12 40 \"^3Visor\"\n"
			_, _ = pc.WriteTo([]byte(resp), addr)
		}
	})
	q3, _ := Get("quake3")
	r3, err := q3.Query(context.Background(), testReq(q3Port))
	if err != nil || r3.Name != "Red Arena" || !r3.Password || r3.Players[0].Name != "Visor" {
		t.Fatalf("quake3 failed: res=%+v err=%v", r3, err)
	}
	keepReq := testReq(q3Port)
	keepReq.KeepColors = true
	r3k, err := q3.Query(context.Background(), keepReq)
	if err != nil || r3k.Name != "^1Red ^2Arena" {
		t.Fatalf("quake3 KeepColors failed: res=%+v err=%v", r3k, err)
	}
}

func TestGameSpy123Protocols(t *testing.T) {
	// GameSpy 1 multi-packet + BF1942 off-by-one teams + stale player trim
	gs1Port := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		p1 := `\hostname\BF1942 Server\mapname\wake_island\gamename\bfield1942\maxplayers\64\numplayers\1\hostport\14567\queryid\9.1`
		p2 := `\teamname_0\Axis\teamname_1\Allies\player_0\Rommel\score_0\30\ping_0\45\team_0\1\player_1\StaleGhost\score_1\0\ping_1\0\team_1\2\final\\queryid\9.2`
		_, _ = pc.WriteTo([]byte(p1), addr)
		_, _ = pc.WriteTo([]byte(p2), addr)
	})
	gs1, _ := Get("gamespy1")
	r1, err := gs1.Query(context.Background(), testReq(gs1Port))
	if err != nil {
		t.Fatalf("gamespy1 failed: %v", err)
	}
	if r1.Name != "BF1942 Server" || r1.GamePort != 14567 || len(r1.Players) != 1 || r1.Players[0].Team != "Axis" {
		t.Fatalf("unexpected gamespy1 result: %+v", r1)
	}

	// GameSpy 2
	gs2Port := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		if len(pkt) < 10 {
			return
		}
		var b bytes.Buffer
		b.WriteByte(0)
		_ = binary.Write(&b, binary.BigEndian, uint32(1))
		switch {
		case pkt[7] == 0xff:
			b.WriteString("hostname\x00GS2 Arena\x00mapname\x00dm_map\x00maxplayers\x0016\x00numplayers\x001\x00\x00")
		case pkt[8] == 0xff:
			b.WriteByte(0)
			b.WriteByte(1) // row count
			b.WriteString("player_\x00score_\x00ping_\x00\x00")
			b.WriteString("Neo\x0055\x0018\x00")
		case pkt[9] == 0xff:
			b.WriteByte(0)
			b.WriteByte(0)
		}
		_, _ = pc.WriteTo(b.Bytes(), addr)
	})
	gs2, _ := Get("gamespy2")
	r2, err := gs2.Query(context.Background(), testReq(gs2Port))
	if err != nil {
		t.Fatalf("gamespy2 failed: %v", err)
	}
	if r2.Name != "GS2 Arena" || len(r2.Players) != 1 || r2.Players[0].Name != "Neo" {
		t.Fatalf("unexpected gamespy2 result: %+v", r2)
	}

	// GameSpy 3 with challenge + splitnum
	gs3Port := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		if len(pkt) < 7 {
			return
		}
		switch pkt[2] {
		case 0x09:
			var b bytes.Buffer
			b.WriteByte(0x09)
			b.Write(pkt[3:7])
			b.WriteString("123456\x00")
			_, _ = pc.WriteTo(b.Bytes(), addr)
		case 0x00:
			var b bytes.Buffer
			b.WriteByte(0x00)
			b.Write(pkt[3:7])
			b.WriteString("splitnum\x00")
			b.WriteByte(0x80) // packet 0, last flag
			b.WriteByte(0x00)
			b.WriteString("hostname\x00GS3 Server\x00mapname\x00karkand\x00maxplayers\x0064\x00numplayers\x001\x00\x00")
			b.WriteByte(0x01)
			b.WriteString("player_\x00")
			b.WriteByte(0)
			b.WriteString("PlayerOne\x00\x00")
			b.WriteString("score_\x00")
			b.WriteByte(0)
			b.WriteString("100\x00\x00\x00")
			_, _ = pc.WriteTo(b.Bytes(), addr)
		}
	})
	gs3, _ := Get("gamespy3")
	r3, err := gs3.Query(context.Background(), testReq(gs3Port))
	if err != nil {
		t.Fatalf("gamespy3 failed: %v", err)
	}
	if r3.Name != "GS3 Server" || r3.Map != "karkand" || len(r3.Players) != 1 || r3.Players[0].Name != "PlayerOne" {
		t.Fatalf("unexpected gamespy3 result: %+v", r3)
	}
}

var _ = io.EOF
var _ = httptest.NewServer
var _ = http.StatusOK
var _ = strconv.Itoa
