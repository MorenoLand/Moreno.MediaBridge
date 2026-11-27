package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

func (s *server) remoteAdmin(w http.ResponseWriter, r *http.Request) (Session, bool) {
	sess, ok := s.currentSession(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return Session{}, false
	}
	if !sess.IsAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "remote Jellyfin sync requires a Jellyfin administrator"})
		return Session{}, false
	}
	return sess, true
}

func (s *server) handleRemoteAccounts(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.remoteAdmin(w, r); !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"accounts": s.remote.List()})
	case http.MethodPost:
		var req struct {
			Label    string `json:"label"`
			URL      string `json:"url"`
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
			return
		}
		base, err := normalizeRemoteURL(req.URL)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		req.Username = strings.TrimSpace(req.Username)
		if req.Username == "" || req.Password == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "username and password are required"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		acc, err := remoteLogin(ctx, base, req.Username, req.Password)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		if strings.TrimSpace(req.Label) != "" {
			acc.Label = strings.TrimSpace(req.Label)
		}
		acc, err = s.remote.Add(acc)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		infoLog.Printf("remote account added %s", acc.Label)
		writeJSON(w, http.StatusOK, map[string]any{"account": acc.View()})
	default:
		methodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *server) handleRemoteLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.remoteAdmin(w, r); !ok {
		return
	}
	var req struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil || req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing account"})
		return
	}
	s.remoteJobs.CancelAccount(req.ID)
	s.remoteJobs.ForgetAccount(req.ID)
	if err := s.remote.Remove(req.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	infoLog.Printf("remote account removed %s", req.ID)
	writeJSON(w, http.StatusOK, map[string]any{"loggedOut": true})
}

func (s *server) remoteAccount(w http.ResponseWriter, r *http.Request) (RemoteAccount, bool) {
	id := strings.TrimSpace(r.URL.Query().Get("account"))
	acc, ok := s.remote.Get(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown remote account"})
		return RemoteAccount{}, false
	}
	return acc, true
}

func (s *server) handleRemoteViews(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.remoteAdmin(w, r); !ok {
		return
	}
	acc, ok := s.remoteAccount(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	items, err := remoteViews(ctx, acc)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *server) handleRemoteItems(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.remoteAdmin(w, r)
	if !ok {
		return
	}
	acc, ok := s.remoteAccount(w, r)
	if !ok {
		return
	}
	parent := strings.TrimSpace(r.URL.Query().Get("parent"))
	if parent == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing library"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	items, err := remoteItems(ctx, acc, parent)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	s.annotateLocalItems(ctx, sess, items)
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *server) remoteSeriesSizes(ctx context.Context, acc RemoteAccount, parent string) map[string]int64 {
	key := acc.ID + "|" + parent
	s.remoteSizeMu.Lock()
	if hit, ok := s.remoteSizes[key]; ok && time.Since(hit.at) < 10*time.Minute {
		sizes := hit.sizes
		s.remoteSizeMu.Unlock()
		return sizes
	}
	s.remoteSizeMu.Unlock()
	sizes := remoteChildSizes(ctx, acc, parent, "series")
	s.remoteSizeMu.Lock()
	if s.remoteSizes == nil || len(s.remoteSizes) > 64 {
		s.remoteSizes = map[string]remoteSizeEntry{}
	}
	s.remoteSizes[key] = remoteSizeEntry{at: time.Now(), sizes: sizes}
	s.remoteSizeMu.Unlock()
	return sizes
}

type remoteSizeView struct {
	ID        string `json:"id"`
	Size      int64  `json:"size,omitempty"`
	LocalSize int64  `json:"localSize,omitempty"`
	Local     bool   `json:"local,omitempty"`
}

func (s *server) handleRemoteSizes(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.remoteAdmin(w, r)
	if !ok {
		return
	}
	acc, ok := s.remoteAccount(w, r)
	if !ok {
		return
	}
	parent := strings.TrimSpace(r.URL.Query().Get("parent"))
	if parent == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing library"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	items, err := remoteItemsLite(ctx, acc, parent)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	hasSeries := false
	for _, item := range items {
		if item.Type == "Series" {
			hasSeries = true
			break
		}
	}
	var remoteSizes map[string]int64
	var wg sync.WaitGroup
	if hasSeries {
		wg.Add(1)
		go func() {
			defer wg.Done()
			remoteSizes = s.remoteSeriesSizes(ctx, acc, parent)
		}()
	}
	lib := s.localLibraryFor(ctx, sess)
	matches := map[string]localCopy{}
	var seriesIDs, movieIDs []string
	if lib != nil {
		for _, item := range items {
			found, ok := lib.match(item.Type, item.ProviderIds, item.Name, item.ProductionYear)
			if !ok {
				continue
			}
			matches[item.ID] = found
			switch found.Type {
			case "Series":
				seriesIDs = append(seriesIDs, found.ID)
			case "Movie":
				movieIDs = append(movieIDs, found.ID)
			}
		}
	}
	localSeries := s.localSeriesTotals(ctx, sess, seriesIDs)
	localMovies := s.localItemSizes(ctx, sess, movieIDs)
	wg.Wait()
	out := make([]remoteSizeView, 0, len(items))
	for _, item := range items {
		entry := remoteSizeView{ID: item.ID, Size: remoteSizes[item.ID]}
		if found, ok := matches[item.ID]; ok {
			entry.Local = true
			if found.Type == "Series" {
				entry.LocalSize = localSeries[found.ID]
			} else {
				entry.LocalSize = localMovies[found.ID]
			}
		}
		if entry.Size == 0 && !entry.Local {
			continue
		}
		out = append(out, entry)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *server) handleRemoteSeasons(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.remoteAdmin(w, r)
	if !ok {
		return
	}
	acc, ok := s.remoteAccount(w, r)
	if !ok {
		return
	}
	series := strings.TrimSpace(r.URL.Query().Get("series"))
	if series == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing series"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	items, err := remoteSeasons(ctx, acc, series)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	if seriesItem, seriesErr := remoteItemByID(ctx, acc, series); seriesErr == nil {
		s.annotateLocalSeasons(ctx, sess, seriesItem, items)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *server) handleRemoteEpisodes(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.remoteAdmin(w, r)
	if !ok {
		return
	}
	acc, ok := s.remoteAccount(w, r)
	if !ok {
		return
	}
	series := strings.TrimSpace(r.URL.Query().Get("series"))
	season := strings.TrimSpace(r.URL.Query().Get("season"))
	if series == "" || season == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing series or season"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	items, err := remoteEpisodes(ctx, acc, series, season)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	if seriesItem, seriesErr := remoteItemByID(ctx, acc, series); seriesErr == nil {
		s.annotateLocalEpisodes(ctx, sess, seriesItem, items)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *server) remoteBatchDetails(batchID string) (TorrentDetails, error) {
	jobs := s.remoteJobs.BatchJobs(batchID)
	if len(jobs) == 0 {
		return TorrentDetails{}, errors.New("unknown remote batch")
	}
	scan := ""
	for _, job := range jobs {
		if scan == "" {
			scan = job.ScanPath
		}
	}
	if scan == "" {
		return TorrentDetails{}, errors.New("the batch has no staging folder")
	}
	root := filepath.Dir(scan)
	labels := []string{"radarr"}
	if jobs[0].MediaType == "episode" {
		labels = []string{"tv-sonarr"}
	}
	details := TorrentDetails{Torrent: Torrent{
		Name:        filepath.Base(scan),
		DownloadDir: root,
		PercentDone: 1,
		Labels:      labels,
	}}
	for _, job := range jobs {
		if job.Status != "done" && !(job.Total > 0 && job.Done >= job.Total) {
			continue
		}
		// Jobs keep the path they were downloaded to. After a sort has moved
		// the file, that path is stale and must not be offered again.
		if info, statErr := os.Stat(job.Dest); statErr != nil || info.IsDir() {
			continue
		}
		rel, err := filepath.Rel(root, job.Dest)
		if err != nil {
			rel = filepath.Base(job.Dest)
		}
		details.Files = append(details.Files, TorrentFile{
			Name: rel, Length: job.Total, BytesCompleted: job.Done, Wanted: true, PercentDone: 1,
		})
	}
	if len(details.Files) == 0 {
		return TorrentDetails{}, errors.New("there are no finished files to sort")
	}
	return details, nil
}

func (s *server) handleRemoteSort(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.remoteAdmin(w, r); !ok {
		return
	}
	var req struct {
		BatchID  string `json:"batchId"`
		Arr      string `json:"arr"`
		DestRoot string `json:"destRoot"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	details, err := s.remoteBatchDetails(req.BatchID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	preview, err := s.sortPreview(ctx, details, req.Arr)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	if req.DestRoot != "" && s.useLocalSort() {
		if err := remapSortRoot(&preview, s.cfg.Library, req.DestRoot); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, preview)
}

func (s *server) handleRemoteSortApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.remoteAdmin(w, r); !ok {
		return
	}
	var req SortApplyRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	batchID := r.URL.Query().Get("batchId")
	if batchID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing batch"})
		return
	}
	details, err := s.remoteBatchDetails(batchID)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	req.RemoveTorrent = false
	req.DeleteData = false
	res, err := s.sortApply(ctx, details, req)
	if err == nil && req.DestRoot != "" {
		s.rememberSortRoot(req.DestRoot)
	}
	if err != nil {
		res.Error = err.Error()
		res.Warnings = append(res.Warnings, err.Error())
		writeJSON(w, http.StatusBadGateway, res)
		return
	}
	for _, job := range s.remoteJobs.BatchJobs(batchID) {
		if _, statErr := os.Stat(job.Dest); os.IsNotExist(statErr) {
			s.remoteJobs.MarkSorted(job.ID)
		}
	}
	if scan := s.remoteJobs.ScanPath(batchID); scan != "" {
		s.remoteJobs.PruneStaging(scan)
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) handleRemoteItem(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.remoteAdmin(w, r); !ok {
		return
	}
	acc, ok := s.remoteAccount(w, r)
	if !ok {
		return
	}
	item := strings.TrimSpace(r.URL.Query().Get("item"))
	if item == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing item"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	var out struct {
		Name              string   `json:"Name"`
		Overview          string   `json:"Overview"`
		ProductionYear    int      `json:"ProductionYear"`
		Type              string   `json:"Type"`
		BackdropImageTags []string `json:"BackdropImageTags"`
	}
	q := url.Values{"Fields": {"Overview"}}
	err := remoteGet(ctx, acc, "/Users/"+url.PathEscape(acc.UserID)+"/Items/"+url.PathEscape(item), q, &out)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name": out.Name, "overview": out.Overview, "year": out.ProductionYear,
		"type": out.Type, "backdrop": len(out.BackdropImageTags) > 0,
	})
}

func (s *server) handleRemoteImage(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.remoteAdmin(w, r); !ok {
		return
	}
	acc, ok := s.remoteAccount(w, r)
	if !ok {
		return
	}
	item := strings.TrimSpace(r.URL.Query().Get("item"))
	if item == "" {
		http.NotFound(w, r)
		return
	}
	kind := "Primary"
	switch strings.ToLower(r.URL.Query().Get("type")) {
	case "backdrop":
		kind = "Backdrop"
	case "thumb":
		kind = "Thumb"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	cacheKey := imageCacheKey(acc.ID, item, kind)
	if s.imageCache != nil {
		if data, ok := s.imageCache.Get(cacheKey); ok {
			w.Header().Set("Content-Type", http.DetectContentType(data))
			w.Header().Set("Cache-Control", "private, max-age=86400")
			_, _ = w.Write(data)
			return
		}
	}
	max := "maxHeight=300&quality=80"
	if kind == "Backdrop" {
		max = "maxWidth=1200&quality=80"
	}
	u := strings.TrimRight(acc.URL, "/") + "/Items/" + url.PathEscape(item) + "/Images/" + kind + "?" + max
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	req.Header.Set("Authorization", `MediaBrowser Token="`+acc.Token+`"`)
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		http.NotFound(w, r)
		return
	}
	if ct := resp.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	}
	w.Header().Set("Cache-Control", "private, max-age=86400")
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if readErr != nil {
		http.NotFound(w, r)
		return
	}
	if s.imageCache != nil {
		s.imageCache.Put(cacheKey, data)
	}
	_, _ = w.Write(data)
}

func (s *server) handleRemoteRoot(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.remoteAdmin(w, r); !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	root, err := s.transmission.DownloadDir(ctx)
	if err != nil {
		if cached := s.cachedRemoteRoot(); cached != "" {
			writeJSON(w, http.StatusOK, map[string]any{"root": cached, "stale": true})
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	s.setRemoteRoot(root)
	writeJSON(w, http.StatusOK, map[string]any{"root": root})
}

func (s *server) handleRemoteJobs(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.remoteAdmin(w, r); !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"jobs": s.remoteJobs.List()})
	case http.MethodPost:
		var req struct {
			AccountID  string   `json:"accountId"`
			Root       string   `json:"root"`
			BatchTitle string   `json:"batchTitle"`
			ImageItem  string   `json:"imageItem"`
			ItemIDs    []string `json:"itemIds"`
			Replace    bool     `json:"replace"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 128<<10)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
			return
		}
		acc, ok := s.remote.Get(req.AccountID)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown remote account"})
			return
		}
		root := strings.TrimSpace(req.Root)
		if root == "" {
			root = s.cachedRemoteRoot()
		}
		if root == "" {
			var err error
			root, err = s.transmission.DownloadDir(r.Context())
			if err != nil {
				writeJSON(w, http.StatusBadGateway, map[string]string{"error": "could not read the daemon download folder: " + err.Error()})
				return
			}
			s.setRemoteRoot(root)
		}
		if !filepath.IsAbs(root) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "destination root must be an absolute path"})
			return
		}
		if len(req.ItemIDs) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "select at least one item"})
			return
		}
		if len(req.ItemIDs) > 1000 {
			req.ItemIDs = req.ItemIDs[:1000]
		}
		ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
		defer cancel()
		items := make([]remoteItem, len(req.ItemIDs))
		var failures []string
		var mu sync.Mutex
		sem := make(chan struct{}, 8)
		var wg sync.WaitGroup
		for i, id := range req.ItemIDs {
			wg.Add(1)
			go func(i int, id string) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				item, err := remoteItemByID(ctx, acc, id)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					failures = append(failures, err.Error())
					return
				}
				if item.Type != "Episode" && item.Type != "Movie" {
					failures = append(failures, item.Name+": not a movie or episode")
					return
				}
				items[i] = item
			}(i, id)
		}
		wg.Wait()
		ready := items[:0]
		for _, item := range items {
			if item.ID != "" {
				ready = append(ready, item)
			}
		}
		jobs := s.remoteJobs.StartBatch(acc, ready, root, req.BatchTitle, req.ImageItem, req.Replace)
		infoLog.Printf("remote queue account=%s jobs=%d failed=%d", acc.ID, len(jobs), len(failures))
		writeJSON(w, http.StatusOK, map[string]any{"jobs": jobs, "errors": failures, "batches": s.remoteJobs.Batches()})
	default:
		methodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *server) handleRemoteCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.remoteAdmin(w, r); !ok {
		return
	}
	var req struct {
		ID      string `json:"id"`
		BatchID string `json:"batchId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	if req.BatchID != "" {
		s.remoteJobs.CancelBatch(req.BatchID)
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
		return
	}
	if req.ID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing job"})
		return
	}
	s.remoteJobs.Cancel(req.ID)
	writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
}

func (s *server) handleRemoteAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.remoteAdmin(w, r); !ok {
		return
	}
	var req struct {
		Action    string `json:"action"`
		ID        string `json:"id"`
		BatchID   string `json:"batchId"`
		AccountID string `json:"accountId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	accID := req.AccountID
	if accID == "" && req.ID != "" {
		if job, ok := s.remoteJobs.Get(req.ID); ok {
			accID = job.AccountID
		}
	}
	if accID == "" && req.BatchID != "" {
		for _, job := range s.remoteJobs.BatchJobs(req.BatchID) {
			accID = job.AccountID
			break
		}
	}
	acc, ok := s.remote.Get(accID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown remote account"})
		return
	}
	switch req.Action {
	case "start", "force-start":
		if req.BatchID != "" {
			writeJSON(w, http.StatusOK, map[string]any{"started": s.remoteJobs.StartJobs(acc, req.BatchID)})
			return
		}
		if req.ID == "" || !s.remoteJobs.StartJob(acc, req.ID) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that job cannot be started"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"started": 1})
	case "remove", "remove-data":
		if req.BatchID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing batch"})
			return
		}
		n := s.remoteJobs.RemoveBatch(req.BatchID, req.Action == "remove-data")
		writeJSON(w, http.StatusOK, map[string]any{"removed": n})
		return
	case "stop":
		if req.BatchID != "" {
			writeJSON(w, http.StatusOK, map[string]any{"stopped": s.remoteJobs.PauseJobs(req.BatchID)})
			return
		}
		if req.ID == "" || !s.remoteJobs.PauseJob(req.ID) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that job cannot be stopped"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"stopped": 1})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown action"})
	}
}

func (s *server) handleRemoteRetry(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.remoteAdmin(w, r); !ok {
		return
	}
	var req struct {
		ID        string `json:"id"`
		BatchID   string `json:"batchId"`
		AccountID string `json:"accountId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	accID := req.AccountID
	if accID == "" && req.ID != "" {
		if job, ok := s.remoteJobs.Get(req.ID); ok {
			accID = job.AccountID
		}
	}
	if accID == "" && req.BatchID != "" {
		for _, job := range s.remoteJobs.BatchJobs(req.BatchID) {
			accID = job.AccountID
			break
		}
	}
	acc, ok := s.remote.Get(accID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown remote account"})
		return
	}
	if req.BatchID != "" {
		n := s.remoteJobs.RetryBatch(acc, req.BatchID)
		writeJSON(w, http.StatusOK, map[string]any{"retried": n})
		return
	}
	if req.ID == "" || !s.remoteJobs.Retry(acc, req.ID) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that job is not in a retryable state"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"retried": 1})
}

func (s *server) handleRemoteImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.remoteAdmin(w, r); !ok {
		return
	}
	var req struct {
		ID      string `json:"id"`
		BatchID string `json:"batchId"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	var jobs []RemoteJob
	if req.BatchID != "" {
		jobs = s.remoteJobs.BatchJobs(req.BatchID)
	} else if req.ID != "" {
		if job, ok := s.remoteJobs.Get(req.ID); ok {
			jobs = []RemoteJob{job}
		}
	}
	if len(jobs) == 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown job"})
		return
	}
	paths := map[string]string{}
	for _, job := range jobs {
		if job.Status == "done" && !job.Imported && job.ScanPath != "" {
			paths[job.ScanPath] = job.MediaType
		}
	}
	if len(paths) == 0 {
		imported := 0
		for _, job := range jobs {
			if job.Imported {
				imported++
			}
		}
		if imported > 0 && imported == len(jobs) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Everything in this batch is already imported."})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "There are no finished files to import."})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	var firstErr error
	for path, mediaType := range paths {
		if err := s.arrs.ScanPath(ctx, path, mediaType); err != nil {
			firstErr = err
			continue
		}
		for _, job := range jobs {
			if job.ScanPath == path {
				s.remoteJobs.MarkImported(job.ID, nil)
			}
		}
		infoLog.Printf("remote import path=%s", path)
	}
	if firstErr != nil {
		for _, job := range jobs {
			s.remoteJobs.MarkImported(job.ID, firstErr)
		}
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": firstErr.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"imported": true})
}
