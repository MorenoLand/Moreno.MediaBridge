package app

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var webhookEventNames = []string{"pending", "approved", "available", "declined", "failed"}

// notify posts one request lifecycle event to the configured webhook.
func (s *server) notify(event string, req MediaRequest, message string) {
	cfg := s.cfg.Webhook
	if !cfg.Enabled || strings.TrimSpace(cfg.URL) == "" {
		return
	}
	if len(cfg.Events) > 0 {
		allowed := false
		for _, name := range cfg.Events {
			if strings.EqualFold(name, event) {
				allowed = true
				break
			}
		}
		if !allowed {
			return
		}
	}
	payload := map[string]any{
		"notification_type":      strings.ToUpper(event),
		"event":                  event,
		"subject":                req.Title,
		"message":                message,
		"media_type":             req.MediaType,
		"media_tmdbid":           req.TMDBID,
		"media_status":           req.Status,
		"request_id":             req.ID,
		"requestedBy_username":   req.UserName,
		"requestedBy_jellyfinId": req.UserID,
		"seasons":                req.Seasons,
		"timestamp":              time.Now().UTC().Format(time.RFC3339),
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	target := cfg.URL
	go func() {
		client := &http.Client{Timeout: 15 * time.Second}
		resp, err := client.Post(target, "application/json", bytes.NewReader(body))
		if err != nil {
			log.Printf("webhook %s: %v", event, err)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			log.Printf("webhook %s: %s", event, resp.Status)
		}
	}()
}

func validWebhookURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	return err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Host != ""
}
