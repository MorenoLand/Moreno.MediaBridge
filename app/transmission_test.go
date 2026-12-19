package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type fakeTransmission struct {
	sessionSet map[string]any
	torrentSet map[string]any
	stopped    []int64
}

func newFakeTransmission(t *testing.T, torrents string) (*fakeTransmission, *httptest.Server) {
	t.Helper()
	f := &fakeTransmission{}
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
			f.sessionSet = req.Arguments
			_, _ = w.Write([]byte(`{"result":"success"}`))
		case "torrent-get":
			_, _ = w.Write([]byte(`{"result":"success","arguments":{"torrents":` + torrents + `}}`))
		case "torrent-set":
			f.torrentSet = req.Arguments
			_, _ = w.Write([]byte(`{"result":"success"}`))
		case "torrent-stop":
			raw, _ := json.Marshal(req.Arguments["ids"])
			if err := json.Unmarshal(raw, &f.stopped); err != nil {
				t.Fatalf("ids: %v", err)
			}
			_, _ = w.Write([]byte(`{"result":"success"}`))
		default:
			t.Fatalf("unexpected method %q", req.Method)
		}
	}))
	return f, srv
}

func TestEnforceNoSeedingBlocksUploadsAndStopsFinishedTorrents(t *testing.T) {
	f, srv := newFakeTransmission(t, `[
		{"id":1,"status":0,"percentDone":1,"uploadLimited":true,"uploadLimit":0},
		{"id":2,"status":4,"percentDone":0.5,"uploadLimited":true,"uploadLimit":0},
		{"id":3,"status":4,"percentDone":1,"uploadLimited":false,"uploadLimit":100},
		{"id":4,"status":5,"percentDone":1,"uploadLimited":true,"uploadLimit":0},
		{"id":5,"status":6,"percentDone":1,"uploadLimited":true,"uploadLimit":5}
	]`)
	defer srv.Close()

	client := NewTransmissionClient(srv.URL)
	n, err := client.EnforceNoSeeding(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 || len(f.stopped) != 3 || f.stopped[0] != 3 || f.stopped[1] != 4 || f.stopped[2] != 5 {
		t.Fatalf("stopped %v (n=%d), want ids 3,4,5", f.stopped, n)
	}
	if f.sessionSet["seedRatioLimited"] != true || f.sessionSet["seedRatioLimit"] != 0.0 {
		t.Fatalf("session-set %v", f.sessionSet)
	}
	if f.sessionSet["speed-limit-up"] != 0.0 || f.sessionSet["speed-limit-up-enabled"] != true {
		t.Fatalf("upload block not enforced: %v", f.sessionSet)
	}
	ids, _ := json.Marshal(f.torrentSet["ids"])
	if string(ids) != "[3,5]" {
		t.Fatalf("torrent-set ids %s, want [3,5]", ids)
	}
	if f.torrentSet["uploadLimited"] != true || f.torrentSet["uploadLimit"] != 0.0 {
		t.Fatalf("torrent-set %v", f.torrentSet)
	}
}

func TestTorrentsPayloadRefreshesAfterCacheWindow(t *testing.T) {
	var mu sync.Mutex
	list := `[{"id":4,"name":"Cast Away","percentDone":0.08,"totalSize":1185,"downloadedEver":100,"peersConnected":13,"status":4,"rateDownload":10}]`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Transmission-Session-Id") == "" {
			w.Header().Set("X-Transmission-Session-Id", "probe")
			w.WriteHeader(http.StatusConflict)
			return
		}
		var req struct {
			Method string `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Method {
		case "torrent-get":
			mu.Lock()
			body := list
			mu.Unlock()
			_, _ = w.Write([]byte(`{"result":"success","arguments":{"torrents":` + body + `}}`))
		case "session-stats":
			_, _ = w.Write([]byte(`{"result":"success","arguments":{"torrentCount":2,"activeTorrentCount":2,"pausedTorrentCount":0,"downloadSpeed":1234,"uploadSpeed":0}}`))
		case "session-get":
			_, _ = w.Write([]byte(`{"result":"success","arguments":{"version":"4.1.3","download-dir-free-space":9000}}`))
		default:
			_, _ = w.Write([]byte(`{"result":"success"}`))
		}
	}))
	defer srv.Close()

	cfg := Config{Transmission: TransmissionConfig{URL: srv.URL, PollSeconds: 3}}
	s := &server{cfg: cfg, transmission: NewTransmissionClient(srv.URL), arrs: newArrTracker(cfg), remoteJobs: NewRemoteManager("")}
	s.seedingSweepAt = time.Now()
	first, err := s.torrentsPayload(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if first["count"] != 1 {
		t.Fatalf("first count = %v, want 1", first["count"])
	}
	sess, ok := first["session"].(SessionInfo)
	if !ok || sess.Version != "4.1.3" || sess.DownloadSpeed != 1234 {
		t.Fatalf("session = %#v", first["session"])
	}
	s.torrentsMu.Lock()
	cachedAt := s.torrentsAt
	s.torrentsMu.Unlock()

	mu.Lock()
	list = `[{"id":4,"name":"Cast Away","percentDone":0.09,"totalSize":1185,"downloadedEver":110,"peersConnected":13,"status":4},{"id":5,"name":"Cast Away (2000)","percentDone":0.02,"totalSize":997,"downloadedEver":20,"peersConnected":4,"status":4}]`
	mu.Unlock()
	second, err := s.torrentsPayload(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if second["count"] != 1 {
		t.Fatalf("cached count = %v, want the still-cached single torrent", second["count"])
	}
	s.torrentsMu.Lock()
	afterCached := s.torrentsAt
	s.torrentsMu.Unlock()
	if !afterCached.Equal(cachedAt) {
		t.Fatal("serving a cached list must not extend its timestamp")
	}

	s.torrentsMu.Lock()
	s.torrentsAt = time.Now().Add(-11 * time.Second)
	s.torrentsMu.Unlock()
	third, err := s.torrentsPayload(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if third["count"] != 2 {
		t.Fatalf("refreshed count = %v, want 2", third["count"])
	}
}

func TestAllowUploadsLiftsZeroLimits(t *testing.T) {
	f, srv := newFakeTransmission(t, `[
		{"id":1,"uploadLimited":true,"uploadLimit":0},
		{"id":2,"uploadLimited":false,"uploadLimit":100},
		{"id":3,"uploadLimited":true,"uploadLimit":5}
	]`)
	defer srv.Close()

	client := NewTransmissionClient(srv.URL)
	if err := client.AllowUploads(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.sessionSet["speed-limit-up-enabled"] != false {
		t.Fatalf("session-set %v", f.sessionSet)
	}
	ids, _ := json.Marshal(f.torrentSet["ids"])
	if string(ids) != "[1]" || f.torrentSet["uploadLimited"] != false {
		t.Fatalf("torrent-set %v", f.torrentSet)
	}
}
