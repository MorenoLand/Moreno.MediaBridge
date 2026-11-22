package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestEnforceNoSeedingSetsRatioAndStopsFinishedTorrents(t *testing.T) {
	var sessionSet map[string]any
	var stopped []int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Transmission-Session-Id") == "" {
			w.Header().Set("X-Transmission-Session-Id", "probe")
			w.WriteHeader(http.StatusConflict)
			return
		}
		var req struct {
			Method    string         `json:"method"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode: %v", err)
		}
		switch req.Method {
		case "session-set":
			sessionSet = req.Arguments
			_, _ = w.Write([]byte(`{"result":"success"}`))
		case "torrent-get":
			_, _ = w.Write([]byte(`{"result":"success","arguments":{"torrents":[
				{"id":1,"status":0,"percentDone":1},
				{"id":2,"status":4,"percentDone":0.5},
				{"id":3,"status":4,"percentDone":1},
				{"id":4,"status":5,"percentDone":1},
				{"id":5,"status":6,"percentDone":1}
			]}}`))
		case "torrent-stop":
			raw, _ := json.Marshal(req.Arguments["ids"])
			if err := json.Unmarshal(raw, &stopped); err != nil {
				t.Fatalf("ids: %v", err)
			}
			_, _ = w.Write([]byte(`{"result":"success"}`))
		default:
			t.Fatalf("unexpected method %q", req.Method)
		}
	}))
	defer srv.Close()

	client := NewTransmissionClient(srv.URL)
	n, err := client.EnforceNoSeeding(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 || len(stopped) != 3 || stopped[0] != 3 || stopped[1] != 4 || stopped[2] != 5 {
		t.Fatalf("stopped %v (n=%d), want ids 3,4,5", stopped, n)
	}
	if sessionSet["seedRatioLimited"] != true || sessionSet["seedRatioLimit"] != 0.0 {
		t.Fatalf("session-set %v", sessionSet)
	}
	if _, ok := sessionSet["uploadLimit"]; ok {
		t.Fatalf("uploadLimit is not a block: %v", sessionSet)
	}
}
