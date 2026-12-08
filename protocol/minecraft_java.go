package protocol

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/Gasuge/go-gamedig/internal/binreader"
	"github.com/Gasuge/go-gamedig/internal/netutil"
)

// MinecraftJavaProtocol implements the Minecraft Java Edition Server List Ping
// (SLP) protocol over TCP.
//
// Wire format reference: https://wiki.vg/Server_List_Ping
//   - Handshake packet (ID 0x00): protocolVersion(47), host, port, nextState(1)
//   - Status Request (ID 0x00, empty payload)
//   - Status Response (ID 0x00, VarInt-prefixed JSON payload)
type MinecraftJavaProtocol struct{}

func init() {
	Register(&MinecraftJavaProtocol{})
}

// Name returns "minecraftvanilla".
func (p *MinecraftJavaProtocol) Name() string {
	return "minecraftvanilla"
}

// Query performs a Java Edition Server List Ping against the target host/port.
func (p *MinecraftJavaProtocol) Query(ctx context.Context, req *Request) (*Result, error) {
	port := req.Port
	if port == 0 {
		port = 25565
	}
	rCopy := *req
	rCopy.Port = port

	conn, dialRTT, err := netutil.TCPDial(ctx, rCopy.TargetAddr(), rCopy.SocketTimeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	stopWatch := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now())
	})
	defer stopWatch()

	// Build Handshake (0x00) + Status Request (0x00).
	hostBytes := []byte(rCopy.Host)
	var hsPayload bytes.Buffer
	hsPayload.Write(binreader.EncodeVarInt(47))
	hsPayload.Write(binreader.EncodeVarInt(int32(len(hostBytes))))
	hsPayload.Write(hostBytes)
	_ = binary.Write(&hsPayload, binary.BigEndian, port)
	hsPayload.Write(binreader.EncodeVarInt(1))

	var out bytes.Buffer
	out.Write(buildMCPacket(0x00, hsPayload.Bytes()))
	out.Write(buildMCPacket(0x00, nil))

	if _, err := conn.Write(out.Bytes()); err != nil {
		return nil, fmt.Errorf("minecraftvanilla: write handshake: %w", err)
	}

	pktID, payload, err := readMCPacket(conn)
	if err != nil {
		return nil, fmt.Errorf("minecraftvanilla: read status: %w", err)
	}
	if pktID != 0x00 {
		return nil, fmt.Errorf("minecraftvanilla: unexpected packet id 0x%02x", pktID)
	}

	pr := binreader.New(payload)
	jsonStr, err := pr.VarIntString()
	if err != nil {
		return nil, fmt.Errorf("minecraftvanilla: decode status string: %w", err)
	}

	var status map[string]any
	if err := json.Unmarshal([]byte(jsonStr), &status); err != nil {
		return nil, fmt.Errorf("minecraftvanilla: parse status json: %w", err)
	}

	res := NewResult()
	res.Raw = status
	res.Ping = dialRTT.Milliseconds()

	if desc, ok := status["description"]; ok {
		motd := flattenMCDisc(desc)
		if !req.KeepColors {
			motd = StripMinecraftColors(motd)
		}
		res.Name = motd
	}

	if ver, ok := status["version"].(map[string]any); ok {
		if name, ok := ver["name"].(string); ok {
			if !req.KeepColors {
				name = StripMinecraftColors(name)
			}
			res.Version = name
		}
	}

	if playersObj, ok := status["players"].(map[string]any); ok {
		if maxP, ok := playersObj["max"].(float64); ok {
			res.MaxPlayers = int(maxP)
		}
		if onlineP, ok := playersObj["online"].(float64); ok {
			res.NumPlayers = int(onlineP)
		}
		if sample, ok := playersObj["sample"].([]any); ok {
			for _, item := range sample {
				m, ok := item.(map[string]any)
				if !ok {
					continue
				}
				name, _ := m["name"].(string)
				if !req.KeepColors {
					name = StripMinecraftColors(name)
				}
				res.Players = append(res.Players, Player{
					Name: name,
					Raw:  m,
				})
			}
		}
	}

	// Best-effort SLP Ping packet (0x01) for precise RTT measurement.
	var pingBuf bytes.Buffer
	_ = binary.Write(&pingBuf, binary.BigEndian, time.Now().UnixMilli())
	pingStart := time.Now()
	if _, err := conn.Write(buildMCPacket(0x01, pingBuf.Bytes())); err == nil {
		if pid, _, err := readMCPacket(conn); err == nil && pid == 0x01 {
			res.Ping = time.Since(pingStart).Milliseconds()
		}
	}

	return res, nil
}

func buildMCPacket(id int32, payload []byte) []byte {
	idBytes := binreader.EncodeVarInt(id)
	length := len(idBytes) + len(payload)
	lenBytes := binreader.EncodeVarInt(int32(length))
	out := make([]byte, 0, len(lenBytes)+length)
	out = append(out, lenBytes...)
	out = append(out, idBytes...)
	out = append(out, payload...)
	return out
}

func readMCPacket(conn net.Conn) (int32, []byte, error) {
	length, err := readVarIntFromConn(conn)
	if err != nil {
		return 0, nil, err
	}
	if length <= 0 || length > 4*1024*1024 {
		return 0, nil, fmt.Errorf("invalid packet length %d", length)
	}
	buf := make([]byte, length)
	if _, err := io.ReadFull(conn, buf); err != nil {
		return 0, nil, err
	}
	r := binreader.New(buf)
	id, err := r.VarInt()
	if err != nil {
		return 0, nil, err
	}
	return id, r.Rest(), nil
}

func readVarIntFromConn(r io.Reader) (int32, error) {
	var numRead uint
	var result uint32
	b := make([]byte, 1)
	for {
		if _, err := io.ReadFull(r, b); err != nil {
			return 0, err
		}
		val := uint32(b[0] & 0x7F)
		result |= val << (7 * numRead)
		numRead++
		if numRead > 5 {
			return 0, errors.New("varint exceeds 5 bytes")
		}
		if b[0]&0x80 == 0 {
			break
		}
	}
	return int32(result), nil
}

// flattenMCDisc flattens a Minecraft JSON text component tree into plain text.
func flattenMCDisc(v any) string {
	switch node := v.(type) {
	case string:
		return node
	case map[string]any:
		var out string
		if text, ok := node["text"].(string); ok {
			out += text
		}
		if extra, ok := node["extra"].([]any); ok {
			for _, child := range extra {
				out += flattenMCDisc(child)
			}
		}
		return out
	case []any:
		var out string
		for _, child := range node {
			out += flattenMCDisc(child)
		}
		return out
	default:
		return ""
	}
}
