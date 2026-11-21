package app

import (
	"encoding/json"
	"os"
	"strings"
	"sync"
)

// ArtworkStore keeps the titles a user identified by hand. It lives next to
// config.json, keyed by info hash so a rename or a new display name cannot lose
// the choice.
type ArtworkStore struct {
	mu   sync.Mutex
	file string
	m    map[string]Artwork
}

func NewArtworkStore(file string) *ArtworkStore {
	return &ArtworkStore{file: file, m: map[string]Artwork{}}
}

// Load reads saved identifications. A missing file is normal; a corrupt one is
// ignored rather than allowed to stop the dashboard from starting.
func (s *ArtworkStore) Load() {
	if s == nil || s.file == "" {
		return
	}
	data, err := os.ReadFile(s.file)
	if err != nil {
		return
	}
	var stored map[string]Artwork
	if err := json.Unmarshal(data, &stored); err != nil {
		return
	}
	s.mu.Lock()
	s.m = stored
	s.mu.Unlock()
}

func (s *ArtworkStore) Get(hash, name string) (Artwork, bool) {
	if s == nil {
		return Artwork{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	art, ok := s.m[artworkKey(hash, name)]
	return art, ok
}

func (s *ArtworkStore) Set(hash, name string, art Artwork) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]Artwork{}
	}
	s.m[artworkKey(hash, name)] = art
	return s.save()
}

func (s *ArtworkStore) Delete(hash, name string) error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, artworkKey(hash, name))
	return s.save()
}

// save writes a temp file then renames it, so a crash mid-write cannot leave a
// half-written identification file behind.
func (s *ArtworkStore) save() error {
	if s.file == "" {
		return nil
	}
	data, err := json.MarshalIndent(s.m, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.file + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, s.file)
}

func artworkKey(hash, name string) string {
	if h := strings.ToLower(strings.TrimSpace(hash)); h != "" {
		return "hash:" + h
	}
	return "name:" + strings.ToLower(strings.TrimSpace(name))
}
