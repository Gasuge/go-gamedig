// Package netutil provides context-aware UDP, TCP, HTTP, and DNS helpers with
// round-trip time (RTT) measurement for game server query protocols.
package netutil

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

const maxUDPPacketSize = 65535

// EffectiveDeadline computes the earlier of ctx.Deadline() and time.Now().Add(timeout).
func EffectiveDeadline(ctx context.Context, timeout time.Duration) time.Time {
	if timeout <= 0 {
		timeout = 2 * time.Second
	}
	deadline := time.Now().Add(timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		return ctxDeadline
	}
	return deadline
}

// ResolveHost resolves a hostname to an IP string, preferring IPv4 addresses
// because many legacy game query protocols operate exclusively over IPv4.
// If host is already an IP address, it is returned unchanged.
func ResolveHost(ctx context.Context, host string) (string, error) {
	if host == "" {
		return "", errors.New("netutil: empty host")
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String(), nil
	}

	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return "", fmt.Errorf("netutil: resolve %q: %w", host, err)
	}
	if len(addrs) == 0 {
		return "", fmt.Errorf("netutil: no addresses found for %q", host)
	}

	for _, addr := range addrs {
		if v4 := addr.IP.To4(); v4 != nil {
			return v4.String(), nil
		}
	}
	return addrs[0].IP.String(), nil
}

// LookupSRV performs a DNS SRV lookup for _service._proto.name and returns the
// highest-priority target host and port.
func LookupSRV(ctx context.Context, service, proto, name string) (string, uint16, bool) {
	if net.ParseIP(name) != nil {
		return "", 0, false
	}
	_, records, err := net.DefaultResolver.LookupSRV(ctx, service, proto, name)
	if err != nil || len(records) == 0 {
		return "", 0, false
	}
	target := strings.TrimSuffix(records[0].Target, ".")
	if target == "" || records[0].Port == 0 {
		return "", 0, false
	}
	return target, records[0].Port, true
}

// UDPSession manages a connected UDP socket so multiple request/response
// exchanges (such as Valve A2S or GameSpy3 challenge handshakes) share the same
// local ephemeral source port.
type UDPSession struct {
	conn net.Conn
	buf  []byte
}

// DialUDP opens a connected UDP session to addr (host:port) respecting ctx.
func DialUDP(ctx context.Context, addr string) (*UDPSession, error) {
	var d net.Dialer
	conn, err := d.DialContext(ctx, "udp", addr)
	if err != nil {
		return nil, fmt.Errorf("netutil: udp dial %s: %w", addr, err)
	}
	return &UDPSession{
		conn: conn,
		buf:  make([]byte, maxUDPPacketSize),
	}, nil
}

// Close closes the underlying UDP socket.
func (s *UDPSession) Close() error {
	if s.conn != nil {
		return s.conn.Close()
	}
	return nil
}

// Exchange sends payload on the UDP session and reads incoming datagrams until
// onPacket returns done=true or a non-nil error. It returns the RTT measured
// from sending payload to receiving the first response packet.
func (s *UDPSession) Exchange(
	ctx context.Context,
	payload []byte,
	timeout time.Duration,
	onPacket func(pkt []byte) (done bool, err error),
) (time.Duration, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}

	deadline := EffectiveDeadline(ctx, timeout)
	if err := s.conn.SetDeadline(deadline); err != nil {
		return 0, fmt.Errorf("netutil: set udp deadline: %w", err)
	}

	// Watch for context cancellation so Read unblocks promptly when ctx cancels.
	stopWatch := context.AfterFunc(ctx, func() {
		_ = s.conn.SetDeadline(time.Now())
	})
	defer stopWatch()

	start := time.Now()
	if _, err := s.conn.Write(payload); err != nil {
		return 0, fmt.Errorf("netutil: udp write: %w", err)
	}

	var firstRTT time.Duration
	receivedAny := false

	for {
		n, err := s.conn.Read(s.buf)
		if err != nil {
			if ctx.Err() != nil {
				return firstRTT, ctx.Err()
			}
			return firstRTT, fmt.Errorf("netutil: udp read: %w", err)
		}
		if !receivedAny {
			firstRTT = time.Since(start)
			receivedAny = true
		}

		pkt := make([]byte, n)
		copy(pkt, s.buf[:n])

		done, cbErr := onPacket(pkt)
		if cbErr != nil {
			return firstRTT, cbErr
		}
		if done {
			return firstRTT, nil
		}
	}
}

// UDPExchange performs a single UDP request/response exchange on a fresh socket.
func UDPExchange(
	ctx context.Context,
	addr string,
	payload []byte,
	timeout time.Duration,
	onPacket func(pkt []byte) (done bool, err error),
) (time.Duration, error) {
	sess, err := DialUDP(ctx, addr)
	if err != nil {
		return 0, err
	}
	defer sess.Close()
	return sess.Exchange(ctx, payload, timeout, onPacket)
}

// TCPDial opens a TCP connection to addr within timeout/ctx and measures the
// TCP handshake RTT.
func TCPDial(ctx context.Context, addr string, timeout time.Duration) (net.Conn, time.Duration, error) {
	deadline := EffectiveDeadline(ctx, timeout)
	dialCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()

	var d net.Dialer
	start := time.Now()
	conn, err := d.DialContext(dialCtx, "tcp", addr)
	rtt := time.Since(start)
	if err != nil {
		return nil, 0, fmt.Errorf("netutil: tcp dial %s: %w", addr, err)
	}
	_ = conn.SetDeadline(deadline)
	return conn, rtt, nil
}

// HTTPClient returns a standard http.Client configured with the given timeout.
func HTTPClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	return &http.Client{
		Timeout: timeout,
	}
}
