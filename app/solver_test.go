package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRRGetFallsBackToSolver(t *testing.T) {
	indexer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("<html>Just a moment...</html>"))
	}))
	defer indexer.Close()
	var seen string
	solver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1" || r.Method != http.MethodPost {
			t.Errorf("solver got %s %s", r.Method, r.URL.Path)
		}
		var body struct {
			Cmd string `json:"cmd"`
			URL string `json:"url"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		seen = body.URL
		_, _ = w.Write([]byte(`{"status":"ok","solution":{"status":200,"response":"<rss>solved</rss>"}}`))
	}))
	defer solver.Close()

	old := activeSolver
	activeSolver = newSolverClient(SolverConfig{Enabled: true, URL: solver.URL, TimeoutSeconds: 5})
	defer func() { activeSolver = old }()

	body, err := rrGet(context.Background(), indexer.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "<rss>solved</rss>" || seen != indexer.URL {
		t.Fatalf("body=%q seen=%q", body, seen)
	}
}

func TestRRGetWithoutSolverKeepsError(t *testing.T) {
	indexer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer indexer.Close()
	old := activeSolver
	activeSolver = nil
	defer func() { activeSolver = old }()
	if _, err := rrGet(context.Background(), indexer.URL); err == nil {
		t.Fatal("expected the 403 to surface without a solver")
	}
}

func TestLooksLikeChallenge(t *testing.T) {
	if !looksLikeChallenge([]byte("<title>Just a moment...</title>")) {
		t.Fatal("cloudflare page not detected")
	}
	if looksLikeChallenge([]byte(`{"results":[]}`)) {
		t.Fatal("plain json flagged as a challenge")
	}
}
