// Package app implements the MediaBridge server: Jellyfin authentication,
// a Transmission client, library management, and the HTTP API behind the
// single-page UI.
//
// The entrypoint lives in the repository root so the program can be run with
// `go run .`; all of the real work is here.
package app

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"html"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed web
var webAssets embed.FS

// version is a var, not a const, so scripts/build.ps1 can override it with
// -ldflags "-X moreno.mediabridge/app.version=...".
var version = "0.1.0"

type server struct {
	cfg          Config
	jellyfin     *JellyfinClient
	transmission *TransmissionClient
	tmdb         *TMDBClient
	steam        *steamClient
	artwork      *ArtworkStore
	remote       *RemoteStore
	remoteJobs   *RemoteManager
	arrs         *ArrTracker
	sessions     *SessionStore
	secureCookie bool
	bgPool       *bgPool
	assetV       string

	remoteRootMu sync.Mutex
	remoteRoot   string

	remoteSizeMu sync.Mutex
	remoteSizes  map[string]remoteSizeEntry

	torrentsMu     sync.Mutex
	cachedTorrents []Torrent
	torrentsAt     time.Time
	txCallMu       sync.Mutex
	txStateMu      sync.Mutex
	txBackoffUntil time.Time
	txFailures     int
	txLastError    string

	seedingSweepMu sync.Mutex
	seedingSweepAt time.Time
	allowOnce      sync.Once

	catalog      *CatalogStore
	indexers     *IndexerStore
	requests     *RequestStore
	downloads    *DownloadStore
	userPolicies *UserPolicyStore
	imageCache   *ImageCache
	libMu        sync.Mutex
	libSnap      *librarySnapshot
	releaseMu    sync.Mutex
	releaseCache map[string]releaseCacheEntry
	configFile   string

	sessionMu         sync.Mutex
	sessionCached     any
	sessionAt         time.Time
	sessionRefreshing bool
}

func (s *server) txState() (time.Time, string) {
	s.txStateMu.Lock()
	defer s.txStateMu.Unlock()
	return s.txBackoffUntil, s.txLastError
}

func (s *server) txFailed(err error) {
	s.txStateMu.Lock()
	defer s.txStateMu.Unlock()
	s.txFailures++
	delay := 5 * time.Second << minInt(s.txFailures-1, 4)
	if delay > 60*time.Second {
		delay = 60 * time.Second
	}
	s.txBackoffUntil = time.Now().Add(delay)
	s.txLastError = err.Error()
}

func (s *server) txSuccess() {
	s.txStateMu.Lock()
	s.txFailures = 0
	s.txBackoffUntil = time.Time{}
	s.txLastError = ""
	s.txStateMu.Unlock()
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func (s *server) cacheTorrents(torrents []Torrent) {
	out := make([]Torrent, len(torrents))
	copy(out, torrents)
	for i := range out {
		out[i].Labels = append([]string(nil), torrents[i].Labels...)
	}
	s.torrentsMu.Lock()
	s.cachedTorrents = out
	s.torrentsAt = time.Now()
	s.torrentsMu.Unlock()
}

func (s *server) torrentsCacheAge() time.Duration {
	s.torrentsMu.Lock()
	defer s.torrentsMu.Unlock()
	return time.Since(s.torrentsAt)
}

func (s *server) localSortConfigured() bool {
	return strings.TrimSpace(s.cfg.Library.Movies) != "" || strings.TrimSpace(s.cfg.Library.TV) != ""
}

// enforceSeedingPolicy keeps uploads and seeding off while
// transmission.seeding is disabled, and lifts the zero-upload block once at
// startup when seeding is enabled. A forced call runs immediately; the
// throttled background call catches torrents finishing on their own.
func (s *server) enforceSeedingPolicy(force bool) {
	if s.cfg.Transmission.Seeding {
		s.allowOnce.Do(func() {
			go func() {
				runCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				if err := s.transmission.AllowUploads(runCtx); err != nil {
					log.Printf("upload policy: %v", err)
				}
			}()
		})
		return
	}
	if !force {
		s.seedingSweepMu.Lock()
		due := time.Since(s.seedingSweepAt) >= time.Minute
		if due {
			s.seedingSweepAt = time.Now()
		}
		s.seedingSweepMu.Unlock()
		if !due {
			return
		}
	}
	go func() {
		runCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if n, err := s.transmission.EnforceNoSeeding(runCtx); err != nil {
			log.Printf("seeding enforcement: %v", err)
		} else if n > 0 {
			infoLog.Printf("seeding enforcement stopped %d torrent(s)", n)
		}
	}()
}

func (s *server) useLocalSort() bool {
	switch strings.ToLower(strings.TrimSpace(s.cfg.Library.Mode)) {
	case "local":
		return true
	case "arr":
		return false
	}
	return !s.arrs.configured()
}

func (s *server) sortAvailable() bool {
	if s.useLocalSort() {
		return s.localSortConfigured()
	}
	return s.arrs.configured()
}

func (s *server) sortPreview(ctx context.Context, details TorrentDetails, arr string) (SortPreview, error) {
	if s.useLocalSort() {
		if !s.localSortConfigured() {
			return SortPreview{}, errors.New("no library paths configured")
		}
		return localSortPreview(details, s.cfg.Library)
	}
	if !s.arrs.configured() {
		return SortPreview{}, errors.New("no Radarr or Sonarr configured")
	}
	return s.arrs.SortPreview(ctx, details, arr)
}

func (s *server) sortApply(ctx context.Context, details TorrentDetails, req SortApplyRequest) (SortResult, error) {
	if s.useLocalSort() {
		if !s.localSortConfigured() {
			return SortResult{}, errors.New("no library paths configured")
		}
		return localSortApply(ctx, details, req, s.cfg.Library)
	}
	if !s.arrs.configured() {
		return SortResult{}, errors.New("no Radarr or Sonarr configured")
	}
	return s.arrs.SortApply(ctx, details, req)
}

// invalidateTorrentsCache makes the next poll read Transmission again. Every
// mutation calls this so a just-added torrent shows up immediately instead of
// waiting out the ten-second list cache.
func (s *server) invalidateTorrentsCache() {
	s.torrentsMu.Lock()
	s.torrentsAt = time.Time{}
	s.torrentsMu.Unlock()
}

func (s *server) torrentsCache() []Torrent {
	s.torrentsMu.Lock()
	defer s.torrentsMu.Unlock()
	out := make([]Torrent, len(s.cachedTorrents))
	copy(out, s.cachedTorrents)
	for i := range out {
		out[i].Labels = append([]string(nil), s.cachedTorrents[i].Labels...)
	}
	return out
}

func (s *server) cachedRemoteRoot() string {
	s.remoteRootMu.Lock()
	defer s.remoteRootMu.Unlock()
	return s.remoteRoot
}

func (s *server) setRemoteRoot(root string) {
	s.remoteRootMu.Lock()
	s.remoteRoot = root
	s.remoteRootMu.Unlock()
}

// Run parses flags, starts the HTTP server and blocks until the process is
// asked to stop.
func Run() {
	configPath := flag.String("config", "config.json", "path to config.json")
	showVersion := flag.Bool("version", false, "print version and exit")
	importArrs := flag.Bool("import-arrs", false, "import the Radarr/Sonarr catalogs and exit")
	flag.Parse()

	if *showVersion {
		infoLog.Println("MediaBridge", version)
		return
	}

	cfg, err := loadConfig(*configPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	activeSolver = newSolverClient(cfg.Solver)

	// Remember-me sessions persist next to the config file so they survive
	// restarts. Short sessions stay memory-only by design.
	sessionsFile, artworkFile, remoteFile, remoteJobsFile := "", "", "", ""
	catalogFile, indexersFile, requestsFile, downloadsFile := "", "", "", ""
	usersFile := ""
	configFile := ""
	dir := ""
	if abs, err := filepath.Abs(*configPath); err == nil {
		dir = filepath.Dir(abs)
		configFile = abs
		sessionsFile = filepath.Join(dir, "sessions.json")
		artworkFile = filepath.Join(dir, "artwork.json")
		remoteFile = filepath.Join(dir, "remote.json")
		remoteJobsFile = filepath.Join(dir, "remote-jobs.json")
		catalogFile = filepath.Join(dir, "catalog.json")
		indexersFile = filepath.Join(dir, "indexers.json")
		requestsFile = filepath.Join(dir, "requests.json")
		downloadsFile = filepath.Join(dir, "downloads.json")
		usersFile = filepath.Join(dir, "users.json")
	}
	imageCache := newImageCache(filepath.Join(dir, "image-cache"), cfg.Cache.ThumbnailMaxMB)
	logPath := cfg.LogFile
	if logPath == "" {
		logPath = filepath.Join(dir, "mediabridge.log")
	} else if !filepath.IsAbs(logPath) {
		logPath = filepath.Join(dir, logPath)
	}
	setupLogging(logPath, int64(cfg.LogMaxMB)<<20)
	sessions := NewSessionStore(sessionsFile)
	sessions.Load()
	artwork := NewArtworkStore(artworkFile)
	artwork.Load()
	remote := NewRemoteStore(remoteFile)
	remote.Load()
	catalog, err := loadCatalogStore(catalogFile)
	if err != nil {
		log.Fatalf("catalog: %v", err)
	}
	indexers, err := loadIndexerStore(indexersFile)
	if err != nil {
		log.Fatalf("indexers: %v", err)
	}
	requests, err := loadRequestStore(requestsFile)
	if err != nil {
		log.Fatalf("requests: %v", err)
	}
	downloads, err := loadDownloadStore(downloadsFile)
	if err != nil {
		log.Fatalf("downloads: %v", err)
	}
	userPolicies, err := loadUserPolicyStore(usersFile)
	if err != nil {
		log.Fatalf("users: %v", err)
	}

	srv := &server{
		cfg:          cfg,
		jellyfin:     NewJellyfinClient(cfg.Jellyfin),
		transmission: NewTransmissionClient(cfg.Transmission.URL),
		tmdb:         NewTMDBClient(cfg.TMDB.APIKey),
		steam:        newSteamClient(),
		artwork:      artwork,
		remote:       remote,
		remoteJobs:   NewRemoteManager(remoteJobsFile),
		arrs:         newArrTracker(cfg),
		sessions:     sessions,
		catalog:      catalog,
		indexers:     indexers,
		requests:     requests,
		downloads:    downloads,
		userPolicies: userPolicies,
		imageCache:   imageCache,
		secureCookie: cfg.SecureCookie,
		bgPool:       backgroundPoolFor(cfg.LoginBackground),
		assetV:       assetVersion(),
		configFile:   configFile,
	}
	srv.remoteJobs.Load()
	for _, job := range srv.remoteJobs.Pending() {
		if acc, ok := srv.remote.Get(job.AccountID); ok {
			srv.remoteJobs.Resume(acc, job)
		} else {
			srv.remoteJobs.Cancel(job.ID)
		}
	}
	srv.enforceSeedingPolicy(true)

	if *importArrs {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		movies, series, err := srv.importFromArrs(ctx)
		cancel()
		if err != nil {
			log.Fatalf("import arrs: %v", err)
		}
		infoLog.Printf("imported %d movies and %d series from Radarr/Sonarr", movies, series)
		return
	}

	// Daemon RPC credentials from config let polling work with auth enabled
	// before anyone has signed in.
	if cfg.Transmission.Username != "" {
		srv.transmission.SetBasicAuth(cfg.Transmission.Username, cfg.Transmission.Password)
	}

	// Expire stale sessions periodically.
	stopSweeper := make(chan struct{})
	defer close(stopSweeper)
	go func() {
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				srv.sessions.Sweep()
			case <-stopSweeper:
				return
			}
		}
	}()

	// Native library loop: import finished grabs every minute and look for
	// wanted releases on a rolling interval.
	go func() {
		downloads := time.NewTicker(time.Minute)
		search := time.NewTicker(5 * time.Minute)
		first := time.NewTimer(90 * time.Second)
		defer downloads.Stop()
		defer search.Stop()
		defer first.Stop()
		runSearch := func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			srv.rrAutoSearch(ctx)
			cancel()
		}
		for {
			select {
			case <-downloads.C:
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				srv.processNativeDownloads(ctx)
				srv.refreshRequestAvailability(ctx)
				cancel()
			case <-first.C:
				runSearch()
			case <-search.C:
				runSearch()
			case <-stopSweeper:
				return
			}
		}
	}()

	assets, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatalf("assets: %v", err)
	}

	mux := http.NewServeMux()
	mux.Handle("/", noCache(srv.handleIndex(assets)))
	mux.HandleFunc("/login-bg", srv.handleLoginBackground)
	mux.HandleFunc("/api/login", srv.handleLogin)
	mux.HandleFunc("/api/logout", srv.handleLogout)
	mux.HandleFunc("/api/session", srv.handleSessionState)
	mux.HandleFunc("/api/torrents", srv.handleTorrents)
	mux.HandleFunc("/api/torrents/action", srv.handleTorrentAction)
	mux.HandleFunc("/api/torrent", srv.handleTorrentDetails)
	mux.HandleFunc("/api/torrent/add", srv.handleTorrentAdd)
	mux.HandleFunc("/api/artwork", srv.handleArtwork)
	mux.HandleFunc("/api/artwork/search", srv.handleArtworkSearch)
	mux.HandleFunc("/api/artwork/select", srv.handleArtworkSelect)
	mux.HandleFunc("/api/remote/accounts", srv.handleRemoteAccounts)
	mux.HandleFunc("/api/remote/logout", srv.handleRemoteLogout)
	mux.HandleFunc("/api/remote/views", srv.handleRemoteViews)
	mux.HandleFunc("/api/remote/items", srv.handleRemoteItems)
	mux.HandleFunc("/api/remote/sizes", srv.handleRemoteSizes)
	mux.HandleFunc("/api/remote/seasons", srv.handleRemoteSeasons)
	mux.HandleFunc("/api/remote/episodes", srv.handleRemoteEpisodes)
	mux.HandleFunc("/api/remote/jobs", srv.handleRemoteJobs)
	mux.HandleFunc("/api/remote/jobs/cancel", srv.handleRemoteCancel)
	mux.HandleFunc("/api/remote/jobs/action", srv.handleRemoteAction)
	mux.HandleFunc("/api/remote/batches/sort", srv.handleRemoteSort)
	mux.HandleFunc("/api/remote/batches/sort/apply", srv.handleRemoteSortApply)
	mux.HandleFunc("/api/remote/jobs/retry", srv.handleRemoteRetry)
	mux.HandleFunc("/api/remote/jobs/import", srv.handleRemoteImport)
	mux.HandleFunc("/api/remote/root", srv.handleRemoteRoot)
	mux.HandleFunc("/api/remote/image", srv.handleRemoteImage)
	mux.HandleFunc("/api/remote/item", srv.handleRemoteItem)
	mux.HandleFunc("/api/arr-refresh", srv.handleArrRefresh)
	mux.HandleFunc("/api/arr-regrab", srv.handleArrRegrab)
	mux.HandleFunc("/api/torrent/sort", srv.handleTorrentSort)
	mux.HandleFunc("/api/torrent/sort/apply", srv.handleTorrentSortApply)
	mux.HandleFunc("/api/session-settings", srv.handleSessionSettings)
	mux.HandleFunc("/api/port-test", srv.handlePortTest)
	mux.HandleFunc("/api/fs/list", srv.handleFSList)
	mux.HandleFunc("/api/fs/recent", srv.handleFSRecent)
	mux.HandleFunc("/api/health", srv.handleHealth)
	mux.HandleFunc("/api/rr/lookup", srv.handleRRLookup)
	mux.HandleFunc("/api/rr/discover", srv.handleRRDiscover)
	mux.HandleFunc("/api/rr/catalog", srv.handleRRCatalog)
	mux.HandleFunc("/api/rr/catalog/monitor", srv.handleRRMonitor)
	mux.HandleFunc("/api/rr/catalog/remove", srv.handleRRRemove)
	mux.HandleFunc("/api/rr/wanted", srv.handleRRWanted)
	mux.HandleFunc("/api/rr/releases", srv.handleRRReleases)
	mux.HandleFunc("/api/rr/grab", srv.handleRRGrab)
	mux.HandleFunc("/api/rr/search", srv.handleRRSearch)
	mux.HandleFunc("/api/rr/requests", srv.handleRRRequests)
	mux.HandleFunc("/api/rr/title", srv.handleRRTitle)
	mux.HandleFunc("/api/rr/person", srv.handleRRPerson)
	mux.HandleFunc("/api/rr/requests/remove", srv.handleRRRequestRemove)
	mux.HandleFunc("/api/rr/requests/status", srv.handleRRRequestStatus)
	mux.HandleFunc("/api/rr/downloads", srv.handleRRDownloads)
	mux.HandleFunc("/api/rr/indexers", srv.handleRRIndexers)
	mux.HandleFunc("/api/rr/indexers/export", srv.handleRRIndexerExport)
	mux.HandleFunc("/api/rr/indexers/import", srv.handleRRIndexerImport)
	mux.HandleFunc("/api/rr/indexers/remove", srv.handleRRIndexerRemove)
	mux.HandleFunc("/api/rr/profiles", srv.handleRRProfiles)
	mux.HandleFunc("/api/rr/limits", srv.handleRRLimits)
	mux.HandleFunc("/api/rr/settings", srv.handleRRLimits)
	mux.HandleFunc("/api/rr/users", srv.handleRRUsers)
	mux.HandleFunc("/api/rr/import-arrs", srv.handleRRImportArrs)
	if srv.cfg.Torrentio.Enabled {
		mux.HandleFunc("/torrentio/api", srv.handleTorrentio)
		mux.HandleFunc("/api/findrr", srv.handleFindrr)
	}

	httpServer := &http.Server{
		Addr:              cfg.Listen,
		Handler:           logRequests(mux),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	// Log the effective endpoints once, so a misconfigured box is obvious in
	// the service log instead of showing up as an empty dashboard.
	infoLog.Printf("MediaBridge %s listening on http://%s", version, cfg.Listen)
	infoLog.Printf("  jellyfin     -> %s", cfg.Jellyfin.URL)
	infoLog.Printf("  transmission -> %s", cfg.Transmission.URL)
	if cfg.Torrentio.Enabled {
		infoLog.Printf("  torrentio    -> /torrentio/api")
	}

	go func() {
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	infoLog.Println("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

// ---- handlers -------------------------------------------------------------

// handleIndex serves the single-page app. The app decides whether to show the
// login form or the dashboard based on /api/session.
//
// index.html is rendered once at startup rather than per request: the only
// substitutions are the configured title and background, both fixed for the
// lifetime of the process.
func (s *server) handleIndex(assets fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(assets))

	raw, err := fs.ReadFile(assets, "index.html")
	if err != nil {
		log.Fatalf("index.html missing from embedded assets: %v", err)
	}
	index := s.renderIndex(string(raw))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			// Assets are served no-store. This is a single-user LAN dashboard
			// where a stale stylesheet costs more than the round trip: browsers
			// and iframes otherwise heuristically cache CSS/JS even with a
			// bumped ?v= query string, which silently strands the UI on old
			// layout rules.
			w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
			w.Header().Set("Pragma", "no-cache")
			w.Header().Set("Expires", "0")
			fileServer.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate, max-age=0")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if _, err := io.WriteString(w, index); err != nil {
			log.Printf("index: %v", err)
		}
	})
}

// loginBackgroundCSS returns the CSS background-image value for the login
// screen, or "" when there is no usable background.
//
// A local path is served by this process at /login-bg, referenced relatively
// so it survives being mounted under a reverse-proxy prefix. That covers
// both a single file and a directory pool (random image per load).
func (s *server) loginBackgroundCSS() string {
	bg := strings.TrimSpace(s.cfg.LoginBackground)
	if bg == "" {
		return ""
	}
	// Reject anything that could break out of the url('...') value we inject.
	// Both quote types are refused; single quotes wrap the value below.
	if strings.ContainsAny(bg, "\"'\n\r()<>") {
		infoLog.Printf("loginBackground ignored: contains characters that are not allowed in a CSS url()")
		return ""
	}
	if isRemoteURL(bg) {
		return `url('` + bg + `')`
	}
	if s.bgPool != nil {
		// Directory pool: the class is always emitted and /login-bg resolves
		// per request. Until the first scan finishes it 404s and the page
		// falls back to the body background.
		return `url('login-bg')`
	}
	if _, err := os.Stat(bg); err != nil {
		log.Printf("loginBackground ignored, cannot read %s: %v", bg, err)
		return ""
	}
	// Relative so <base href="./"> resolves it under any prefix.
	return `url('login-bg')`
}

func isRemoteURL(s string) bool {
	lower := strings.ToLower(s)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// renderIndex substitutes the placeholders in index.html.
func (s *server) renderIndex(src string) string {
	title := s.cfg.AppTitle
	if title == "" {
		title = "Transfers"
	}

	attrs := ""
	if bg := s.loginBackgroundCSS(); bg != "" {
		attrs = ` class="has-login-bg" style="--login-bg: ` + bg + `"`
	}

	replacer := strings.NewReplacer(
		"{{BODY_ATTRS}}", attrs,
		"{{TITLE}}", html.EscapeString(title),
		"{{ASSET_V}}", s.assetV,
	)
	return replacer.Replace(src)
}

// assetVersion fingerprints the embedded CSS and JS so every build gets
// fresh cache keys (style.css?v=…, app.js?v=…). Browsers and proxies may
// otherwise keep serving stale assets across deploys.
//
// box.js and the three.js build it imports are in the list because they are
// loaded the same way: a change to the renderer would otherwise keep serving a
// cached module, and the case would quietly not be the one that was written.
func assetVersion() string {
	h := sha256.New()
	for _, name := range []string{
		"web/style.css",
		"web/app.js",
		"web/box.js",
		"web/vendor/three.module.min.js",
	} {
		data, err := webAssets.ReadFile(name)
		if err != nil {
			continue
		}
		h.Write(data)
	}
	sum := h.Sum(nil)
	return hex.EncodeToString(sum[:4])
}

// handleLoginBackground serves the local file named by loginBackground, or a
// random image per load when it names a directory pool. Remote URLs are
// fetched by the browser directly and never proxied through here.
func (s *server) handleLoginBackground(w http.ResponseWriter, r *http.Request) {
	bg := strings.TrimSpace(s.cfg.LoginBackground)
	if bg == "" || isRemoteURL(bg) {
		http.NotFound(w, r)
		return
	}
	if s.bgPool != nil {
		// Random per load, so it must not be cached.
		f := s.bgPool.get()
		if f == "" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		http.ServeFile(w, r, f)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	http.ServeFile(w, r, bg)
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Remember bool   `json:"remember"`
	// Method selects the sign-in path: "jelly" (default) or "trans".
	Method string `json:"method"`
}

// authMethods describes which sign-in options the login page should render.
// It is deliberately explicit rather than inferred client side so the page can
// never offer a method the server would refuse.
func (s *server) authMethods(ctx context.Context) map[string]any {
	transEnabled := s.cfg.Transmission.TransmissionAuthEnabled()
	daemonAuth := false
	if transEnabled {
		if required, err := s.transmission.RequiresAuth(ctx); err == nil {
			daemonAuth = required
		}
	}
	// transauth removes the login page entirely: the app signs in against
	// Transmission on load, so there is nothing for a human to do here.
	autoLogin := s.cfg.Transmission.TransAuth && s.cfg.Transmission.Username != ""

	return map[string]any{
		"jelly": true,
		"trans": transEnabled,
		// Does the daemon actually demand credentials? Reported so the UI can
		// explain why the option is disabled when it is not enabled.
		"daemonRequiresAuth": daemonAuth,
		"autoLogin":          autoLogin,
		"preferred":          s.cfg.Transmission.PreferredAuth(),
	}
}

func (s *server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}

	var req loginRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	// Transmission sign-in: validate against the daemon's own RPC auth.
	if strings.EqualFold(strings.TrimSpace(req.Method), "trans") {
		s.loginViaTransmission(w, r, req, ctx)
		return
	}

	// Keep the Jellyfin token in memory so remote browsing can check our own
	// library without asking for credentials again. It is never persisted.
	token, user, err := s.jellyfin.Authenticate(ctx, req.Username, req.Password)
	if err != nil {
		log.Printf("login failed for %q: %v", req.Username, err)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	}

	persistent := req.Remember && s.cfg.RememberMeDays > 0
	id, _ := s.sessions.CreateWithMethod(user.Name, user.ID, user.IsAdmin(), s.sessionLifetime(req.Remember), persistent, "jelly")
	s.sessions.SetJellyfinToken(id, token)
	setSessionCookie(w, id, s.secureCookie, s.sessionLifetime(req.Remember))

	infoLog.Printf("login ok: %s (admin=%v)", user.Name, user.IsAdmin())
	writeJSON(w, http.StatusOK, map[string]any{
		"username": user.Name,
		"isAdmin":  user.IsAdmin(),
		"backdrop": s.backdropInfo(),
	})
}

// loginViaTransmission authenticates against the daemon rather than Jellyfin.
// Whoever holds valid RPC credentials has full control of Transmission, so the
// resulting session is treated as an administrator: there is no separate
// privilege level to map onto.
func (s *server) loginViaTransmission(w http.ResponseWriter, r *http.Request, req loginRequest, ctx context.Context) {
	if !s.cfg.Transmission.TransmissionAuthEnabled() {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": "Transmission sign-in is disabled. Set transmission.username, or transmission.noauth to allow it without daemon auth.",
		})
		return
	}

	if err := s.transmission.VerifyCredentials(ctx, req.Username, req.Password); err != nil {
		log.Printf("transmission login failed for %q: %v", req.Username, err)
		msg := err.Error()
		if errors.Is(err, ErrTransmissionAuth) {
			msg = "Transmission rejected those credentials"
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": msg})
		return
	}

	// Adopt the credentials that worked, so background polling keeps working
	// even when the daemon has auth enabled and config.json left it blank.
	s.transmission.SetBasicAuth(req.Username, req.Password)

	persistent := req.Remember && s.cfg.RememberMeDays > 0
	name := req.Username
	if name == "" {
		name = "transmission"
	}
	id, _ := s.sessions.CreateWithMethod(name, "transmission", true, s.sessionLifetime(req.Remember), persistent, "trans")
	setSessionCookie(w, id, s.secureCookie, s.sessionLifetime(req.Remember))

	infoLog.Printf("login ok via transmission: %s (admin=true)", name)
	writeJSON(w, http.StatusOK, map[string]any{
		"username": name,
		"isAdmin":  true,
		"method":   "trans",
		"backdrop": s.backdropInfo(),
	})
}

// sessionLifetime returns how long a login lasts. Remember-me stretches it
// to RememberMeDays; the default stays at SessionTTLMinutes. Either way only
// the random session ID persists — never the password.
func (s *server) sessionLifetime(remember bool) time.Duration {
	if remember && s.cfg.RememberMeDays > 0 {
		return time.Duration(s.cfg.RememberMeDays) * 24 * time.Hour
	}
	return time.Duration(s.cfg.SessionTTLMinutes) * time.Minute
}

func (s *server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if c, err := r.Cookie(sessionCookieName); err == nil {
		s.sessions.Delete(c.Value)
	}
	clearSessionCookie(w, s.secureCookie)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// backdropInfo reports whether the login art should rotate, and how often.
// Shared by the login and session endpoints.
func (s *server) backdropInfo() map[string]any {
	minutes := s.cfg.BackdropRotateMinutes
	if minutes < 0 {
		minutes = 0
	}
	return map[string]any{
		"rotate":     s.bgPool != nil && minutes > 0,
		"intervalMs": minutes * 60 * 1000,
	}
}

func (s *server) handleSessionState(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	sess, ok := s.currentSession(r)
	if !ok {
		// Not signed in: still report which methods are on offer so the login
		// page can render the right buttons without a second round trip.
		methods := s.authMethods(ctx)
		payload := map[string]any{"authenticated": false, "authMethods": methods}
		// transauth with credentials configured means the login page should
		// not appear at all; the client signs in on load.
		if methods["autoLogin"] == true {
			payload["autoLogin"] = true
		}
		writeJSON(w, http.StatusOK, payload)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"username":      sess.Username,
		"isAdmin":       sess.IsAdmin,
		"method":        sess.Method,
		"backdrop":      s.backdropInfo(),
	})
}

func (s *server) handleTorrents(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.currentSession(r); !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return
	}

	payload, err := s.torrentsPayload(r.Context())
	if err != nil {
		log.Printf("torrent-get: %v", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

// torrentsPayload fetches the list and aggregates the header numbers. Both
// the read endpoint and the action endpoint return this shape so the client
// can re-render from either response without a second round trip.
func (s *server) torrentsPayload(ctx context.Context) (map[string]any, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	s.enforceSeedingPolicy(false)

	torrents := s.torrentsCache()
	backoffUntil, lastErr := s.txState()
	var txErr error
	fetched := false
	if lastErr != "" {
		txErr = errors.New(lastErr)
	}
	if len(torrents) > 0 && s.torrentsCacheAge() < time.Second {
		// Coalesce requests that arrive together; each scheduled poll still asks
		// Transmission so torrents added by other clients show up on the next tick.
		txErr = nil
	} else if time.Now().After(backoffUntil) {
		if s.txCallMu.TryLock() {
			txCtx, txCancel := context.WithTimeout(ctx, 45*time.Second)
			fresh, err := s.transmission.Torrents(txCtx)
			txCancel()
			s.txCallMu.Unlock()
			if err == nil {
				torrents = fresh
				txErr = nil
				s.txSuccess()
				fetched = true
			} else {
				txErr = err
				s.txFailed(err)
				infoLog.Printf("transmission unavailable: %v", err)
			}
		} else {
			txErr = errors.New("transmission request already in flight")
		}
	}
	// txErr keeps the last good list visible; the dashboard must not go blank
	// because the daemon is busy or briefly unreachable.

	// Titles and type for the cards and the copy actions. Cheap and pure, so
	// it runs on every poll rather than being cached.
	for i := range torrents {
		parsed := cleanReleaseName(torrents[i].Name)
		torrents[i].Clean = cleanNameFromParsed(parsed)
		torrents[i].MediaType = mediaTypeFor(parsed, torrents[i].Labels)
		if art, ok := s.artwork.Get(torrents[i].HashString, torrents[i].Name); ok && art.MediaType != "" {
			torrents[i].MediaType = art.MediaType
		}
	}
	if fetched {
		s.cacheTorrents(torrents)
	}

	var active, totalDown, totalUp int64
	for _, t := range torrents {
		if t.IsActive() {
			active++
		}
		totalDown += t.RateDownload
		totalUp += t.RateUpload
	}

	// Cross-reference Radarr/Sonarr by torrent hash so the client can badge
	// downloads that finished but were never imported. Read-only and cached;
	// a slow or unreachable arr must never fail the torrent list.
	arrSnapshot := s.arrs.Snapshot(reqCtx)
	var arrRadarr, arrSonarr ArrHealth
	arrEnabled := false
	if arrSnapshot != nil {
		arrRadarr = arrSnapshot.Radarr
		arrSonarr = arrSnapshot.Sonarr
		arrEnabled = true
		for i := range torrents {
			if st, ok := arrSnapshot.lookup(torrents[i].HashString); ok {
				torrents[i].Arr = &st
			}
		}
	}

	poll := s.cfg.Transmission.PollSeconds
	if txErr != nil && poll < 10 {
		poll = 10
	}
	session := s.sessionInfo(reqCtx)
	remoteBatches := s.remoteJobs.Batches()
	for i := range remoteBatches {
		if art, ok := s.artwork.Get("remote:"+remoteBatches[i].ID, remoteBatches[i].Title); ok {
			remoteBatches[i].Poster = art.Poster
			remoteBatches[i].Backdrop = art.Backdrop
			remoteBatches[i].Overview = art.Overview
			remoteBatches[i].Year = art.Year
			remoteBatches[i].Manual = true
		}
	}
	payload := map[string]any{
		"torrents":          torrents,
		"count":             len(torrents),
		"activeCount":       active,
		"rateDownload":      totalDown,
		"rateUpload":        totalUp,
		"pollSeconds":       poll,
		"refreshedAt":       time.Now().UTC().Format(time.RFC3339),
		"session":           session,
		"remoteBatches":     remoteBatches,
		"findrr":            s.cfg.Torrentio.Enabled,
		"localSort":         s.useLocalSort(),
		"transmissionDown":  txErr != nil,
		"transmissionError": "",
	}
	if txErr != nil {
		payload["transmissionError"] = txErr.Error()
	}
	if arrEnabled {
		payload["arrs"] = map[string]any{
			"enabled": true,
			"radarr":  arrRadarr,
			"sonarr":  arrSonarr,
		}
	}
	return payload, nil
}

// sessionInfo gathers the status-bar numbers. It never fails the payload:
// on error the client keeps the previous values and shows a dash.
func (s *server) sessionInfo(ctx context.Context) any {
	s.sessionMu.Lock()
	if time.Since(s.sessionAt) < 10*time.Second || s.sessionRefreshing {
		cached := s.sessionCached
		s.sessionMu.Unlock()
		return cached
	}
	s.sessionRefreshing = true
	s.sessionMu.Unlock()

	info, err := s.transmission.SessionInfo(ctx)

	s.sessionMu.Lock()
	s.sessionRefreshing = false
	s.sessionAt = time.Now()
	if err == nil {
		s.sessionCached = info
	} else {
		infoLog.Printf("session info: %v", err)
	}
	cached := s.sessionCached
	s.sessionMu.Unlock()
	return cached
}

type torrentActionRequest struct {
	Action   string  `json:"action"`
	IDs      []int64 `json:"ids"`
	Name     string  `json:"name"`
	Location string  `json:"location"`
}

// actionMethods maps the client-facing action names to Transmission RPC
// methods. Queue moves go through QueueMove, which prefixes "queue-move-".
// Rename and move are handled separately because they carry extra arguments.
var actionMethods = map[string]string{
	"pause":        "torrent-stop",
	"resume":       "torrent-start",
	"force-start":  "torrent-start-now",
	"verify":       "torrent-verify",
	"reannounce":   "torrent-reannounce",
	"remove":       "torrent-remove",
	"remove-data":  "torrent-remove",
	"move-top":     "top",
	"move-up":      "up",
	"move-down":    "down",
	"move-bottom":  "bottom",
	"stop-seeding": "",
}

func (s *server) handleTorrentAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	sess, ok := s.currentSession(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return
	}
	if s.cfg.ControlsRequireAdmin && !sess.IsAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "controlling transfers requires a Jellyfin administrator"})
		return
	}

	var req torrentActionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}

	action := strings.ToLower(strings.TrimSpace(req.Action))
	method, ok := actionMethods[action]
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unknown action"})
		return
	}
	if len(req.IDs) == 0 || len(req.IDs) > 1000 {
		// stop-seeding sweeps the whole session and takes no ids.
		if action != "stop-seeding" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "provide between 1 and 1000 torrent ids"})
			return
		}
	}
	for _, id := range req.IDs {
		if id < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid torrent id"})
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	var err error
	stoppedSeeding := -1
	switch action {
	case "stop-seeding":
		var n int
		n, err = s.transmission.EnforceNoSeeding(ctx)
		stoppedSeeding = n
	case "pause":
		err = s.transmission.Stop(ctx, req.IDs)
	case "resume":
		err = s.transmission.Start(ctx, req.IDs)
	case "force-start":
		err = s.transmission.StartNow(ctx, req.IDs)
	case "verify":
		err = s.transmission.Verify(ctx, req.IDs)
	case "reannounce":
		err = s.transmission.Reannounce(ctx, req.IDs)
	case "remove":
		err = s.transmission.Remove(ctx, req.IDs, false)
	case "remove-data":
		err = s.transmission.Remove(ctx, req.IDs, true)
	case "rename":
		// Rename targets one torrent and takes the new leaf name. Slashes
		// would escape into subdirectories, so they are rejected. The
		// current name comes from a fresh lookup so the client cannot
		// address an arbitrary path.
		if len(req.IDs) != 1 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "rename targets exactly one torrent"})
			return
		}
		name := strings.TrimSpace(req.Name)
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) || len(name) > 255 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid name"})
			return
		}
		current, err := s.transmission.Details(ctx, req.IDs[0])
		if err != nil {
			log.Printf("rename lookup %v: %v", req.IDs, err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		err = s.transmission.Rename(ctx, req.IDs[0], current.Name, name)
	case "move":
		location := strings.TrimSpace(req.Location)
		if location == "" || len(location) > 1024 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid location"})
			return
		}
		err = s.transmission.SetLocation(ctx, req.IDs, location, true)
	default:
		err = s.transmission.QueueMove(ctx, method, req.IDs)
	}
	if err != nil {
		log.Printf("torrent action %s %v: %v", action, req.IDs, err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}

	s.invalidateTorrentsCache()
	if action == "resume" || action == "force-start" {
		s.enforceSeedingPolicy(true)
	}
	payload, err := s.torrentsPayload(r.Context())
	if err != nil {
		log.Printf("torrent-get after action: %v", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	if stoppedSeeding >= 0 {
		payload["stoppedSeeding"] = stoppedSeeding
	}
	writeJSON(w, http.StatusOK, payload)
}

// maxTorrentUpload caps an uploaded .torrent. Real ones are a few hundred KB;
// a megabyte is generous while keeping a hostile upload from filling memory.
const maxTorrentUpload = 1 << 20

// handleTorrentAdd adds a download from a URL, magnet link or .torrent file,
// mirroring the daemon's own add dialog. Admin-only: it starts new transfers
// and consumes bandwidth and disk.
//
// The destination is left to Transmission's configured default rather than
// being offered here, so this never becomes a second place to change it.
func (s *server) handleTorrentAdd(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	sess, ok := s.currentSession(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return
	}
	if !sess.IsAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "adding downloads requires a Jellyfin administrator"})
		return
	}

	// Parse the multipart body by hand so an oversized upload is refused
	// before it is buffered in full.
	mr, err := r.MultipartReader()
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "expected a multipart upload"})
		return
	}

	var link string
	var metainfo []byte
	var fileName string
	var paused bool

	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed upload"})
			return
		}
		switch part.FormName() {
		case "url":
			b, err := io.ReadAll(io.LimitReader(part, 8<<10))
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "could not read the link"})
				return
			}
			link = strings.TrimSpace(string(b))
		case "paused":
			b, err := io.ReadAll(io.LimitReader(part, 16))
			if err != nil {
				continue
			}
			paused = strings.TrimSpace(string(b)) == "true" || strings.TrimSpace(string(b)) == "on"
		case "file":
			if part.FileName() == "" {
				continue
			}
			fileName = part.FileName()
			b, err := io.ReadAll(io.LimitReader(part, maxTorrentUpload+1))
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "could not read the torrent file"})
				return
			}
			if len(b) > maxTorrentUpload {
				writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "that .torrent file is too large"})
				return
			}
			metainfo = b
		}
		part.Close()
	}

	if link == "" && len(metainfo) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "choose a .torrent file or paste a link"})
		return
	}
	if !looksLikeTorrentLink(link) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "that is not a magnet link or http(s) URL"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	res, err := s.transmission.AddTorrent(ctx, link, metainfo, "", paused)
	if err != nil {
		log.Printf("torrent-add: %v", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}

	msg := "Added " + res.Name
	if res.Duplicate {
		msg = "Already in the list: " + res.Name
	}
	if fileName != "" {
		msg += " (from " + fileName + ")"
	}
	infoLog.Printf("torrent-add: %s id=%d duplicate=%v", res.Name, res.ID, res.Duplicate)
	s.invalidateTorrentsCache()
	s.enforceSeedingPolicy(true)
	writeJSON(w, http.StatusOK, map[string]any{
		"added": res.Added, "duplicate": res.Duplicate,
		"id": res.ID, "name": res.Name, "message": msg,
	})
}

// looksLikeTorrentLink keeps the daemon from being handed arbitrary input.
func looksLikeTorrentLink(s string) bool {
	if s == "" {
		return false
	}
	l := strings.ToLower(s)
	return strings.HasPrefix(l, "magnet:?") ||
		strings.HasPrefix(l, "http://") ||
		strings.HasPrefix(l, "https://")
}

// handleArrRefresh asks Radarr/Sonarr to re-scan their download folder and
// import anything they recognise. Admin-only: it changes state inside the arrs
// even though it never moves or deletes files itself.
func (s *server) handleArrRefresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	sess, ok := s.currentSession(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return
	}
	if !sess.IsAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "refreshing imports requires a Jellyfin administrator"})
		return
	}
	if !s.arrs.configured() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no Radarr or Sonarr configured"})
		return
	}

	which := r.URL.Query().Get("which")
	if which == "" {
		which = "both"
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	refreshed, err := s.arrs.Refresh(ctx, which)
	payload := map[string]any{
		"requested": which,
		"refreshed": refreshed,
	}
	if err != nil {
		payload["error"] = err.Error()
	}
	if err != nil {
		log.Printf("arr refresh requested=%s refreshed=%v err=%v", which, refreshed, err)
	} else {
		infoLog.Printf("arr refresh requested=%s refreshed=%v", which, refreshed)
	}
	writeJSON(w, http.StatusOK, payload)
}

// handleArrRegrab asks Radarr/Sonarr to search again for selected downloads
// whose media is tracked but has no file. Unlike a re-scan this generates real
// traffic, so it is admin-only, scoped strictly to the caller's selection, and
// reports how many were sent.
func (s *server) handleArrRegrab(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	sess, ok := s.currentSession(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return
	}
	if !sess.IsAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "re-grabbing downloads requires a Jellyfin administrator"})
		return
	}
	if !s.arrs.configured() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no Radarr or Sonarr configured"})
		return
	}

	var req struct {
		Hashes []string `json:"hashes"`
		Which  string   `json:"which"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	if len(req.Hashes) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "nothing selected"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	res, err := s.arrs.Regrab(ctx, req.Hashes, req.Which)
	status := http.StatusOK
	if err != nil {
		status = http.StatusBadRequest
		res.Errors = append(res.Errors, err.Error())
	}
	if err != nil {
		log.Printf("arr regrab selected=%d candidates=%d sent=%d err=%v", len(req.Hashes), res.Candidates, res.Sent, err)
	} else {
		infoLog.Printf("arr regrab selected=%d candidates=%d sent=%d", len(req.Hashes), res.Candidates, res.Sent)
	}
	writeJSON(w, status, res)
}

// handleTorrentSort works out where a download that no arr asked for should go.
// It is read-only: it asks the arr to parse the folder and reports what it
// matched, and moves nothing. Every signed-in user may look.
func (s *server) handleTorrentSort(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.currentSession(r); !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return
	}
	if !s.sortAvailable() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no Radarr, Sonarr, or library paths configured"})
		return
	}

	var req struct {
		ID       int64  `json:"id"`
		Arr      string `json:"arr"`
		DestRoot string `json:"destRoot"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	if req.ID < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}

	// Parsing a folder is not instant: the arr hashes and probes every file in
	// it before it can say what the release is.
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	details, err := s.transmission.Details(ctx, req.ID)
	if err != nil {
		log.Printf("sort preview %d: %v", req.ID, err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	var preview SortPreview
	preview, err = s.sortPreview(ctx, details, req.Arr)
	if err != nil {
		log.Printf("sort preview %d: %v", req.ID, err)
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

// handleTorrentSortApply carries out the dialog's decision. It moves files and
// can remove a torrent, so it is admin-only. The preview is recomputed inside
// SortApply, so the request can only ever name files the arr itself reported --
// no media id, quality or destination is taken from the browser.
func (s *server) handleTorrentSortApply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	sess, ok := s.currentSession(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return
	}
	if !sess.IsAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "sorting a download requires a Jellyfin administrator"})
		return
	}
	if !s.sortAvailable() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no Radarr, Sonarr, or library paths configured"})
		return
	}

	var req SortApplyRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	if req.TorrentID < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}

	// An arr import is a queued job that has to be waited on, so this runs
	// longer than a normal request.
	ctx, cancel := context.WithTimeout(r.Context(), 180*time.Second)
	defer cancel()

	details, err := s.transmission.Details(ctx, req.TorrentID)
	if err != nil {
		log.Printf("sort apply %d: %v", req.TorrentID, err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}

	var res SortResult
	res, err = s.sortApply(ctx, details, req)
	if err == nil && req.DestRoot != "" {
		s.rememberSortRoot(req.DestRoot)
	}
	status := http.StatusOK
	if err != nil {
		status = http.StatusBadRequest
	}

	// The torrent is only dropped once the files really landed somewhere else.
	// A copy leaves the originals in place, so it never removes anything.
	if err == nil && req.RemoveTorrent && !req.Copy {
		if rerr := s.transmission.Remove(ctx, []int64{details.ID}, req.DeleteData); rerr != nil {
			res.Warnings = append(res.Warnings, "sorted, but the torrent could not be removed: "+rerr.Error())
		} else {
			res.TorrentRemoved = true
		}
	}
	if err != nil {
		res.Error = err.Error()
		res.Warnings = append(res.Warnings, err.Error())
	}
	if res.TorrentRemoved {
		s.invalidateTorrentsCache()
	}

	if err != nil {
		log.Printf("sort torrent=%d arr=%s engine=%s selected=%d moved=%d replaced=%d removed=%v err=%v",
			details.ID, res.Arr, res.Engine, len(req.Paths), len(res.Moved), len(res.Replaced), res.TorrentRemoved, err)
	} else {
		infoLog.Printf("sort torrent=%d arr=%s engine=%s selected=%d moved=%d replaced=%d removed=%v",
			details.ID, res.Arr, res.Engine, len(req.Paths), len(res.Moved), len(res.Replaced), res.TorrentRemoved)
	}
	writeJSON(w, status, res)
}

// handleTorrentDetails returns the full record for one torrent. Viewing is
// open to every signed-in user; only mutations are admin-gated.
func (s *server) handleTorrentDetails(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.currentSession(r); !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return
	}

	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil || id < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	details, err := s.transmission.Details(ctx, id)
	if err != nil {
		log.Printf("torrent details %d: %v", id, err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, details)
}

// handleArtwork resolves one torrent to poster art. Viewing is open to
// every signed-in user. Without a TMDB key configured it reports so and the
// client renders title placeholders instead.
func (s *server) handleArtwork(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.currentSession(r); !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return
	}

	id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if err != nil || id < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	meta, err := s.transmission.Meta(ctx, id)
	if err != nil {
		log.Printf("artwork meta %d: %v", id, err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}

	if art, ok := s.artwork.Get(meta.HashString, meta.Name); ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled": s.tmdb.Enabled(), "id": id, "found": true, "tmdbId": art.ID, "provider": art.Provider, "manual": true,
			"title": art.Title, "year": art.Year, "mediaType": art.MediaType,
			"poster": art.Poster, "backdrop": art.Backdrop, "overview": art.Overview,
			"rating": art.Rating, "runtime": art.Runtime, "genres": art.Genres, "cast": art.Cast,
		})
		return
	}

	// Title parsing needs no key, so cards get clean names even before one
	// is configured. Only the poster lookup needs TMDB.
	parsed := cleanReleaseName(meta.Name)
	mediaType := mediaTypeFor(parsed, meta.Labels)
	base := map[string]any{
		"enabled": s.tmdb.Enabled(), "id": id, "found": false, "provider": "tmdb", "manual": false,
		"title": parsed.Title, "year": parsed.Year, "mediaType": mediaType,
	}
	if !s.tmdb.Enabled() {
		writeJSON(w, http.StatusOK, base)
		return
	}

	art, err := s.tmdb.Artwork(ctx, meta.Name, meta.Labels)
	if err != nil {
		if strings.Contains(err.Error(), "no match") || strings.Contains(err.Error(), "unparsable") {
			infoLog.Printf("artwork %d %q: %v", id, meta.Name, err)
		} else {
			log.Printf("artwork %d %q: %v", id, meta.Name, err)
		}
		writeJSON(w, http.StatusOK, base)
		return
	}
	base["found"] = true
	base["tmdbId"] = art.ID
	base["title"] = art.Title
	base["year"] = art.Year
	base["mediaType"] = art.MediaType
	base["poster"] = art.Poster
	base["backdrop"] = art.Backdrop
	base["overview"] = art.Overview
	writeJSON(w, http.StatusOK, base)
}

// handleArtworkSearch backs the Identify dialog. Read-only, so any signed-in
// user may look; only saving a choice is admin-only.
func (s *server) handleArtworkSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if _, ok := s.currentSession(r); !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "type a title or an IMDb id"})
		return
	}
	if len(query) > 200 {
		query = query[:200]
	}
	mediaType := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("type")))
	if mediaType != "movie" && mediaType != "tv" && mediaType != "game" && mediaType != "software" {
		mediaType = ""
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	var results []TitleResult
	var err error
	if mediaType == "game" || mediaType == "software" {
		results, err = s.steam.Search(ctx, query, mediaType)
	} else {
		if !s.tmdb.Enabled() {
			writeJSON(w, http.StatusOK, map[string]any{"results": []TitleResult{}, "enabled": false})
			return
		}
		year, _ := strconv.Atoi(r.URL.Query().Get("year"))
		results, err = s.tmdb.SearchTitles(ctx, query, mediaType, year)
	}
	if err != nil {
		log.Printf("artwork search %q: %v", query, err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results, "enabled": true})
}

// handleArtworkSelect stores a manual match. Admin-only because it changes the
// poster and title every user sees for that torrent.
func (s *server) handleArtworkSelect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	sess, ok := s.currentSession(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return
	}
	if !sess.IsAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "identifying a download requires a Jellyfin administrator"})
		return
	}
	var req struct {
		ID        int64  `json:"id"`
		BatchID   string `json:"batchId"`
		TMDBID    int64  `json:"tmdbId"`
		MediaType string `json:"mediaType"`
		Provider  string `json:"provider"`
		Clear     bool   `json:"clear"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	hash, name := "", ""
	var err error
	if req.BatchID != "" {
		jobs := s.remoteJobs.BatchJobs(req.BatchID)
		if len(jobs) == 0 {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown remote batch"})
			return
		}
		hash = "remote:" + req.BatchID
		name = jobs[0].BatchTitle
		if name == "" {
			name = jobs[0].Title
		}
	} else {
		meta, err := s.transmission.Meta(ctx, req.ID)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		hash, name = meta.HashString, meta.Name
	}
	if req.Clear {
		if err := s.artwork.Delete(hash, name); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"cleared": true})
		return
	}
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	if provider == "" {
		if req.MediaType == "game" || req.MediaType == "software" {
			provider = "steam"
		} else {
			provider = "tmdb"
		}
	}
	var art Artwork
	if provider == "steam" {
		art, err = s.steam.ArtworkByID(ctx, req.TMDBID)
	} else {
		if !s.tmdb.Enabled() {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "TMDB is not configured"})
			return
		}
		art, err = s.tmdb.ArtworkByID(ctx, req.MediaType, req.TMDBID)
	}
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	if err := s.artwork.Set(hash, name, art); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	infoLog.Printf("artwork identify torrent=%d batch=%q %s=%s/%d %q", req.ID, req.BatchID, provider, req.MediaType, req.TMDBID, art.Title)
	writeJSON(w, http.StatusOK, art)
}

// handleSessionSettings serves the daemon configuration on GET and applies
// allowlisted changes on POST. Reading needs a login; writing is always
// admin-only, regardless of controlsRequireAdmin: these knobs reshape the
// whole daemon, not individual transfers.
func (s *server) handleSessionSettings(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.currentSession(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	if r.Method == http.MethodGet {
		settings, err := s.transmission.SessionSettings(ctx)
		if err != nil {
			log.Printf("session-get: %v", err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, settings)
		return
	}

	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodGet, http.MethodPost)
		return
	}
	if !sess.IsAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "daemon settings require a Jellyfin administrator"})
		return
	}

	var raw map[string]any
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&raw); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "malformed request"})
		return
	}
	settings, err := sanitizeSessionSettings(raw)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if err := s.transmission.SetSessionSettings(ctx, settings); err != nil {
		log.Printf("session-set: %v", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handlePortTest asks the daemon whether its peer port is reachable.
func (s *server) handlePortTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	sess, ok := s.currentSession(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return
	}
	if !sess.IsAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "port testing requires a Jellyfin administrator"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	open, err := s.transmission.PortTest(ctx)
	if err != nil {
		log.Printf("port-test: %v", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"open": open})
}

// handleHealth is unauthenticated on purpose so a monitor can check the
// dependencies. It exposes no secrets, only reachability.
func (s *server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	status := map[string]any{
		"version":      version,
		"jellyfin":     "unknown",
		"transmission": "unknown",
	}
	code := http.StatusOK

	if err := s.jellyfin.Ping(ctx); err != nil {
		status["jellyfin"] = "unreachable"
		code = http.StatusServiceUnavailable
	} else {
		status["jellyfin"] = "ok"
	}

	if err := s.transmission.Ping(ctx); err != nil {
		status["transmission"] = "unreachable"
		if code == http.StatusOK {
			code = http.StatusServiceUnavailable
		}
	} else {
		status["transmission"] = "ok"
	}

	writeJSON(w, code, status)
}

// ---- helpers --------------------------------------------------------------

func (s *server) currentSession(r *http.Request) (Session, bool) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil {
		return Session{}, false
	}
	return s.sessions.Get(c.Value)
}

func writeJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("write json: %v", err)
	}
}

func methodNotAllowed(w http.ResponseWriter, allowed ...string) {
	w.Header().Set("Allow", strings.Join(allowed, ", "))
	writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
}

// noCache keeps the browser from holding onto a stale dashboard after a
// restart.
func noCache(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// statusRecorder captures the response code for the access log.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		infoLog.Printf("%s %s %d %s", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
	})
}
