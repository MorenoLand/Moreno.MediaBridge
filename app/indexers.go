package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// Indexer is one search source. Torrentio needs no configuration; torznab
// entries point at any Prowlarr/Jackett/newznab compatible endpoint.
type Indexer struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	URL        string `json:"url,omitempty"`
	APIPath    string `json:"apiPath,omitempty"`
	APIKey     string `json:"apiKey,omitempty"`
	Categories []int  `json:"categories,omitempty"`
	Priority   int    `json:"priority"`
	Enabled    bool   `json:"enabled"`
}

// IndexerStore keeps indexers in indexers.json beside the config.
type IndexerStore struct {
	mu    sync.Mutex
	path  string
	items []Indexer
}

func defaultIndexers() []Indexer {
	return []Indexer{
		{ID: "torrentio", Name: "Torrentio", Kind: "torrentio", Priority: 1, Enabled: true, Categories: []int{2000, 5000}},
		{ID: "yts", Name: "YTS", Kind: "yts", URL: "https://yts.lt", Priority: 2, Enabled: true, Categories: []int{2000}},
		{ID: "apibay", Name: "The Pirate Bay", Kind: "apibay", URL: "https://apibay.org", Priority: 3, Enabled: true, Categories: []int{2000, 5000}},
		{ID: "nyaa", Name: "Nyaa", Kind: "nyaa", URL: "https://nyaa.si", Priority: 4, Enabled: true, Categories: []int{5000}},
	}
}

func loadIndexerStore(path string) (*IndexerStore, error) {
	st := &IndexerStore{path: path}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		st.items = defaultIndexers()
		return st, st.saveLocked()
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &st.items); err != nil {
		return nil, fmt.Errorf("indexers.json: %w", err)
	}
	if len(st.items) == 0 {
		st.items = defaultIndexers()
	}
	return st, nil
}

func (st *IndexerStore) saveLocked() error {
	return saveJSON(st.path, st.items)
}

// List returns a copy so callers can render without holding the lock.
func (st *IndexerStore) List() []Indexer {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make([]Indexer, len(st.items))
	copy(out, st.items)
	return out
}

func (st *IndexerStore) Enabled() []Indexer {
	var out []Indexer
	for _, ix := range st.List() {
		if ix.Enabled {
			out = append(out, ix)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Priority < out[j].Priority })
	return out
}

// Upsert adds or replaces an indexer by ID and persists the store.
func (st *IndexerStore) Upsert(ix Indexer) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	for i := range st.items {
		if st.items[i].ID == ix.ID {
			st.items[i] = ix
			return st.saveLocked()
		}
	}
	st.items = append(st.items, ix)
	return st.saveLocked()
}

func (st *IndexerStore) Remove(id string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	for i := range st.items {
		if st.items[i].ID == id {
			st.items = append(st.items[:i], st.items[i+1:]...)
			return st.saveLocked()
		}
	}
	return nil
}

// SearchQuery is everything an indexer may need to build its request.
type SearchQuery struct {
	Title     string `json:"title"`
	MediaType string `json:"mediaType"`
	Year      int    `json:"year"`
	IMDB      string `json:"imdbId"`
	TMDB      int64  `json:"tmdbId"`
	TVDB      int64  `json:"tvdbId"`
	Season    int    `json:"season"`
	Episode   int    `json:"episode"`
	Query     string `json:"query"`
}

func (q SearchQuery) text() string {
	if strings.TrimSpace(q.Query) != "" {
		return strings.TrimSpace(q.Query)
	}
	return strings.TrimSpace(q.Title)
}

func (q SearchQuery) episodeText() string {
	text := q.text()
	if q.MediaType == "tv" && q.Season > 0 {
		if q.Episode > 0 {
			return fmt.Sprintf("%s S%02dE%02d", text, q.Season, q.Episode)
		}
		return fmt.Sprintf("%s S%02d", text, q.Season)
	}
	return text
}

func (s *server) searchReleases(ctx context.Context, q SearchQuery, limit int) ([]Release, []string) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	type result struct {
		releases []Release
		err      error
		name     string
	}
	clients := s.indexerClients()
	results := make(chan result, len(clients))
	for _, ix := range clients {
		go func(ix Indexer) {
			timeout := 20 * time.Second
			if activeSolver != nil {
				timeout = 90 * time.Second
			}
			cctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			releases, err := s.searchIndexer(cctx, ix, q, limit)
			results <- result{releases: releases, err: err, name: ix.Name}
		}(ix)
	}
	var all []Release
	var errs []string
	for range clients {
		res := <-results
		if res.err != nil {
			errs = append(errs, res.name+": "+res.err.Error())
			continue
		}
		all = append(all, res.releases...)
	}
	seen := map[string]int{}
	var out []Release
	for _, rel := range all {
		rel.Hash = strings.ToLower(strings.TrimSpace(rel.Hash))
		if rel.Hash == "" {
			continue
		}
		if i, ok := seen[rel.Hash]; ok {
			if rel.Seeders > out[i].Seeders {
				out[i] = rel
			}
			continue
		}
		seen[rel.Hash] = len(out)
		out = append(out, rel)
	}
	sortReleases(out)
	if len(out) > limit {
		out = out[:limit]
	}
	return out, errs
}

func (s *server) searchIndexer(ctx context.Context, ix Indexer, q SearchQuery, limit int) ([]Release, error) {
	switch ix.Kind {
	case "torrentio":
		return s.searchTorrentio(ctx, ix, q)
	case "torznab", "newznab":
		return searchTorznab(ctx, ix, q, limit)
	case "yts":
		return searchYTS(ctx, ix, q, limit)
	case "apibay":
		return searchAPIBay(ctx, ix, q, limit)
	case "nyaa":
		return searchNyaa(ctx, ix, q, limit)
	}
	return nil, fmt.Errorf("unknown indexer kind %q", ix.Kind)
}

func (s *server) indexerClients() []Indexer {
	if s.indexers == nil {
		return nil
	}
	return s.indexers.Enabled()
}
