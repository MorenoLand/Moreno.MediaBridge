package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// SolverClient talks to a FlareSolverr or Byparr instance, which expose the
// same /v1 request.get contract.
type SolverClient struct {
	base    string
	http    *http.Client
	timeout time.Duration
}

func newSolverClient(cfg SolverConfig) *SolverClient {
	base := strings.TrimRight(strings.TrimSpace(cfg.URL), "/")
	if !cfg.Enabled || base == "" {
		return nil
	}
	seconds := cfg.TimeoutSeconds
	if seconds <= 0 {
		seconds = 60
	}
	return &SolverClient{
		base:    base,
		http:    &http.Client{Timeout: time.Duration(seconds+15) * time.Second},
		timeout: time.Duration(seconds) * time.Second,
	}
}

type solverReply struct {
	Status   string `json:"status"`
	Message  string `json:"message"`
	Solution struct {
		Status   int    `json:"status"`
		Response string `json:"response"`
		URL      string `json:"url"`
	} `json:"solution"`
}

// Solve asks the bypass service for a fully rendered page.
func (c *SolverClient) Solve(ctx context.Context, target string) ([]byte, error) {
	payload, err := json.Marshal(map[string]any{
		"cmd": "request.get", "url": target, "maxTimeout": c.timeout.Milliseconds(),
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/v1", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	var reply solverReply
	if err := json.Unmarshal(raw, &reply); err != nil {
		return nil, fmt.Errorf("solver: %s", resp.Status)
	}
	if !strings.EqualFold(reply.Status, "ok") {
		if reply.Message != "" {
			return nil, errors.New("solver: " + reply.Message)
		}
		return nil, fmt.Errorf("solver: %s", reply.Status)
	}
	if reply.Solution.Status >= 400 {
		return nil, fmt.Errorf("solver: target returned %d", reply.Solution.Status)
	}
	if reply.Solution.Response == "" {
		return nil, errors.New("solver returned an empty page")
	}
	return []byte(reply.Solution.Response), nil
}

var activeSolver *SolverClient

func looksLikeChallenge(body []byte) bool {
	lower := strings.ToLower(string(body))
	for _, marker := range []string{
		"just a moment", "cf-challenge", "challenge-platform",
		"attention required", "enable javascript and cookies",
	} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
