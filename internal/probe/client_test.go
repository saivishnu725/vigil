package probe

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/saivishnu725/vigil/internal/api"
)

func TestClient(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+api.PathMonitors, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(api.Error{Error: "unknown region key"})
			return
		}
		json.NewEncoder(w).Encode(api.MonitorsResponse{Monitors: []api.Monitor{{ID: 7}}})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	work, err := NewClient(srv.URL, "secret", srv.Client()).Monitors(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(work.Monitors) != 1 || work.Monitors[0].ID != 7 {
		t.Errorf("monitors = %+v, want one with ID 7", work.Monitors)
	}

	_, err = NewClient(srv.URL, "wrong", srv.Client()).Monitors(t.Context())
	if err == nil {
		t.Error("wrong key: err = nil, want an error")
	}
}
