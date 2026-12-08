package netutil

import (
	"context"
	"net"
	"testing"
	"time"
)

func TestResolveHostLiteralIP(t *testing.T) {
	ip, err := ResolveHost(context.Background(), "127.0.0.1")
	if err != nil {
		t.Fatalf("ResolveHost failed: %v", err)
	}
	if ip != "127.0.0.1" {
		t.Fatalf("got %q, want 127.0.0.1", ip)
	}
	if _, err := ResolveHost(context.Background(), ""); err == nil {
		t.Fatal("expected error for empty host")
	}
}

func TestUDPExchangeAndMultiPacket(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket: %v", err)
	}
	defer pc.Close()

	go func() {
		buf := make([]byte, 128)
		for {
			n, addr, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			msg := string(buf[:n])
			if msg == "PING1" {
				_, _ = pc.WriteTo([]byte("PART1"), addr)
				_, _ = pc.WriteTo([]byte("PART2"), addr)
			} else if msg == "PING2" {
				_, _ = pc.WriteTo([]byte("PONG2"), addr)
			}
		}
	}()

	sess, err := DialUDP(context.Background(), pc.LocalAddr().String())
	if err != nil {
		t.Fatalf("DialUDP: %v", err)
	}
	defer sess.Close()

	var parts []string
	rtt, err := sess.Exchange(context.Background(), []byte("PING1"), time.Second, func(pkt []byte) (bool, error) {
		parts = append(parts, string(pkt))
		return len(parts) == 2, nil
	})
	if err != nil {
		t.Fatalf("Exchange 1 failed: %v", err)
	}
	if rtt < 0 || len(parts) != 2 {
		t.Fatalf("unexpected rtt=%v parts=%v", rtt, parts)
	}

	var reply2 string
	_, err = sess.Exchange(context.Background(), []byte("PING2"), time.Second, func(pkt []byte) (bool, error) {
		reply2 = string(pkt)
		return true, nil
	})
	if err != nil || reply2 != "PONG2" {
		t.Fatalf("Exchange 2 = (%q, %v), want PONG2", reply2, err)
	}
}

func TestUDPExchangeTimeoutAndCancel(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket: %v", err)
	}
	defer pc.Close()

	_, err = UDPExchange(context.Background(), pc.LocalAddr().String(), []byte("NO_REPLY"), 50*time.Millisecond, func(pkt []byte) (bool, error) {
		return true, nil
	})
	if err == nil {
		t.Fatal("expected timeout error")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = UDPExchange(ctx, pc.LocalAddr().String(), []byte("CANCELED"), time.Second, func(pkt []byte) (bool, error) {
		return true, nil
	})
	if err == nil {
		t.Fatal("expected cancellation error")
	}
}

func TestTCPDial(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	defer ln.Close()

	go func() {
		conn, err := ln.Accept()
		if err == nil {
			_ = conn.Close()
		}
	}()

	conn, rtt, err := TCPDial(context.Background(), ln.Addr().String(), time.Second)
	if err != nil {
		t.Fatalf("TCPDial failed: %v", err)
	}
	_ = conn.Close()
	if rtt < 0 {
		t.Fatalf("unexpected negative rtt: %v", rtt)
	}
}
