package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"
)

// Download tracks one release grabbed by MediaBridge itself.
type Download struct {
	Hash      string    `json:"hash"`
	Title     string    `json:"title"`
	ItemID    string    `json:"itemId"`
	MediaType string    `json:"mediaType"`
	TMDBID    int64     `json:"tmdbId"`
	Season    int       `json:"season,omitempty"`
	Episode   int       `json:"episode,omitempty"`
	Quality   string    `json:"quality"`
	Indexer   string    `json:"indexer"`
	TorrentID int64     `json:"torrentId,omitempty"`
	Status    string    `json:"status"`
	Error     string    `json:"error,omitempty"`
	Grabbed   time.Time `json:"grabbed"`
	Updated   time.Time `json:"updated"`
}

// DownloadStore keeps native grabs in downloads.json.
type DownloadStore struct {
	mu   sync.Mutex
	path string
	m    map[string]Download
}

func loadDownloadStore(path string) (*DownloadStore, error) {
	st := &DownloadStore{path: path, m: map[string]Download{}}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &st.m); err != nil {
		return nil, fmt.Errorf("downloads.json: %w", err)
	}
	return st, nil
}

func (st *DownloadStore) saveLocked() error { return saveJSON(st.path, st.m) }

func (st *DownloadStore) Add(dl Download) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	dl.Grabbed, dl.Updated = time.Now().UTC(), time.Now().UTC()
	st.m[dl.Hash] = dl
	return st.saveLocked()
}

func (st *DownloadStore) Update(hash string, fn func(*Download)) {
	st.mu.Lock()
	defer st.mu.Unlock()
	dl, ok := st.m[hash]
	if !ok {
		return
	}
	fn(&dl)
	dl.Updated = time.Now().UTC()
	st.m[hash] = dl
	_ = st.saveLocked()
}

func (st *DownloadStore) Get(hash string) (Download, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	dl, ok := st.m[hash]
	return dl, ok
}

func (st *DownloadStore) List() []Download {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make([]Download, 0, len(st.m))
	for _, dl := range st.m {
		out = append(out, dl)
	}
	return out
}

func (st *DownloadStore) Active(itemID string) bool {
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, dl := range st.m {
		if dl.ItemID == itemID && (dl.Status == "grabbed" || dl.Status == "downloading") {
			return true
		}
	}
	return false
}

func (s *server) grabRelease(ctx context.Context, rel Release, item CatalogItem, season, episode int) (Download, error) {
	link := strings.TrimSpace(rel.Magnet)
	if link == "" {
		link = strings.TrimSpace(rel.DownloadURL)
	}
	if link == "" {
		return Download{}, errors.New("release has no magnet or download URL")
	}
	res, err := s.transmission.AddTorrent(ctx, link, nil, "", false)
	if err != nil {
		return Download{}, err
	}
	var id int64
	if res.Added {
		id = res.ID
	} else if res.Duplicate {
		id = res.ID
	}
	dl := Download{
		Hash: rel.Hash, Title: rel.Title, ItemID: item.ID, MediaType: item.MediaType,
		TMDBID: item.TMDBID, Season: season, Episode: episode, Quality: rel.Quality.Name,
		Indexer: rel.Indexer, TorrentID: id, Status: "grabbed",
	}
	if err := s.downloads.Add(dl); err != nil {
		return dl, err
	}
	infoLog.Printf("grabbed %s for %s (%s)", rel.Title, item.Title, rel.Indexer)
	return dl, nil
}

// processNativeDownloads imports completed native grabs through the local sorter.
func (s *server) processNativeDownloads(ctx context.Context) {
	active := s.downloads.List()
	if len(active) == 0 {
		return
	}
	torrents, err := s.transmission.Torrents(ctx)
	if err != nil {
		return
	}
	byHash := map[string]Torrent{}
	for _, tor := range torrents {
		byHash[strings.ToLower(tor.HashString)] = tor
	}
	for _, dl := range active {
		if dl.Status != "grabbed" && dl.Status != "downloading" {
			continue
		}
		tor, ok := byHash[strings.ToLower(dl.Hash)]
		if !ok {
			if time.Since(dl.Grabbed) > 30*time.Minute {
				s.downloads.Update(dl.Hash, func(d *Download) { d.Status = "failed"; d.Error = "torrent disappeared from Transmission" })
			}
			continue
		}
		if tor.PercentDone < 1 {
			s.downloads.Update(dl.Hash, func(d *Download) { d.Status = "downloading" })
			continue
		}
		// Stop first so Windows closes the file handles; the next pass imports
		// once the daemon reports status 0.
		if tor.Status != 0 {
			if err := s.transmission.Stop(ctx, []int64{tor.ID}); err != nil {
				log.Printf("native import stop %s: %v", tor.Name, err)
			}
			continue
		}
		details, err := s.transmission.Details(ctx, tor.ID)
		if err != nil {
			continue
		}
		preview, err := localSortPreview(details, s.cfg.Library)
		if err != nil || preview.Error != "" {
			s.downloads.Update(dl.Hash, func(d *Download) {
				d.Status = "failed"
				if err != nil {
					d.Error = err.Error()
				} else {
					d.Error = preview.Error
				}
			})
			continue
		}
		var paths []string
		for _, m := range preview.Matches {
			if m.Blocked || m.DestExists {
				continue
			}
			paths = append(paths, m.Path)
		}
		if len(paths) == 0 {
			s.downloads.Update(dl.Hash, func(d *Download) {
				d.Status = "failed"
				d.Error = "nothing safe to import: every match is blocked or already exists"
			})
			continue
		}
		res, err := localSortApply(ctx, details, SortApplyRequest{
			TorrentID: tor.ID, Engine: "move", Paths: paths, RemoveTorrent: true, DeleteData: true,
		}, s.cfg.Library)
		if err != nil {
			s.downloads.Update(dl.Hash, func(d *Download) { d.Status = "failed"; d.Error = err.Error() })
			continue
		}
		if rerr := s.transmission.Remove(ctx, []int64{tor.ID}, true); rerr != nil {
			log.Printf("native import remove %s: %v", tor.Name, rerr)
		}
		s.downloads.Update(dl.Hash, func(d *Download) { d.Status = "imported"; d.Error = "" })
		s.notify("available", MediaRequest{
			ID: dl.ItemID, MediaType: dl.MediaType, TMDBID: dl.TMDBID,
			Title: dl.Title, Status: "available",
		}, "Imported into the library")
		_, _ = s.catalog.Update(dl.ItemID, func(item *CatalogItem) {
			item.LastImport = time.Now().UTC()
			if dl.MediaType == "movie" {
				item.FileQuality = qualityFromName(parseReleaseName(dl.Title)).ID
			}
		})
		infoLog.Printf("imported %s: %s", dl.Title, res.Summary)
	}
}

// searchItemAsync runs one search pass for a catalog item in the background.
func (s *server) searchItemAsync(item CatalogItem) {
	if s.downloads.Active(item.ID) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		lib, _ := s.jellyfinLibrary(ctx)
		if item.MediaType == "movie" {
			if rel, found := s.findForItem(ctx, item, 0, 0, lib); found {
				_, _ = s.grabRelease(ctx, rel, item, 0, 0)
			}
		} else {
			have := lib.seasons(item)
			for _, season := range wantedSeasons(item, have) {
				if rel, found := s.findForItem(ctx, item, season.Number, 0, lib); found {
					_, _ = s.grabRelease(ctx, rel, item, season.Number, 0)
				}
			}
		}
		_, _ = s.catalog.Update(item.ID, func(it *CatalogItem) { it.LastSearch = time.Now().UTC() })
	}()
}

// cancelDownloadsForItem removes active grabs that belong to a dropped request.
func (s *server) cancelDownloadsForItem(ctx context.Context, itemID string) {
	for _, dl := range s.downloads.List() {
		if dl.ItemID != itemID || (dl.Status != "grabbed" && dl.Status != "downloading") {
			continue
		}
		if dl.TorrentID > 0 {
			_ = s.transmission.Remove(ctx, []int64{dl.TorrentID}, true)
		}
		s.downloads.Update(dl.Hash, func(d *Download) {
			d.Status = "cancelled"
			d.Error = "request removed"
		})
	}
}

// hasActiveRequest reports whether any user still holds an open request.
func (s *server) hasActiveRequest(itemID string) bool {
	for _, req := range s.requests.List() {
		if req.Status != "pending" && req.Status != "approved" {
			continue
		}
		if fmt.Sprintf("%s:%d", req.MediaType, req.TMDBID) == itemID {
			return true
		}
	}
	return false
}

// rrAutoSearch finds wanted releases and grabs the best one per item.
func (s *server) rrAutoSearch(ctx context.Context) {
	if s.cfg.RR.AutoSearch == false {
		return
	}
	lib, err := s.jellyfinLibrary(ctx)
	if err != nil {
		log.Printf("rr auto search: library scan: %v", err)
		lib = nil
	}
	max := s.cfg.RR.MaxGrabs
	if max <= 0 {
		max = 3
	}
	grabbed, attempts := 0, 0
	for _, item := range s.catalog.List() {
		if grabbed >= max || attempts >= max*6 {
			break
		}
		if !item.Monitored || s.downloads.Active(item.ID) {
			continue
		}
		// Imported arr catalogs stay passive: grabbing the backlog is what
		// Radarr was already doing, and it is not wanted here. Requests and
		// explicit Search clicks still run through searchItemAsync.
		if item.Source == "radarr" || item.Source == "sonarr" {
			continue
		}
		if !item.LastSearch.IsZero() && time.Since(item.LastSearch) < time.Duration(s.cfg.RR.SearchIntervalMinutes)*time.Minute {
			continue
		}
		attempts++
		if item.MediaType == "movie" {
			if !lib.hasMovie(item) {
				if rel, ok := s.findForItem(ctx, item, 0, 0, lib); ok {
					if _, err := s.grabRelease(ctx, rel, item, 0, 0); err != nil {
						log.Printf("rr grab %s: %v", item.Title, err)
					} else {
						grabbed++
					}
				}
			}
			_, _ = s.catalog.Update(item.ID, func(it *CatalogItem) { it.LastSearch = time.Now().UTC() })
			continue
		}
		have := lib.seasons(item)
		for _, season := range wantedSeasons(item, have) {
			if grabbed >= max {
				break
			}
			if rel, ok := s.findForItem(ctx, item, season.Number, 0, lib); ok {
				if _, err := s.grabRelease(ctx, rel, item, season.Number, 0); err != nil {
					log.Printf("rr grab %s S%02d: %v", item.Title, season.Number, err)
				} else {
					grabbed++
				}
			}
		}
		_, _ = s.catalog.Update(item.ID, func(it *CatalogItem) { it.LastSearch = time.Now().UTC() })
	}
}

func (s *server) findForItem(ctx context.Context, item CatalogItem, season, episode int, lib *librarySnapshot) (Release, bool) {
	item = s.ensureIMDB(ctx, item)
	q := SearchQuery{
		Title: item.Title, MediaType: item.MediaType, Year: item.Year,
		IMDB: item.IMDBID, TMDB: item.TMDBID, TVDB: item.TVDBID, Season: season, Episode: episode,
	}
	releases, _ := s.searchReleases(ctx, q, 100)
	profile := profileFor(item.ProfileID)
	for i := range releases {
		releases[i] = evaluateRelease(releases[i], item, profile, lib, s.rrLimits())
	}
	return pickRelease(releases, item.MediaType == "tv" && episode == 0)
}
