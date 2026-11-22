package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestWebhookNotify(t *testing.T) {
	ch := make(chan map[string]any, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		ch <- payload
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	s := &server{cfg: Config{Webhook: WebhookConfig{Enabled: true, URL: srv.URL, Events: []string{"approved"}}}}
	s.notify("approved", MediaRequest{ID: "req-1", Title: "Film", MediaType: "movie", TMDBID: 7, Status: "approved", UserName: "Viewer"}, "Request created")
	select {
	case payload := <-ch:
		if payload["notification_type"] != "APPROVED" || payload["media_tmdbid"] != float64(7) {
			t.Fatalf("payload %+v", payload)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("webhook not delivered")
	}
	s.cfg.Webhook.Events = []string{"pending"}
	s.notify("approved", MediaRequest{Title: "Film"}, "ignored")
}
