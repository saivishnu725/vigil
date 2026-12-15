package check

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func TestPingLocalhost(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	got := Ping(ctx, "127.0.0.1", Rules{})
	if got.Err != nil && strings.Contains(got.Err.Error(), "open ICMP socket") {
		t.Skipf("ICMP not allowed on this machine: %v", got.Err)
	}
	if !got.Healthy {
		t.Errorf("Healthy = false, Err = %v, Reason = %q", got.Err, got.Reason)
	}
}

func TestPingSocketUnavailable(t *testing.T) {
	// Pretend this machine may open neither kind of ICMP socket.
	openICMP = func() (net.PacketConn, bool, error) {
		return nil, false, errors.New("socket: operation not permitted")
	}
	t.Cleanup(func() { openICMP = listenICMP })

	got := Ping(t.Context(), "127.0.0.1", Rules{})
	if !got.Unsupported || got.Healthy || got.Err == nil {
		t.Errorf("got Unsupported %v, Healthy %v, Err %v; want unsupported with an error", got.Unsupported, got.Healthy, got.Err)
	}

	// Retrying cannot help, so only one attempt is made.
	spec := Spec{Kind: KindPing, Target: "127.0.0.1", Timeout: time.Second}
	if res := RunWithRetries(t.Context(), nil, spec, 3, time.Hour); res.Attempts != 1 || !res.Unsupported {
		t.Errorf("RunWithRetries: Attempts = %d, Unsupported = %v; want 1 attempt, unsupported", res.Attempts, res.Unsupported)
	}
}

func TestPingTimeoutIsFailure(t *testing.T) {
	// A socket that opens fine but never gets a reply: ordinary UDP sockets
	// stand in for the ICMP socket, so no special permission is needed.
	quiet, err := net.ListenPacket("udp4", "127.0.0.1:0") // receives the echo request and ignores it
	if err != nil {
		t.Fatal(err)
	}
	defer quiet.Close()
	openICMP = func() (net.PacketConn, bool, error) {
		conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
		return redirectConn{PacketConn: conn, to: quiet.LocalAddr()}, false, err
	}
	t.Cleanup(func() { openICMP = listenICMP })

	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	got := Ping(ctx, "127.0.0.1", Rules{})
	if got.Unsupported || got.Healthy {
		t.Errorf("got Unsupported %v, Healthy %v; want a plain failure", got.Unsupported, got.Healthy)
	}
	var netErr net.Error
	if !errors.As(got.Err, &netErr) || !netErr.Timeout() {
		t.Errorf("Err = %v, want a timeout", got.Err)
	}
}

// redirectConn sends every packet to one fixed address, whatever address
// the caller gives.
type redirectConn struct {
	net.PacketConn
	to net.Addr
}

func (c redirectConn) WriteTo(b []byte, _ net.Addr) (int, error) {
	return c.PacketConn.WriteTo(b, c.to)
}
