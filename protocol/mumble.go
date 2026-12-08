package protocol

import (
	"context"
	"encoding/binary"
	"fmt"

	"github.com/Gasuge/go-gamedig/internal/binreader"
	"github.com/Gasuge/go-gamedig/internal/netutil"
)

// MumbleProtocol implements the Mumble UDP ping protocol ("mumbleping").
//
// Wire format:
//   - Request  (12 bytes): 4 zero bytes + 8-byte ping ident
//   - Response (24 bytes): [uint32 BE version (major.minor.patch)] [8B ident]
//     [uint32 BE numPlayers] [uint32 BE maxPlayers] [uint32 BE allowedBandwidth]
type MumbleProtocol struct{}

func init() {
	Register(&MumbleProtocol{})
}

// Name returns "mumbleping".
func (p *MumbleProtocol) Name() string { return "mumbleping" }

// Query sends a 12-byte Mumble UDP ping packet and parses the 24-byte reply.
func (p *MumbleProtocol) Query(ctx context.Context, req *Request) (*Result, error) {
	port := req.Port
	if port == 0 {
		port = 64738
	}
	rCopy := *req
	rCopy.Port = port

	pingPkt := []byte{0, 0, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8}
	var body []byte

	rtt, err := netutil.UDPExchange(ctx, rCopy.TargetAddr(), pingPkt, rCopy.SocketTimeout, func(pkt []byte) (bool, error) {
		if len(pkt) < 24 {
			return false, nil
		}
		body = pkt
		return true, nil
	})
	if err != nil {
		return nil, err
	}

	r := binreader.New(body)
	r.SetOrder(binary.BigEndian)
	_ = r.Skip(1)
	major, _ := r.Uint8()
	minor, _ := r.Uint8()
	patch, _ := r.Uint8()
	_ = r.Skip(8) // ident
	numPlayers, _ := r.Uint32()
	maxPlayers, _ := r.Uint32()
	bandwidth, _ := r.Uint32()

	res := NewResult()
	res.Ping = rtt.Milliseconds()
	res.Version = fmt.Sprintf("%d.%d.%d", major, minor, patch)
	res.NumPlayers = int(numPlayers)
	res.MaxPlayers = int(maxPlayers)
	res.Raw["versionMajor"] = int(major)
	res.Raw["versionMinor"] = int(minor)
	res.Raw["versionPatch"] = int(patch)
	res.Raw["allowedbandwidth"] = bandwidth
	return res, nil
}
