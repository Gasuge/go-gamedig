package protocol

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/Gasuge/go-gamedig/internal/binreader"
	"github.com/Gasuge/go-gamedig/internal/netutil"
)

var raknetMagic = []byte{
	0x00, 0xff, 0xff, 0x00,
	0xfe, 0xfe, 0xfe, 0xfe,
	0xfd, 0xfd, 0xfd, 0xfd,
	0x12, 0x34, 0x56, 0x78,
}

var bedrockPingNonce = []byte{0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88}

// MinecraftBedrockProtocol implements RakNet Unconnected Ping status queries for
// Minecraft Bedrock Edition servers over UDP.
//
// Wire format:
//   - Request:  0x01 | 8B timestamp/nonce | 16B RakNet magic | 8B client GUID
//   - Response: 0x1c | 8B nonce | 8B server GUID | 16B magic | uint16 BE len | semicolon-delimited UTF-8 status
type MinecraftBedrockProtocol struct{}

func init() {
	Register(&MinecraftBedrockProtocol{})
}

// Name returns "minecraftbedrock".
func (p *MinecraftBedrockProtocol) Name() string {
	return "minecraftbedrock"
}

// Query sends a RakNet Unconnected Ping and parses the Bedrock status string.
func (p *MinecraftBedrockProtocol) Query(ctx context.Context, req *Request) (*Result, error) {
	port := req.Port
	if port == 0 {
		port = 19132
	}
	rCopy := *req
	rCopy.Port = port

	var pkt bytes.Buffer
	pkt.WriteByte(0x01)
	pkt.Write(bedrockPingNonce)
	pkt.Write(raknetMagic)
	pkt.Write(make([]byte, 8)) // Client GUID

	res := NewResult()
	var parseErr error

	rtt, err := netutil.UDPExchange(ctx, rCopy.TargetAddr(), pkt.Bytes(), rCopy.SocketTimeout, func(resp []byte) (bool, error) {
		r := binreader.New(resp)
		r.SetOrder(binary.BigEndian)

		msgID, err := r.Uint8()
		if err != nil || msgID != 0x1c {
			return false, nil
		}
		nonce, err := r.Bytes(8)
		if err != nil || !bytes.Equal(nonce, bedrockPingNonce) {
			return false, nil
		}
		if err := r.Skip(8); err != nil { // server GUID
			return false, nil
		}
		magic, err := r.Bytes(16)
		if err != nil || !bytes.Equal(magic, raknetMagic) {
			return false, nil
		}
		statusLen, err := r.Uint16()
		if err != nil {
			parseErr = err
			return true, err
		}
		if r.Remaining() != int(statusLen) {
			parseErr = fmt.Errorf("minecraftbedrock: status length mismatch (%d != %d)", r.Remaining(), statusLen)
			return true, parseErr
		}

		parts := strings.Split(string(r.Rest()), ";")
		if len(parts) < 6 {
			parseErr = errors.New("minecraftbedrock: truncated status string")
			return true, parseErr
		}

		res.Raw["edition"] = parts[0]
		name := parts[1]
		if !req.KeepColors {
			name = StripMinecraftColors(name)
		}
		res.Name = name
		res.Raw["protocolVersion"] = parts[2]
		res.Raw["mcVersion"] = parts[3]
		res.Version = parts[3]
		if n, err := strconv.Atoi(parts[4]); err == nil {
			res.NumPlayers = n
		}
		if n, err := strconv.Atoi(parts[5]); err == nil {
			res.MaxPlayers = n
		}
		if len(parts) > 6 {
			res.Raw["serverId"] = parts[6]
		}
		if len(parts) > 7 {
			res.Map = parts[7]
		}
		if len(parts) > 8 {
			res.Raw["gameMode"] = parts[8]
		}
		if len(parts) > 9 {
			if n, err := strconv.Atoi(parts[9]); err == nil {
				res.Raw["nintendoOnly"] = n != 0
			}
		}
		if len(parts) > 10 {
			res.Raw["ipv4Port"] = parts[10]
		}
		if len(parts) > 11 {
			res.Raw["ipv6Port"] = parts[11]
		}
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	if parseErr != nil {
		return nil, parseErr
	}
	res.Ping = rtt.Milliseconds()
	return res, nil
}
