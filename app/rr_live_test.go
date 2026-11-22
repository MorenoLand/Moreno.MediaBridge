package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestLiveDiscover checks the TMDB lists behind the Discover tab.
func TestLiveDiscover(t *testing.T) {
	if os.Getenv("MEDIABRIDGE_LIVE") != "1" {
		t.Skip("set MEDIABRIDGE_LIVE=1 to query TMDB")
	}
	path := os.Getenv("MEDIABRIDGE_CONFIG")
	if path == "" {
		t.Skip("set MEDIABRIDGE_CONFIG to config.json")
	}
	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	client := NewTMDBClient(cfg.TMDB.APIKey)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	for _, list := range []struct{ path, kind string }{
		{"/trending/all/week", ""},
		{"/movie/popular", "movie"},
		{"/tv/popular", "tv"},
	} {
		items, err := client.Discover(ctx, list.path, list.kind)
		if err != nil {
			t.Fatalf("%s: %v", list.path, err)
		}
		if len(items) == 0 {
			t.Fatalf("%s returned nothing", list.path)
		}
		t.Logf("%s: %d items, first=%q (%s)", list.path, len(items), items[0].Title, items[0].MediaType)
	}
	detail, err := client.TitleDetail(ctx, "movie", 603)
	if err != nil {
		t.Fatalf("title detail: %v", err)
	}
	if detail.Title == "" || detail.Overview == "" || detail.Poster == "" {
		t.Fatalf("thin detail %+v", detail)
	}
	t.Logf("detail: %s (%d) %.1f/10 %d genres", detail.Title, detail.Year, detail.Rating, len(detail.Genres))
	tv, err := client.TitleDetail(ctx, "tv", 1399)
	if err != nil {
		t.Fatalf("tv detail: %v", err)
	}
	if len(tv.Seasons) == 0 || len(tv.Cast) == 0 || len(tv.Recommendations) == 0 {
		t.Fatalf("thin tv detail: seasons=%d cast=%d recs=%d", len(tv.Seasons), len(tv.Cast), len(tv.Recommendations))
	}
	t.Logf("tv detail: %s seasons=%d cast=%d recs=%d networks=%v", tv.Title, len(tv.Seasons), len(tv.Cast), len(tv.Recommendations), tv.Networks)
	person, err := client.Person(ctx, 287)
	if err != nil {
		t.Fatalf("person: %v", err)
	}
	if len(person.Credits) == 0 {
		t.Fatal("person has no credits")
	}
	t.Logf("person: %s credits=%d", person.Name, len(person.Credits))
}

// TestLiveCatalogSummary checks the imported catalog against Jellyfin without
// changing either. Needs a file named catalog.json beside the config.
func TestLiveCatalogSummary(t *testing.T) {
	if os.Getenv("MEDIABRIDGE_LIVE") != "1" {
		t.Skip("set MEDIABRIDGE_LIVE=1 to read the live catalog")
	}
	path := os.Getenv("MEDIABRIDGE_CONFIG")
	if path == "" {
		t.Skip("set MEDIABRIDGE_CONFIG to config.json")
	}
	cfg, err := loadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	store, err := loadCatalogStore(filepath.Join(filepath.Dir(path), "catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := &server{cfg: cfg, jellyfin: NewJellyfinClient(cfg.Jellyfin)}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	lib, err := s.jellyfinLibrary(ctx)
	if err != nil {
		t.Fatal(err)
	}
	available, missing := 0, 0
	var sample []string
	for _, item := range store.List() {
		view := s.catalogView(ctx, item, lib)
		if view.Available {
			available++
			continue
		}
		missing++
		if len(sample) < 5 {
			sample = append(sample, item.Title)
		}
	}
	t.Logf("catalog: %d available, %d wanted: %v", available, missing, sample)
	if store.Count() == 0 {
		t.Fatal("catalog is empty")
	}
}
