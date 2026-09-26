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
// to a raw socket, which needs root or CAP_NET_RAW.
func Ping(ctx context.Context, host string, rules Rules) Result {
	res := Result{Target: host}

	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
	if err != nil {
		res.Err = err
		return res
	}
	ip := ips[0]

	conn, dst, err := listenICMP(ip)
	if err != nil {
		res.Err = fmt.Errorf("open ICMP socket: %w", err)
		return res
	}
	defer conn.Close()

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

// listenICMP opens an ICMP socket and returns it with the address type that
// socket expects for ip.
func listenICMP(ip net.IP) (*icmp.PacketConn, net.Addr, error) {
	conn, err := icmp.ListenPacket("udp4", "0.0.0.0")
	if err == nil {
		return conn, &net.UDPAddr{IP: ip}, nil
	}
	conn, rawErr := icmp.ListenPacket("ip4:icmp", "0.0.0.0")
	if rawErr == nil {
		return conn, &net.IPAddr{IP: ip}, nil
	}
	return nil, nil, errors.Join(err, rawErr)
}
