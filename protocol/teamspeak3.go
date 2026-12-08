package protocol

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/Gasuge/go-gamedig/internal/netutil"
)

// TeamSpeak3Protocol implements the TeamSpeak 3 TCP ServerQuery text protocol.
//
// By default TeamSpeak 3 listens on voice port 9987 and ServerQuery TCP port
// 10011. Override the query port using Extra["queryPort"].
type TeamSpeak3Protocol struct{}

func init() {
	Register(&TeamSpeak3Protocol{})
}

// Name returns "teamspeak3".
func (p *TeamSpeak3Protocol) Name() string { return "teamspeak3" }

// Query connects to the TeamSpeak 3 ServerQuery port and retrieves serverinfo,
// clientlist, and channellist.
func (p *TeamSpeak3Protocol) Query(ctx context.Context, req *Request) (*Result, error) {
	voicePort := req.Port
	if voicePort == 0 {
		voicePort = 9987
	}
	queryPort := uint16(10011)
	if qpStr, ok := req.Extra["queryPort"]; ok && qpStr != "" {
		if qp, err := strconv.Atoi(qpStr); err == nil && qp > 0 && qp <= 65535 {
			queryPort = uint16(qp)
		}
	}

	rCopy := *req
	rCopy.Port = queryPort

	conn, rtt, err := netutil.TCPDial(ctx, rCopy.TargetAddr(), rCopy.SocketTimeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	stopWatch := context.AfterFunc(ctx, func() {
		_ = conn.SetDeadline(time.Now())
	})
	defer stopWatch()

	// Read welcome banner ("TS3\n\rWelcome...")
	if err := ts3ReadBanner(conn); err != nil {
		return nil, fmt.Errorf("teamspeak3: read banner: %w", err)
	}

	// Select virtual server by voice port.
	if _, err := ts3SendCommand(conn, fmt.Sprintf("use port=%d", voicePort)); err != nil {
		return nil, fmt.Errorf("teamspeak3: use port=%d: %w", voicePort, err)
	}

	infoBody, err := ts3SendCommand(conn, "serverinfo")
	if err != nil {
		return nil, fmt.Errorf("teamspeak3: serverinfo: %w", err)
	}
	infoRecords := ts3ParseRecords(infoBody)

	res := NewResult()
	res.Ping = rtt.Milliseconds()
	res.GamePort = voicePort

	if len(infoRecords) > 0 {
		info := infoRecords[0]
		for k, v := range info {
			res.Raw[k] = v
		}
		if name, ok := info["virtualserver_name"]; ok {
			res.Name = name
		}
		if ver, ok := info["virtualserver_version"]; ok {
			res.Version = ver
		}
		if mp, err := strconv.Atoi(info["virtualserver_maxclients"]); err == nil {
			res.MaxPlayers = mp
		}
		if pw, ok := info["virtualserver_flag_password"]; ok {
			res.Password = ParseBool(pw)
		}
	}

	if !req.SkipPlayers {
		if clientBody, err := ts3SendCommand(conn, "clientlist"); err == nil {
			clients := ts3ParseRecords(clientBody)
			res.Raw["clients"] = clients
			for _, c := range clients {
				// client_type == "0" indicates regular voice clients (1 = ServerQuery).
				if c["client_type"] == "0" {
					res.Players = append(res.Players, Player{
						Name: c["client_nickname"],
						Raw: map[string]any{
							"cid":  c["cid"],
							"clid": c["clid"],
						},
					})
				}
			}
			res.NumPlayers = len(res.Players)
		}
	}

	if chanBody, err := ts3SendCommand(conn, "channellist -topic"); err == nil {
		res.Raw["channels"] = ts3ParseRecords(chanBody)
	}

	_, _ = conn.Write([]byte("quit\n"))
	return res, nil
}

func ts3ReadBanner(conn net.Conn) error {
	buf := make([]byte, 0, 256)
	tmp := make([]byte, 256)
	for {
		n, err := conn.Read(tmp)
		if err != nil {
			return err
		}
		buf = append(buf, tmp[:n]...)
		if bytes.Contains(buf, []byte("TS3")) && bytes.Contains(buf, []byte("\n\r")) {
			return nil
		}
		if len(buf) > 4096 {
			return fmt.Errorf("unexpected banner %q", string(buf))
		}
	}
}

func ts3SendCommand(conn net.Conn, cmd string) (string, error) {
	if _, err := conn.Write([]byte(cmd + "\n")); err != nil {
		return "", err
	}
	var buf bytes.Buffer
	tmp := make([]byte, 4096)
	const okSuffix = "\n\rerror id=0 msg=ok\n\r"
	for {
		n, err := conn.Read(tmp)
		if err != nil {
			return "", err
		}
		buf.Write(tmp[:n])
		s := buf.String()
		if strings.HasSuffix(s, okSuffix) {
			return strings.TrimSuffix(s, okSuffix), nil
		}
		if strings.Contains(s, "\n\rerror id=") && strings.HasSuffix(s, "\n\r") {
			return "", fmt.Errorf("server error: %s", strings.TrimSpace(s))
		}
	}
}

func ts3ParseRecords(body string) []map[string]string {
	if body == "" {
		return nil
	}
	segments := strings.Split(body, "|")
	out := make([]map[string]string, 0, len(segments))
	for _, seg := range segments {
		unit := map[string]string{}
		for _, field := range strings.Fields(seg) {
			if idx := strings.IndexByte(field, '='); idx >= 0 {
				k := field[:idx]
				v := ts3Unescape(field[idx+1:])
				unit[k] = v
			} else if field != "" {
				unit[field] = ""
			}
		}
		if len(unit) > 0 {
			out = append(out, unit)
		}
	}
	return out
}

func ts3Unescape(s string) string {
	replacer := strings.NewReplacer(
		`\s`, " ",
		`\/`, "/",
		`\p`, "|",
		`\\`, `\`,
	)
	return replacer.Replace(s)
}
