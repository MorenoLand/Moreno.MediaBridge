package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Radarr and Sonarr ("the arrs") track downloads in the download client and
// import them into the library when they finish. Both identify a download by
// the torrent hash, reported as downloadId, which is exactly Transmission's
// hashString. That is the join key used throughout this file: it is exact,
// where matching on names or labels is guesswork.
//
// Three states matter to us, in priority order:
//
//   - stuck:      the arr still has the download queued, it has finished, and
//     the arr is not happy with it (trackedDownloadStatus != "ok", typically
//     importPending or importBlocked). Radarr and Sonarr are waiting on
//     something -- an import exclusion, a missing movie, a rename -- and the
//     files are sitting in the staging folder going nowhere.
//   - unimported: history shows a "grabbed" event for the hash but no
//     "downloadFolderImported" event. The arr asked for this download and
//     never took delivery. This is the "stopped being tracked" case.
//   - imported:   history shows downloadFolderImported. Handled already; the
//     torrent is a leftover and is not flagged.
//
// Note that "imported" and "stuck" are not mutually exclusive in practice: a
// hash can carry an import event and still sit in the queue as importBlocked,
// which is why history alone is not a reliable "already handled" test and why
// the queue is consulted first.

// arrStates that mean the arr has the download but cannot finish with it.
var stuckStates = map[string]bool{
	"importpending": true,
	"importblocked": true,
	"importfailed":  true,
	"pendingimport": true,
}

// ArrState is the per-hash verdict attached to a torrent in the list payload.
type ArrState struct {
	Source string `json:"source"` // "radarr" or "sonarr"
	State  string `json:"state"`  // "stuck" | "unimported" | "imported"
	Title  string `json:"title"`
	Detail string `json:"detail"`
	// MediaID is the arr's own id for the movie or series, needed to ask it
	// to grab the download again.
	MediaID int `json:"mediaId,omitempty"`
}

// ArrHealth is the per-arr connection and problem summary for the header.
type ArrHealth struct {
	Name       string `json:"name"`
	Enabled    bool   `json:"enabled"`
	Reachable  bool   `json:"reachable"`
	Version    string `json:"version,omitempty"`
	Error      string `json:"error,omitempty"`
	Queued     int    `json:"queued"`
	Stuck      int    `json:"stuck"`
	Unimported int    `json:"unimported"`
}

// ArrSnapshot is one cached read of both arrs.
type ArrSnapshot struct {
	Radarr ArrHealth `json:"radarr"`
	Sonarr ArrHealth `json:"sonarr"`
	byHash map[string]ArrState
}

func (s *ArrSnapshot) lookup(hash string) (ArrState, bool) {
	if s == nil || hash == "" {
		return ArrState{}, false
	}
	st, ok := s.byHash[strings.ToLower(hash)]
	return st, ok
}

type arrQueueItem struct {
	DownloadID     string `json:"downloadId"`
	Title          string `json:"title"`
	Status         string `json:"status"`
	TrackedStatus  string `json:"trackedDownloadStatus"`
	TrackedState   string `json:"trackedDownloadState"`
	MovieID        int    `json:"movieId"`
	SeriesID       int    `json:"seriesId"`
	StatusMessages []struct {
		Title string `json:"title"`
		Text  string `json:"text"`
	} `json:"statusMessages"`
}

type arrHistoryRecord struct {
	EventType   string `json:"eventType"`
	DownloadID  string `json:"downloadId"`
	SourceTitle string `json:"sourceTitle"`
	MovieID     int    `json:"movieId"`
	SeriesID    int    `json:"seriesId"`
	Date        string `json:"date"`
}

// arrMedia is the minimal library record needed to tell "already imported"
// apart from "never imported". Both look identical in history; only the
// library knows which happened.
type arrMedia struct {
	ID           int    `json:"id"`
	Title        string `json:"title"`
	HasFile      bool   `json:"hasFile"`
	EpisodeFiles int    `json:"episodeFileCount"`
}

// hasFile reports whether the library entry has media on disk.
func (m arrMedia) hasFile() bool {
	if m.Title == "" {
		// Series records carry episodeFileCount instead of hasFile.
		return m.EpisodeFiles > 0
	}
	return m.HasFile
}

type arrPaged[T any] struct {
	TotalRecords int `json:"totalRecords"`
	Records      []T `json:"records"`
}

// arrClient is a minimal Radarr/Sonarr v3 API client. Authentication uses the
// ?apikey= query parameter, which both apps accept on every endpoint.
type arrClient struct {
	name string
	base string // e.g. http://127.0.0.1:7878/api/v3
	key  string
	http *http.Client
}

func (a *arrClient) enabled() bool { return a != nil && a.key != "" }

func (a *arrClient) endpoint(path string, q url.Values) string {
	v := url.Values{}
	for k, vals := range q {
		v[k] = vals
	}
	if a.key != "" {
		v.Set("apikey", a.key)
	}
	if len(v) == 0 {
		return a.base + path
	}
	return a.base + path + "?" + v.Encode()
}

func (a *arrClient) get(ctx context.Context, path string, q url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.endpoint(path, q), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s %s: %s", a.name, path, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (a *arrClient) post(ctx context.Context, path string, body any, out any) error {
	buf, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.endpoint(path, nil), strings.NewReader(string(buf)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("%s %s: %s", a.name, path, resp.Status)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (a *arrClient) version(ctx context.Context) (string, error) {
	var st struct {
		Version string `json:"version"`
	}
	if err := a.get(ctx, "/system/status", nil, &st); err != nil {
		return "", err
	}
	return st.Version, nil
}

// queue reads every queued download. pageSize is generous because a busy
// library can hold a few hundred; the response is paged.
func (a *arrClient) queue(ctx context.Context) ([]arrQueueItem, error) {
	var out []arrQueueItem
	for page := 1; page <= 6; page++ {
		var res arrPaged[arrQueueItem]
		q := url.Values{
			"page":     {strconv.Itoa(page)},
			"pageSize": {"250"},
		}
		if err := a.get(ctx, "/queue", q, &res); err != nil {
			return nil, err
		}
		out = append(out, res.Records...)
		if len(res.Records) == 0 || len(out) >= res.TotalRecords {
			break
		}
	}
	return out, nil
}

// history reads recent history events, newest first. The cap keeps the request
// bounded: we only care about downloads recent enough to still be sitting in
// the download client.
func (a *arrClient) history(ctx context.Context, max int) ([]arrHistoryRecord, error) {
	var out []arrHistoryRecord
	for page := 1; page <= 4; page++ {
		var res arrPaged[arrHistoryRecord]
		q := url.Values{
			"page":           {strconv.Itoa(page)},
			"pageSize":       {"250"},
			"sortKey":        {"date"},
			"sortDirection":  {"descending"},
			"includeEpisode": {"true"},
		}
		if err := a.get(ctx, "/history", q, &res); err != nil {
			return nil, err
		}
		out = append(out, res.Records...)
		if len(res.Records) == 0 || len(out) >= max {
			break
		}
	}
	return out, nil
}

// library fetches the arr's media list so a download can be judged by whether
// the movie or series already has a file. One request, cached with the
// snapshot; without it, "already imported" and "never imported" are
// indistinguishable in history.
func (a *arrClient) library(ctx context.Context) ([]arrMedia, error) {
	if a.name == "sonarr" {
		var series []struct {
			ID         int    `json:"id"`
			Title      string `json:"title"`
			Statistics struct {
				EpisodeFileCount int `json:"episodeFileCount"`
			} `json:"statistics"`
		}
		if err := a.get(ctx, "/series", nil, &series); err != nil {
			return nil, err
		}
		out := make([]arrMedia, 0, len(series))
		for _, s := range series {
			out = append(out, arrMedia{ID: s.ID, Title: s.Title, EpisodeFiles: s.Statistics.EpisodeFileCount})
		}
		return out, nil
	}
	var movies []arrMedia
	if err := a.get(ctx, "/movie", nil, &movies); err != nil {
		return nil, err
	}
	return movies, nil
}

// refreshMonitoredDownloads asks the arr to re-scan its download folder and
// import anything it recognises. It is idempotent and safe: it never deletes
// or moves files, it only re-runs the import check.
//
// It does not recover a missing download. If the media was never grabbed
// again there is nothing staged to import, so the caller needs a search.
func (a *arrClient) refreshMonitoredDownloads(ctx context.Context) error {
	return a.post(ctx, "/command", map[string]any{"name": "RefreshMonitoredDownloads"}, nil)
}

// search re-requests downloads for the given media ids. This is the action
// that actually rescues an orphan whose data is no longer in the queue.
func (a *arrClient) search(ctx context.Context, ids []int) error {
	name := "MoviesSearch"
	body := map[string]any{"name": name, "movieIds": ids}
	if a.name == "sonarr" {
		return a.post(ctx, "/command", map[string]any{"name": "MissingEpisodeSearch", "seriesId": ids[0]}, nil)
	}
	return a.post(ctx, "/command", body, nil)
}

// ArrTracker polls the configured arrs and caches the result briefly, because
// the dashboard polls Transmission every few seconds and neither arr needs
// that resolution.
type ArrTracker struct {
	radarr *arrClient
	sonarr *arrClient

	mu       sync.Mutex
	snapshot *ArrSnapshot
	fetched  time.Time
	ttl      time.Duration
}

const arrSnapshotTTL = 20 * time.Second

func newArrTracker(cfg Config) *ArrTracker {
	mk := func(name string, c ArrConfig) *arrClient {
		if c.APIKey == "" || c.Port == 0 {
			return nil
		}
		host := c.Host
		if host == "" {
			host = "127.0.0.1"
		}
		return &arrClient{
			name: name,
			base: fmt.Sprintf("http://%s:%d/api/v3", host, c.Port),
			key:  c.APIKey,
			http: &http.Client{Timeout: 20 * time.Second},
		}
	}
	return &ArrTracker{
		radarr: mk("radarr", cfg.Radarr),
		sonarr: mk("sonarr", cfg.Sonarr),
		ttl:    arrSnapshotTTL,
	}
}

// configured reports whether at least one arr has a key set.
func (t *ArrTracker) configured() bool {
	return (t.radarr != nil && t.radarr.enabled()) || (t.sonarr != nil && t.sonarr.enabled())
}

// Snapshot returns a cached read, refreshing when the cache is stale.
func (t *ArrTracker) Snapshot(ctx context.Context) *ArrSnapshot {
	if t == nil || !t.configured() {
		return nil
	}
	t.mu.Lock()
	if t.snapshot != nil && time.Since(t.fetched) < t.ttl {
		snap := t.snapshot
		t.mu.Unlock()
		return snap
	}
	t.mu.Unlock()

	reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	snap := t.poll(reqCtx)

	t.mu.Lock()
	t.snapshot = snap
	t.fetched = time.Now()
	t.mu.Unlock()
	return snap
}

// Invalidate drops the cache so the next read re-polls immediately. Used after
// a refresh command so the UI reflects the new state without waiting out the
// TTL.
func (t *ArrTracker) Invalidate() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.snapshot = nil
	t.mu.Unlock()
}

func (t *ArrTracker) poll(ctx context.Context) *ArrSnapshot {
	snap := &ArrSnapshot{byHash: map[string]ArrState{}}
	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, c := range []*arrClient{t.radarr, t.sonarr} {
		if c == nil || !c.enabled() {
			continue
		}
		wg.Add(1)
		go func(c *arrClient) {
			defer wg.Done()
			health := ArrHealth{Name: c.name, Enabled: true}

			version, err := c.version(ctx)
			if err != nil {
				health.Error = err.Error()
				mu.Lock()
				if c.name == "radarr" {
					snap.Radarr = health
				} else {
					snap.Sonarr = health
				}
				mu.Unlock()
				return
			}
			health.Reachable = true
			health.Version = version

			queue, qerr := c.queue(ctx)
			history, herr := c.history(ctx, 750)
			library, lerr := c.library(ctx)
			lib := map[int]arrMedia{}
			for _, m := range library {
				lib[m.ID] = m
			}
			if qerr != nil {
				health.Error = qerr.Error()
			}
			if herr != nil {
				if health.Error == "" {
					health.Error = herr.Error()
				}
			}
			if lerr != nil {
				log.Printf("arr library %s: %v", c.name, lerr)
			}
			health.Queued = len(queue)

			states := classifyArr(c.name, queue, history, lib)
			stuck, unimported := 0, 0
			for _, st := range states {
				switch st.State {
				case "stuck":
					stuck++
				case "unimported":
					unimported++
				}
			}
			health.Stuck = stuck
			health.Unimported = unimported

			mu.Lock()
			if c.name == "radarr" {
				snap.Radarr = health
			} else {
				snap.Sonarr = health
			}
			for hash, st := range states {
				// Radarr and Sonarr should never claim the same hash, but if
				// they do, the more urgent verdict wins.
				if prev, ok := snap.byHash[hash]; !ok || prev.State == "imported" {
					snap.byHash[hash] = st
				}
			}
			mu.Unlock()
		}(c)
	}
	wg.Wait()

	if len(snap.byHash) > 0 {
		infoLog.Printf("arr tracker: %d tracked hashes (%d stuck)", len(snap.byHash),
			countState(snap, "stuck"))
	}
	return snap
}

func countState(s *ArrSnapshot, state string) int {
	n := 0
	for _, st := range s.byHash {
		if st.State == state {
			n++
		}
	}
	return n
}

// classifyArr turns one arr's queue and history into a hash -> state map.
// Queue wins over history because a live queue entry is the stronger signal:
// a hash can carry an import event and still be sitting blocked.
//
// The library decides what a stuck or unimported hash actually means. Without
// it, a download whose movie was already imported looks identical to one the
// arr never took delivery of, and the fix is different for each: the first
// needs nothing at all, the second needs a fresh grab.
func classifyArr(source string, queue []arrQueueItem, history []arrHistoryRecord, library map[int]arrMedia) map[string]ArrState {
	states := map[string]ArrState{}

	grabbed := map[string]arrHistoryRecord{}
	imported := map[string]arrHistoryRecord{}
	for _, h := range history {
		hash := strings.ToLower(strings.TrimSpace(h.DownloadID))
		if hash == "" {
			continue
		}
		switch h.EventType {
		case "grabbed":
			if _, seen := grabbed[hash]; !seen {
				grabbed[hash] = h
			}
		case "downloadFolderImported":
			imported[hash] = h
		}
	}

	mediaID := func(h arrHistoryRecord) int {
		if h.MovieID != 0 {
			return h.MovieID
		}
		return h.SeriesID
	}
	libraryHasFile := func(h arrHistoryRecord) (bool, bool) {
		id := mediaID(h)
		if id == 0 {
			return false, false
		}
		m, ok := library[id]
		if !ok {
			return false, false
		}
		return m.hasFile(), true
	}

	// Already imported and no longer queued: a leftover. Benign, and worth
	// surfacing so the torrent can be cleaned up, but not a problem.
	for hash, h := range imported {
		states[hash] = ArrState{
			Source: source, State: "imported", Title: h.SourceTitle,
			Detail: "already in the library",
		}
	}

	// Grabbed, never imported. If the library already has the file, the
	// history is simply incomplete or the record aged out, and the download
	// is already handled.
	for hash, h := range grabbed {
		if _, done := imported[hash]; done {
			continue
		}
		if has, known := libraryHasFile(h); known && has {
			states[hash] = ArrState{
				Source: source, State: "imported", Title: h.SourceTitle,
				Detail: "already in the library",
			}
			continue
		}
		detail := "grabbed but never imported"
		if has, known := libraryHasFile(h); known && !has {
			detail = "tracked but has no file in the library"
		} else if !known {
			detail = "grabbed but never imported, and not in the library"
		}
		states[hash] = ArrState{
			Source: source, State: "unimported", Title: h.SourceTitle, Detail: detail,
			MediaID: mediaID(h),
		}
	}

	// Queue last: a finished-but-unhappy entry outranks everything.
	for _, q := range queue {
		hash := strings.ToLower(strings.TrimSpace(q.DownloadID))
		if hash == "" || !queueIsStuck(q) {
			continue
		}
		detail := strings.TrimSpace(q.TrackedState)
		if len(q.StatusMessages) > 0 && strings.TrimSpace(q.StatusMessages[0].Text) != "" {
			detail = strings.TrimSpace(q.StatusMessages[0].Text)
		}
		// A copy already in the library used to downgrade this to "imported"
		// and drop the badge, on the reasoning that the arr was simply
		// refusing a duplicate. That reasoning only holds if the arr is
		// refusing a duplicate, and the arr says nothing about why it is
		// blocked: it reports the same importBlocked whether the cause is a
		// duplicate, an import exclusion, a missing file or a rename it
		// cannot make. The library holding some other release of the same
		// film says nothing about whether this download was ever taken
		// delivery of, and collapsing the two meant a genuinely blocked
		// download was indistinguishable from a clean leftover. The block is
		// kept, with the context noted.
		if h, ok := grabbed[hash]; ok {
			if has, known := libraryHasFile(h); known && has {
				detail += " - a copy is already in the library"
			}
		}
		states[hash] = ArrState{Source: source, State: "stuck", Title: q.Title, Detail: detail}
	}
	return states
}

// queueIsStuck reports a finished download the arr cannot finish with.
// trackedDownloadStatus is authoritative: "ok" means the arr is content with
// the download whatever the state field says, and an empty status means
// unknown, which is deliberately not flagged. Only a status the arr reports as
// unhealthy, or a recognised bad state, counts.
func queueIsStuck(q arrQueueItem) bool {
	if !strings.EqualFold(strings.TrimSpace(q.Status), "completed") {
		return false
	}
	status := strings.ToLower(strings.TrimSpace(q.TrackedStatus))
	state := strings.ToLower(strings.TrimSpace(q.TrackedState))
	if status == "ok" {
		return false
	}
	if status != "" {
		return true
	}
	// No status reported at all: fall back to the state name.
	return stuckStates[state]
}

// RegrabTarget is one media item the arr should search for again.
type RegrabTarget struct {
	Source  string `json:"source"`
	MediaID int    `json:"mediaId"`
	Title   string `json:"title"`
}

// RegrabResult reports what a re-grab actually did.
type RegrabResult struct {
	// Candidates is how many downloads looked re-grabbable before anything was
	// sent, so the UI can show a count before committing to real traffic.
	Candidates int            `json:"candidates"`
	Sent       int            `json:"sent"`
	Targets    []RegrabTarget `json:"targets,omitempty"`
	Errors     []string       `json:"errors,omitempty"`
}

// Regrab asks the arrs to search again for the given downloads whose media is
// tracked but has no file. This is the only action that recovers a genuinely
// missing download: RefreshMonitoredDownloads only re-checks what is already
// staged.
//
// Deliberately scoped to an explicit selection. A mass sweep would re-grab
// every tracked-but-missing title at once, which is a large and irreversible
// commitment of bandwidth that nobody should trigger by accident.
//
// Hashes are matched against the server's own snapshot, so the caller can only
// ever ask for media the server already knows is missing; no media id is ever
// taken from the request.
func (t *ArrTracker) Regrab(ctx context.Context, hashes []string, which string) (RegrabResult, error) {
	if t == nil || !t.configured() {
		return RegrabResult{}, fmt.Errorf("no Radarr or Sonarr configured")
	}
	want := strings.ToLower(strings.TrimSpace(which))
	if want == "" || want == "all" {
		want = "both"
	}

	snap := t.Snapshot(ctx)
	if snap == nil {
		return RegrabResult{}, fmt.Errorf("no arr snapshot available")
	}

	wanted := make(map[string]bool, len(hashes))
	for _, h := range hashes {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			wanted[h] = true
		}
	}
	if len(wanted) == 0 {
		return RegrabResult{}, fmt.Errorf("nothing selected")
	}

	bySource := map[string][]RegrabTarget{}
	seen := map[string]bool{}
	var res RegrabResult
	for hash, st := range snap.byHash {
		if !wanted[hash] || st.State != "unimported" || st.MediaID <= 0 {
			continue
		}
		if want != "both" && st.Source != want {
			continue
		}
		key := fmt.Sprintf("%s:%d:%s", st.Source, st.MediaID, st.Title)
		if seen[key] {
			continue
		}
		seen[key] = true
		bySource[st.Source] = append(bySource[st.Source], RegrabTarget{
			Source: st.Source, MediaID: st.MediaID, Title: st.Title,
		})
	}

	for _, src := range []string{"radarr", "sonarr"} {
		targets := bySource[src]
		if len(targets) == 0 {
			continue
		}
		res.Candidates += len(targets)
		client := t.radarr
		if src == "sonarr" {
			client = t.sonarr
		}
		if client == nil || !client.enabled() {
			res.Errors = append(res.Errors, src+" is not configured")
			continue
		}
		ids := make([]int, 0, len(targets))
		for _, tg := range targets {
			ids = append(ids, tg.MediaID)
		}
		if err := client.search(ctx, ids); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", src, err))
			continue
		}
		res.Sent += len(targets)
		if len(res.Targets) < 60 {
			res.Targets = append(res.Targets, targets...)
		}
	}

	t.Invalidate()
	if res.Candidates == 0 {
		return res, fmt.Errorf("none of the selected downloads are missing a file")
	}
	return res, nil
}

// ScanPath asks the arr to import a finished folder, the same command its
// download client would trigger after a completed download.
func (t *ArrTracker) ScanPath(ctx context.Context, path, mediaType string) error {
	if t == nil {
		return errors.New("no Radarr or Sonarr configured")
	}
	client := t.radarr
	command := "DownloadedMoviesScan"
	if mediaType == "episode" {
		client = t.sonarr
		command = "DownloadedEpisodesScan"
	}
	if client == nil || !client.enabled() {
		name := "Radarr"
		if mediaType == "episode" {
			name = "Sonarr"
		}
		return fmt.Errorf("%s is not configured", name)
	}
	return client.post(ctx, "/command", map[string]any{"name": command, "path": path}, nil)
}

func (t *ArrTracker) Refresh(ctx context.Context, which string) ([]string, error) {
	if t == nil {
		return nil, fmt.Errorf("no arrs configured")
	}
	targets := map[string]*arrClient{}
	switch strings.ToLower(strings.TrimSpace(which)) {
	case "radarr":
		targets["radarr"] = t.radarr
	case "sonarr":
		targets["sonarr"] = t.sonarr
	case "", "both", "all":
		targets["radarr"] = t.radarr
		targets["sonarr"] = t.sonarr
	default:
		return nil, fmt.Errorf("unknown arr %q", which)
	}

	var done []string
	var firstErr error
	names := make([]string, 0, len(targets))
	for n := range targets {
		names = append(names, n)
	}
	sort.Strings(names)

	for _, name := range names {
		c := targets[name]
		if c == nil || !c.enabled() {
			continue
		}
		if err := c.refreshMonitoredDownloads(ctx); err != nil {
			log.Printf("arr refresh %s: %v", name, err)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		done = append(done, name)
	}
	t.Invalidate()
	if firstErr != nil {
		return done, firstErr
	}
	if len(done) == 0 {
		return done, fmt.Errorf("no configured %s to refresh", which)
	}
	return done, nil
}
