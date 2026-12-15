package check

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

// protocolICMP is the IP protocol number of ICMP for IPv4.
const protocolICMP = 1

// Ping sends one ICMP echo request to host (IPv4 only) and waits for the reply.
//
// It first tries an unprivileged "ping socket", which Linux allows for groups
// listed in net.ipv4.ping_group_range. If that is not allowed it falls back
// to a raw socket, which needs root or CAP_NET_RAW. If neither can be opened
// the result is Unsupported: this machine cannot ping anything, which says
// nothing about host. Every other problem (DNS, timeout, unreachable) is a
// normal failure.
func Ping(ctx context.Context, host string, rules Rules) Result {
	res := Result{Target: host}

	// Open the socket before looking up host, so a machine that cannot
	// ping reports Unsupported for every target, whatever happens to DNS.
	conn, raw, err := openICMP()
	if err != nil {
		res.Err = fmt.Errorf("open ICMP socket: %w", err)
		res.Unsupported = true
		return res
	}
	defer conn.Close()

	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
	if err != nil {
		res.Err = err
		return res
	}
	// A ping socket is addressed like UDP, a raw socket by IP alone.
	var dst net.Addr = &net.UDPAddr{IP: ips[0]}
	if raw {
		dst = &net.IPAddr{IP: ips[0]}
	}

	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}

	// The kernel may replace the ID of an unprivileged ping, so the reply is
	// matched on its payload instead.
	payload := fmt.Appendf(nil, "vigil-%d", time.Now().UnixNano())
	msg := icmp.Message{
		Type: ipv4.ICMPTypeEcho,
		Body: &icmp.Echo{ID: 1, Seq: 1, Data: payload},
	}
	packet, err := msg.Marshal(nil)
	if err != nil {
		res.Err = err
		return res
	}

	start := time.Now()
	if _, err := conn.WriteTo(packet, dst); err != nil {
		res.Latency = time.Since(start)
		res.Err = err
		return res
	}

	buf := make([]byte, 1500)
	for {
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			res.Latency = time.Since(start)
			res.Err = err
			return res
		}
		reply, err := icmp.ParseMessage(protocolICMP, buf[:n])
		if err != nil || reply.Type != ipv4.ICMPTypeEchoReply {
			continue // not our reply; keep waiting
		}
		echo, ok := reply.Body.(*icmp.Echo)
		if !ok || !bytes.Equal(echo.Data, payload) {
			continue
		}
		break
	}
	res.Latency = time.Since(start)

	res.Reason = rules.evaluateLatency(res)
	res.Healthy = res.Reason == ""
	return res
}

// openICMP opens the socket Ping uses. It is a variable so tests can
// replace it, since opening a real ICMP socket depends on the machine.
var openICMP = listenICMP

// listenICMP opens an ICMP socket. The bool is false for an unprivileged
// ping socket and true for a raw socket.
func listenICMP() (net.PacketConn, bool, error) {
	conn, err := icmp.ListenPacket("udp4", "0.0.0.0")
	if err == nil {
		return conn, false, nil
	}
	rawConn, rawErr := icmp.ListenPacket("ip4:icmp", "0.0.0.0")
	if rawErr == nil {
		return rawConn, true, nil
	}
	return nil, false, errors.Join(err, rawErr)
}
