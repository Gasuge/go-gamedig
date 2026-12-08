package protocol

import (
	"context"
	"errors"
	"net"
	"sync"

	"github.com/Gasuge/go-gamedig/internal/netutil"
)

// MinecraftProtocol is the unified Minecraft meta-protocol matching node-gamedig.
// It resolves _minecraft._tcp SRV records (when querying a hostname without an
// explicit non-default port) and concurrently probes Java SLP, GameSpy3 Query,
// and Bedrock RakNet, merging the richest available fields.
type MinecraftProtocol struct{}

func init() {
	Register(&MinecraftProtocol{})
}

// Name returns "minecraft".
func (p *MinecraftProtocol) Name() string {
	return "minecraft"
}

// Query concurrently executes minecraftvanilla, gamespy3, and minecraftbedrock
// and merges their results.
func (p *MinecraftProtocol) Query(ctx context.Context, req *Request) (*Result, error) {
	baseReq := *req
	if baseReq.Port == 0 {
		baseReq.Port = 25565
	}

	// Attempt _minecraft._tcp SRV resolution when querying by domain name.
	if net.ParseIP(baseReq.Host) == nil && baseReq.Extra["skipSRV"] != "true" {
		if srvHost, srvPort, ok := netutil.LookupSRV(ctx, "minecraft", "tcp", baseReq.Host); ok {
			if resolvedIP, err := netutil.ResolveHost(ctx, srvHost); err == nil {
				baseReq.Host = srvHost
				baseReq.Address = resolvedIP
				baseReq.Port = srvPort
			}
		}
	}

	var (
		wg          sync.WaitGroup
		vanillaRes  *Result
		gamespyRes  *Result
		bedrockRes  *Result
		javaProto   = &MinecraftJavaProtocol{}
		gs3Proto    = &GameSpy3Protocol{}
		bedrockPrto = &MinecraftBedrockProtocol{}
	)

	wg.Add(3)
	go func() {
		defer wg.Done()
		r, err := javaProto.Query(ctx, &baseReq)
		if err == nil {
			vanillaRes = r
		}
	}()
	go func() {
		defer wg.Done()
		gsReq := baseReq
		r, err := gs3Proto.Query(ctx, &gsReq)
		if err == nil {
			gamespyRes = r
		}
	}()
	go func() {
		defer wg.Done()
		bReq := baseReq
		r, err := bedrockPrto.Query(ctx, &bReq)
		if err == nil {
			bedrockRes = r
		}
	}()
	wg.Wait()

	if vanillaRes == nil && gamespyRes == nil && bedrockRes == nil {
		return nil, errors.New("minecraft: all query protocols (vanilla, gamespy3, bedrock) failed")
	}

	res := NewResult()
	if vanillaRes != nil {
		res.Raw["vanilla"] = vanillaRes
	}
	if gamespyRes != nil {
		res.Raw["gamespy"] = gamespyRes
	}
	if bedrockRes != nil {
		res.Raw["bedrock"] = bedrockRes
	}

	// Merge in ascending order of richness: Bedrock -> Vanilla Java -> GameSpy3.
	if bedrockRes != nil {
		res.Name = bedrockRes.Name
		res.Map = bedrockRes.Map
		res.Version = bedrockRes.Version
		res.NumPlayers = bedrockRes.NumPlayers
		res.MaxPlayers = bedrockRes.MaxPlayers
		if len(bedrockRes.Players) > 0 {
			res.Players = bedrockRes.Players
		}
		res.Ping = bedrockRes.Ping
	}
	if vanillaRes != nil {
		if vanillaRes.Name != "" {
			res.Name = vanillaRes.Name
		}
		if vanillaRes.Version != "" {
			res.Version = vanillaRes.Version
		}
		if vanillaRes.NumPlayers > 0 || res.NumPlayers == 0 {
			res.NumPlayers = vanillaRes.NumPlayers
		}
		if vanillaRes.MaxPlayers > 0 {
			res.MaxPlayers = vanillaRes.MaxPlayers
		}
		if len(vanillaRes.Players) > 0 {
			res.Players = vanillaRes.Players
		}
		if vanillaRes.Ping > 0 {
			res.Ping = vanillaRes.Ping
		}
	}
	if gamespyRes != nil {
		if gamespyRes.Name != "" {
			res.Name = gamespyRes.Name
		}
		if gamespyRes.Map != "" {
			res.Map = gamespyRes.Map
		}
		if gamespyRes.Version != "" {
			res.Version = gamespyRes.Version
		}
		if gamespyRes.NumPlayers > 0 {
			res.NumPlayers = gamespyRes.NumPlayers
		}
		if gamespyRes.MaxPlayers > 0 {
			res.MaxPlayers = gamespyRes.MaxPlayers
		}
		if len(gamespyRes.Players) > 0 {
			res.Players = gamespyRes.Players
		}
		if gamespyRes.Ping > 0 && res.Ping == 0 {
			res.Ping = gamespyRes.Ping
		}
	}

	return res, nil
}
