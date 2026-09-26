package check

import (
	"net"
	"testing"
)

func TestTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	openAddr := ln.Addr().String()

	// Close a second listener straight away to get a port nobody listens on.
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedAddr := closed.Addr().String()
	closed.Close()
	defer ln.Close()

	if got := TCP(t.Context(), openAddr, Rules{}); !got.Healthy || got.Err != nil {
		t.Errorf("open port: Healthy = %v, Err = %v, want healthy", got.Healthy, got.Err)
	}
	if got := TCP(t.Context(), closedAddr, Rules{}); got.Err == nil {
		t.Errorf("closed port: Err = nil, want an error")
	}
}
