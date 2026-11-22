package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config is the on-disk shape of config.json. Every field can be overridden by
// an environment variable so the same binary works in dev and as a service.
type Config struct {
	Listen            string             `json:"listen"`
	Jellyfin          JellyfinConfig     `json:"jellyfin"`
	Transmission      TransmissionConfig `json:"transmission"`
	TMDB              TMDBConfig         `json:"tmdb"`
	SessionTTLMinutes int                `json:"sessionTTLMinutes"`
	// SecureCookie sets the Secure flag on the session cookie. Turn this on
	// whenever the app is reached over HTTPS, including behind a reverse
	// proxy, otherwise the browser will refuse to send the cookie back.
	SecureCookie bool `json:"secureCookie"`
	// ControlsRequireAdmin gates pause/resume/reorder behind Jellyfin
	// administrator status. Viewing stays open to every signed-in user.
	// Turn it off only if every Jellyfin account should be able to drive
	// Transmission.
	ControlsRequireAdmin bool `json:"controlsRequireAdmin"`
	// RememberMeDays is the session lifetime when "Remember me" is checked
	// at login. The default SessionTTLMinutes applies otherwise. Either way
	// only the random session ID is kept — never the password.
	RememberMeDays int `json:"rememberMeDays"`
	// BackdropRotateMinutes swaps the login art for a fresh pool image on
	// this interval, behind both the login card and the dashboard. Zero
	// disables rotation. Only pools rotate; single files and URLs are static.
	BackdropRotateMinutes int `json:"backdropRotateMinutes"`
	// AppTitle is the wordmark shown above the login card.
	AppTitle string `json:"appTitle"`
	// LoginBackground is the image behind the login screen. Either an
	// http(s) URL, a path to a local image file (served at /login-bg), or a
	// path to a directory: the server then serves a random image from it on
	// every load, which suits a Jellyfin metadata tree full of backdrops.
	// Leave empty for the built-in gradient.
	LoginBackground string `json:"loginBackground"`
	// LogFile is the single log file. Relative paths are resolved next to
	// config.json; an empty value uses mediabridge.log there.
	LogFile string `json:"logFile"`
	// LogMaxMB caps the log file. When a write would exceed it the file is
	// truncated. Zero disables the cap.
	LogMaxMB int `json:"logMaxMB"`
	// Radarr and Sonarr are optional. When a key is present the dashboard
	// cross-references their download queue and history against Transmission
	// (joined on the torrent hash) to surface downloads that finished but
	// were never imported. See app/arr.go for the state definitions.
	Radarr ArrConfig `json:"radarr"`
	Sonarr ArrConfig `json:"sonarr"`
	// Torrentio is an optional Torznab endpoint. When enabled, Prowlarr can
	// add MediaBridge as a Generic Torznab indexer and search every provider
	// Torrentio scrapes, including sites Prowlarr has no definition for.
	Torrentio TorrentioConfig `json:"torrentio"`
	// Library is used when Radarr/Sonarr are absent. Sorted movies go under
	// Movies, and episodes under TV/Series/Season XX.
	Library LibraryConfig `json:"library"`
	// RR controls the native catalog, wanted list, and request queue that
	// replace Radarr, Sonarr, and Seerr. AutoSearch stays off until it is
	// explicitly enabled, so importing a large catalog cannot mass-grab.
	RR RRConfig `json:"rr"`
	// Solver points at a FlareSolverr or Byparr instance. When enabled, indexer
	// requests that hit a Cloudflare challenge are retried through it.
	Solver SolverConfig `json:"solver"`
	// Webhook posts request lifecycle events to one endpoint.
	Webhook WebhookConfig `json:"webhook"`
	// Cache caps the on-disk thumbnail cache.
	Cache CacheConfig `json:"cache"`
}

// CacheConfig controls the local thumbnail cache.
type CacheConfig struct {
	ThumbnailMaxMB int `json:"thumbnailMaxMB"`
}

// WebhookConfig is the optional outbound event hook.
type WebhookConfig struct {
	Enabled bool     `json:"enabled"`
	URL     string   `json:"url"`
	Events  []string `json:"events"`
}

// SolverConfig is the anti-bot bridge used for protected indexers.
type SolverConfig struct {
	Enabled        bool   `json:"enabled"`
	URL            string `json:"url"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
}

// RRConfig tunes native library automation.
type RRConfig struct {
	AutoSearch            bool     `json:"autoSearch"`
	AutoApprove           bool     `json:"autoApprove"`
	SearchIntervalMinutes int      `json:"searchIntervalMinutes"`
	MaxGrabs              int      `json:"maxGrabs"`
	Profile               string   `json:"profile"`
	MaxResolution         int      `json:"maxResolution"`
	MovieMaxSizeGB        float64  `json:"movieMaxSizeGB"`
	TVMaxSizeGB           float64  `json:"tvMaxSizeGB"`
	MinSeeders            int      `json:"minSeeders"`
	AllowedLanguages      []string `json:"allowedLanguages"`
	AllowMultiAudio       bool     `json:"allowMultiAudio"`
	BlockAdult            bool     `json:"blockAdult"`
}

type LibraryConfig struct {
	Movies string `json:"movies"`
	TV     string `json:"tv"`
	// Mode picks the sorter: "auto" uses Radarr/Sonarr when configured and
	// otherwise the paths below, "local" always uses the paths, "arr" always
	// asks the arrs.
	Mode            string   `json:"mode"`
	RecentSortRoots []string `json:"recentSortRoots,omitempty"`
}

// TorrentioConfig points at the Torrentio scraper. APIKey is required when
// Enabled is true; requests without it get a 401.
type TorrentioConfig struct {
	Enabled bool   `json:"enabled"`
	APIKey  string `json:"apiKey"`
	BaseURL string `json:"baseUrl"`
}

// ArrConfig points at a Radarr or Sonarr instance. Leave APIKey empty to
// disable that arr entirely.
type ArrConfig struct {
	Host   string `json:"host"`
	Port   int    `json:"port"`
	APIKey string `json:"apiKey"`
}

type JellyfinConfig struct {
	URL        string `json:"url"`
	ClientName string `json:"clientName"`
	DeviceName string `json:"deviceName"`
	// DeviceID must be stable across restarts. If it changes on every launch,
	// Jellyfin treats each login as a new device and the dashboard fills up
	// with orphaned sessions.
	DeviceID string `json:"deviceId"`
	// APIKey is optional and only used for local library lookups when the
	// signed-in session has no Jellyfin token (for example a remembered
	// session restored after a restart). It is never sent to the browser.
	APIKey string `json:"apiKey"`
}

type TransmissionConfig struct {
	URL         string `json:"url"`
	PollSeconds int    `json:"pollSeconds"`
	// Username and Password authenticate against the daemon's own RPC auth.
	// Only needed when the daemon has "Require authentication" enabled.
	Username string `json:"username"`
	Password string `json:"password"`
	// NoAuth allows the Transmission sign-in option to be offered even when
	// the daemon has no auth enabled. Without it the option stays disabled,
	// because signing in with nothing to check would be a false promise.
	NoAuth bool `json:"noauth"`
	// TransAuth removes the login page entirely: the app authenticates
	// against Transmission on load and goes straight to the dashboard. Only
	// sensible when the daemon itself is protected, since it becomes the
	// only thing standing between a browser and full control.
	TransAuth bool `json:"transauth"`
	// DefaultAuth decides which sign-in method the login page offers first:
	// "jelly" (default) or "trans".
	DefaultAuth string `json:"defaultAuth"`
	// Seeding allows uploads and post-completion seeding. It is disabled by
	// default: MediaBridge enforces a 0 ratio, caps uploads at zero, and stops
	// anything that is seeding. Set true to allow normal seeding.
	Seeding bool `json:"seeding"`
}

// TransmissionAuth reports whether the Transmission sign-in option should be
// offered at all: either the daemon demands auth, or noauth explicitly allows
// it, or credentials are configured for it.
func (t TransmissionConfig) TransmissionAuthEnabled() bool {
	return t.Username != "" || t.NoAuth
}

// PreferredAuth normalises DefaultAuth to "jelly" or "trans".
func (t TransmissionConfig) PreferredAuth() string {
	if strings.EqualFold(strings.TrimSpace(t.DefaultAuth), "trans") && t.TransmissionAuthEnabled() {
		return "trans"
	}
	return "jelly"
}

// defaultConfig is used when config.json is absent. Jellyfin is intentionally
// not defaulted to 127.0.0.1: that server binds its LAN address only, so
// loopback is refused. Override if that ever changes.
func defaultConfig() Config {
	return Config{
		Listen: "127.0.0.1:8788",
		Jellyfin: JellyfinConfig{
			URL:        "http://192.168.0.4:8096",
			ClientName: "MediaBridge",
			DeviceName: "Server",
			DeviceID:   "moreno-mediabridge",
		},
		Transmission: TransmissionConfig{
			URL:         "http://127.0.0.1:9091",
			PollSeconds: 3,
			DefaultAuth: "jelly",
		},
		TMDB:                  TMDBConfig{APIKey: defaultTMDBKey},
		SessionTTLMinutes:     720,
		SecureCookie:          false,
		ControlsRequireAdmin:  true,
		RememberMeDays:        30,
		BackdropRotateMinutes: 5,
		AppTitle:              "Transfers",
		LoginBackground:       "",
		LogMaxMB:              10,
		Radarr:                ArrConfig{Host: "127.0.0.1", Port: 7878},
		Sonarr:                ArrConfig{Host: "127.0.0.1", Port: 8989},
		Torrentio:             TorrentioConfig{BaseURL: "https://torrentio.strem.fun"},
		RR:                    RRConfig{AutoSearch: false, AutoApprove: false, SearchIntervalMinutes: 30, MaxGrabs: 3, Profile: "hd-1080p", BlockAdult: true},
		Solver:                SolverConfig{URL: "http://127.0.0.1:8191", TimeoutSeconds: 60},
		Cache:                 CacheConfig{ThumbnailMaxMB: 512},
	}
}

// loadConfig reads path on top of the defaults, so a partial config file only
// overrides the keys it actually names.
func loadConfig(path string) (Config, error) {
	cfg := defaultConfig()

	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		// Windows tooling (PowerShell 5.1's Set-Content -Encoding UTF8,
		// Notepad, some editors) writes a UTF-8 BOM, which encoding/json
		// rejects outright. Strip it before parsing.
		data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
		if err := json.Unmarshal(data, &cfg); err != nil {
			return cfg, fmt.Errorf("parse %s: %w", path, err)
		}
	case os.IsNotExist(err):
		// Fine: run on defaults.
	default:
		return cfg, fmt.Errorf("read %s: %w", path, err)
	}

	envString("MEDIABRIDGE_LISTEN", &cfg.Listen)
	envString("MEDIABRIDGE_JELLYFIN_URL", &cfg.Jellyfin.URL)
	envString("MEDIABRIDGE_JELLYFIN_DEVICE_ID", &cfg.Jellyfin.DeviceID)
	envString("MEDIABRIDGE_TRANSMISSION_URL", &cfg.Transmission.URL)
	envString("MEDIABRIDGE_TMDB_API_KEY", &cfg.TMDB.APIKey)
	envInt("MEDIABRIDGE_POLL_SECONDS", &cfg.Transmission.PollSeconds)
	envInt("MEDIABRIDGE_SESSION_TTL_MINUTES", &cfg.SessionTTLMinutes)
	envBool("MEDIABRIDGE_SECURE_COOKIE", &cfg.SecureCookie)
	envBool("MEDIABRIDGE_CONTROLS_REQUIRE_ADMIN", &cfg.ControlsRequireAdmin)
	envInt("MEDIABRIDGE_REMEMBER_ME_DAYS", &cfg.RememberMeDays)
	envInt("MEDIABRIDGE_BACKDROP_ROTATE_MINUTES", &cfg.BackdropRotateMinutes)
	envString("MEDIABRIDGE_APP_TITLE", &cfg.AppTitle)
	envString("MEDIABRIDGE_LOGIN_BACKGROUND", &cfg.LoginBackground)
	envString("MEDIABRIDGE_RADARR_API_KEY", &cfg.Radarr.APIKey)
	envString("MEDIABRIDGE_SONARR_API_KEY", &cfg.Sonarr.APIKey)
	envInt("MEDIABRIDGE_RADARR_PORT", &cfg.Radarr.Port)
	envInt("MEDIABRIDGE_SONARR_PORT", &cfg.Sonarr.Port)
	envString("MEDIABRIDGE_RADARR_HOST", &cfg.Radarr.Host)
	envString("MEDIABRIDGE_SONARR_HOST", &cfg.Sonarr.Host)
	envString("MEDIABRIDGE_TRANSMISSION_USERNAME", &cfg.Transmission.Username)
	envString("MEDIABRIDGE_TRANSMISSION_PASSWORD", &cfg.Transmission.Password)
	envString("MEDIABRIDGE_DEFAULT_AUTH", &cfg.Transmission.DefaultAuth)
	envBool("MEDIABRIDGE_TRANSMISSION_NOAUTH", &cfg.Transmission.NoAuth)
	envBool("MEDIABRIDGE_TRANSAUTH", &cfg.Transmission.TransAuth)
	envBool("MEDIABRIDGE_SEEDING", &cfg.Transmission.Seeding)

	if cfg.Transmission.PollSeconds < 1 {
		cfg.Transmission.PollSeconds = 1
	}
	if cfg.SessionTTLMinutes < 1 {
		cfg.SessionTTLMinutes = 1
	}
	return cfg, nil
}

func envString(name string, dst *string) {
	if v, ok := os.LookupEnv(name); ok && v != "" {
		*dst = v
	}
}

func envInt(name string, dst *int) {
	if v, ok := os.LookupEnv(name); ok {
		if n, err := strconv.Atoi(v); err == nil {
			*dst = n
		}
	}
}

func envBool(name string, dst *bool) {
	if v, ok := os.LookupEnv(name); ok {
		if b, err := strconv.ParseBool(v); err == nil {
			*dst = b
		}
	}
}
