package main

import (
	"bytes"
	"encoding/json"
	"net"
	"strings"
	"testing"
)

func TestCLIVersionAndLists(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := run([]string{"--version"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "go-gamedig") {
		t.Fatalf("version failed: code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--list-protocols"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "valve") {
		t.Fatalf("list-protocols failed: code=%d out=%q", code, out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := run([]string{"--list-games"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "minecraft") {
		t.Fatalf("list-games failed: code=%d out=%q", code, out.String())
	}
}

func TestCLIMissingTypeAndSuccessQuery(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := run([]string{"127.0.0.1"}, &out, &errBuf); code != 2 {
		t.Fatalf("expected exit code 2 for missing --type, got %d", code)
	}

	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket: %v", err)
	}
	defer pc.Close()

	go func() {
		buf := make([]byte, 64)
		_, addr, err := pc.ReadFrom(buf)
		if err == nil {
			resp := make([]byte, 24)
			resp[1], resp[2], resp[3] = 1, 4, 230
			resp[15] = 3
			resp[19] = 16
			_, _ = pc.WriteTo(resp, addr)
		}
	}()

	out.Reset()
	errBuf.Reset()
	code := run([]string{"--type", "protocol-mumbleping", "--pretty", pc.LocalAddr().String()}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("CLI query failed: code=%d stderr=%q", code, errBuf.String())
	}

	var decoded map[string]any
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON stdout: %v\n%s", err, out.String())
	}
	if decoded["numplayers"] != float64(3) || decoded["maxplayers"] != float64(16) {
		t.Fatalf("unexpected decoded JSON: %v", decoded)
	}
}
