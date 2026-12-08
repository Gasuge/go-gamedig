package protocol

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUnreal2AndASEAndFiveM(t *testing.T) {
	// Unreal 2
	u2Port := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		if len(pkt) < 5 || pkt[0] != 0x79 {
			return
		}
		var b bytes.Buffer
		b.Write([]byte{0x80, 0, 0, 0, pkt[4]})
		switch pkt[4] {
		case 0:
			_ = binary.Write(&b, binary.LittleEndian, uint32(1))
			b.WriteString("127.0.0.1\x00")
			_ = binary.Write(&b, binary.LittleEndian, uint32(7777))
			_ = binary.Write(&b, binary.LittleEndian, uint32(7778))
			b.WriteByte(12)
			b.WriteString("UT2004 Arena\x00")
			b.WriteByte(10)
			b.WriteString("DM-Deck17\x00")
			b.WriteByte(10)
			b.WriteString("DeathMatch\x00")
			_ = binary.Write(&b, binary.LittleEndian, uint32(1))
			_ = binary.Write(&b, binary.LittleEndian, uint32(16))
			_ = binary.Write(&b, binary.LittleEndian, uint32(0)) // ping
		case 1:
			b.WriteByte(13)
			b.WriteString("ServerVersion\x00")
			b.WriteByte(4)
			b.WriteString("3369\x00")
		case 2:
			_ = binary.Write(&b, binary.LittleEndian, uint32(101))
			b.WriteByte(5)
			b.WriteString("Gorge\x00")
			_ = binary.Write(&b, binary.LittleEndian, uint32(25))
			_ = binary.Write(&b, binary.LittleEndian, int32(12))
			_ = binary.Write(&b, binary.LittleEndian, uint32(999))
		}
		_, _ = pc.WriteTo(b.Bytes(), addr)
	})
	u2, _ := Get("unreal2")
	u2Res, err := u2.Query(context.Background(), testReq(u2Port))
	if err != nil {
		t.Fatalf("unreal2 failed: %v", err)
	}
	if u2Res.Name != "UT2004 Arena" || u2Res.Map != "DM-Deck17" || u2Res.Version != "3369" || len(u2Res.Players) != 1 {
		t.Fatalf("unexpected unreal2 result: %+v", u2Res)
	}

	// ASE
	aseStr := func(b *bytes.Buffer, s string) {
		b.WriteByte(byte(len(s) + 1))
		b.WriteString(s)
	}
	asePort := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		if string(pkt) != "s" {
			return
		}
		var b bytes.Buffer
		b.WriteString("EYE1")
		aseStr(&b, "mta")
		aseStr(&b, "22003")
		aseStr(&b, "MTA Freeroam")
		aseStr(&b, "freeroam")
		aseStr(&b, "San Andreas")
		aseStr(&b, "1.6")
		aseStr(&b, "0")
		aseStr(&b, "1")
		aseStr(&b, "128")
		aseStr(&b, "fps")
		aseStr(&b, "60")
		b.WriteByte(1) // empty KV terminator (len-1 == 0)
		// Player with flags: name(1) | score(8) | ping(16)
		b.WriteByte(1 | 8 | 16)
		aseStr(&b, "CJ")
		aseStr(&b, "500")
		aseStr(&b, "32")
		_, _ = pc.WriteTo(b.Bytes(), addr)
	})
	aseP, _ := Get("ase")
	aseRes, err := aseP.Query(context.Background(), testReq(asePort))
	if err != nil || aseRes.Name != "MTA Freeroam" || len(aseRes.Players) != 1 || aseRes.Players[0].Name != "CJ" {
		t.Fatalf("ase failed: res=%+v err=%v", aseRes, err)
	}

	// FiveM (UDP + HTTP)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/info.json":
			_ = json.NewEncoder(w).Encode(map[string]any{"version": "FXServer-1.0"})
		case "/players.json":
			_ = json.NewEncoder(w).Encode([]map[string]any{{"name": "^2Trevor", "ping": 20}})
		}
	}))
	defer srv.Close()

	fmPort := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		if strings.Contains(string(pkt), "getinfo") {
			resp := "\xff\xff\xff\xffinfoResponse\n\\hostname\\^1FiveM RP\\mapname\\Los Santos\\sv_maxclients\\64\\clients\\1\n"
			_, _ = pc.WriteTo([]byte(resp), addr)
		}
	})
	fm, _ := Get("fivem")
	fmReq := testReq(fmPort)
	fmReq.Extra = map[string]string{"httpBase": srv.URL}
	fmRes, err := fm.Query(context.Background(), fmReq)
	if err != nil || fmRes.Name != "FiveM RP" || fmRes.Version != "FXServer-1.0" || len(fmRes.Players) != 1 || fmRes.Players[0].Name != "Trevor" {
		t.Fatalf("fivem failed: res=%+v err=%v", fmRes, err)
	}
}

func TestSAMPAndVCMP(t *testing.T) {
	writePStr4 := func(b *bytes.Buffer, s string) {
		_ = binary.Write(b, binary.LittleEndian, uint32(len(s)))
		b.WriteString(s)
	}
	writePStr1 := func(b *bytes.Buffer, s string) {
		b.WriteByte(byte(len(s)))
		b.WriteString(s)
	}

	sampPort := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		if len(pkt) < 11 || string(pkt[:4]) != "SAMP" {
			return
		}
		var b bytes.Buffer
		b.Write(pkt[:11])
		switch pkt[10] {
		case 'i':
			b.WriteByte(0)
			_ = binary.Write(&b, binary.LittleEndian, uint16(1))
			_ = binary.Write(&b, binary.LittleEndian, uint16(200))
			writePStr4(&b, "LS Roleplay")
			writePStr4(&b, "Roleplay")
			writePStr4(&b, "Los Santos")
		case 'r':
			_ = binary.Write(&b, binary.LittleEndian, uint16(1))
			writePStr1(&b, "version")
			writePStr1(&b, "0.3.7-R2")
		case 'd':
			_ = binary.Write(&b, binary.LittleEndian, uint16(1))
			b.WriteByte(7)
			writePStr1(&b, "Sweet")
			_ = binary.Write(&b, binary.LittleEndian, int32(99))
			_ = binary.Write(&b, binary.LittleEndian, uint32(28))
		}
		_, _ = pc.WriteTo(b.Bytes(), addr)
	})
	sp, _ := Get("samp")
	sRes, err := sp.Query(context.Background(), testReq(sampPort))
	if err != nil || sRes.Name != "LS Roleplay" || sRes.Version != "0.3.7-R2" || len(sRes.Players) != 1 || sRes.Players[0].Name != "Sweet" {
		t.Fatalf("samp failed: res=%+v err=%v", sRes, err)
	}

	// VC-MP
	vcPort := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		if len(pkt) < 11 || string(pkt[:4]) != "VCMP" {
			return
		}
		var b bytes.Buffer
		b.WriteString("MP04")
		b.Write(pkt[4:11])
		switch pkt[10] {
		case 'i':
			b.Write([]byte("0.4.7\x00\x00\x00\x00\x00\x00\x00"))
			b.WriteByte(1)
			_ = binary.Write(&b, binary.LittleEndian, uint16(1))
			_ = binary.Write(&b, binary.LittleEndian, uint16(100))
			writePStr4(&b, "Vice City DM")
			writePStr4(&b, "DM")
			writePStr4(&b, "Vice City")
		case 'c':
			_ = binary.Write(&b, binary.LittleEndian, uint16(1))
			writePStr1(&b, "Tommy")
			_ = binary.Write(&b, binary.LittleEndian, int32(15))
		}
		_, _ = pc.WriteTo(b.Bytes(), addr)
	})
	vp, _ := Get("vcmp")
	vRes, err := vp.Query(context.Background(), testReq(vcPort))
	if err != nil || vRes.Name != "Vice City DM" || !vRes.Password || len(vRes.Players) != 1 || vRes.Players[0].Name != "Tommy" {
		t.Fatalf("vcmp failed: res=%+v err=%v", vRes, err)
	}
}

func TestBattlefieldAndTeamSpeak3TCP(t *testing.T) {
	// Mock Battlefield Frostbite TCP server
	bfLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	t.Cleanup(func() { _ = bfLn.Close() })

	writeBFResp := func(c net.Conn, words ...string) {
		pkt := bfBuildPacket(words)
		binary.LittleEndian.PutUint32(pkt[0:4], 0x40000001)
		_, _ = c.Write(pkt)
	}

	go func() {
		for {
			conn, err := bfLn.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				for i := 0; i < 3; i++ {
					hdr := make([]byte, 8)
					if _, err := c.Read(hdr); err != nil {
						return
					}
					totalLen := binary.LittleEndian.Uint32(hdr[4:8])
					body := make([]byte, totalLen-8)
					_, _ = c.Read(body)
					switch {
					case bytes.Contains(body, []byte("serverInfo")):
						writeBFResp(c, "OK", "BF4 Conquest", "1", "64", "ConquestLarge0", "MP_Siege", "1", "2", "2", "400", "350", "800", "IN_GAME", "true", "true", "false")
					case bytes.Contains(body, []byte("version")):
						writeBFResp(c, "OK", "BF4", "179665")
					case bytes.Contains(body, []byte("listPlayers")):
						writeBFResp(c, "OK", "3", "name", "score", "ping", "1", "Recker", "1200", "30")
					}
				}
			}(conn)
		}
	}()

	bfProto, _ := Get("battlefield")
	bfRes, err := bfProto.Query(context.Background(), testReq(uint16(bfLn.Addr().(*net.TCPAddr).Port)))
	if err != nil || bfRes.Name != "BF4 Conquest" || bfRes.Version != "179665" || len(bfRes.Players) != 1 || bfRes.Players[0].Name != "Recker" {
		t.Fatalf("battlefield failed: res=%+v err=%v", bfRes, err)
	}

	// Mock TeamSpeak 3 ServerQuery TCP server
	tsLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	t.Cleanup(func() { _ = tsLn.Close() })

	go func() {
		for {
			conn, err := tsLn.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = c.Write([]byte("TS3\n\rWelcome to the TeamSpeak 3 ServerQuery interface\n\r"))
				buf := make([]byte, 1024)
				for {
					n, err := c.Read(buf)
					if err != nil {
						return
					}
					cmd := strings.TrimSpace(string(buf[:n]))
					switch {
					case strings.HasPrefix(cmd, "use "):
						_, _ = c.Write([]byte("\n\rerror id=0 msg=ok\n\r"))
					case cmd == "serverinfo":
						_, _ = c.Write([]byte("virtualserver_name=My\\sTS3\\sServer virtualserver_maxclients=32 virtualserver_version=3.13.7 virtualserver_flag_password=1\n\rerror id=0 msg=ok\n\r"))
					case cmd == "clientlist":
						_, _ = c.Write([]byte("clid=1 cid=1 client_nickname=Admin\\sUser client_type=0|clid=2 cid=1 client_nickname=serveradmin client_type=1\n\rerror id=0 msg=ok\n\r"))
					case strings.HasPrefix(cmd, "channellist"):
						_, _ = c.Write([]byte("cid=1 channel_name=Lobby\n\rerror id=0 msg=ok\n\r"))
					case cmd == "quit":
						return
					}
				}
			}(conn)
		}
	}()

	tsProto, _ := Get("teamspeak3")
	tsReq := testReq(9987)
	tsReq.Extra = map[string]string{
		"queryPort": string(rune(0)),
	}
	tsPort := tsLn.Addr().(*net.TCPAddr).Port
	tsReq.Extra = map[string]string{"queryPort": itoa(tsPort)}
	tsRes, err := tsProto.Query(context.Background(), tsReq)
	if err != nil || tsRes.Name != "My TS3 Server" || !tsRes.Password || len(tsRes.Players) != 1 || tsRes.Players[0].Name != "Admin User" {
		t.Fatalf("teamspeak3 failed: res=%+v err=%v", tsRes, err)
	}
}

func TestDoom3MumbleAndHTTPProtocols(t *testing.T) {
	// Doom 3
	d3Port := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		var b bytes.Buffer
		b.WriteString("\xff\xffinfoResponse\x00PiNGPoNg")
		_ = binary.Write(&b, binary.LittleEndian, uint32((1<<16)|3)) // 1.3
		b.WriteString("si_name\x00^2Mars City\x00si_map\x00maps/dm1.entities\x00si_maxplayers\x008\x00si_usepass\x001\x00\x00")
		b.WriteByte(0) // player 0
		_ = binary.Write(&b, binary.LittleEndian, uint16(45))
		_ = binary.Write(&b, binary.LittleEndian, uint32(15000))
		b.WriteString("^1Marine\x00")
		b.WriteByte(0x20) // end of players
		_ = binary.Write(&b, binary.LittleEndian, uint32(7))
		_, _ = pc.WriteTo(b.Bytes(), addr)
	})
	d3, _ := Get("doom3")
	d3Res, err := d3.Query(context.Background(), testReq(d3Port))
	if err != nil || d3Res.Name != "Mars City" || d3Res.Map != "dm1" || !d3Res.Password || len(d3Res.Players) != 1 || d3Res.Players[0].Name != "Marine" {
		t.Fatalf("doom3 failed: res=%+v err=%v", d3Res, err)
	}

	// Mumble Ping
	mPort := startMockUDP(t, func(pc net.PacketConn, addr net.Addr, pkt []byte) {
		resp := make([]byte, 24)
		resp[1], resp[2], resp[3] = 1, 5, 230
		binary.BigEndian.PutUint32(resp[12:16], 11)
		binary.BigEndian.PutUint32(resp[16:20], 100)
		binary.BigEndian.PutUint32(resp[20:24], 72000)
		_, _ = pc.WriteTo(resp, addr)
	})
	mp, _ := Get("mumbleping")
	mRes, err := mp.Query(context.Background(), testReq(mPort))
	if err != nil || mRes.Version != "1.5.230" || mRes.NumPlayers != 11 || mRes.MaxPlayers != 100 {
		t.Fatalf("mumbleping failed: res=%+v err=%v", mRes, err)
	}

	// Terraria TShock
	terrSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":        "200",
			"name":          "TShock World",
			"port":          7777,
			"playercount":   2,
			"maxplayers":    16,
			"world":         "Crimson Isle",
			"serverversion": "1.4.4.9",
			"players": []map[string]any{
				{"nickname": "Guide", "team": 1},
			},
		})
	}))
	defer terrSrv.Close()
	tp, _ := Get("terraria")
	tReq := testReq(7878)
	tReq.Extra = map[string]string{"httpBase": terrSrv.URL, "token": "secret"}
	tRes, err := tp.Query(context.Background(), tReq)
	if err != nil || tRes.Name != "TShock World" || tRes.Map != "Crimson Isle" || len(tRes.Players) != 1 {
		t.Fatalf("terraria failed: res=%+v err=%v", tRes, err)
	}

	// Palworld REST API
	palSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/api/info":
			_ = json.NewEncoder(w).Encode(map[string]any{"servername": "Pal Island", "version": "0.3.1"})
		case "/v1/api/players":
			_ = json.NewEncoder(w).Encode(map[string]any{"players": []map[string]any{{"name": "Tamer", "ping": 22}}})
		case "/v1/api/settings":
			_ = json.NewEncoder(w).Encode(map[string]any{"ServerPlayerMaxNum": 32})
		case "/v1/api/metrics":
			_ = json.NewEncoder(w).Encode(map[string]any{"currentplayernum": 1, "maxplayernum": 32})
		}
	}))
	defer palSrv.Close()
	pp, _ := Get("palworld")
	pReq := testReq(8212)
	pReq.Extra = map[string]string{"httpBase": palSrv.URL, "username": "admin", "password": "pw"}
	pRes, err := pp.Query(context.Background(), pReq)
	if err != nil || pRes.Name != "Pal Island" || pRes.Version != "0.3.1" || pRes.MaxPlayers != 32 || len(pRes.Players) != 1 {
		t.Fatalf("palworld failed: res=%+v err=%v", pRes, err)
	}

	// Discord Widget
	discSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"name":           "GameDig Community",
			"instant_invite": "https://discord.gg/example",
			"members": []map[string]any{
				{"username": "Gopher", "status": "online"},
			},
		})
	}))
	defer discSrv.Close()
	dp, _ := Get("discord")
	dReq := testReq(0)
	dReq.Extra = map[string]string{"guildId": "123456789", "apiBase": discSrv.URL}
	dRes, err := dp.Query(context.Background(), dReq)
	if err != nil || dRes.Name != "GameDig Community" || dRes.Connect != "https://discord.gg/example" || len(dRes.Players) != 1 {
		t.Fatalf("discord failed: res=%+v err=%v", dRes, err)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
