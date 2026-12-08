package gamedig

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Gasuge/go-gamedig/protocol"
)

func TestLookupAndAliases(t *testing.T) {
	cases := []struct {
		query  string
		wantID string
		proto  string
	}{
		{"minecraft", "minecraft", "minecraft"},
		{"mc", "minecraft", "minecraft"},
		{"tf2", "teamfortress2", "valve"},
		{"TF2", "teamfortress2", "valve"},
		{"cs2", "counterstrike2", "valve"},
		{"fivem", "gta5f", "fivem"},
		{"discord", "discord", "discord"},
	}

	for _, tc := range cases {
		def, ok := LookupGame(tc.query)
		if !ok {
			t.Fatalf("LookupGame(%q) returned false", tc.query)
		}
		if def.ID != tc.wantID || def.Protocol != tc.proto {
			t.Fatalf("LookupGame(%q) = (%s, %s), want (%s, %s)", tc.query, def.ID, def.Protocol, tc.wantID, tc.proto)
		}
	}

	if len(Games()) < 250 {
		t.Fatalf("expected >= 250 games, got %d", len(Games()))
	}
	if len(Protocols()) < 20 {
		t.Fatalf("expected >= 20 protocols, got %d", len(Protocols()))
	}
}

func TestValidationAndUnknownErrors(t *testing.T) {
	if _, err := Query(QueryOptions{}); !errors.Is(err, ErrInvalidOptions) {
		t.Fatalf("expected ErrInvalidOptions, got %v", err)
	}
	if _, err := Query(QueryOptions{Type: "does-not-exist", Host: "127.0.0.1"}); !errors.Is(err, ErrUnknownGame) {
		t.Fatalf("expected ErrUnknownGame, got %v", err)
	}
	if _, err := Query(QueryOptions{Type: "protocol-unknown", Host: "127.0.0.1"}); !errors.Is(err, ErrUnknownProtocol) {
		t.Fatalf("expected ErrUnknownProtocol, got %v", err)
	}
	if _, err := Query(QueryOptions{Type: "tf2"}); !errors.Is(err, ErrInvalidOptions) {
		t.Fatalf("expected ErrInvalidOptions for missing host, got %v", err)
	}
}

func TestQueryRetriesAndDirectProtocol(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket: %v", err)
	}
	defer pc.Close()

	var hits atomic.Int32
	go func() {
		buf := make([]byte, 256)
		for {
			_, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			// Drop the first attempt to verify MaxAttempts retry logic.
			if hits.Add(1) == 1 {
				continue
			}
			// Respond with Mumble 24-byte ping response.
			resp := make([]byte, 24)
			resp[1], resp[2], resp[3] = 1, 5, 230
			resp[15] = 7  // numPlayers
			resp[19] = 50 // maxPlayers
			_, _ = pc.WriteTo(resp, addr)
		}
	}()

	udpAddr := pc.LocalAddr().(*net.UDPAddr)
	res, err := Query(QueryOptions{
		Type:          "protocol-mumbleping",
		Host:          "127.0.0.1",
		Port:          uint16(udpAddr.Port),
		MaxAttempts:   2,
		SocketTimeout: 80 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("Query failed: %v", err)
	}
	if res.NumPlayers != 7 || res.MaxPlayers != 50 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.Connect == "" {
		t.Fatal("expected non-empty Connect field")
	}

	rawJSON, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if string(rawJSON) == "" {
		t.Fatal("unexpected empty json")
	}
}

func TestContextCancellationAndTimeout(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket: %v", err)
	}
	defer pc.Close()

	udpAddr := pc.LocalAddr().(*net.UDPAddr)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = QueryContext(ctx, QueryOptions{
		Type: "protocol-mumbleping",
		Host: "127.0.0.1",
		Port: uint16(udpAddr.Port),
	})
	if err == nil {
		t.Fatal("expected error on canceled context")
	}

	_, err = Query(QueryOptions{
		Type:           "protocol-mumbleping",
		Host:           "127.0.0.1",
		Port:           uint16(udpAddr.Port),
		SocketTimeout:  40 * time.Millisecond,
		AttemptTimeout: 40 * time.Millisecond,
	})
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("expected ErrTimeout, got %v", err)
	}
}

type stubProtocol struct{}

func (s *stubProtocol) Name() string { return "teststub" }
func (s *stubProtocol) Query(_ context.Context, req *protocol.Request) (*protocol.Result, error) {
	res := protocol.NewResult()
	res.Name = "Stub Server"
	res.GamePort = req.GamePort
	res.Raw["queryPort"] = req.Port
	return res, nil
}

func TestCustomProtocolAndPortOffset(t *testing.T) {
	RegisterProtocol("teststub", &stubProtocol{})
	RegisterGame(GameDef{
		ID:              "testoffsetgame",
		Name:            "Test Offset Game",
		Protocol:        "teststub",
		Port:            7777,
		PortQueryOffset: 100,
	})

	res, err := Query(QueryOptions{
		Type:    "testoffsetgame",
		Host:    "127.0.0.1",
		Address: "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("Query failed: %v", err)
	}
	if res.Raw["queryPort"] != uint16(7877) || res.GamePort != 7777 {
		t.Fatalf("unexpected port resolution: queryPort=%v gamePort=%d", res.Raw["queryPort"], res.GamePort)
	}

	resExact, err := Query(QueryOptions{
		Type:          "testoffsetgame",
		Host:          "127.0.0.1",
		Address:       "127.0.0.1",
		Port:          8000,
		GivenPortOnly: true,
	})
	if err != nil {
		t.Fatalf("Query GivenPortOnly failed: %v", err)
	}
	if resExact.Raw["queryPort"] != uint16(8000) {
		t.Fatalf("expected exact port 8000, got %v", resExact.Raw["queryPort"])
	}
}
