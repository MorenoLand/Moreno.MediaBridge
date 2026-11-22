package app

import (
	"context"
	"os"
	"testing"
	"time"
)

// TestLiveIndexers talks to the public indexers on purpose. It only runs when
// MEDIABRIDGE_LIVE=1 so ordinary test runs stay offline.
func TestLiveIndexers(t *testing.T) {
	if os.Getenv("MEDIABRIDGE_LIVE") != "1" {
		t.Skip("set MEDIABRIDGE_LIVE=1 to query public indexers")
	}
	s := &server{cfg: defaultConfig()}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cases := []struct {
		name  string
		query SearchQuery
		min   int
	}{
		{"torrentio", SearchQuery{Title: "The Matrix", MediaType: "movie", Year: 1999}, 1},
		{"yts", SearchQuery{Title: "The Matrix", MediaType: "movie", Year: 1999}, 1},
		{"apibay", SearchQuery{Title: "The Matrix", MediaType: "movie", Year: 1999}, 1},
		{"nyaa", SearchQuery{Title: "Frieren", MediaType: "tv", Season: 1, Episode: 1}, 1},
	}
	for _, tc := range cases {
		ix := Indexer{ID: tc.name, Name: tc.name, Kind: tc.name, Enabled: true}
		if tc.name == "yts" {
			ix.URL = "https://yts.lt"
		}
		if tc.name == "apibay" {
			ix.URL = "https://apibay.org"
		}
		if tc.name == "nyaa" {
			ix.URL = "https://nyaa.si"
		}
		rels, err := s.searchIndexer(ctx, ix, tc.query, 50)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if len(rels) < tc.min {
			t.Errorf("%s returned %d releases", tc.name, len(rels))
			continue
		}
		t.Logf("%s: %d releases, first=%q seeders=%d quality=%s", tc.name, len(rels), rels[0].Title, rels[0].Seeders, rels[0].Quality.Name)
	}
}

// TestLiveArrImport exercises the one-time Radarr/Sonarr migration against a
// throwaway catalog file, so it never touches the live catalog.json.
func TestLiveArrImport(t *testing.T) {
	if os.Getenv("MEDIABRIDGE_LIVE") != "1" {
		t.Skip("set MEDIABRIDGE_LIVE=1 to query Radarr and Sonarr")
	}
	path := os.Getenv("MEDIABRIDGE_CONFIG")
	if path == "" {
		t.Skip("set MEDIABRIDGE_CONFIG to config.json")
	}
	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	store, err := loadCatalogStore(t.TempDir() + "/catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	s := &server{cfg: cfg, arrs: newArrTracker(cfg), catalog: store}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	movies, series, err := s.importFromArrs(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("imported %d movies and %d series", movies, series)
	if movies == 0 || series == 0 {
		t.Fatal("arr import returned nothing")
	}
	first := store.List()[0]
	if first.Title == "" || first.ProfileID == "" {
		t.Fatalf("bad catalog entry %+v", first)
	}
}

// TestLiveJellyfinLibrary checks the server-level library scan used for
// availability. Needs the real config for the API key.
func TestLiveJellyfinLibrary(t *testing.T) {
	if os.Getenv("MEDIABRIDGE_LIVE") != "1" {
		t.Skip("set MEDIABRIDGE_LIVE=1 to query Jellyfin")
	}
	path := os.Getenv("MEDIABRIDGE_CONFIG")
	if path == "" {
		t.Skip("set MEDIABRIDGE_CONFIG to config.json")
	}
	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	s := &server{cfg: cfg, jellyfin: NewJellyfinClient(cfg.Jellyfin)}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	snap, err := s.jellyfinLibrary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("jellyfin: %d movies, %d series", len(snap.movies), len(snap.series))
	if len(snap.movies) == 0 && len(snap.series) == 0 {
		t.Fatal("empty Jellyfin library")
	}
}
