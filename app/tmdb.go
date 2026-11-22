package app

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// TMDBClient resolves torrent release names to poster art via TMDB. The API
// key stays server-side: the browser only ever sees poster URLs and titles.
// A v4 Read Access Token (JWT) is sent as a Bearer token; a legacy v3 key is
// sent as an api_key parameter.
type TMDBClient struct {
	apiKey string
	http   *http.Client

	mu        sync.Mutex
	cache     map[string]Artwork
	castCache map[string][]string
}

type TMDBConfig struct {
	// APIKey authenticates poster lookups. Empty means posters are off and
	// cards show title placeholders. A v4 Read Access Token (JWT) is sent
	// as a Bearer token; a legacy v3 key is sent as an api_key parameter.
	APIKey string `json:"apiKey"`
}

// defaultTMDBKey is the public fallback key Seerr/Overseerr themselves ship
// for users who never configured one. Anyone can replace it with their own
// free key from https://www.themoviedb.org/settings/api; a personal key is
// politer to TMDB's rate limits than sharing this one.
const defaultTMDBKey = "431a8708161bcd1f1fbe7536137e61ed"

// Artwork is what the card view needs. Empty Poster means no match (or no
// key configured) and the client renders a title placeholder instead.
type Artwork struct {
	ID        int64    `json:"id,omitempty"`
	Provider  string   `json:"provider,omitempty"`
	Title     string   `json:"title"`
	Year      int      `json:"year"`
	MediaType string   `json:"mediaType"` // "movie" or "tv"
	Poster    string   `json:"poster"`
	Backdrop  string   `json:"backdrop"`
	Overview  string   `json:"overview"`
	Cast      []string `json:"cast,omitempty"`
	Rating    float64  `json:"rating,omitempty"`
	Runtime   int      `json:"runtime,omitempty"`
	Genres    []string `json:"genres,omitempty"`
}

// CastNames is the top-billed cast, limited so a long ensemble does not turn
// the detail panel into a wall of text.
func (a Artwork) CastNames(limit int) []string {
	if limit <= 0 || limit > len(a.Cast) {
		limit = len(a.Cast)
	}
	if limit == 0 {
		return nil
	}
	return a.Cast[:limit]
}

func NewTMDBClient(apiKey string) *TMDBClient {
	return &TMDBClient{
		apiKey:    strings.TrimSpace(apiKey),
		http:      &http.Client{Timeout: 15 * time.Second},
		cache:     make(map[string]Artwork),
		castCache: make(map[string][]string),
	}
}

func (t *TMDBClient) Enabled() bool {
	return t.apiKey != ""
}

// PosterURL builds a full image URL from a TMDB path. w342 suits cards;
// w780 suits backdrops.
func PosterURL(path, size string) string {
	if path == "" {
		return ""
	}
	if size == "" {
		size = "w342"
	}
	return "https://image.tmdb.org/t/p/" + size + path
}

// parsedTitle is a release name reduced to a searchable query.
type parsedTitle struct {
	Title   string
	Year    int
	IsTV    bool
	Season  int
	Episode int
}

var (
	yearRe      = regexp.MustCompile(`\b(19\d{2}|20[0-2]\d)\b`)
	episodeRe   = regexp.MustCompile(`(?i)\bS(\d{1,2})E(\d{1,3})\b`)
	seasonRe    = regexp.MustCompile(`(?i)(?:\bS(\d{1,2})\b|\bSeason\s+(\d{1,2})\b)`)
	wwwPrefixRe = regexp.MustCompile(`(?i)^www\.[a-z0-9.-]+\s*-\s*`)
	extRe       = regexp.MustCompile(`(?i)\.(mkv|mp4|m4v|avi|mov|wmv|flv|webm|mpg|mpeg|m2ts|iso|srt|ts)$`)
)

// releaseStopwords are tokens that are never part of a title. Compared
// case-insensitively after stripping non-alphanumerics from the token.
var releaseStopwords = map[string]bool{
	"720p": true, "1080p": true, "1080i": true, "2160p": true, "4k": true,
	"uhd": true, "bluray": true, "bdrip": true, "brrip": true, "webrip": true,
	"webdl": true, "web": true, "dl": true, "hdtv": true, "dvdrip": true,
	"dvdscr": true, "hdcam": true, "cam": true, "ts": true, "tc": true,
	"x264": true, "x265": true, "h264": true, "h265": true, "hevc": true,
	"xvid": true, "avc": true, "aac": true, "ac3": true, "ddp": true,
	"dd": true, "atmos": true, "truehd": true, "dts": true, "flac": true,
	"extended": true, "unrated": true, "remastered": true, "proper": true,
	"repack": true, "rerip": true, "imax": true, "hdr": true, "sdr": true,
	"10bit": true, "8bit": true, "12bit": true, "hdr10": true, "dolby": true,
	"vision": true, "ddp5": true, "dts-hd": true, "ma": true, "yts": true,
	"yify": true, "rarbg": true, "eztv": true, "ettv": true, "galaxyrg": true,
	"tgx": true, "moviesfd": true, "nezu": true, "ntb": true, "turbo": true,
	"killers": true, "asap": true, "sva": true, "deflate": true, "psa": true,
	"sub": true, "subs": true, "eng": true, "hindi": true, "english": true,
	"tamil": true, "telugu": true, "dual": true, "audio": true, "org": true,
	"multi": true, "sample": true, "with": true, "hon3": true, "mkvcage": true,
	"brrrip": true, "bdmux": true,
	"hc": true, "hq": true, "line": true,
}

// cleanReleaseName reduces a torrent/release name to a TMDB query.
func cleanReleaseName(raw string) parsedTitle {
	var p parsedTitle

	s := html.UnescapeString(raw)
	s = wwwPrefixRe.ReplaceAllString(s, "")
	// The container extension has to be stripped while the dot is still a dot:
	// after the next line replaces dots with spaces there is nothing left for
	// extRe to match, and the tag rides along into the title.
	s = extRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, ".", " ")
	s = strings.ReplaceAll(s, "_", " ")
	s = strings.ReplaceAll(s, "+", " ")
	s = strings.Join(strings.Fields(s), " ")

	// Episode marker first: everything before it is the series name.
	if m := episodeRe.FindStringSubmatch(s); m != nil {
		idx := strings.Index(s, m[0])
		p.IsTV = true
		p.Season, _ = strconv.Atoi(m[1])
		p.Episode, _ = strconv.Atoi(m[2])
		p.Title = cleanWords(s[:idx])
		return p
	}
	// Season packs without an episode marker.
	if m := seasonRe.FindStringSubmatch(s); m != nil {
		idx := strings.Index(s, m[0])
		p.IsTV = true
		for _, g := range m[1:] {
			if g != "" {
				p.Season, _ = strconv.Atoi(g)
			}
		}
		p.Title = cleanWords(s[:idx])
		return p
	}

	// Year cut: titles live left of the year, tags live right of it.
	if m := yearRe.FindStringSubmatch(s); m != nil {
		p.Year, _ = strconv.Atoi(m[1])
		s = s[:strings.Index(s, m[0])]
	}
	p.Title = cleanWords(s)
	return p
}

// cleanName renders a release name as a human title for the copy actions: the
// film, or the series and episode, with the source, codec, resolution and
// group tags gone. An empty result means the name did not parse into anything
// recognisable, and callers fall back to the raw release name.
func cleanName(raw string) string {
	return cleanNameFromParsed(cleanReleaseName(raw))
}

// mediaTypeFor decides what a download is, for the card badge and the artwork
// query. A label is the arr's own verdict, so it wins whenever there is one;
// without a label the release name is all there is, and an episode or season
// marker means a series.
func mediaTypeFor(p parsedTitle, labels []string) string {
	if kind := mediaTypeFromLabels(labels); kind != "" {
		return kind
	}
	if p.IsTV {
		return "tv"
	}
	return "movie"
}

func cleanNameFromParsed(p parsedTitle) string {
	title := strings.TrimSpace(p.Title)
	if title == "" {
		return ""
	}
	if p.IsTV {
		switch {
		case p.Season > 0 && p.Episode > 0:
			return fmt.Sprintf("%s S%02dE%02d", title, p.Season, p.Episode)
		case p.Season > 0:
			return fmt.Sprintf("%s S%02d", title, p.Season)
		}
		return title
	}
	if p.Year > 0 {
		return fmt.Sprintf("%s (%d)", title, p.Year)
	}
	return title
}

// cleanWords drops tag tokens and release-group suffixes from a candidate.
func cleanWords(s string) string {
	for _, r := range []string{"[", "]", "{", "}"} {
		s = strings.ReplaceAll(s, r, " ")
	}
	s = strings.ReplaceAll(s, "(", " ")
	s = strings.ReplaceAll(s, ")", " ")

	tokens := strings.Fields(s)
	out := tokens[:0]
	for _, tok := range tokens {
		norm := normToken(tok)
		if norm == "" || releaseStopwords[norm] {
			continue
		}
		// Size tokens like 999MB / 1GB / 800MB.
		if sizeTokenRe.MatchString(norm) {
			continue
		}
		out = append(out, tok)
	}

	// Trailing "-Group" suffix, but only with codec context: the token
	// before the dash must itself be a tag, otherwise this is a title
	// hyphen like Spider-Man.
	if n := len(out); n >= 2 {
		last := out[n-1]
		if dashGroupRe.MatchString(last) {
			prev := normToken(out[n-2])
			if releaseStopwords[prev] {
				out = out[:n-1]
			}
		}
		// Merge a dangling dash: ["Spider-", "Man"] -> ["Spider-Man"].
		merged := out[:0]
		for _, tok := range out {
			if strings.HasSuffix(tok, "-") && len(merged) > 0 {
				merged[len(merged)-1] += strings.TrimSuffix(tok, "-")
			} else if tok == "-" {
				continue
			} else {
				merged = append(merged, tok)
			}
		}
		out = merged
	}

	joined := strings.Join(out, " ")
	joined = strings.ReplaceAll(joined, " - ", "-")
	joined = strings.ReplaceAll(joined, "  ", " ")
	return strings.Trim(joined, " -")
}

var (
	sizeTokenRe = regexp.MustCompile(`^\d+(\.\d+)?(mb|gb)$`)
	dashGroupRe = regexp.MustCompile(`^[A-Za-z0-9]{2,8}$`)
)

// normToken lowercases a token and strips everything but a-z0-9.
func normToken(tok string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(tok) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// mediaTypeFromLabels maps Transmission labels to movie/tv. Radarr tags
// movies, Sonarr tags shows; any other label still counts as the arr's word
// and reads as a movie. An unlabelled download returns "", which lets the
// caller fall back to the release name instead of guessing from silence.
func mediaTypeFromLabels(labels []string) string {
	labelled := false
	for _, l := range labels {
		low := strings.TrimSpace(strings.ToLower(l))
		if low == "" {
			continue
		}
		labelled = true
		if strings.Contains(low, "sonarr") || low == "tv" || strings.Contains(low, "tv-") {
			return "tv"
		}
	}
	if !labelled {
		return ""
	}
	return "movie"
}

type tmdbSearchResult struct {
	ID               int64   `json:"id"`
	MediaType        string  `json:"media_type"`
	Title            string  `json:"title"`
	Name             string  `json:"name"`
	PosterPath       string  `json:"poster_path"`
	BackdropPath     string  `json:"backdrop_path"`
	Overview         string  `json:"overview"`
	ReleaseDate      string  `json:"release_date"`
	FirstAirDate     string  `json:"first_air_date"`
	VoteCount        int     `json:"vote_count"`
	Popularity       float64 `json:"popularity"`
	Character        string  `json:"character"`
	VoteAverage      float64 `json:"vote_average"`
	GenreIDs         []int   `json:"genre_ids"`
	OriginalLanguage string  `json:"original_language"`
}

type tmdbSearchResponse struct {
	Results []tmdbSearchResult `json:"results"`
}

// search queries one TMDB search endpoint and returns raw results.
// getJSON performs an authenticated GET against the v3 API and decodes JSON
// into out. Shared by search and credits so auth and error handling live in
// one place: v4 read tokens travel as a Bearer header, legacy keys as a query
// parameter.
func (t *TMDBClient) getJSON(ctx context.Context, path string, out any) error {
	u := "https://api.themoviedb.org/3" + path
	if strings.Count(t.apiKey, ".") < 2 {
		sep := "?"
		if strings.Contains(u, "?") {
			sep = "&"
		}
		u += sep + "api_key=" + url.QueryEscape(t.apiKey)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if strings.Count(t.apiKey, ".") >= 2 {
		req.Header.Set("Authorization", "Bearer "+t.apiKey)
	}

	resp, err := t.http.Do(req)
	if err != nil {
		return fmt.Errorf("tmdb: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return fmt.Errorf("tmdb: rejected the API key (%s)", resp.Status)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tmdb: %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}

func (t *TMDBClient) search(ctx context.Context, endpoint, query string, year int) ([]tmdbSearchResult, error) {
	q := url.Values{}
	q.Set("query", query)
	q.Set("include_adult", "false")
	if year > 0 {
		if endpoint == "tv" {
			q.Set("first_air_date_year", strconv.Itoa(year))
		} else {
			q.Set("year", strconv.Itoa(year))
		}
	}
	if strings.Count(t.apiKey, ".") < 2 {
		q.Set("api_key", t.apiKey)
	}

	u := "https://api.themoviedb.org/3/search/" + endpoint + "?" + q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if strings.Count(t.apiKey, ".") >= 2 {
		req.Header.Set("Authorization", "Bearer "+t.apiKey)
	}

	resp, err := t.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tmdb: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("tmdb: rejected the API key (%s)", resp.Status)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tmdb: %s", resp.Status)
	}

	var parsed tmdbSearchResponse
	dec := json.NewDecoder(io.LimitReader(resp.Body, 1<<20))
	if err := dec.Decode(&parsed); err != nil {
		return nil, fmt.Errorf("tmdb: bad reply: %w", err)
	}
	return parsed.Results, nil
}

// TitleResult is one candidate in the Identify dialog.
type TitleResult struct {
	ID        int64   `json:"id"`
	Provider  string  `json:"provider,omitempty"`
	Title     string  `json:"title"`
	Year      int     `json:"year"`
	MediaType string  `json:"mediaType"`
	Poster    string  `json:"poster,omitempty"`
	Overview  string  `json:"overview,omitempty"`
	Rating    float64 `json:"rating,omitempty"`
}

var imdbRe = regexp.MustCompile(`(?i)^tt\d{6,}$`)

// SearchTitles looks a title up for the Identify dialog. Both endpoints are
// searched unless one is named; a pasted IMDb id goes through /find instead.
func (t *TMDBClient) SearchTitles(ctx context.Context, query, mediaType string, year int) ([]TitleResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("tmdb: empty search")
	}
	types := []string{"movie", "tv"}
	if mediaType == "movie" || mediaType == "tv" {
		types = []string{mediaType}
	}

	var out []TitleResult
	var firstErr error
	if imdbRe.MatchString(query) {
		var res struct {
			MovieResults []tmdbSearchResult `json:"movie_results"`
			TVResults    []tmdbSearchResult `json:"tv_results"`
		}
		if err := t.getJSON(ctx, "/find/"+url.PathEscape(query)+"?external_source=imdb_id", &res); err != nil {
			return nil, err
		}
		for _, mt := range types {
			list := res.MovieResults
			if mt == "tv" {
				list = res.TVResults
			}
			for _, r := range list {
				out = append(out, titleResult(r, mt))
			}
		}
	} else {
		for _, mt := range types {
			results, err := t.search(ctx, mt, query, year)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			for _, r := range results {
				out = append(out, titleResult(r, mt))
			}
		}
	}
	if len(out) == 0 && firstErr != nil {
		return nil, firstErr
	}
	want := normTitle(query)
	sort.SliceStable(out, func(i, j int) bool {
		if year > 0 && (out[i].Year == year) != (out[j].Year == year) {
			return out[i].Year == year
		}
		si := titleSimilarity(normTitle(out[i].Title), want)
		sj := titleSimilarity(normTitle(out[j].Title), want)
		if si != sj {
			return si > sj
		}
		if (out[i].Poster != "") != (out[j].Poster != "") {
			return out[i].Poster != ""
		}
		return out[i].Rating > out[j].Rating
	})
	if len(out) > 24 {
		out = out[:24]
	}
	return out, nil
}

func titleResult(r tmdbSearchResult, mediaType string) TitleResult {
	return TitleResult{
		ID:        r.ID,
		Provider:  "tmdb",
		Title:     resultTitle(r),
		Year:      resultYear(r),
		MediaType: mediaType,
		Poster:    PosterURL(r.PosterPath, "w342"),
		Overview:  r.Overview,
		Rating:    r.VoteAverage,
	}
}

// ArtworkByID fetches the full record for a title the user picked by hand.
func (t *TMDBClient) ArtworkByID(ctx context.Context, mediaType string, id int64) (Artwork, error) {
	if mediaType != "movie" && mediaType != "tv" {
		return Artwork{}, fmt.Errorf("tmdb: unknown media type %q", mediaType)
	}
	var r struct {
		ID             int64   `json:"id"`
		Title          string  `json:"title"`
		Name           string  `json:"name"`
		ReleaseDate    string  `json:"release_date"`
		FirstAirDate   string  `json:"first_air_date"`
		PosterPath     string  `json:"poster_path"`
		BackdropPath   string  `json:"backdrop_path"`
		Overview       string  `json:"overview"`
		VoteAverage    float64 `json:"vote_average"`
		Runtime        int     `json:"runtime"`
		EpisodeRuntime []int   `json:"episode_run_time"`
		Genres         []struct {
			ID int `json:"id"`
		} `json:"genres"`
	}
	if err := t.getJSON(ctx, fmt.Sprintf("/%s/%d", mediaType, id), &r); err != nil {
		return Artwork{}, err
	}
	date := r.ReleaseDate
	if date == "" {
		date = r.FirstAirDate
	}
	year := 0
	if len(date) >= 4 {
		year, _ = strconv.Atoi(date[:4])
	}
	title := r.Title
	if title == "" {
		title = r.Name
	}
	runtime := r.Runtime
	if runtime == 0 && len(r.EpisodeRuntime) > 0 {
		runtime = r.EpisodeRuntime[0]
	}
	genreIDs := make([]int, 0, len(r.Genres))
	for _, g := range r.Genres {
		genreIDs = append(genreIDs, g.ID)
	}
	art := Artwork{
		ID:        id,
		Provider:  "tmdb",
		Title:     title,
		Year:      year,
		MediaType: mediaType,
		Poster:    PosterURL(r.PosterPath, "w342"),
		Backdrop:  PosterURL(r.BackdropPath, "w780"),
		Overview:  r.Overview,
		Rating:    r.VoteAverage,
		Runtime:   runtime,
		Genres:    genreNames(genreIDs),
	}
	return t.enrichArt(ctx, art, mediaType, id), nil
}

// Artwork resolves a torrent to poster art, consulting the cache first.
// Order: hinted type first, then the other type as a fallback.
func (t *TMDBClient) Artwork(ctx context.Context, torrentName string, labels []string) (Artwork, error) {
	var empty Artwork
	if !t.Enabled() {
		return empty, fmt.Errorf("tmdb: no API key configured")
	}

	p := cleanReleaseName(torrentName)
	if p.Title == "" {
		return empty, fmt.Errorf("tmdb: unparsable name %q", torrentName)
	}

	hint := mediaTypeFor(p, labels)
	key := hint + "|" + strings.ToLower(p.Title) + "|" + strconv.Itoa(p.Year)

	t.mu.Lock()
	if art, ok := t.cache[key]; ok {
		t.mu.Unlock()
		return art, nil
	}
	t.mu.Unlock()

	order := []string{hint}
	if hint == "movie" {
		order = append(order, "tv")
	} else {
		order = append(order, "movie")
	}

	// Candidate titles, best guess first. Some releases lead with a site or
	// group joined by a hyphen -- "KatmovieHD-Pain.and.Gain.2013.720p" parses
	// to "KatmovieHD-Pain and Gain" and matches nothing. Rather than strip
	// prefixes eagerly, which would break genuinely hyphenated titles such as
	// "Spider-Man.2002", each candidate is tried in turn and the first hit
	// wins. The extra request only happens when the first lookup misses.
	candidates := []parsedTitle{p}
	if stripped, ok := stripLeadingSource(torrentName); ok {
		candidates = append(candidates, stripped)
	}
	// Sequels carry subtitle words TMDB does not have: the release says
	// "Mulan 2 The Final War" where the title is "Mulan 2". Shortening from the
	// right recovers those. Bounded to three extra lookups, and only reached
	// when the full name found nothing.
	candidates = append(candidates, shortenTail(candidates[len(candidates)-1], p)...)

	for _, cand := range candidates {
		if cand.Title == "" {
			continue
		}
		for _, mediaType := range order {
			results, err := t.search(ctx, mediaType, cand.Title, cand.Year)
			if err != nil {
				// Auth failures are final; anything else tries the next type.
				if strings.Contains(err.Error(), "API key") {
					return empty, err
				}
				continue
			}
			if art, ok := pickResult(results, mediaType, cand); ok {
				// Credits are a second call, best-effort, and only for titles
				// that already resolved: a missing cast must not cost the art.
				for _, r := range results {
					if r.ID != 0 && (r.Title == art.Title || r.Name == art.Title) {
						art = t.enrichArt(ctx, art, mediaType, r.ID)
						break
					}
				}
				t.mu.Lock()
				t.cache[key] = art
				t.mu.Unlock()
				return art, nil
			}
		}
	}
	return empty, fmt.Errorf("tmdb: no match for %q", p.Title)
}

// shortenTail yields progressively shorter versions of a parsed title by
// dropping words from the end, which is how sequel subtitles get shed. It
// never drops below two words, and never changes the year, so a shortened
// guess still has to land on something plausible.
func shortenTail(base parsedTitle, primary parsedTitle) []parsedTitle {
	words := strings.Fields(base.Title)
	if len(words) <= 2 {
		return nil
	}
	// When the prefix candidate already lost words, measure against the
	// original so we do not emit a duplicate of it.
	seen := map[string]bool{primary.Title: true, base.Title: true}
	var out []parsedTitle
	for drop := 1; drop <= 3 && len(words)-drop >= 2; drop++ {
		kept := words[:len(words)-drop]
		// Dropping onto a trailing article gives a query that can never
		// match, so skip it rather than spend a request on it.
		if isArticleToken(kept[len(kept)-1]) {
			continue
		}
		title := strings.Join(kept, " ")
		if seen[title] {
			continue
		}
		seen[title] = true
		out = append(out, parsedTitle{Title: title, Year: base.Year, IsTV: base.IsTV})
	}
	return out
}

// isArticleToken reports whether a word is a leading article.
func isArticleToken(w string) bool {
	switch strings.ToLower(strings.Trim(w, ".:")) {
	case "the", "a", "an":
		return true
	}
	return false
}

// sourcePrefixRe matches a leading site or group token joined to the rest of
// a release name by a hyphen or " - ".
var sourcePrefixRe = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]{0,28}?)\s*-\s+?(.+)$|^([A-Za-z0-9][A-Za-z0-9._]{0,24})\s*-\s*(.+)$`)

// stripLeadingSource re-parses a release name with any leading site or group
// prefix removed. It reports false when there is no prefix worth removing.
func stripLeadingSource(raw string) (parsedTitle, bool) {
	m := sourcePrefixRe.FindStringSubmatch(raw)
	if m == nil {
		return parsedTitle{}, false
	}
	prefix, rest := m[1], m[2]
	if prefix == "" {
		prefix, rest = m[3], m[4]
	}
	rest = strings.TrimSpace(rest)
	// The remainder has to look like a release name in its own right, which
	// is what keeps a real hyphenated title from being cut in half.
	if rest == "" || !yearRe.MatchString(rest) {
		return parsedTitle{}, false
	}
	// A prefix that is a single ordinary word is far more likely to be part of
	// the title than a source: "Spider-Man" must survive.
	if !strings.ContainsAny(prefix, "0123456789") && !strings.Contains(prefix, ".") &&
		!looksLikeSource(prefix) {
		return parsedTitle{}, false
	}
	out := cleanReleaseName(rest)
	if out.Title == "" {
		return parsedTitle{}, false
	}
	return out, true
}

// sourceSuffixes are the endings that mark a token as a site or group name
// rather than a word of the title.
var sourceSuffixes = []string{
	"hd", "tv", "movie", "movies", "film", "films", "zone", "org", "com",
	"net", "to", "in", "co", "ru", "cc", "ws", "me", "se", "ly", "to",
}

// looksLikeSource reports whether a token reads as a site or group name.
func looksLikeSource(tok string) bool {
	lower := strings.ToLower(tok)
	for _, suf := range sourceSuffixes {
		if strings.HasSuffix(lower, suf) && len(lower) > len(suf) {
			return true
		}
	}
	return false
}

// pickResult chooses the result that actually matches the release: the year
// has to agree when the name carried one, and the title has to resemble the
// query. TMDB returns a 1980 film for a 2025 release when both share a name,
// so taking the first poster is not good enough.
func pickResult(results []tmdbSearchResult, mediaType string, p parsedTitle) (Artwork, bool) {
	if len(results) == 0 {
		return Artwork{}, false
	}
	want := normTitle(p.Title)
	bestScore, best := -1, tmdbSearchResult{}
	for _, r := range results {
		got := normTitle(resultTitle(r))
		titleScore := titleSimilarity(got, want)
		if titleScore == 0 {
			continue
		}
		y := resultYear(r)
		yearScore := 0
		if p.Year > 0 {
			switch {
			case y == 0:
				yearScore = 0
			case y == p.Year:
				yearScore = 60
			case y == p.Year-1 || y == p.Year+1:
				yearScore = 25
			default:
				continue
			}
		}
		score := yearScore + titleScore
		if r.PosterPath != "" {
			score += 5
		}
		if score > bestScore || (score == bestScore && r.VoteCount > best.VoteCount) {
			bestScore, best = score, r
		}
	}
	if bestScore < 0 {
		return Artwork{}, false
	}
	year := resultYear(best)
	if year == 0 {
		year = p.Year
	}
	art := Artwork{
		ID:        best.ID,
		Provider:  "tmdb",
		Title:     resultTitle(best),
		Year:      year,
		MediaType: mediaType,
		Poster:    PosterURL(best.PosterPath, "w342"),
		Backdrop:  PosterURL(best.BackdropPath, "w780"),
		Overview:  best.Overview,
		Rating:    best.VoteAverage,
		Genres:    genreNames(best.GenreIDs),
	}
	return art, true
}

// resultTitle is the display title on either search endpoint.
func resultTitle(r tmdbSearchResult) string {
	if r.Title != "" {
		return r.Title
	}
	return r.Name
}

// resultYear reads the four-digit year off a TMDB release date.
func resultYear(r tmdbSearchResult) int {
	date := r.ReleaseDate
	if date == "" {
		date = r.FirstAirDate
	}
	if len(date) < 4 {
		return 0
	}
	y, _ := strconv.Atoi(date[:4])
	return y
}

// vulgarFractions keeps fraction titles searchable after ASCII folding:
// "33⅓" has to compare equal to the release name's "33 1 3".
var vulgarFractions = strings.NewReplacer(
	"½", " 1 2 ", "⅓", " 1 3 ", "⅔", " 2 3 ",
	"¼", " 1 4 ", "¾", " 3 4 ", "⅛", " 1 8 ",
	"⅜", " 3 8 ", "⅝", " 5 8 ", "⅞", " 7 8 ",
)

// normTitle folds case and punctuation so "Airplane!" and "Airplane" compare
// equal.
func normTitle(s string) string {
	s = vulgarFractions.Replace(s)
	var b strings.Builder
	space := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			space = false
		} else if !space && b.Len() > 0 {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

// titleSimilarity scores how much a TMDB title looks like the release title.
// Zero means it does not, which is the gate that keeps a sequel spin-off from
// matching just because it shares a word.
func titleSimilarity(got, want string) int {
	switch {
	case got == "" || want == "":
		return 0
	case got == want:
		return 40
	case strings.HasPrefix(got, want+" ") || strings.HasPrefix(want, got+" "):
		return 25
	case strings.Contains(got, want) || strings.Contains(want, got):
		return 15
	}
	for _, word := range strings.Fields(want) {
		if !strings.Contains(" "+got+" ", " "+word+" ") {
			return 0
		}
	}
	return 10
}

// enrichArt adds cast and other detail that needs a second call, keyed by the
// tmdb id we matched on. Best-effort throughout: missing credits must never
// cost us the artwork we already resolved.
func (t *TMDBClient) enrichArt(ctx context.Context, art Artwork, tmdbType string, id int64) Artwork {
	if id == 0 || tmdbType == "" {
		return art
	}
	key := fmt.Sprintf("%s:%d", tmdbType, id)
	t.mu.Lock()
	names, ok := t.castCache[key]
	t.mu.Unlock()
	if !ok {
		var res struct {
			Cast []struct {
				Name string `json:"name"`
			} `json:"cast"`
			Credits []struct {
				Name string `json:"name"`
			} `json:"credits"`
		}
		if err := t.getJSON(ctx, fmt.Sprintf("/%s/%d/credits", tmdbType, id), &res); err != nil {
			log.Printf("tmdb credits %s: %v", key, err)
			names = nil
		} else {
			src := res.Cast
			if len(src) == 0 {
				src = res.Credits
			}
			names = make([]string, 0, 12)
			for _, c := range src {
				if c.Name == "" {
					continue
				}
				names = append(names, c.Name)
				if len(names) == 12 {
					break
				}
			}
		}
		t.mu.Lock()
		if t.castCache == nil {
			t.castCache = map[string][]string{}
		}
		t.castCache[key] = names
		t.mu.Unlock()
	}
	art.Cast = names
	return art
}

// genreNames maps TMDB genre ids to labels for the common set, so the detail
// panel does not need a second lookup round trip.
func genreNames(ids []int) []string {
	labels := map[int]string{
		28: "Action", 12: "Adventure", 16: "Animation", 35: "Comedy",
		80: "Crime", 99: "Documentary", 18: "Drama", 10751: "Family",
		14: "Fantasy", 36: "History", 27: "Horror", 10402: "Music",
		9648: "Mystery", 10749: "Romance", 878: "Science Fiction", 53: "Thriller",
		10752: "War", 37: "Western", 10759: "Action & Adventure", 10765: "Sci-Fi & Fantasy",
	}
	out := make([]string, 0, 4)
	for _, id := range ids {
		if l, ok := labels[id]; ok {
			out = append(out, l)
		}
		if len(out) == 4 {
			break
		}
	}
	return out
}
