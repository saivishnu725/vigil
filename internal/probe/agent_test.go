package probe

import (
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/saivishnu725/vigil/internal/alert"
	"github.com/saivishnu725/vigil/internal/check"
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

func TestAddResultUnsupported(t *testing.T) {
	// The canary is a closed port, so this probe looks offline: an ordinary
	// failure would be dropped. An unsupported check must still be sent,
	// marked, so the server can leave this region out of the vote.
	var logs strings.Builder
	log := slog.New(slog.NewTextHandler(&logs, nil))
	a := NewAgent(nil, nil, []string{"127.0.0.1:1"}, log)

	job := Job{MonitorID: 7, Spec: check.Spec{Kind: check.KindPing, Target: "example.com"}}
	unsupported := check.Result{Target: "example.com", Unsupported: true, Err: errors.New("open ICMP socket: not permitted")}
	a.addResult(job, time.Now(), unsupported)
	a.addResult(job, time.Now(), unsupported)
	a.addResult(job, time.Now(), check.Result{Target: "example.com", Err: errors.New("timeout")})

	if len(a.pending) != 2 {
		t.Fatalf("got %d pending results, want the 2 unsupported ones", len(a.pending))
	}
	if !a.pending[0].Unsupported || a.pending[0].Healthy {
		t.Errorf("pending[0] = %+v, want unsupported and not healthy", a.pending[0])
	}
	if n := strings.Count(logs.String(), "cannot run these checks"); n != 1 {
		t.Errorf("logged the unsupported warning %d times, want once", n)
	}
}
