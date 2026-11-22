package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// JellyfinClient authenticates users against Jellyfin's own endpoint, so this
// app never stores passwords and inherits whatever auth Jellyfin already has
// (including SSO plugins, if any).
type JellyfinClient struct {
	baseURL string
	cfg     JellyfinConfig
	http    *http.Client
}

func NewJellyfinClient(cfg JellyfinConfig) *JellyfinClient {
	return &JellyfinClient{
		baseURL: strings.TrimRight(cfg.URL, "/"),
		cfg:     cfg,
		http:    &http.Client{Timeout: 15 * time.Second},
	}
}

// authHeader is the legacy MediaBrowser header Jellyfin still requires on
// authentication endpoints. It identifies this app to Jellyfin.
func (j *JellyfinClient) authHeader() string {
	return fmt.Sprintf(
		`MediaBrowser Client=%q, Device=%q, DeviceId=%q, Version="1.0.0"`,
		j.cfg.ClientName, j.cfg.DeviceName, j.cfg.DeviceID,
	)
}

type jellyfinAuthRequest struct {
	Username string `json:"Username"`
	Pw       string `json:"Pw"`
}

type JellyfinUser struct {
	ID          string         `json:"Id"`
	Name        string         `json:"Name"`
	HasPassword bool           `json:"HasPassword"`
	Policy      JellyfinPolicy `json:"Policy"`
}

// JellyfinPolicy is the nested Policy object on a user. IsAdministrator is
// what gates the Jellyfin dashboard and admin API.
type JellyfinPolicy struct {
	IsAdministrator bool `json:"IsAdministrator"`
}

// IsAdmin reports whether the user is a Jellyfin administrator.
func (u JellyfinUser) IsAdmin() bool {
	return u.Policy.IsAdministrator
}

type jellyfinAuthResponse struct {
	AccessToken string       `json:"AccessToken"`
	User        JellyfinUser `json:"User"`
	ServerID    string       `json:"ServerId"`
}

// Authenticate validates the username and password with Jellyfin. It returns
// the access token and user, or an error safe to show to the user.
//
// The token is deliberately not stored by the server: it is only used to prove
// the credentials were valid at login time. Sessions get their own random ID.
func (j *JellyfinClient) Authenticate(ctx context.Context, username, password string) (string, JellyfinUser, error) {
	var user JellyfinUser

	username = strings.TrimSpace(username)
	if username == "" || password == "" {
		return "", user, fmt.Errorf("username and password are required")
	}

	payload, err := json.Marshal(jellyfinAuthRequest{Username: username, Pw: password})
	if err != nil {
		return "", user, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		j.baseURL+"/Users/AuthenticateByName", bytes.NewReader(payload))
	if err != nil {
		return "", user, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Emby-Authorization", j.authHeader())

	resp, err := j.http.Do(req)
	if err != nil {
		return "", user, fmt.Errorf("cannot reach Jellyfin at %s: %w", j.baseURL, err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	switch {
	case resp.StatusCode == http.StatusUnauthorized,
		resp.StatusCode == http.StatusForbidden:
		return "", user, fmt.Errorf("Jellyfin rejected those credentials")
	case resp.StatusCode != http.StatusOK:
		return "", user, fmt.Errorf("Jellyfin returned %s", resp.Status)
	}

	var auth jellyfinAuthResponse
	if err := json.Unmarshal(body, &auth); err != nil {
		return "", user, fmt.Errorf("unexpected reply from Jellyfin: %w", err)
	}
	if auth.AccessToken == "" || auth.User.ID == "" {
		return "", user, fmt.Errorf("Jellyfin did not return a usable session")
	}

	return auth.AccessToken, auth.User, nil
}

// Users lists Jellyfin accounts using the server API key.
func (j *JellyfinClient) Users(ctx context.Context) ([]JellyfinUser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, j.baseURL+"/Users", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Emby-Token", j.cfg.APIKey)
	resp, err := j.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jellyfin: %s", resp.Status)
	}
	var users []JellyfinUser
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&users); err != nil {
		return nil, err
	}
	return users, nil
}

// Ping reports whether Jellyfin is reachable. Used by /api/health.
func (j *JellyfinClient) Ping(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, j.baseURL+"/System/Info/Public", nil)
	if err != nil {
		return err
	}
	resp, err := j.http.Do(req)
	if err != nil {
		return fmt.Errorf("jellyfin unreachable: %w", err)
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("jellyfin returned %s", resp.Status)
	}
	return nil
}
