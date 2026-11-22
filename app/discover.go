package app

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"time"
)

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
