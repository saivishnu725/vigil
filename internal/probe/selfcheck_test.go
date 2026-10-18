package probe

import (
	"net"
	"testing"
)

func TestOnline(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	closed, _ := net.Listen("tcp", "127.0.0.1:0")
	closedAddr := closed.Addr().String()
	closed.Close()

	if !Online(t.Context(), []string{closedAddr, ln.Addr().String()}) {
		t.Error("one canary answers: Online = false, want true")
	}
	if Online(t.Context(), []string{closedAddr}) {
		t.Error("no canary answers: Online = true, want false")
	}
}
