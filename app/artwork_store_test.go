package app

import (
	"path/filepath"
	"testing"
)

func TestArtworkStorePersistsByHash(t *testing.T) {
	file := filepath.Join(t.TempDir(), "artwork.json")
	s := NewArtworkStore(file)
	want := Artwork{ID: 1498014, Title: "Airplane 2025", Year: 2025, Poster: "poster.jpg"}

	if err := s.Set("ABC123", "old name", want); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, ok := s.Get("abc123", "a completely different name")
	if !ok || got.Title != want.Title || got.ID != want.ID {
		t.Fatalf("hash lookup = %+v, %v; want the saved identification", got, ok)
	}

	loaded := NewArtworkStore(file)
	loaded.Load()
	got, ok = loaded.Get("ABC123", "")
	if !ok || got.Poster != want.Poster {
		t.Fatalf("reloaded lookup = %+v, %v", got, ok)
	}

	if err := loaded.Delete("ABC123", ""); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, ok := loaded.Get("ABC123", ""); ok {
		t.Fatal("the identification should be gone")
	}
}

func TestArtworkStoreFallsBackToName(t *testing.T) {
	s := NewArtworkStore(filepath.Join(t.TempDir(), "artwork.json"))
	if err := s.Set("", "Airplane 2025", Artwork{Title: "Airplane 2025"}); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if _, ok := s.Get("", "airplane 2025"); !ok {
		t.Fatal("a hashless torrent should match on its name")
	}
}
