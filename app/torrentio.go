package app

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// torrentioItem is one release ready for a Torznab item.
type torrentioItem struct {
	Title     string `json:"title"`
	Hash      string `json:"hash"`
	FileIdx   int    `json:"fileIdx"`
	Size      int64  `json:"size"`
	Seeders   int    `json:"seeders"`
	Category  int    `json:"category"`
	Magnet    string `json:"magnet"`
	Poster    string `json:"poster,omitempty"`
	Provider  string `json:"provider,omitempty"`
	Local     bool   `json:"local,omitempty"`
	LocalSize int64  `json:"localSize,omitempty"`
}

type torrentioReplyStream struct {
	Name          string `json:"name"`
	Title         string `json:"title"`
	InfoHash      string `json:"infoHash"`
	FileIdx       int    `json:"fileIdx"`
	BehaviorHints struct {
		Filename string `json:"filename"`
	} `json:"behaviorHints"`
	Sources []string `json:"sources"`
}

type torrentioReply struct {
	Streams []torrentioReplyStream `json:"streams"`
}

type cinemetaReply struct {
	Metas []struct {
		ID          string `json:"id"`
		ImdbID      string `json:"imdb_id"`
		Name        string `json:"name"`
		ReleaseInfo string `json:"releaseInfo"`
		Type        string `json:"type"`
		Poster      string `json:"poster"`
	} `json:"metas"`
}

var (
	torrentioSizeRE  = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(B|KB|MB|GB|TB)`)
	torrentioSeedsRE = regexp.MustCompile(`👤\s*([\d,]+)`)
	torrentioProvRE  = regexp.MustCompile(`⚙️?\s*([^\s]+)`)
	torrentioHashRE  = regexp.MustCompile(`^[a-fA-F0-9]{40}$`)
	torrentioExtRE   = regexp.MustCompile(`\.[A-Za-z0-9]{2,4}$`)
	torrentioHTTP    = &http.Client{Timeout: 25 * time.Second}
)

var torrentioDefaultTrackers = []string{
	"udp://tracker.opentrackr.org:1337/announce",
	"udp://open.stealth.si:80/announce",
	"udp://tracker.torrent.eu.org:451/announce",
	"udp://exodus.desync.com:6969/announce",
	"udp://open.demonii.com:1337/announce",
	"udp://tracker.openbittorrent.com:6969/announce",
}

type torrentioCacheEntry struct {
	at   time.Time
	body []byte
}

var (
	torrentioCacheMu sync.Mutex
	torrentioCache   = map[string]torrentioCacheEntry{}
)

func torrentioSizeBytes(text string) int64 {
	m := torrentioSizeRE.FindStringSubmatch(text)
	if len(m) != 3 {
		return 0
	}
	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0
	}
	mul := float64(1)
	switch strings.ToUpper(m[2]) {
	case "KB":
		mul = 1024
	case "MB":
		mul = 1024 * 1024
	case "GB":
		mul = 1024 * 1024 * 1024
	case "TB":
		mul = 1024 * 1024 * 1024 * 1024
	}
	return int64(n * mul)
}

func torrentioRelease(s string, kind string) string {
	if kind == "series" && s != "" {
		return torrentioExtRE.ReplaceAllString(s, "")
	}
	lines := strings.Split(s, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "Torrentio") || strings.Contains(line, "👤") || strings.Contains(line, "💾") {
			continue
		}
		return line
	}
	return "Torrentio"
}

func torrentioParseStream(stream torrentioReplyStream, kind string) *torrentioItem {
	if !torrentioHashRE.MatchString(stream.InfoHash) {
		return nil
	}
	statLine := ""
	for _, line := range strings.Split(stream.Title, "\n") {
		if strings.Contains(line, "💾") {
			statLine = line
			break
		}
	}
	if statLine == "" {
		lines := strings.Split(strings.TrimSpace(stream.Title), "\n")
		if len(lines) > 0 {
			statLine = lines[len(lines)-1]
		}
	}
	seeders := 0
	if m := torrentioSeedsRE.FindStringSubmatch(statLine); len(m) == 2 {
		seeders, _ = strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
	}
	provider := ""
	if m := torrentioProvRE.FindStringSubmatch(statLine); len(m) == 2 {
		provider = m[1]
	}
	release := torrentioRelease(stream.Title, kind)
	if kind == "series" && stream.BehaviorHints.Filename != "" {
		release = torrentioExtRE.ReplaceAllString(stream.BehaviorHints.Filename, "")
	}
	trackers := append([]string{}, torrentioDefaultTrackers...)
	for _, source := range stream.Sources {
		if strings.HasPrefix(source, "tracker:") {
			trackers = append(trackers, strings.TrimPrefix(source, "tracker:"))
		}
	}
	seen := map[string]bool{}
	var parts []string
	parts = append(parts, "magnet:?xt=urn:btih:"+stream.InfoHash, "dn="+url.QueryEscape(release))
	for _, tracker := range trackers {
		if tracker == "" || seen[tracker] {
			continue
		}
		seen[tracker] = true
		parts = append(parts, "tr="+url.QueryEscape(tracker))
	}
	category := 2000
	if kind == "series" {
		category = 5000
	}
	return &torrentioItem{
		Title:    release,
		Hash:     strings.ToLower(stream.InfoHash),
		FileIdx:  stream.FileIdx,
		Size:     torrentioSizeBytes(statLine),
		Seeders:  seeders,
		Provider: provider,
		Category: category,
		Magnet:   strings.Join(parts, "&"),
	}
}

func torrentioCollect(streams []torrentioReplyStream, kind string) []torrentioItem {
	seen := map[string]bool{}
	out := make([]torrentioItem, 0, len(streams))
	for _, stream := range streams {
		item := torrentioParseStream(stream, kind)
		if item == nil {
			continue
		}
		key := item.Hash + ":" + strconv.Itoa(item.FileIdx)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, *item)
	}
	return out
}

func torrentioGetJSON(ctx context.Context, rawURL string, out any) error {
	torrentioCacheMu.Lock()
	if entry, ok := torrentioCache[rawURL]; ok {
		if time.Since(entry.at) < 5*time.Minute {
			torrentioCacheMu.Unlock()
			return json.Unmarshal(entry.body, out)
		}
		delete(torrentioCache, rawURL)
	}
	torrentioCacheMu.Unlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "MediaBridge/torrentio")
	resp, err := torrentioHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("torrentio: %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(body, out); err != nil {
		return err
	}
	torrentioCacheMu.Lock()
	if len(torrentioCache) > 256 {
		torrentioCache = map[string]torrentioCacheEntry{}
	}
	torrentioCache[rawURL] = torrentioCacheEntry{at: time.Now(), body: body}
	torrentioCacheMu.Unlock()
	return nil
}

func torrentioBase(cfg TorrentioConfig) string {
	base := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if base == "" {
		base = "https://torrentio.strem.fun"
	}
	return base
}

type torrentioMetaInfo struct {
	IMDB   string
	Name   string
	Year   string
	Poster string
}

func torrentioResolveMeta(ctx context.Context, cfg TorrentioConfig, query, kind, year string) torrentioMetaInfo {
	if strings.TrimSpace(query) == "" {
		return torrentioMetaInfo{}
	}
	path := "/catalog/series/top/search="
	if kind == "movie" {
		path = "/catalog/movie/top/search="
	}
	var reply cinemetaReply
	if err := torrentioGetJSON(ctx, "https://v3-cinemeta.strem.io"+path+url.QueryEscape(query)+".json", &reply); err != nil {
		return torrentioMetaInfo{}
	}
	var fallback torrentioMetaInfo
	for _, meta := range reply.Metas {
		id := meta.ImdbID
		if id == "" && strings.HasPrefix(meta.ID, "tt") {
			id = meta.ID
		}
		if !strings.HasPrefix(id, "tt") {
			continue
		}
		info := torrentioMetaInfo{
			IMDB: id, Name: meta.Name, Year: meta.ReleaseInfo,
			Poster: strings.Replace(meta.Poster, "/small/", "/medium/", 1),
		}
		if fallback.IMDB == "" {
			fallback = info
		}
		nameOK := strings.EqualFold(strings.TrimSpace(meta.Name), strings.TrimSpace(query))
		yearOK := year == "" || strings.HasPrefix(meta.ReleaseInfo, year)
		if nameOK && yearOK {
			return info
		}
	}
	return fallback
}

func torrentioResolveImdb(ctx context.Context, cfg TorrentioConfig, query, kind, year string) string {
	return torrentioResolveMeta(ctx, cfg, query, kind, year).IMDB
}

var (
	torrentioSeasonRE     = regexp.MustCompile(`(?i)\bS(\d{1,3})(?:E(\d{1,4}))?\b`)
	torrentioSeasonWordRE = regexp.MustCompile(`(?i)\bseason\s+(\d{1,3})(?:\s*(?:episode|ep)\s*(\d{1,4}))?`)
	torrentioCrossRE      = regexp.MustCompile(`(?i)\b(\d{1,3})x(\d{1,4})\b`)
)

// torrentioParseQuery pulls S03E05, "season 3 episode 5", or 3x05 out of a
// search so the series lookup asks for that season instead of defaulting to 1.
func torrentioParseQuery(query string) (string, int, int) {
	season, episode := 0, 0
	clean := query
	apply := func(re *regexp.Regexp) bool {
		m := re.FindStringSubmatch(clean)
		if m == nil {
			return false
		}
		season, _ = strconv.Atoi(m[1])
		if len(m) > 2 && m[2] != "" {
			episode, _ = strconv.Atoi(m[2])
		}
		clean = re.ReplaceAllString(clean, " ")
		return true
	}
	if !apply(torrentioSeasonRE) && !apply(torrentioSeasonWordRE) {
		apply(torrentioCrossRE)
	}
	clean = strings.Join(strings.Fields(clean), " ")
	if clean == "" {
		clean = query
	}
	return clean, season, episode
}

func torrentioDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func torrentioStreams(ctx context.Context, cfg TorrentioConfig, imdb, kind, season, episode string) []torrentioReplyStream {
	id := strings.TrimPrefix(strings.TrimSpace(imdb), "tt")
	if id == "" {
		return nil
	}
	for _, r := range id {
		if r < '0' || r > '9' {
			return nil
		}
	}
	path := "/stream/movie/tt" + id + ".json"
	if kind == "series" {
		path = "/stream/series/tt" + id + ":" + season + ":" + episode + ".json"
	}
	var reply torrentioReply
	if err := torrentioGetJSON(ctx, torrentioBase(cfg)+path, &reply); err != nil {
		return nil
	}
	return reply.Streams
}

func torrentioTestItem() torrentioItem {
	return torrentioItem{
		Title:    "Torrentio Bridge Test",
		Hash:     "0000000000000000000000000000000000000000",
		Size:     1,
		Seeders:  1,
		Category: 8000,
		Magnet:   "magnet:?xt=urn:btih:0000000000000000000000000000000000000000",
	}
}

func torrentioItemXML(item torrentioItem) string {
	attrs := [][2]string{
		{"size", strconv.FormatInt(item.Size, 10)},
		{"seeders", strconv.Itoa(item.Seeders)},
		{"peers", strconv.Itoa(item.Seeders)},
		{"infohash", item.Hash},
		{"magneturl", item.Magnet},
	}
	var attrXML strings.Builder
	for _, attr := range attrs {
		attrXML.WriteString(`      <torznab:attr name="` + attr[0] + `" value="` + html.EscapeString(attr[1]) + `"/>` + "\n")
	}
	return "    <item>\n" +
		"      <title>" + html.EscapeString(item.Title) + "</title>\n" +
		`      <guid isPermaLink="false">torrentio-` + html.EscapeString(item.Hash) + "-" + strconv.Itoa(item.FileIdx) + "</guid>\n" +
		"      <link>" + html.EscapeString(item.Magnet) + "</link>\n" +
		`      <enclosure url="` + html.EscapeString(item.Magnet) + `" length="` + strconv.FormatInt(item.Size, 10) + `" type="application/x-bittorrent"/>` + "\n" +
		"      <category>" + strconv.Itoa(item.Category) + "</category>\n" +
		"      <pubDate>" + time.Now().UTC().Format(time.RFC1123) + "</pubDate>\n" +
		attrXML.String() +
		"    </item>\n"
}

func torrentioFeed(items []torrentioItem) string {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	b.WriteString("<rss version=\"2.0\" xmlns:torznab=\"http://torznab.com/schemas/2015/feed\">\n")
	b.WriteString("  <channel>\n")
	b.WriteString("    <title>Torrentio</title>\n")
	b.WriteString("    <description>Torrentio provider bridge</description>\n")
	b.WriteString("    <link>https://torrentio.strem.fun</link>\n")
	b.WriteString(`    <newznab:response xmlns:newznab="http://www.newznab.com/DTD/2010/feeds/attributes/" offset="0" total="` + strconv.Itoa(len(items)) + "\"/>\n")
	for _, item := range items {
		b.WriteString(torrentioItemXML(item))
	}
	b.WriteString("  </channel>\n</rss>\n")
	return b.String()
}

func torrentioCaps() string {
	return "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n" +
		"<caps>\n" +
		"  <server version=\"1.0\" title=\"Torrentio\"/>\n" +
		"  <limits max=\"200\" default=\"100\"/>\n" +
		"  <searching>\n" +
		"    <search available=\"yes\" supportedParams=\"q\"/>\n" +
		"    <movie-search available=\"yes\" supportedParams=\"q,imdbid,year\"/>\n" +
		"    <tv-search available=\"yes\" supportedParams=\"q,imdbid,season,ep\"/>\n" +
		"  </searching>\n" +
		"  <categories>\n" +
		"    <category id=\"2000\" name=\"Movies\"><subcat id=\"2040\" name=\"Movies/HD\"/><subcat id=\"2045\" name=\"Movies/UHD\"/></category>\n" +
		"    <category id=\"5000\" name=\"TV\"><subcat id=\"5040\" name=\"TV/HD\"/><subcat id=\"5045\" name=\"TV/UHD\"/></category>\n" +
		"    <category id=\"8000\" name=\"Other\"/>\n" +
		"  </categories>\n" +
		"</caps>\n"
}

func (s *server) findrrLocalSize(ctx context.Context, sess Session, kind string, meta torrentioMetaInfo, season, episode int) (int64, bool) {
	lib := s.localLibraryFor(ctx, sess)
	if lib == nil {
		return 0, false
	}
	providers := map[string]string{"Imdb": meta.IMDB}
	year := 0
	if len(meta.Year) >= 4 {
		year, _ = strconv.Atoi(meta.Year[:4])
	}
	if kind == "movie" {
		found, ok := lib.match("Movie", providers, meta.Name, year)
		return found.Size, ok
	}
	if season > 0 && episode > 0 {
		return lib.matchEpisode(providers, meta.Name, season, episode)
	}
	if season > 0 {
		return lib.matchSeason(providers, meta.Name, season)
	}
	found, ok := lib.match("Series", providers, meta.Name, year)
	return found.Size, ok
}

func (s *server) handleFindrr(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	sess, ok := s.currentSession(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "not signed in"})
		return
	}
	if !sess.IsAdmin {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "searching requires a Jellyfin administrator"})
		return
	}
	if !s.cfg.Torrentio.Enabled {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Torrentio is not enabled"})
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if query == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "type a title to search"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	cleanQuery, season, episode := torrentioParseQuery(query)
	if cleanQuery == "" {
		cleanQuery = query
	}
	var items []torrentioItem
	seen := map[string]bool{}
	add := func(found []torrentioItem) {
		for _, item := range found {
			key := item.Hash + ":" + strconv.Itoa(item.FileIdx)
			if seen[key] {
				continue
			}
			seen[key] = true
			items = append(items, item)
		}
	}
	applyLocal := func(found []torrentioItem, kind string, meta torrentioMetaInfo, season, episode int) {
		if len(found) == 0 {
			return
		}
		size, ok := s.findrrLocalSize(ctx, sess, kind, meta, season, episode)
		if !ok {
			return
		}
		for i := range found {
			found[i].Local = true
			found[i].LocalSize = size
		}
	}
	if season > 0 {
		if episode == 0 {
			episode = 1
		}
		if meta := torrentioResolveMeta(ctx, s.cfg.Torrentio, cleanQuery, "series", ""); meta.IMDB != "" {
			found := torrentioCollect(torrentioStreams(ctx, s.cfg.Torrentio, meta.IMDB, "series", strconv.Itoa(season), strconv.Itoa(episode)), "series")
			for i := range found {
				found[i].Poster = meta.Poster
			}
			applyLocal(found, "series", meta, season, episode)
			add(found)
		}
	} else {
		if meta := torrentioResolveMeta(ctx, s.cfg.Torrentio, cleanQuery, "movie", ""); meta.IMDB != "" {
			found := torrentioCollect(torrentioStreams(ctx, s.cfg.Torrentio, meta.IMDB, "movie", "", ""), "movie")
			for i := range found {
				found[i].Poster = meta.Poster
			}
			applyLocal(found, "movie", meta, 0, 0)
			add(found)
		}
		if meta := torrentioResolveMeta(ctx, s.cfg.Torrentio, cleanQuery, "series", ""); meta.IMDB != "" {
			found := torrentioCollect(torrentioStreams(ctx, s.cfg.Torrentio, meta.IMDB, "series", "1", "1"), "series")
			for i := range found {
				found[i].Poster = meta.Poster
			}
			applyLocal(found, "series", meta, 0, 0)
			add(found)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Seeders > items[j].Seeders })
	if len(items) > 50 {
		items = items[:50]
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func torrentioWriteXML(w http.ResponseWriter, body string) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, body)
}

func (s *server) handleTorrentio(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	params := r.URL.Query()
	key := params.Get("apikey")
	if key == "" {
		key = r.Header.Get("X-Api-Key")
	}
	if s.cfg.Torrentio.APIKey == "" || subtle.ConstantTimeCompare([]byte(key), []byte(s.cfg.Torrentio.APIKey)) != 1 {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `<error code="100" description="Invalid API key"/>`)
		return
	}

	mode := params.Get("t")
	if mode == "" {
		mode = "search"
	}
	if mode == "caps" {
		torrentioWriteXML(w, torrentioCaps())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	query := strings.TrimSpace(params.Get("q"))
	imdbID := strings.TrimSpace(params.Get("imdbid"))
	year := strings.TrimSpace(params.Get("year"))
	limit := 100
	if n, err := strconv.Atoi(params.Get("limit")); err == nil && n > 0 {
		limit = n
	}
	if limit > 200 {
		limit = 200
	}
	wantsTV := false
	wantsMovie := false
	for _, raw := range strings.Split(params.Get("cat"), ",") {
		n, _ := strconv.Atoi(strings.TrimSpace(raw))
		if n >= 5000 && n < 6000 {
			wantsTV = true
		}
		if n >= 2000 && n < 3000 {
			wantsMovie = true
		}
	}

	var items []torrentioItem
	if (mode == "search" || mode == "movie") && query == "" && imdbID == "" {
		items = append(items, torrentioTestItem())
	}
	if mode == "movie" || (mode == "search" && !wantsTV) {
		imdb := imdbID
		if imdb == "" {
			imdb = torrentioResolveImdb(ctx, s.cfg.Torrentio, query, "movie", year)
		}
		items = append(items, torrentioCollect(torrentioStreams(ctx, s.cfg.Torrentio, imdb, "movie", "", ""), "movie")...)
	}
	if mode == "tvsearch" || (mode == "search" && !wantsMovie) {
		season := params.Get("season")
		if season == "" {
			season = "1"
		} else {
			season = torrentioDigits(season)
			if season == "" {
				season = "1"
			}
		}
		episode := params.Get("ep")
		if episode == "" {
			episode = "1"
		} else {
			episode = torrentioDigits(episode)
			if episode == "" {
				episode = "1"
			}
		}
		imdb := imdbID
		if imdb == "" {
			imdb = torrentioResolveImdb(ctx, s.cfg.Torrentio, query, "series", year)
		}
		items = append(items, torrentioCollect(torrentioStreams(ctx, s.cfg.Torrentio, imdb, "series", season, episode), "series")...)
	}
	if len(items) > limit {
		items = items[:limit]
	}
	torrentioWriteXML(w, torrentioFeed(items))
}
