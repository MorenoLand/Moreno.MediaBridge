package app

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// CastMember is one billed actor in the detail panel.
type CastMember struct {
	Name      string `json:"name"`
	Character string `json:"character,omitempty"`
	Photo     string `json:"photo,omitempty"`
}

// SeasonInfo is one season row in the detail panel.
type SeasonInfo struct {
	Number    int    `json:"seasonNumber"`
	Episodes  int    `json:"episodeCount"`
	AirDate   string `json:"airDate,omitempty"`
	Monitored bool   `json:"monitored"`
}

// TitleDetail is the Seerr-style metadata panel for one TMDB title.
type TitleDetail struct {
	MediaType       string        `json:"mediaType"`
	TMDBID          int64         `json:"tmdbId"`
	IMDBID          string        `json:"imdbId,omitempty"`
	Title           string        `json:"title"`
	Year            int           `json:"year"`
	Overview        string        `json:"overview,omitempty"`
	Tagline         string        `json:"tagline,omitempty"`
	Status          string        `json:"status,omitempty"`
	Poster          string        `json:"poster,omitempty"`
	Backdrop        string        `json:"backdrop,omitempty"`
	Rating          float64       `json:"rating,omitempty"`
	Votes           int           `json:"votes,omitempty"`
	Runtime         int           `json:"runtime,omitempty"`
	Genres          []string      `json:"genres,omitempty"`
	Language        string        `json:"language,omitempty"`
	Networks        []string      `json:"networks,omitempty"`
	Studios         []string      `json:"studios,omitempty"`
	SeasonCount     int           `json:"seasonCount,omitempty"`
	EpisodeCount    int           `json:"episodeCount,omitempty"`
	Cast            []CastMember  `json:"cast,omitempty"`
	Seasons         []SeasonInfo  `json:"seasons,omitempty"`
	Recommendations []TitleResult `json:"recommendations,omitempty"`
}

func (t *TMDBClient) TitleDetail(ctx context.Context, mediaType string, id int64) (TitleDetail, error) {
	var doc tmdbDetails
	if err := t.getJSON(ctx, fmt.Sprintf("/%s/%d?append_to_response=external_ids,credits,recommendations", mediaType, id), &doc); err != nil {
		return TitleDetail{}, err
	}
	title, date := doc.Title, doc.ReleaseDate
	if mediaType == "tv" {
		title, date = doc.Name, doc.FirstAirDate
	}
	runtime := doc.Runtime
	if runtime == 0 && len(doc.EpisodeRuntime) > 0 {
		runtime = doc.EpisodeRuntime[0]
	}
	detail := TitleDetail{
		MediaType: mediaType, TMDBID: id, IMDBID: doc.ExternalIDs.IMDB,
		Title: title, Year: tmdbYear(date), Overview: doc.Overview, Tagline: doc.Tagline,
		Status: doc.Status, Poster: PosterURL(doc.PosterPath, "w342"), Backdrop: PosterURL(doc.BackdropPath, "w1280"),
		Rating: doc.VoteAverage, Votes: doc.VoteCount, Runtime: runtime,
		Language: doc.OriginalLanguage, SeasonCount: doc.NumberOfSeasons, EpisodeCount: doc.NumberOfEpisodes,
	}
	for _, genre := range doc.Genres {
		detail.Genres = append(detail.Genres, genre.Name)
	}
	for _, network := range doc.Networks {
		detail.Networks = append(detail.Networks, network.Name)
	}
	for _, studio := range doc.ProductionCompanies {
		detail.Studios = append(detail.Studios, studio.Name)
	}
	for _, member := range doc.Credits.Cast {
		if len(detail.Cast) >= 18 {
			break
		}
		detail.Cast = append(detail.Cast, CastMember{
			Name: member.Name, Character: member.Character,
			Photo: PosterURL(member.ProfilePath, "w185"),
		})
	}
	for _, season := range doc.Seasons {
		if season.SeasonNumber == 0 {
			continue
		}
		detail.Seasons = append(detail.Seasons, SeasonInfo{
			Number: season.SeasonNumber, Episodes: season.EpisodeCount, AirDate: season.AirDate,
		})
	}
	for _, rec := range doc.Recommendations.Results {
		kind := rec.MediaType
		if kind == "" {
			kind = mediaType
		}
		if kind != "movie" && kind != "tv" {
			continue
		}
		detail.Recommendations = append(detail.Recommendations, titleResult(rec, kind))
		if len(detail.Recommendations) >= 12 {
			break
		}
	}
	return detail, nil
}

func (s *server) handleRRTitle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	sess, ok := s.requireSession(w, r)
	if !ok {
		return
	}
	mediaType := r.URL.Query().Get("type")
	if mediaType != "movie" && mediaType != "tv" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "type must be movie or tv"})
		return
	}
	id, _ := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
	if id <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	detail, err := s.tmdb.TitleDetail(ctx, mediaType, id)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	item, inCatalog := s.catalog.Get(mediaType + ":" + strconv.FormatInt(id, 10))
	lib, _ := s.jellyfinLibrary(ctx)
	available := false
	if inCatalog {
		available = s.catalogView(ctx, item, lib).Available
	} else if lib != nil {
		if mediaType == "movie" {
			available = lib.movies[id]
		} else {
			available = len(lib.seasons(CatalogItem{TMDBID: id})) > 0
		}
	}
	var request *MediaRequest
	for _, req := range s.requests.List() {
		if req.MediaType != mediaType || req.TMDBID != id {
			continue
		}
		if req.Status == "declined" {
			continue
		}
		if !sess.IsAdmin && req.UserID != sess.JellyfinUserID {
			continue
		}
		copy := req
		request = &copy
	}
	payload := map[string]any{"detail": detail, "available": available, "request": request}
	if inCatalog {
		payload["catalog"] = item
	}
	writeJSON(w, http.StatusOK, payload)
}

// discoverItem is a TMDB result plus what MediaBridge and Jellyfin know about it.
type discoverItem struct {
	TitleResult
	CatalogID string `json:"catalogId,omitempty"`
	Available bool   `json:"available"`
}

// Discover fetches one TMDB list. The path is a v3 endpoint such as
// /trending/all/week or /movie/popular; the media type fills in for endpoints
// that do not return media_type.
func (t *TMDBClient) Discover(ctx context.Context, path, mediaType string) ([]TitleResult, error) {
	var reply tmdbSearchResponse
	if err := t.getJSON(ctx, path, &reply); err != nil {
		return nil, err
	}
	out := make([]TitleResult, 0, len(reply.Results))
	for _, result := range reply.Results {
		kind := result.MediaType
		if kind == "" {
			kind = mediaType
		}
		if kind != "movie" && kind != "tv" {
			continue
		}
		out = append(out, titleResult(result, kind))
	}
	return out, nil
}

func (s *server) handleRRDiscover(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if _, ok := s.requireSession(w, r); !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	lists := []struct {
		id    string
		title string
		path  string
		kind  string
	}{
		{"trending", "Trending this week", "/trending/all/week", ""},
		{"movies", "Popular movies", "/movie/popular", "movie"},
		{"tv", "Popular TV", "/tv/popular", "tv"},
	}
	results := make([][]TitleResult, len(lists))
	var wg sync.WaitGroup
	for i := range lists {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], _ = s.tmdb.Discover(ctx, lists[i].path, lists[i].kind)
		}(i)
	}
	wg.Wait()

	lib, _ := s.jellyfinLibrary(ctx)
	catalog := map[string]CatalogItem{}
	for _, item := range s.catalog.List() {
		catalog[item.ID] = item
	}
	sections := make([]map[string]any, 0, len(lists))
	for i, list := range lists {
		items := make([]discoverItem, 0, len(results[i]))
		for _, result := range results[i] {
			id := result.MediaType + ":" + strconv.FormatInt(result.ID, 10)
			entry := discoverItem{TitleResult: result}
			if item, found := catalog[id]; found {
				entry.CatalogID = item.ID
				entry.Available = s.catalogView(ctx, item, lib).Available
			}
			if !entry.Available && lib != nil {
				if result.MediaType == "movie" {
					entry.Available = lib.movies[result.ID]
				} else if seasons := lib.seasons(CatalogItem{TMDBID: result.ID}); len(seasons) > 0 {
					entry.Available = true
				}
			}
			items = append(items, entry)
		}
		sections = append(sections, map[string]any{"id": list.id, "title": list.title, "items": items})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sections": sections})
}
