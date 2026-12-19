package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"
)

func testHandlerServer(t *testing.T, admin bool) (*server, []*http.Cookie) {
	t.Helper()
	dir := t.TempDir()
	cfg := Config{Listen: "127.0.0.1:0", Jellyfin: JellyfinConfig{URL: "http://jellyfin.test", APIKey: "key"}}
	catalog, err := loadCatalogStore(dir + "/catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	indexers, err := loadIndexerStore(dir + "/indexers.json")
	if err != nil {
		t.Fatal(err)
	}
	requests, err := loadRequestStore(dir + "/requests.json")
	if err != nil {
		t.Fatal(err)
	}
	downloads, err := loadDownloadStore(dir + "/downloads.json")
	if err != nil {
		t.Fatal(err)
	}
	sessions := NewSessionStore("")
	raw, _ := sessions.Create("Admin", "jf-1", admin, time.Hour, false)
	srv := &server{
		cfg: cfg, jellyfin: NewJellyfinClient(cfg.Jellyfin), catalog: catalog,
		indexers: indexers, requests: requests, downloads: downloads, sessions: sessions,
	}
	return srv, []*http.Cookie{{Name: sessionCookieName, Value: raw}}
}

func TestRRCatalogAndWantedUseJellyfinAvailability(t *testing.T) {
	srv, cookies := testHandlerServer(t, true)
	lib := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/Items" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"Items":[
			{"Id":"m1","Type":"Movie","ProviderIds":{"Tmdb":"10"}},
			{"Id":"s1","Type":"Series","ProviderIds":{"Tmdb":"20","Tvdb":"200"}},
			{"Id":"e1","Type":"Episode","SeriesId":"s1","ParentIndexNumber":1},
			{"Id":"e2","Type":"Episode","SeriesId":"s1","ParentIndexNumber":1}
		]}`))
	}))
	defer lib.Close()
	srv.cfg.Jellyfin.URL = lib.URL
	srv.jellyfin = NewJellyfinClient(srv.cfg.Jellyfin)

	if err := srv.catalog.Upsert(CatalogItem{ID: "movie:10", MediaType: "movie", TMDBID: 10, Title: "Present Movie", Monitored: true}); err != nil {
		t.Fatal(err)
	}
	if err := srv.catalog.Upsert(CatalogItem{
		ID: "tv:20", MediaType: "tv", TMDBID: 20, Title: "Short Show", Monitored: true, Source: "native",
		Seasons: []CatalogSeason{{Number: 1, Monitored: true, Episodes: 5, Aired: true}},
	}); err != nil {
		t.Fatal(err)
	}

	get := func(path string) map[string]any {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(cookies[0])
		rec := httptest.NewRecorder()
		switch path {
		case "/api/rr/catalog":
			srv.handleRRCatalog(rec, req)
		case "/api/rr/wanted":
			srv.handleRRWanted(rec, req)
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	catalog := get("/api/rr/catalog")
	items, _ := catalog["items"].([]any)
	if len(items) != 2 {
		t.Fatalf("catalog items %d", len(items))
	}
	for _, raw := range items {
		item := raw.(map[string]any)
		available := item["available"].(bool)
		if item["title"] == "Present Movie" && !available {
			t.Fatal("movie with a Jellyfin item should be available")
		}
		if item["title"] == "Short Show" && available {
			t.Fatal("series with 2 of 5 episodes should not be available")
		}
	}
	wanted := get("/api/rr/wanted")
	if wanted["count"].(float64) != 1 {
		t.Fatalf("wanted %v", wanted["count"])
	}
}

func TestRRRequestAvailabilityAndPermissions(t *testing.T) {
	srv, cookies := testHandlerServer(t, false)
	req, err := srv.requests.Add(MediaRequest{
		MediaType: "movie", TMDBID: 10, Title: "Present Movie", UserID: "jf-2", UserName: "Viewer", Status: "approved",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.catalog.Upsert(CatalogItem{ID: "movie:10", MediaType: "movie", TMDBID: 10, Title: "Present Movie", Monitored: true}); err != nil {
		t.Fatal(err)
	}
	lib := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"Items":[{"Id":"m1","Type":"Movie","ProviderIds":{"Tmdb":"10"}}]}`))
	}))
	defer lib.Close()
	srv.cfg.Jellyfin.URL = lib.URL
	srv.jellyfin = NewJellyfinClient(srv.cfg.Jellyfin)
	srv.refreshRequestAvailability(t.Context())
	updated, _ := srv.requests.Get(req.ID)
	if updated.Status != "available" {
		t.Fatalf("request status %q", updated.Status)
	}

	body := `{"id":"` + req.ID + `","status":"approved"}`
	httpReq := httptest.NewRequest(http.MethodPost, "/api/rr/requests/status", strings.NewReader(body))
	httpReq.AddCookie(cookies[0])
	rec := httptest.NewRecorder()
	srv.handleRRRequestStatus(rec, httpReq)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin approve: %d", rec.Code)
	}
}

func TestRRGrabUsesCachedRelease(t *testing.T) {
	srv, cookies := testHandlerServer(t, true)
	srv.cfg.Jellyfin.APIKey = ""
	srv.indexers = &IndexerStore{}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Transmission-Session-Id") == "" {
			w.Header().Set("X-Transmission-Session-Id", "probe")
			w.WriteHeader(http.StatusConflict)
			return
		}
		var req struct {
			Method string `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if req.Method == "torrent-add" {
			_, _ = w.Write([]byte(`{"result":"success","arguments":{"torrent-added":{"id":9,"name":"Film"}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"result":"success","arguments":{}}`))
	}))
	defer ts.Close()
	srv.transmission = NewTransmissionClient(ts.URL)
	const hash = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	rel := Release{
		Title: "Film.2021.720p.WEB-DL.x264-GRP", Hash: hash, Magnet: buildMagnet(hash, "Film"),
		Size: 1 << 30, Seeders: 10, IndexerID: "torrentio", Indexer: "Torrentio", Category: 2000,
	}
	rel.Parsed = parseReleaseName(rel.Title)
	rel.Quality = qualityFromName(rel.Parsed)
	srv.rememberReleases([]Release{rel})
	if err := srv.catalog.Upsert(CatalogItem{ID: "movie:1", MediaType: "movie", TMDBID: 1, Title: "Film", Year: 2021, Monitored: true}); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/rr/grab", strings.NewReader(`{"id":"movie:1","hash":"`+hash+`","force":true}`))
	req.AddCookie(cookies[0])
	rec := httptest.NewRecorder()
	srv.handleRRGrab(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("grab: %d %s", rec.Code, rec.Body.String())
	}
	dl, ok := srv.downloads.Get(hash)
	if !ok || dl.TorrentID != 9 || dl.Status != "grabbed" {
		t.Fatalf("download = %+v, %v", dl, ok)
	}
}

func TestRRLimitsSave(t *testing.T) {
	srv, cookies := testHandlerServer(t, true)
	srv.configFile = t.TempDir() + "/config.json"
	body := `{"profile":"hd-720p","maxResolution":720,"movieMaxSizeGB":5,"tvMaxSizeGB":0,"minSeeders":2,"autoSearch":false,"autoApprove":false,"searchIntervalMinutes":30,"maxGrabs":3,"allowedLanguages":["en"],"allowMultiAudio":false}`
	req := httptest.NewRequest(http.MethodPost, "/api/rr/limits", strings.NewReader(body))
	req.AddCookie(cookies[0])
	rec := httptest.NewRecorder()
	srv.handleRRLimits(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("save limits: %d %s", rec.Code, rec.Body.String())
	}
	if srv.cfg.RR.Profile != "hd-720p" || srv.cfg.RR.MaxResolution != 720 || srv.cfg.RR.MovieMaxSizeGB != 5 || srv.cfg.RR.MinSeeders != 2 {
		t.Fatalf("limits not applied: %+v", srv.cfg.RR)
	}
	if len(srv.cfg.RR.AllowedLanguages) != 1 || srv.cfg.RR.AllowedLanguages[0] != "en" {
		t.Fatalf("languages not applied: %+v", srv.cfg.RR.AllowedLanguages)
	}
	if _, err := os.Stat(srv.configFile); err != nil {
		t.Fatalf("config not saved: %v", err)
	}
}

func TestRRUserPolicySaves(t *testing.T) {
	srv, cookies := testHandlerServer(t, true)
	store, err := loadUserPolicyStore(t.TempDir() + "/users.json")
	if err != nil {
		t.Fatal(err)
	}
	srv.userPolicies = store
	body := `{"id":"jf-2","name":"Viewer","allowRequests":true,"autoApprove":true}`
	req := httptest.NewRequest(http.MethodPost, "/api/rr/users", strings.NewReader(body))
	req.AddCookie(cookies[0])
	rec := httptest.NewRecorder()
	srv.handleRRUsers(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("user policy: %d %s", rec.Code, rec.Body.String())
	}
	policy, ok := store.Get("jf-2")
	if !ok || !policy.AllowRequests || !policy.AutoApprove {
		t.Fatalf("policy not saved: %+v", policy)
	}
}

func TestRRIndexerImport(t *testing.T) {
	srv, cookies := testHandlerServer(t, true)
	body := `{"indexers":[{"id":"custom","name":"Custom","kind":"torznab","url":"http://indexer.test","apiPath":"/api","enabled":true}]}`
	req := httptest.NewRequest(http.MethodPost, "/api/rr/indexers/import", strings.NewReader(body))
	req.AddCookie(cookies[0])
	rec := httptest.NewRecorder()
	srv.handleRRIndexerImport(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("import: %d %s", rec.Code, rec.Body.String())
	}
	found := false
	for _, ix := range srv.indexers.List() {
		if ix.ID == "custom" && ix.URL == "http://indexer.test" {
			found = true
		}
	}
	if !found {
		t.Fatal("imported indexer missing")
	}
}

func TestFSRecentPersists(t *testing.T) {
	srv, cookies := testHandlerServer(t, true)
	srv.configFile = t.TempDir() + "/config.json"
	dir := t.TempDir()
	body := `{"path":` + strconv.Quote(dir) + `}`
	req := httptest.NewRequest(http.MethodPost, "/api/fs/recent", strings.NewReader(body))
	req.AddCookie(cookies[0])
	rec := httptest.NewRecorder()
	srv.handleFSRecent(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("recent: %d %s", rec.Code, rec.Body.String())
	}
	if len(srv.cfg.Library.RecentSortRoots) != 1 || srv.cfg.Library.RecentSortRoots[0] != dir {
		t.Fatalf("recent roots %v", srv.cfg.Library.RecentSortRoots)
	}
}

func TestRRIndexerAdminOnly(t *testing.T) {
	srv, cookies := testHandlerServer(t, false)
	body := `{"name":"Custom","kind":"torznab","url":"http://indexer.test","apiPath":"/api","enabled":true}`
	req := httptest.NewRequest(http.MethodPost, "/api/rr/indexers", strings.NewReader(body))
	req.AddCookie(cookies[0])
	rec := httptest.NewRecorder()
	srv.handleRRIndexers(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin indexer add: %d", rec.Code)
	}
}
