package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// TransmissionClient speaks Transmission's RPC protocol.
//
// Two details matter here and both are easy to get wrong:
//
//  1. The 409 handshake. Every call needs an X-Transmission-Session-Id. The
//     daemon hands one out with a 409; we cache it and reuse it until the
//     daemon invalidates it.
//  2. The URL decides the Host header, and Transmission 4 rejects requests
//     whose Host is not on its whitelist with a 421. Always dial loopback
//     (127.0.0.1), never the public hostname, or the host whitelist rejects us
//     even though the request is local.
type TransmissionClient struct {
	endpoint string
	http     *http.Client

	mu        sync.Mutex
	rpcMu     sync.Mutex
	sessionID string
	username  string
	password  string

	// authProbe caches whether the daemon demands RPC auth, so the login page
	// can offer the Transmission option only when it would actually work.
	probeMu    sync.Mutex
	probeAt    time.Time
	probeValue bool
	probeOK    bool

	// seedCache holds per-torrent scrape totals from trackerStats. Fetching
	// trackerStats for every torrent costs ~2MB a round trip, so it refreshes
	// at most once a minute and the list poll merges the last known values.
	seedMu         sync.Mutex
	seeds          map[int64]seedTotals
	seedsAt        time.Time
	seedTTL        time.Duration
	seedRefreshing bool
}

type seedTotals struct {
	Seeders  int64
	Leechers int64
}

func NewTransmissionClient(baseURL string) *TransmissionClient {
	return &TransmissionClient{
		// Transmission's RPC lives under /transmission/rpc on the same port
		// as the web UI.
		endpoint: strings.TrimRight(baseURL, "/") + "/transmission/rpc",
		http: &http.Client{
			Timeout:   45 * time.Second,
			Transport: &http.Transport{DisableKeepAlives: true, MaxIdleConnsPerHost: 1},
		},
		seeds:   make(map[int64]seedTotals),
		seedTTL: time.Minute,
	}
}

type rpcRequest struct {
	Method    string         `json:"method"`
	Arguments map[string]any `json:"arguments"`
	Tag       int            `json:"tag"`
}

type rpcResponse struct {
	Result    string          `json:"result"`
	Arguments json.RawMessage `json:"arguments"`
	Tag       int             `json:"tag"`
}

type rpcError struct {
	Result string `json:"result"`
}

var errNoSession = fmt.Errorf("transmission: no session id")

// call performs one RPC round trip, transparently handling the 409 handshake.
// tag is unused by the daemon but required to be present in the payload.
func (c *TransmissionClient) call(ctx context.Context, method string, args map[string]any) (json.RawMessage, error) {
	// Transmission's RPC loop is unhappy with concurrent requests once the
	// queue is large, so every call goes through one at a time.
	c.rpcMu.Lock()
	defer c.rpcMu.Unlock()
	if args == nil {
		args = map[string]any{}
	}
	body, err := json.Marshal(rpcRequest{Method: method, Arguments: args, Tag: 1})
	if err != nil {
		return nil, err
	}

	// Two attempts: one with the cached session, one after learning a new one.
	for attempt := 0; attempt < 2; attempt++ {
		resp, newSession, err := c.do(ctx, body)
		if err != nil {
			return nil, err
		}

		if newSession != "" {
			c.mu.Lock()
			c.sessionID = newSession
			c.mu.Unlock()
			continue // retry immediately with the fresh id
		}

		var parsed rpcResponse
		if err := json.Unmarshal(resp, &parsed); err != nil {
			return nil, fmt.Errorf("transmission: bad reply to %s: %w", method, err)
		}
		if parsed.Result != "success" {
			var e rpcError
			_ = json.Unmarshal(resp, &e)
			if e.Result == "" {
				e.Result = parsed.Result
			}
			return nil, fmt.Errorf("transmission: %s failed: %s", method, e.Result)
		}
		return parsed.Arguments, nil
	}
	return nil, errNoSession
}

// do sends one request. A second return value carries a session id when the
// daemon answered 409 and expects us to retry with it.
func (c *TransmissionClient) do(ctx context.Context, body []byte) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	// Do not leave idle RPC sockets behind; Transmission's HTTP server gets
	// unhappy with a pile of keep-alive connections on Windows.
	req.Close = true

	c.mu.Lock()
	sid := c.sessionID
	user, pass := c.username, c.password
	c.mu.Unlock()
	if sid != "" {
		req.Header.Set("X-Transmission-Session-Id", sid)
	}
	// Transmission's RPC auth is HTTP Basic, and only when the daemon has it
	// switched on. Sending it unconditionally is harmless: a daemon with no
	// auth ignores the header.
	if user != "" {
		req.SetBasicAuth(user, pass)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("cannot reach Transmission at %s: %w", c.endpoint, err)
	}
	defer resp.Body.Close()

	payload, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))

	if resp.StatusCode == http.StatusConflict {
		next := resp.Header.Get("X-Transmission-Session-Id")
		if next == "" {
			return nil, "", fmt.Errorf("transmission: 409 with no session id")
		}
		return nil, next, nil
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, "", ErrTransmissionAuth
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("transmission: HTTP %s", resp.Status)
	}
	return payload, "", nil
}

// SetBasicAuth applies RPC credentials to every subsequent call.
func (c *TransmissionClient) SetBasicAuth(user, pass string) {
	c.mu.Lock()
	c.username, c.password = user, pass
	c.mu.Unlock()
}

// ClearBasicAuth drops any configured credentials.
func (c *TransmissionClient) ClearBasicAuth() { c.SetBasicAuth("", "") }

// ErrTransmissionAuth is returned when the daemon rejects our credentials.
var ErrTransmissionAuth = errors.New("transmission rejected the credentials")

// VerifyCredentials checks a username and password against the daemon without
// disturbing the credentials the client already uses. This is what a
// Transmission-based sign-in is validated with.
func (c *TransmissionClient) VerifyCredentials(ctx context.Context, user, pass string) error {
	c.mu.Lock()
	savedUser, savedPass := c.username, c.password
	c.mu.Unlock()

	c.SetBasicAuth(user, pass)
	_, err := c.SessionInfo(ctx)
	c.SetBasicAuth(savedUser, savedPass)

	if err != nil {
		if errors.Is(err, ErrTransmissionAuth) {
			return ErrTransmissionAuth
		}
		return err
	}
	return nil
}

// RequiresAuth reports whether the daemon answers 401 without credentials.
// Cached briefly: the login page asks on every load but the answer only
// changes when someone edits settings.json in the daemon.
func (c *TransmissionClient) RequiresAuth(ctx context.Context) (bool, error) {
	c.probeMu.Lock()
	if c.probeOK && time.Since(c.probeAt) < time.Minute {
		v := c.probeValue
		c.probeMu.Unlock()
		return v, nil
	}
	c.probeMu.Unlock()

	required, err := c.probeAuth(ctx)

	c.probeMu.Lock()
	c.probeValue, c.probeOK, c.probeAt = required, err == nil, time.Now()
	c.probeMu.Unlock()
	return required, err
}

func (c *TransmissionClient) probeAuth(ctx context.Context) (bool, error) {
	c.mu.Lock()
	savedUser, savedPass := c.username, c.password
	c.mu.Unlock()

	c.SetBasicAuth("", "")
	_, err := c.SessionInfo(ctx)
	c.SetBasicAuth(savedUser, savedPass)

	if errors.Is(err, ErrTransmissionAuth) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return false, nil
}

// Torrent is one row in the UI. Field names match Transmission's RPC names so
// the mapping stays obvious.
type Torrent struct {
	ID             int64   `json:"id"`
	Name           string  `json:"name"`
	Status         int     `json:"status"`
	PercentDone    float64 `json:"percentDone"`
	TotalSize      int64   `json:"totalSize"`
	DownloadedEver int64   `json:"downloadedEver"`
	RateDownload   int64   `json:"rateDownload"`
	RateUpload     int64   `json:"rateUpload"`
	ETA            int64   `json:"eta"`
	QueuePosition  int64   `json:"queuePosition"`
	PeersConnected int     `json:"peersConnected"`
	// Seeders/Leechers are scrape totals merged from the seed cache. -1
	// means unknown (no tracker has reported yet).
	Seeders     int64    `json:"seeders"`
	Leechers    int64    `json:"leechers"`
	DownloadDir string   `json:"downloadDir"`
	Labels      []string `json:"labels"`
	Error       int      `json:"error"`
	ErrorString string   `json:"errorString"`
	// HashString is the info hash, used to join against Radarr/Sonarr, which
	// report the same value as downloadId.
	HashString string `json:"hashString"`
	// Arr is the Radarr/Sonarr verdict for this download, or nil when no arr
	// is configured or the arrs have never heard of it.
	Arr *ArrState `json:"arr,omitempty"`
	// Clean is the release name reduced to something worth pasting into a
	// search: "Popeye (1980)" rather than the tagged release string. Derived
	// on read for the copy actions, never sent back to Transmission, and left
	// empty when the name cannot be parsed usefully.
	Clean string `json:"clean,omitempty"`
	// MediaType is "tv" or "movie" for the card badge and the artwork query.
	// Derived from the release name first, because a download that no arr has
	// tagged carries no label at all.
	MediaType string `json:"mediaType,omitempty"`
}

// IsActive reports whether this torrent is doing something right now.
func (t Torrent) IsActive() bool {
	return t.RateDownload > 0 || t.RateUpload > 0 || t.Status == 2 // 2 == checking
}

var torrentFields = []string{
	"id", "name", "status", "percentDone", "totalSize", "downloadedEver",
	"rateDownload", "rateUpload", "eta", "queuePosition", "peersConnected",
	"downloadDir", "labels", "error", "errorString", "hashString",
}

// Torrents fetches every torrent, active ones first then the rest, both
// ordered by name for a stable display.
func (c *TransmissionClient) Torrents(ctx context.Context) ([]Torrent, error) {
	raw, err := c.call(ctx, "torrent-get", map[string]any{"fields": torrentFields})
	if err != nil {
		return nil, err
	}

	var wrapper struct {
		Torrents []Torrent `json:"torrents"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		return nil, fmt.Errorf("transmission: bad torrent-get reply: %w", err)
	}

	sortTorrents(wrapper.Torrents)
	c.mergeSeedTotals(wrapper.Torrents)
	return wrapper.Torrents, nil
}

// mergeSeedTotals attaches cached scrape totals to each torrent and refreshes
// the cache when it is older than the TTL. Unknown totals stay -1.
func (c *TransmissionClient) mergeSeedTotals(ts []Torrent) {
	// Do not ask Transmission for trackerStats. Even for active torrents the
	// request can wedge the daemon's RPC loop on a large queue; an unknown seed
	// count is better than a frozen dashboard.
	for i := range ts {
		ts[i].Seeders = -1
		ts[i].Leechers = -1
	}
}

type trackerScrape struct {
	ID           int64 `json:"id"`
	TrackerStats []struct {
		SeederCount  int64 `json:"seederCount"`
		LeecherCount int64 `json:"leecherCount"`
	} `json:"trackerStats"`
}

// refreshSeedTotals pulls trackerStats for the active torrents only and sums
// the scrape counts. Asking for every torrent at once can block Transmission's
// RPC loop for a queue this size, which is worse than a dash in the seed
// column. Negative scrape values mean "unknown" and are skipped.
func (c *TransmissionClient) refreshSeedTotals(ids []int64) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	raw, err := c.call(ctx, "torrent-get", map[string]any{
		"fields": []string{"id", "trackerStats"},
		"ids":    ids,
	})
	if err != nil {
		c.seedMu.Lock()
		c.seedRefreshing = false
		c.seedMu.Unlock()
		return // keep serving the previous cache
	}

	var wrapper struct {
		Torrents []trackerScrape `json:"torrents"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		c.seedMu.Lock()
		c.seedRefreshing = false
		c.seedMu.Unlock()
		return
	}

	next := make(map[int64]seedTotals, len(wrapper.Torrents))
	for _, t := range wrapper.Torrents {
		tot := seedTotals{Seeders: -1, Leechers: -1}
		var s, l int64
		var haveS, haveL bool
		for _, tr := range t.TrackerStats {
			if tr.SeederCount >= 0 {
				s += tr.SeederCount
				haveS = true
			}
			if tr.LeecherCount >= 0 {
				l += tr.LeecherCount
				haveL = true
			}
		}
		if haveS {
			tot.Seeders = s
		}
		if haveL {
			tot.Leechers = l
		}
		next[t.ID] = tot
	}

	c.seedMu.Lock()
	c.seeds = next
	c.seedsAt = time.Now()
	c.seedRefreshing = false
	c.seedMu.Unlock()
}

// sortTorrents puts transferring torrents first, then everything else, with a
// case-insensitive name tiebreak.
func sortTorrents(ts []Torrent) {
	less := func(i, j int) bool {
		a, b := ts[i], ts[j]
		if a.IsActive() != b.IsActive() {
			return a.IsActive()
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	}
	// insertion sort: n is small (hundreds) and this avoids pulling in "sort"
	// just for the generic closure.
	for i := 1; i < len(ts); i++ {
		for j := i; j > 0 && less(j, j-1); j-- {
			ts[j], ts[j-1] = ts[j-1], ts[j]
		}
	}
}

// Ping reports whether Transmission is reachable.
func (c *TransmissionClient) Ping(ctx context.Context) error {
	_, err := c.call(ctx, "session-get", map[string]any{})
	return err
}

// torrentAction runs one mutating RPC method against the given torrent IDs.
// Every method here returns result "success" with an empty arguments object;
// anything else surfaces as an error from call.
func (c *TransmissionClient) torrentAction(ctx context.Context, method string, ids []int64) error {
	_, err := c.call(ctx, method, map[string]any{"ids": ids})
	if err != nil {
		return fmt.Errorf("transmission: %s: %w", method, err)
	}
	return nil
}

// Start resumes paused torrents.
func (c *TransmissionClient) Start(ctx context.Context, ids []int64) error {
	return c.torrentAction(ctx, "torrent-start", ids)
}

// Stop pauses torrents. Data already downloaded is kept.
func (c *TransmissionClient) Stop(ctx context.Context, ids []int64) error {
	return c.torrentAction(ctx, "torrent-stop", ids)
}

// QueueMove reorders torrents. Direction is one of top, up, down, bottom.
func (c *TransmissionClient) QueueMove(ctx context.Context, direction string, ids []int64) error {
	return c.torrentAction(ctx, "queue-move-"+direction, ids)
}

// StartNow resumes torrents regardless of queue position.
func (c *TransmissionClient) StartNow(ctx context.Context, ids []int64) error {
	return c.torrentAction(ctx, "torrent-start-now", ids)
}

// EnforceNoSeeding blocks uploads entirely by enabling the upload speed limit
// at 0 KB/s, which Transmission treats as no transfer rather than unlimited,
// and stops every finished torrent. It returns how many torrents were stopped.
func (c *TransmissionClient) EnforceNoSeeding(ctx context.Context) (int, error) {
	if _, err := c.call(ctx, "session-set", map[string]any{
		"seedRatioLimit":         0.0,
		"seedRatioLimited":       true,
		"speed-limit-up":         0,
		"speed-limit-up-enabled": true,
	}); err != nil {
		return 0, fmt.Errorf("transmission: session-set: %w", err)
	}

	raw, err := c.call(ctx, "torrent-get", map[string]any{
		"fields": []string{"id", "status", "percentDone", "uploadLimited", "uploadLimit"},
	})
	if err != nil {
		return 0, err
	}
	var wrapper struct {
		Torrents []struct {
			ID            int64   `json:"id"`
			Status        int     `json:"status"`
			PercentDone   float64 `json:"percentDone"`
			UploadLimited bool    `json:"uploadLimited"`
			UploadLimit   int     `json:"uploadLimit"`
		} `json:"torrents"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		return 0, fmt.Errorf("transmission: bad torrent-get reply: %w", err)
	}

	var ids, unlimited []int64
	for _, t := range wrapper.Torrents {
		if !t.UploadLimited || t.UploadLimit != 0 {
			unlimited = append(unlimited, t.ID)
		}
		// 5 is queued-to-seed and 6 is seeding; a finished torrent still in
		// the download queue (4) is stopped too.
		if t.Status == 5 || t.Status == 6 || (t.Status == 4 && t.PercentDone >= 1) {
			ids = append(ids, t.ID)
		}
	}
	if len(unlimited) > 0 {
		if _, err := c.call(ctx, "torrent-set", map[string]any{
			"ids":           unlimited,
			"uploadLimited": true,
			"uploadLimit":   0,
		}); err != nil {
			return 0, fmt.Errorf("transmission: torrent-set: %w", err)
		}
	}
	if len(ids) == 0 {
		return 0, nil
	}
	if err := c.Stop(ctx, ids); err != nil {
		return 0, err
	}
	return len(ids), nil
}

// AllowUploads lifts the zero-upload policy so normal seeding works again once
// transmission.seeding is enabled.
func (c *TransmissionClient) AllowUploads(ctx context.Context) error {
	if _, err := c.call(ctx, "session-set", map[string]any{
		"speed-limit-up-enabled": false,
	}); err != nil {
		return fmt.Errorf("transmission: session-set: %w", err)
	}
	raw, err := c.call(ctx, "torrent-get", map[string]any{
		"fields": []string{"id", "uploadLimited", "uploadLimit"},
	})
	if err != nil {
		return err
	}
	var wrapper struct {
		Torrents []struct {
			ID            int64 `json:"id"`
			UploadLimited bool  `json:"uploadLimited"`
			UploadLimit   int   `json:"uploadLimit"`
		} `json:"torrents"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		return fmt.Errorf("transmission: bad torrent-get reply: %w", err)
	}
	var ids []int64
	for _, t := range wrapper.Torrents {
		if t.UploadLimited && t.UploadLimit == 0 {
			ids = append(ids, t.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	if _, err := c.call(ctx, "torrent-set", map[string]any{
		"ids":           ids,
		"uploadLimited": false,
	}); err != nil {
		return fmt.Errorf("transmission: torrent-set: %w", err)
	}
	return nil
}

// Verify re-checks local data against the torrent metadata.
func (c *TransmissionClient) Verify(ctx context.Context, ids []int64) error {
	return c.torrentAction(ctx, "torrent-verify", ids)
}

// Reannounce asks trackers for fresh peer lists.
func (c *TransmissionClient) Reannounce(ctx context.Context, ids []int64) error {
	return c.torrentAction(ctx, "torrent-reannounce", ids)
}

// Remove drops torrents from the session. With deleteData the downloaded
// files go too; without it the data stays on disk for later re-adding.
func (c *TransmissionClient) Remove(ctx context.Context, ids []int64, deleteData bool) error {
	_, err := c.call(ctx, "torrent-remove", map[string]any{
		"ids":               ids,
		"delete-local-data": deleteData,
	})
	if err != nil {
		return fmt.Errorf("transmission: torrent-remove: %w", err)
	}
	return nil
}

// AddResult reports what torrent-add did. Transmission answers with either a
// new torrent or a duplicate, and telling those apart is the whole point of
// the call.
type AddResult struct {
	Added     bool
	Duplicate bool
	ID        int64
	Name      string
}

// AddTorrent adds a download from either a URL or magnet link, or from the
// bytes of a .torrent file.
//
// downloadDir is deliberately optional: omitted, the daemon uses its own
// configured default, which is what the real Transmission client does and
// keeps this dashboard from being a second place to change that setting.
// paused mirrors "Start when added".
func (c *TransmissionClient) AddTorrent(ctx context.Context, link string, metainfo []byte, downloadDir string, paused bool) (AddResult, error) {
	var res AddResult
	if len(metainfo) == 0 && strings.TrimSpace(link) == "" {
		return res, errors.New("nothing to add: give a link or a .torrent file")
	}

	args := map[string]any{
		"paused": paused,
	}
	if downloadDir != "" {
		args["download-dir"] = downloadDir
	}
	if len(metainfo) > 0 {
		// Transmission wants the torrent file base64 encoded in metainfo.
		args["metainfo"] = base64.StdEncoding.EncodeToString(metainfo)
	} else {
		args["filename"] = strings.TrimSpace(link)
	}

	raw, err := c.call(ctx, "torrent-add", args)
	if err != nil {
		return res, fmt.Errorf("transmission: torrent-add: %w", err)
	}

	var reply struct {
		Added struct {
			ID      int64  `json:"id"`
			Name    string `json:"name"`
			HashStr string `json:"hashString"`
		} `json:"torrent-added"`
		Duplicate struct {
			ID      int64  `json:"id"`
			Name    string `json:"name"`
			HashStr string `json:"hashString"`
		} `json:"torrent-duplicate"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return res, fmt.Errorf("transmission: bad torrent-add reply: %w", err)
	}
	switch {
	case reply.Added.ID != 0:
		res = AddResult{Added: true, ID: reply.Added.ID, Name: reply.Added.Name}
	case reply.Duplicate.ID != 0:
		res = AddResult{Duplicate: true, ID: reply.Duplicate.ID, Name: reply.Duplicate.Name}
	default:
		return res, errors.New("transmission accepted the torrent but reported nothing")
	}
	return res, nil
}

// Rename renames a file or folder inside a torrent. Path is the current
// name as Transmission knows it (usually the torrent name for the top
// level); name is the new leaf name, never a path.
func (c *TransmissionClient) Rename(ctx context.Context, id int64, path, name string) error {
	_, err := c.call(ctx, "torrent-rename-path", map[string]any{
		"ids":  []int64{id},
		"path": path,
		"name": name,
	})
	if err != nil {
		return fmt.Errorf("transmission: torrent-rename-path: %w", err)
	}
	return nil
}

// SetLocation moves torrent data. With move the files are relocated on disk;
// without it only future downloads target the new directory.
func (c *TransmissionClient) SetLocation(ctx context.Context, ids []int64, location string, move bool) error {
	_, err := c.call(ctx, "torrent-set-location", map[string]any{
		"ids":      ids,
		"location": location,
		"move":     move,
	})
	if err != nil {
		return fmt.Errorf("transmission: torrent-set-location: %w", err)
	}
	return nil
}

// SessionInfo gathers the status-bar numbers: daemon version, current
// transfer rates, free space in the download directory, and torrent counts.
type SessionInfo struct {
	Version       string `json:"version"`
	DownloadSpeed int64  `json:"downloadSpeed"`
	UploadSpeed   int64  `json:"uploadSpeed"`
	FreeSpace     int64  `json:"freeSpace"`
	TorrentCount  int    `json:"torrentCount"`
	ActiveCount   int    `json:"activeTorrentCount"`
	PausedCount   int    `json:"pausedTorrentCount"`
}

func (c *TransmissionClient) SessionInfo(ctx context.Context) (SessionInfo, error) {
	var info SessionInfo

	rawStats, err := c.call(ctx, "session-stats", map[string]any{})
	if err != nil {
		return info, err
	}
	var stats struct {
		DownloadSpeed      int64 `json:"downloadSpeed"`
		UploadSpeed        int64 `json:"uploadSpeed"`
		TorrentCount       int   `json:"torrentCount"`
		ActiveTorrentCount int   `json:"activeTorrentCount"`
		PausedTorrentCount int   `json:"pausedTorrentCount"`
	}
	if err := json.Unmarshal(rawStats, &stats); err != nil {
		return info, fmt.Errorf("transmission: bad session-stats reply: %w", err)
	}

	rawGet, err := c.call(ctx, "session-get", map[string]any{})
	if err != nil {
		return info, err
	}
	var get struct {
		Version              string `json:"version"`
		DownloadDirFreeSpace int64  `json:"download-dir-free-space"`
	}
	if err := json.Unmarshal(rawGet, &get); err != nil {
		return info, fmt.Errorf("transmission: bad session-get reply: %w", err)
	}

	info.Version = get.Version
	info.FreeSpace = get.DownloadDirFreeSpace
	info.DownloadSpeed = stats.DownloadSpeed
	info.UploadSpeed = stats.UploadSpeed
	info.TorrentCount = stats.TorrentCount
	info.ActiveCount = stats.ActiveTorrentCount
	info.PausedCount = stats.PausedTorrentCount
	return info, nil
}

// DownloadDir returns the daemon's default download folder, which is where
// remote Jellyfin downloads are staged unless the user names another root.
func (c *TransmissionClient) DownloadDir(ctx context.Context) (string, error) {
	raw, err := c.call(ctx, "session-get", map[string]any{})
	if err != nil {
		return "", err
	}
	var get struct {
		DownloadDir string `json:"download-dir"`
	}
	if err := json.Unmarshal(raw, &get); err != nil {
		return "", fmt.Errorf("transmission: bad session-get reply: %w", err)
	}
	return strings.TrimSpace(get.DownloadDir), nil
}

// Tracker pairs a configured tracker with its latest scrape state. The two
// arrays run parallel in the RPC reply and are joined here by index.
type Tracker struct {
	Announce           string `json:"announce"`
	Tier               int    `json:"tier"`
	Seeders            int64  `json:"seeders"`
	Leechers           int64  `json:"leechers"`
	Downloaders        int64  `json:"downloaders"`
	LastAnnounceResult string `json:"lastAnnounceResult"`
}

// Peer is one connected peer, trimmed to what the Peers tab shows.
type Peer struct {
	Address      string  `json:"address"`
	ClientName   string  `json:"clientName"`
	Progress     float64 `json:"progress"`
	RateToClient int64   `json:"rateToClient"`
	RateToPeer   int64   `json:"rateToPeer"`
	Flags        string  `json:"flags"`
}

// TorrentFile pairs a file entry with its progress record by index.
type TorrentFile struct {
	Name           string  `json:"name"`
	Length         int64   `json:"length"`
	BytesCompleted int64   `json:"bytesCompleted"`
	Wanted         bool    `json:"wanted"`
	PercentDone    float64 `json:"percentDone"`
}

// TorrentDetails is everything the details panel needs for one torrent.
type TorrentDetails struct {
	Torrent
	MagnetLink      string        `json:"magnetLink"`
	Pieces          string        `json:"pieces"`
	PieceCount      int64         `json:"pieceCount"`
	PieceSize       int64         `json:"pieceSize"`
	UploadRatio     float64       `json:"uploadRatio"`
	UploadedEver    int64         `json:"uploadedEver"`
	DownloadLimit   int64         `json:"downloadLimit"`
	DownloadLimited bool          `json:"downloadLimited"`
	UploadLimit     int64         `json:"uploadLimit"`
	UploadLimited   bool          `json:"uploadLimited"`
	HaveValid       int64         `json:"haveValid"`
	HaveUnchecked   int64         `json:"haveUnchecked"`
	IsFinished      bool          `json:"isFinished"`
	AddedDate       int64         `json:"addedDate"`
	ActivityDate    int64         `json:"activityDate"`
	DateCreated     int64         `json:"dateCreated"`
	Creator         string        `json:"creator"`
	Comment         string        `json:"comment"`
	HashString      string        `json:"hashString"`
	Trackers        []Tracker     `json:"trackers"`
	Peers           []Peer        `json:"peers"`
	Files           []TorrentFile `json:"files"`
}

var detailFields = []string{
	"id", "name", "status", "percentDone", "totalSize", "downloadedEver",
	"rateDownload", "rateUpload", "eta", "queuePosition", "peersConnected",
	"downloadDir", "labels", "error", "errorString",
	"magnetLink", "pieces", "pieceCount", "pieceSize",
	"uploadRatio", "uploadedEver", "downloadLimit", "downloadLimited",
	"uploadLimit", "uploadLimited", "haveValid", "haveUnchecked",
	"isFinished", "addedDate", "activityDate", "dateCreated",
	"creator", "comment", "hashString",
	"trackers", "trackerStats", "peers", "files", "fileStats",
}

// Details fetches the full record for one torrent.
func (c *TransmissionClient) Details(ctx context.Context, id int64) (TorrentDetails, error) {
	var details TorrentDetails

	raw, err := c.call(ctx, "torrent-get", map[string]any{
		"ids":    []int64{id},
		"fields": detailFields,
	})
	if err != nil {
		return details, err
	}

	var wrapper struct {
		Torrents []struct {
			Torrent
			MagnetLink      string  `json:"magnetLink"`
			Pieces          string  `json:"pieces"`
			PieceCount      int64   `json:"pieceCount"`
			PieceSize       int64   `json:"pieceSize"`
			UploadRatio     float64 `json:"uploadRatio"`
			UploadedEver    int64   `json:"uploadedEver"`
			DownloadLimit   int64   `json:"downloadLimit"`
			DownloadLimited bool    `json:"downloadLimited"`
			UploadLimit     int64   `json:"uploadLimit"`
			UploadLimited   bool    `json:"uploadLimited"`
			HaveValid       int64   `json:"haveValid"`
			HaveUnchecked   int64   `json:"haveUnchecked"`
			IsFinished      bool    `json:"isFinished"`
			AddedDate       int64   `json:"addedDate"`
			ActivityDate    int64   `json:"activityDate"`
			DateCreated     int64   `json:"dateCreated"`
			Creator         string  `json:"creator"`
			Comment         string  `json:"comment"`
			HashString      string  `json:"hashString"`
			Trackers        []struct {
				Announce string `json:"announce"`
				Tier     int    `json:"tier"`
			} `json:"trackers"`
			TrackerStats []struct {
				SeederCount        int64  `json:"seederCount"`
				LeecherCount       int64  `json:"leecherCount"`
				DownloaderCount    int64  `json:"downloaderCount"`
				LastAnnounceResult string `json:"lastAnnounceResult"`
			} `json:"trackerStats"`
			Peers []struct {
				Address      string  `json:"address"`
				ClientName   string  `json:"clientName"`
				Progress     float64 `json:"progress"`
				RateToClient int64   `json:"rateToClient"`
				RateToPeer   int64   `json:"rateToPeer"`
				FlagStr      string  `json:"flagStr"`
			} `json:"peers"`
			Files []struct {
				Name   string `json:"name"`
				Length int64  `json:"length"`
			} `json:"files"`
			FileStats []struct {
				BytesCompleted int64 `json:"bytesCompleted"`
				Wanted         bool  `json:"wanted"`
			} `json:"fileStats"`
		} `json:"torrents"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		return details, fmt.Errorf("transmission: bad torrent-get reply: %w", err)
	}
	if len(wrapper.Torrents) == 0 {
		return details, fmt.Errorf("transmission: torrent %d not found", id)
	}

	src := wrapper.Torrents[0]
	details.Torrent = src.Torrent
	details.MagnetLink = src.MagnetLink
	details.Pieces = src.Pieces
	details.PieceCount = src.PieceCount
	details.PieceSize = src.PieceSize
	details.UploadRatio = src.UploadRatio
	details.UploadedEver = src.UploadedEver
	details.DownloadLimit = src.DownloadLimit
	details.DownloadLimited = src.DownloadLimited
	details.UploadLimit = src.UploadLimit
	details.UploadLimited = src.UploadLimited
	details.HaveValid = src.HaveValid
	details.HaveUnchecked = src.HaveUnchecked
	details.IsFinished = src.IsFinished
	details.AddedDate = src.AddedDate
	details.ActivityDate = src.ActivityDate
	details.DateCreated = src.DateCreated
	details.Creator = src.Creator
	details.Comment = src.Comment
	details.HashString = src.HashString

	for i, tr := range src.Trackers {
		t := Tracker{Announce: tr.Announce, Tier: tr.Tier, Seeders: -1, Leechers: -1, Downloaders: -1}
		if i < len(src.TrackerStats) {
			st := src.TrackerStats[i]
			t.Seeders = st.SeederCount
			t.Leechers = st.LeecherCount
			t.Downloaders = st.DownloaderCount
			t.LastAnnounceResult = st.LastAnnounceResult
		}
		details.Trackers = append(details.Trackers, t)
	}
	for _, p := range src.Peers {
		details.Peers = append(details.Peers, Peer{
			Address: p.Address, ClientName: p.ClientName, Progress: p.Progress,
			RateToClient: p.RateToClient, RateToPeer: p.RateToPeer, Flags: p.FlagStr,
		})
	}
	for i, f := range src.Files {
		tf := TorrentFile{Name: f.Name, Length: f.Length}
		if i < len(src.FileStats) {
			tf.BytesCompleted = src.FileStats[i].BytesCompleted
			tf.Wanted = src.FileStats[i].Wanted
		}
		if f.Length > 0 {
			tf.PercentDone = float64(tf.BytesCompleted) / float64(f.Length)
		} else {
			tf.PercentDone = 1
		}
		details.Files = append(details.Files, tf)
	}
	return details, nil
}

// TorrentMeta is the lightest possible record: just enough to resolve
// artwork without pulling files, peers or pieces.
type TorrentMeta struct {
	ID         int64    `json:"id"`
	Name       string   `json:"name"`
	Labels     []string `json:"labels"`
	HashString string   `json:"hashString"`
}

// Meta fetches name and labels for one torrent.
func (c *TransmissionClient) Meta(ctx context.Context, id int64) (TorrentMeta, error) {
	var meta TorrentMeta

	raw, err := c.call(ctx, "torrent-get", map[string]any{
		"ids":    []int64{id},
		"fields": []string{"id", "name", "labels", "hashString"},
	})
	if err != nil {
		return meta, err
	}
	var wrapper struct {
		Torrents []TorrentMeta `json:"torrents"`
	}
	if err := json.Unmarshal(raw, &wrapper); err != nil {
		return meta, fmt.Errorf("transmission: bad torrent-get reply: %w", err)
	}
	if len(wrapper.Torrents) == 0 {
		return meta, fmt.Errorf("transmission: torrent %d not found", id)
	}
	return wrapper.Torrents[0], nil
}
