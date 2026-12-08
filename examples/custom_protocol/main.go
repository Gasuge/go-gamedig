// Command custom_protocol demonstrates implementing and registering a custom
// query protocol and game definition, tested against an in-process UDP server.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"

	"github.com/Gasuge/go-gamedig"
	"github.com/Gasuge/go-gamedig/protocol"
)

// EchoStatusProtocol implements a minimal line-based UDP protocol:
// Request:  "STATUS"
// Response: "<name>|<map>|<players>/<max>"
type EchoStatusProtocol struct{}

func (p *EchoStatusProtocol) Name() string { return "echostatus" }

func (p *EchoStatusProtocol) Query(ctx context.Context, req *protocol.Request) (*protocol.Result, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "udp", req.TargetAddr())
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	if _, err := conn.Write([]byte("STATUS")); err != nil {
		return nil, err
	}

	buf := make([]byte, 1024)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, err
	}

	parts := strings.Split(string(buf[:n]), "|")
	if len(parts) != 3 {
		return nil, fmt.Errorf("unexpected response: %q", string(buf[:n]))
	}
	counts := strings.Split(parts[2], "/")
	cur, _ := strconv.Atoi(counts[0])
	max, _ := strconv.Atoi(counts[1])

	res := protocol.NewResult()
	res.Name = parts[0]
	res.Map = parts[1]
	res.NumPlayers = cur
	res.MaxPlayers = max
	return res, nil
}

func main() {
	// Register the custom protocol and a custom game definition.
	gamedig.RegisterProtocol("echostatus", &EchoStatusProtocol{})
	gamedig.RegisterGame(gamedig.GameDef{
		ID:       "mycustomgame",
		Name:     "My Custom Game",
		Protocol: "echostatus",
		Port:     9000,
	})

	// Spin up an in-process UDP mock server for demonstration.
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	defer pc.Close()

	go func() {
		buf := make([]byte, 64)
		n, addr, err := pc.ReadFrom(buf)
		if err == nil && string(buf[:n]) == "STATUS" {
			_, _ = pc.WriteTo([]byte("Custom Arena|dm_void|12/32"), addr)
		}
	}()

	udpAddr := pc.LocalAddr().(*net.UDPAddr)
	res, err := gamedig.Query(gamedig.QueryOptions{
		Type: "mycustomgame",
		Host: "127.0.0.1",
		Port: uint16(udpAddr.Port),
	})
	if err != nil {
		log.Fatal(err)
	}

	out, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(out))
}
