package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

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
