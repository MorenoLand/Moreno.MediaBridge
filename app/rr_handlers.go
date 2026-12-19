package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

func decodeJSON(w http.ResponseWriter, r *http.Request, max int64, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, max)).Decode(v); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return false
	}
	return true
}

func (s *server) requireSession(w http.ResponseWriter, r *http.Request) (Session, bool) {
	sess, ok := s.currentSession(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return Session{}, false
	}
	return sess, true
}

func (s *server) requireAdmin(w http.ResponseWriter, r *http.Request) (Session, bool) {
	sess, ok := s.requireSession(w, r)
	if !ok {
		return Session{}, false
	}
	if !sess.IsAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "requires a Jellyfin administrator"})
		return Session{}, false
	}
	return sess, true
}

// CatalogView adds live availability without writing it into the store.
type CatalogView struct {
	CatalogItem
	Available       bool        `json:"available"`
	HaveEpisodes    map[int]int `json:"haveEpisodes,omitempty"`
	MissingSeasons  []int       `json:"missingSeasons,omitempty"`
	MissingEpisodes int         `json:"missingEpisodes,omitempty"`
}

func (s *server) catalogView(ctx context.Context, item CatalogItem, lib *librarySnapshot) CatalogView {
	view := CatalogView{CatalogItem: item}
	if lib == nil {
		return view
	}
	if item.MediaType == "movie" {
		view.Available = lib.hasMovie(item)
		return view
	}
	have := lib.seasons(item)
	view.HaveEpisodes = have
	complete := true
	for _, season := range item.Seasons {
		if !season.Monitored || !season.Aired || season.Episodes == 0 {
			continue
		}
		if have[season.Number] < season.Episodes {
			complete = false
			view.MissingSeasons = append(view.MissingSeasons, season.Number)
			view.MissingEpisodes += season.Episodes - have[season.Number]
		}
	}
	view.Available = complete
	return view
}

func (s *server) catalogViews(ctx context.Context, items []CatalogItem) []CatalogView {
	lib, err := s.jellyfinLibrary(ctx)
	if err != nil {
		log.Printf("jellyfin library: %v", err)
		lib = nil
	}
	views := make([]CatalogView, 0, len(items))
	for _, item := range items {
		views = append(views, s.catalogView(ctx, item, lib))
	}
	return views
}

func (s *server) addCatalogItem(ctx context.Context, mediaType string, tmdbID int64, seasons []int, profileID string) (CatalogItem, error) {
	if mediaType != "movie" && mediaType != "tv" {
		return CatalogItem{}, errors.New("mediaType must be movie or tv")
	}
	if tmdbID <= 0 {
		return CatalogItem{}, errors.New("tmdbId is required")
	}
	item, err := s.tmdb.Details(ctx, mediaType, tmdbID)
	if err != nil {
		return CatalogItem{}, err
	}
	if profileID == "" {
		profileID = s.cfg.RR.Profile
	}
	item.ProfileID = profileFor(profileID).ID
	if mediaType == "movie" {
		item.RootFolder = strings.TrimSpace(s.cfg.Library.Movies)
	} else {
		item.RootFolder = strings.TrimSpace(s.cfg.Library.TV)
		if len(seasons) > 0 {
			want := map[int]bool{}
			for _, season := range seasons {
				want[season] = true
			}
			for i := range item.Seasons {
				item.Seasons[i].Monitored = want[item.Seasons[i].Number]
			}
		}
	}
	item.Source = "native"
	if existing, found := s.catalog.Get(item.ID); found {
		item.Added = existing.Added
		item.Source = existing.Source
		item.Path = existing.Path
		item.FileQuality = existing.FileQuality
		item.LastSearch = existing.LastSearch
		item.LastImport = existing.LastImport
		if item.MediaType == "tv" {
			wanted := map[int]bool{}
			for _, season := range seasons {
				wanted[season] = true
			}
			for i := range item.Seasons {
				if wanted[item.Seasons[i].Number] || (len(seasons) == 0 && item.Seasons[i].Aired) {
					item.Seasons[i].Monitored = true
					continue
				}
				for _, old := range existing.Seasons {
					if old.Number == item.Seasons[i].Number && old.Monitored {
						item.Seasons[i].Monitored = true
					}
				}
			}
		}
	}
	if err := s.catalog.Upsert(item); err != nil {
		return item, err
	}
	return item, nil
}

func (s *server) handleRRLookup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	sess, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"results": []TitleResult{}})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	results, err := s.tmdb.SearchTitles(ctx, q, r.URL.Query().Get("type"), 0)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	catalog := map[string]CatalogItem{}
	for _, item := range s.catalog.List() {
		catalog[item.ID] = item
	}
	type lookupResult struct {
		TitleResult
		CatalogID string `json:"catalogId,omitempty"`
	}
	out := make([]lookupResult, 0, len(results))
	for _, res := range results {
		id := res.MediaType + ":" + strconv.FormatInt(res.ID, 10)
		entry := lookupResult{TitleResult: res}
		if item, found := catalog[id]; found {
			entry.CatalogID = item.ID
		}
		out = append(out, entry)
	}
	_ = sess
	writeJSON(w, http.StatusOK, map[string]any{"results": out})
}

func (s *server) handleRRCatalog(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		sess, ok := s.requireSession(w, r)
		if !ok {
			return
		}
		_ = sess
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		items := s.catalog.List()
		mediaType := strings.TrimSpace(r.URL.Query().Get("type"))
		filter := strings.TrimSpace(r.URL.Query().Get("filter"))
		filtered := items[:0]
		for _, item := range items {
			if mediaType != "" && item.MediaType != mediaType {
				continue
			}
			filtered = append(filtered, item)
		}
		views := s.catalogViews(ctx, filtered)
		if filter == "missing" || filter == "wanted" {
			var keep []CatalogView
			for _, view := range views {
				if !view.Available {
					keep = append(keep, view)
				}
			}
			views = keep
		}
		if filter == "available" {
			var keep []CatalogView
			for _, view := range views {
				if view.Available {
					keep = append(keep, view)
				}
			}
			views = keep
		}
		sort.SliceStable(views, func(i, j int) bool { return views[i].Title < views[j].Title })
		writeJSON(w, http.StatusOK, map[string]any{"items": views, "count": len(views)})
	case http.MethodPost:
		if _, ok := s.requireAdmin(w, r); !ok {
			return
		}
		var body struct {
			MediaType string `json:"mediaType"`
			TMDBID    int64  `json:"tmdbId"`
			Seasons   []int  `json:"seasons"`
			ProfileID string `json:"profileId"`
		}
		if !decodeJSON(w, r, 32<<10, &body) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		item, err := s.addCatalogItem(ctx, body.MediaType, body.TMDBID, body.Seasons, body.ProfileID)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, item)
	default:
		methodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *server) handleRRMonitor(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	var body struct {
		ID        string `json:"id"`
		Monitored bool   `json:"monitored"`
		Seasons   []int  `json:"seasons"`
	}
	if !decodeJSON(w, r, 16<<10, &body) {
		return
	}
	item, ok := s.catalog.Update(body.ID, func(item *CatalogItem) {
		item.Monitored = body.Monitored
		if len(body.Seasons) > 0 {
			want := map[int]bool{}
			for _, season := range body.Seasons {
				want[season] = true
			}
			for i := range item.Seasons {
				item.Seasons[i].Monitored = want[item.Seasons[i].Number]
			}
		}
	})
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not in catalog"})
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *server) handleRRRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if !decodeJSON(w, r, 8<<10, &body) {
		return
	}
	if err := s.catalog.Remove(body.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "removed"})
}

func (s *server) handleRRWanted(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if _, ok := s.requireSession(w, r); !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	lib, err := s.jellyfinLibrary(ctx)
	if err != nil {
		lib = nil
	}
	var wanted []CatalogView
	for _, item := range s.catalog.List() {
		// Imported arr catalogs keep their monitored flags, but they are not
		// things this app decided to want. Only native adds and approved
		// requests belong on the Wanted screen.
		if !item.Monitored || item.Source != "native" {
			continue
		}
		view := s.catalogView(ctx, item, lib)
		if !view.Available {
			wanted = append(wanted, view)
		}
	}
	sort.SliceStable(wanted, func(i, j int) bool { return wanted[i].Title < wanted[j].Title })
	writeJSON(w, http.StatusOK, map[string]any{"items": wanted, "count": len(wanted)})
}

func (s *server) handleRRReleases(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if _, ok := s.requireSession(w, r); !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	if activeSolver != nil {
		cancel()
		ctx, cancel = context.WithTimeout(r.Context(), 120*time.Second)
	}
	defer cancel()
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	season, _ := strconv.Atoi(r.URL.Query().Get("season"))
	episode, _ := strconv.Atoi(r.URL.Query().Get("episode"))
	var q SearchQuery
	var item CatalogItem
	haveItem := false
	if id != "" {
		item, haveItem = s.catalog.Get(id)
		if !haveItem {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not in catalog"})
			return
		}
		item = s.ensureIMDB(ctx, item)
		q = SearchQuery{
			Title: item.Title, MediaType: item.MediaType, Year: item.Year,
			IMDB: item.IMDBID, TMDB: item.TMDBID, TVDB: item.TVDBID, Season: season, Episode: episode,
		}
	} else {
		q = SearchQuery{
			Title: r.URL.Query().Get("q"), MediaType: r.URL.Query().Get("type"),
			Query: r.URL.Query().Get("q"),
		}
		q.Year, _ = strconv.Atoi(r.URL.Query().Get("year"))
		if q.Title == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "q or id is required"})
			return
		}
	}
	releases, errs := s.searchReleases(ctx, q, 100)
	lib, _ := s.jellyfinLibrary(ctx)
	profile := profileFor(s.cfg.RR.Profile)
	if haveItem {
		profile = profileFor(item.ProfileID)
		for i := range releases {
			releases[i] = evaluateRelease(releases[i], item, profile, lib, s.rrLimits())
		}
	} else {
		for i := range releases {
			releases[i].Parsed = parseReleaseName(releases[i].Title)
			releases[i].Quality = qualityFromName(releases[i].Parsed)
			if releases[i].Quality.ID == 0 {
				releases[i].Rejected = "unknown quality"
			}
		}
	}
	if s.cfg.RR.BlockAdult {
		kept := releases[:0]
		for _, rel := range releases {
			if looksAdult(rel.Title, rel.Category) {
				continue
			}
			kept = append(kept, rel)
		}
		releases = kept
	}
	writeJSON(w, http.StatusOK, map[string]any{"releases": releases, "errors": errs})
}

func (s *server) handleRRGrab(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	var body struct {
		ID      string `json:"id"`
		Hash    string `json:"hash"`
		Season  int    `json:"season"`
		Episode int    `json:"episode"`
		Force   bool   `json:"force"`
	}
	if !decodeJSON(w, r, 16<<10, &body) {
		return
	}
	item, ok := s.catalog.Get(body.ID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not in catalog"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	lib, _ := s.jellyfinLibrary(ctx)
	profile := profileFor(item.ProfileID)
	var chosen Release
	found := false
	if cached, ok := s.releaseByHash(body.Hash); ok {
		chosen = evaluateRelease(cached, item, profile, lib, s.rrLimits())
		found = true
	} else {
		q := SearchQuery{
			Title: item.Title, MediaType: item.MediaType, Year: item.Year,
			IMDB: item.IMDBID, TMDB: item.TMDBID, TVDB: item.TVDBID, Season: body.Season, Episode: body.Episode,
		}
		releases, _ := s.searchReleases(ctx, q, 100)
		for _, rel := range releases {
			if !strings.EqualFold(rel.Hash, body.Hash) {
				continue
			}
			chosen = evaluateRelease(rel, item, profile, lib, s.rrLimits())
			found = true
			break
		}
	}
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "that release is no longer offered by the indexers"})
		return
	}
	if chosen.Rejected != "" && !body.Force {
		writeJSON(w, http.StatusConflict, map[string]string{"error": chosen.Rejected})
		return
	}
	if chosen.Rejected != "" {
		infoLog.Printf("forced grab over rejection: %s", chosen.Rejected)
	}
	dl, err := s.grabRelease(ctx, chosen, item, body.Season, body.Episode)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, dl)
}

func (s *server) handleRRSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if !decodeJSON(w, r, 8<<10, &body) {
		return
	}
	item, ok := s.catalog.Get(body.ID)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not in catalog"})
		return
	}
	s.searchItemAsync(item)
	writeJSON(w, http.StatusOK, map[string]string{"status": "searching"})
}

func (s *server) handleRRRequests(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		all := s.requests.List()
		out := make([]MediaRequest, 0, len(all))
		for _, req := range all {
			if !sess.IsAdmin && req.UserID != sess.JellyfinUserID {
				continue
			}
			out = append(out, req)
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Created.After(out[j].Created) })
		writeJSON(w, http.StatusOK, map[string]any{"items": out})
	case http.MethodPost:
		var body struct {
			MediaType string `json:"mediaType"`
			TMDBID    int64  `json:"tmdbId"`
			Seasons   []int  `json:"seasons"`
			Note      string `json:"note"`
		}
		if !decodeJSON(w, r, 32<<10, &body) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		item, err := s.tmdb.Details(ctx, body.MediaType, body.TMDBID)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		for _, req := range s.requests.List() {
			if req.TMDBID == body.TMDBID && req.MediaType == body.MediaType && req.UserID == sess.JellyfinUserID &&
				(req.Status == "pending" || req.Status == "approved") {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "you already requested this"})
				return
			}
		}
		policy, hasPolicy := s.userPolicies.Get(sess.JellyfinUserID)
		if hasPolicy && !policy.AllowRequests {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "requests are disabled for your account"})
			return
		}
		status := "pending"
		autoApprove := s.cfg.RR.AutoApprove
		if hasPolicy {
			autoApprove = policy.AutoApprove
		}
		if sess.IsAdmin || autoApprove {
			status = "approved"
		}
		req, err := s.requests.Add(MediaRequest{
			MediaType: body.MediaType, TMDBID: body.TMDBID, Title: item.Title, Year: item.Year,
			Poster: item.Poster, Seasons: body.Seasons, UserID: sess.JellyfinUserID,
			UserName: sess.Username, Status: status, Note: body.Note,
		})
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		if status == "approved" {
			if item, err := s.addCatalogItem(ctx, req.MediaType, req.TMDBID, req.Seasons, ""); err != nil {
				log.Printf("request %s add: %v", req.ID, err)
			} else {
				s.searchItemAsync(item)
			}
		}
		s.notify(status, req, "Request created")
		writeJSON(w, http.StatusOK, req)
	default:
		methodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *server) handleRRRequestStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	sess, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	var body struct {
		ID         string `json:"id"`
		Status     string `json:"status"`
		SkipSearch bool   `json:"skipSearch"`
	}
	if !decodeJSON(w, r, 8<<10, &body) {
		return
	}
	if body.Status != "pending" && body.Status != "approved" && body.Status != "declined" && body.Status != "available" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown status"})
		return
	}
	existing, found := s.requests.Get(body.ID)
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "request not found"})
		return
	}
	owner := existing.UserID == sess.JellyfinUserID
	if !sess.IsAdmin && !(owner && existing.Status == "pending" && body.Status == "declined") {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "requires a Jellyfin administrator"})
		return
	}
	req, _ := s.requests.Update(body.ID, func(req *MediaRequest) { req.Status = body.Status })
	s.notify(body.Status, req, "Request status changed")
	if body.Status == "approved" {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		if item, err := s.addCatalogItem(ctx, req.MediaType, req.TMDBID, req.Seasons, ""); err != nil {
			log.Printf("request %s add: %v", req.ID, err)
		} else if !body.SkipSearch {
			s.searchItemAsync(item)
		}
	}
	if body.Status == "declined" {
		itemID := fmt.Sprintf("%s:%d", existing.MediaType, existing.TMDBID)
		if !s.hasActiveRequest(itemID) {
			ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
			s.cancelDownloadsForItem(ctx, itemID)
			cancel()
		}
	}
	writeJSON(w, http.StatusOK, req)
}

func (s *server) handleRRRequestRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	sess, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if !decodeJSON(w, r, 8<<10, &body) {
		return
	}
	req, found := s.requests.Get(body.ID)
	if !found {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "request not found"})
		return
	}
	if !sess.IsAdmin && req.UserID != sess.JellyfinUserID {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "requires a Jellyfin administrator"})
		return
	}
	if err := s.requests.Remove(body.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	itemID := fmt.Sprintf("%s:%d", req.MediaType, req.TMDBID)
	if !s.hasActiveRequest(itemID) {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		s.cancelDownloadsForItem(ctx, itemID)
		cancel()
	}
	s.notify("declined", req, "Request removed")
	writeJSON(w, http.StatusOK, map[string]string{"status": "removed"})
}

func (s *server) refreshRequestAvailability(ctx context.Context) {
	lib, err := s.jellyfinLibrary(ctx)
	if err != nil {
		return
	}
	for _, req := range s.requests.List() {
		if req.Status != "approved" && req.Status != "available" {
			continue
		}
		item, ok := s.catalog.Get(fmt.Sprintf("%s:%d", req.MediaType, req.TMDBID))
		if !ok {
			continue
		}
		view := s.catalogView(ctx, item, lib)
		if !view.Available {
			continue
		}
		if req.MediaType == "tv" && len(req.Seasons) > 0 {
			complete := true
			for _, season := range req.Seasons {
				for _, entry := range view.Seasons {
					if entry.Number == season && view.HaveEpisodes[season] < entry.Episodes {
						complete = false
					}
				}
			}
			if !complete {
				continue
			}
		}
		if req.Status != "available" {
			_, _ = s.requests.Update(req.ID, func(req *MediaRequest) { req.Status = "available" })
		}
	}
}

func (s *server) handleRRDownloads(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if _, ok := s.requireSession(w, r); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": s.downloads.List()})
}

func (s *server) handleRRIndexers(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		sess, ok := s.requireSession(w, r)
		if !ok {
			return
		}
		list := s.indexers.List()
		if !sess.IsAdmin {
			for i := range list {
				list[i].APIKey = ""
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"indexers": list, "solver": activeSolver != nil})
	case http.MethodPost:
		if _, ok := s.requireAdmin(w, r); !ok {
			return
		}
		var body Indexer
		if !decodeJSON(w, r, 32<<10, &body) {
			return
		}
		body.ID = strings.TrimSpace(body.ID)
		if body.ID == "" {
			body.ID = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(body.Name), " ", "-"))
		}
		if body.ID == "" || body.Name == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id and name are required"})
			return
		}
		if err := s.indexers.Upsert(body); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, body)
	default:
		methodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *server) handleRRIndexerExport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"indexers": s.indexers.List()})
}

func (s *server) handleRRIndexerImport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	var body struct {
		Indexers []Indexer `json:"indexers"`
	}
	if !decodeJSON(w, r, 2<<20, &body) {
		return
	}
	if len(body.Indexers) == 0 || len(body.Indexers) > 500 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "expected 1 to 500 indexers"})
		return
	}
	saved := 0
	for _, ix := range body.Indexers {
		ix.ID = strings.TrimSpace(ix.ID)
		ix.Name = strings.TrimSpace(ix.Name)
		ix.Kind = strings.ToLower(strings.TrimSpace(ix.Kind))
		if ix.ID == "" && ix.Name != "" {
			ix.ID = strings.ToLower(strings.ReplaceAll(ix.Name, " ", "-"))
		}
		switch ix.Kind {
		case "torrentio", "torznab", "newznab", "yts", "apibay", "nyaa":
		default:
			continue
		}
		if ix.ID == "" || ix.Name == "" {
			continue
		}
		if err := s.indexers.Upsert(ix); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		saved++
	}
	writeJSON(w, http.StatusOK, map[string]any{"saved": saved})
}

func (s *server) handleRRIndexerRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	var body struct {
		ID string `json:"id"`
	}
	if !decodeJSON(w, r, 8<<10, &body) {
		return
	}
	if err := s.indexers.Remove(body.ID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "removed"})
}

func (s *server) handleRRUsers(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	switch r.Method {
	case http.MethodGet:
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		users, _ := s.jellyfin.Users(ctx)
		policies := map[string]UserPolicy{}
		for _, policy := range s.userPolicies.List() {
			policies[policy.ID] = policy
		}
		counts := map[string]int{}
		names := map[string]string{}
		for _, req := range s.requests.List() {
			counts[req.UserID]++
			names[req.UserID] = req.UserName
		}
		seen := map[string]bool{}
		out := make([]map[string]any, 0, len(users))
		add := func(id, name string, admin bool) {
			if id == "" || seen[id] {
				return
			}
			seen[id] = true
			policy, has := policies[id]
			allow, auto := true, s.cfg.RR.AutoApprove
			if has {
				allow, auto = policy.AllowRequests, policy.AutoApprove
			}
			out = append(out, map[string]any{
				"id": id, "name": name, "admin": admin,
				"allowRequests": allow, "autoApprove": auto, "requests": counts[id],
			})
		}
		for _, user := range users {
			add(user.ID, user.Name, user.IsAdmin())
		}
		for id, name := range names {
			add(id, name, false)
		}
		writeJSON(w, http.StatusOK, map[string]any{"users": out})
	case http.MethodPost:
		var body struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			AllowRequests bool   `json:"allowRequests"`
			AutoApprove   bool   `json:"autoApprove"`
		}
		if !decodeJSON(w, r, 16<<10, &body) {
			return
		}
		if body.ID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id is required"})
			return
		}
		if err := s.userPolicies.Upsert(UserPolicy{
			ID: body.ID, Name: body.Name,
			AllowRequests: body.AllowRequests, AutoApprove: body.AutoApprove,
		}); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
	default:
		methodNotAllowed(w, http.MethodGet, http.MethodPost)
	}
}

func (s *server) handleRRLimits(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if _, ok := s.requireSession(w, r); !ok {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"profile": s.cfg.RR.Profile, "maxResolution": s.cfg.RR.MaxResolution,
			"movieMaxSizeGB": s.cfg.RR.MovieMaxSizeGB, "tvMaxSizeGB": s.cfg.RR.TVMaxSizeGB,
			"minSeeders": s.cfg.RR.MinSeeders, "profiles": qualityProfiles,
			"autoSearch": s.cfg.RR.AutoSearch, "autoApprove": s.cfg.RR.AutoApprove,
			"searchIntervalMinutes": s.cfg.RR.SearchIntervalMinutes, "maxGrabs": s.cfg.RR.MaxGrabs,
			"allowedLanguages": s.cfg.RR.AllowedLanguages, "allowMultiAudio": s.cfg.RR.AllowMultiAudio,
			"blockAdult":    s.cfg.RR.BlockAdult,
			"libraryMovies": s.cfg.Library.Movies, "libraryTV": s.cfg.Library.TV, "libraryMode": s.cfg.Library.Mode,
			"solverEnabled": s.cfg.Solver.Enabled, "solverURL": s.cfg.Solver.URL, "solverTimeoutSeconds": s.cfg.Solver.TimeoutSeconds,
			"webhookEnabled": s.cfg.Webhook.Enabled, "webhookURL": s.cfg.Webhook.URL, "webhookEvents": s.cfg.Webhook.Events,
			"webhookEventNames": webhookEventNames, "thumbnailMaxMB": s.cfg.Cache.ThumbnailMaxMB,
			"languages": []map[string]string{
				{"code": "en", "name": "English"}, {"code": "ru", "name": "Russian"},
				{"code": "uk", "name": "Ukrainian"}, {"code": "fr", "name": "French"},
				{"code": "de", "name": "German"}, {"code": "it", "name": "Italian"},
				{"code": "es", "name": "Spanish"}, {"code": "pt", "name": "Portuguese"},
				{"code": "hi", "name": "Hindi"}, {"code": "ja", "name": "Japanese"},
				{"code": "ta", "name": "Tamil"}, {"code": "te", "name": "Telugu"},
				{"code": "ko", "name": "Korean"}, {"code": "zh", "name": "Chinese"},
			},
		})
		return
	}
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodGet, http.MethodPost)
		return
	}
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	var body struct {
		Profile               string   `json:"profile"`
		MaxResolution         int      `json:"maxResolution"`
		MovieMaxSizeGB        float64  `json:"movieMaxSizeGB"`
		TVMaxSizeGB           float64  `json:"tvMaxSizeGB"`
		MinSeeders            int      `json:"minSeeders"`
		AutoSearch            bool     `json:"autoSearch"`
		AutoApprove           bool     `json:"autoApprove"`
		SearchIntervalMinutes int      `json:"searchIntervalMinutes"`
		MaxGrabs              int      `json:"maxGrabs"`
		AllowedLanguages      []string `json:"allowedLanguages"`
		AllowMultiAudio       bool     `json:"allowMultiAudio"`
		BlockAdult            bool     `json:"blockAdult"`
		LibraryMovies         string   `json:"libraryMovies"`
		LibraryTV             string   `json:"libraryTV"`
		LibraryMode           string   `json:"libraryMode"`
		SolverEnabled         bool     `json:"solverEnabled"`
		SolverURL             string   `json:"solverURL"`
		SolverTimeoutSeconds  int      `json:"solverTimeoutSeconds"`
		WebhookEnabled        bool     `json:"webhookEnabled"`
		WebhookURL            string   `json:"webhookURL"`
		WebhookEvents         []string `json:"webhookEvents"`
		ThumbnailMaxMB        int      `json:"thumbnailMaxMB"`
	}
	if !decodeJSON(w, r, 32<<10, &body) {
		return
	}
	validProfile := false
	for _, profile := range qualityProfiles {
		if profile.ID == body.Profile {
			validProfile = true
			break
		}
	}
	if !validProfile {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown quality profile"})
		return
	}
	switch body.MaxResolution {
	case 0, 480, 576, 720, 1080, 2160:
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "maxResolution must be 0, 480, 576, 720, 1080, or 2160"})
		return
	}
	if body.MovieMaxSizeGB < 0 || body.TVMaxSizeGB < 0 || body.MinSeeders < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "limits cannot be negative"})
		return
	}
	if body.SearchIntervalMinutes <= 0 || body.MaxGrabs <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "search interval and max grabs must be positive"})
		return
	}
	allowed := map[string]bool{"any": true, "en": true, "ru": true, "uk": true, "fr": true, "de": true, "it": true, "es": true, "pt": true, "hi": true, "ta": true, "te": true, "ja": true, "ko": true, "zh": true}
	var languages []string
	seen := map[string]bool{}
	for _, code := range body.AllowedLanguages {
		code = strings.ToLower(strings.TrimSpace(code))
		if code == "" || seen[code] {
			continue
		}
		if !allowed[code] {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown language " + code})
			return
		}
		seen[code] = true
		languages = append(languages, code)
	}
	mode := strings.ToLower(strings.TrimSpace(body.LibraryMode))
	if mode != "" && mode != "auto" && mode != "local" && mode != "arr" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "libraryMode must be auto, local, or arr"})
		return
	}
	solverURL := strings.TrimSpace(body.SolverURL)
	if body.SolverEnabled && solverURL == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "solver URL is required when bypass is enabled"})
		return
	}
	timeout := body.SolverTimeoutSeconds
	if timeout <= 0 {
		timeout = 60
	}
	if timeout < 5 || timeout > 300 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "solver timeout must be between 5 and 300 seconds"})
		return
	}
	webhookURL := strings.TrimSpace(body.WebhookURL)
	if body.WebhookEnabled && !validWebhookURL(webhookURL) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "webhook URL must be http or https"})
		return
	}
	if body.ThumbnailMaxMB < 0 || body.ThumbnailMaxMB > 102400 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "thumbnail cache must be between 0 and 102400 MB"})
		return
	}
	eventNames := map[string]bool{}
	for _, name := range webhookEventNames {
		eventNames[name] = true
	}
	var webhookEvents []string
	seenEvents := map[string]bool{}
	for _, name := range body.WebhookEvents {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" || seenEvents[name] {
			continue
		}
		if !eventNames[name] {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown webhook event " + name})
			return
		}
		seenEvents[name] = true
		webhookEvents = append(webhookEvents, name)
	}
	s.cfg.RR.Profile = body.Profile
	s.cfg.RR.MaxResolution = body.MaxResolution
	s.cfg.RR.MovieMaxSizeGB = body.MovieMaxSizeGB
	s.cfg.RR.TVMaxSizeGB = body.TVMaxSizeGB
	s.cfg.RR.MinSeeders = body.MinSeeders
	s.cfg.RR.AutoSearch = body.AutoSearch
	s.cfg.RR.AutoApprove = body.AutoApprove
	s.cfg.RR.SearchIntervalMinutes = body.SearchIntervalMinutes
	s.cfg.RR.MaxGrabs = body.MaxGrabs
	s.cfg.RR.AllowedLanguages = languages
	s.cfg.RR.AllowMultiAudio = body.AllowMultiAudio
	s.cfg.RR.BlockAdult = body.BlockAdult
	s.cfg.Library.Movies = strings.TrimSpace(body.LibraryMovies)
	s.cfg.Library.TV = strings.TrimSpace(body.LibraryTV)
	if mode != "" {
		s.cfg.Library.Mode = mode
	}
	s.cfg.Solver.Enabled = body.SolverEnabled
	s.cfg.Solver.URL = solverURL
	s.cfg.Solver.TimeoutSeconds = timeout
	activeSolver = newSolverClient(s.cfg.Solver)
	s.cfg.Webhook.Enabled = body.WebhookEnabled
	s.cfg.Webhook.URL = webhookURL
	s.cfg.Webhook.Events = webhookEvents
	s.cfg.Cache.ThumbnailMaxMB = body.ThumbnailMaxMB
	if s.imageCache != nil {
		s.imageCache.SetLimit(body.ThumbnailMaxMB)
	}
	if s.configFile != "" {
		if err := saveJSON(s.configFile, s.cfg); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "saved"})
}

func (s *server) handleRRProfiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if _, ok := s.requireSession(w, r); !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"profiles": qualityProfiles, "qualities": qualityLadder})
}
