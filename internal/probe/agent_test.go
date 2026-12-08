package probe

import (
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/saivishnu725/vigil/internal/alert"
)

func TestWatchServer(t *testing.T) {
	// A local listener stands in for the internet, so the probe counts as online.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()

	var titles []string
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		titles = append(titles, r.Method)
	}))
	defer hook.Close()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := NewAgent(nil, nil, []string{ln.Addr().String()}, log)
	a.SetFallback(&alert.Sender{HTTP: hook.Client()}, alert.KindWebhook, hook.URL)

	start := time.Now()
	a.watchServer(t.Context(), true, start)
	a.watchServer(t.Context(), false, start.Add(time.Minute)) // too soon
	if len(titles) != 0 {
		t.Fatalf("alert after 1 minute; want none")
	}
	a.watchServer(t.Context(), false, start.Add(6*time.Minute))
	a.watchServer(t.Context(), false, start.Add(7*time.Minute)) // no repeat
	if len(titles) != 1 {
		t.Fatalf("got %d alerts while down, want 1", len(titles))
	}
	a.watchServer(t.Context(), true, start.Add(8*time.Minute))
	if len(titles) != 2 {
		t.Errorf("got %d alerts after recovery, want 2", len(titles))
	}
}
