package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSteamSearchAndDetails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/storesearch/":
			_, _ = w.Write([]byte(`{"items":[{"id":620,"name":"Portal 2","tiny_image":"https://x/tiny.jpg","metascore":"95"}]}`))
		case "/api/appdetails":
			_, _ = w.Write([]byte(`{"620":{"success":true,"data":{"type":"game","name":"Portal 2","short_description":"A puzzle game.","header_image":"https://x/header.jpg","background":"https://x/bg.jpg","release_date":{"date":"18 Apr, 2011"},"genres":[{"description":"Action"},{"description":"Adventure"}],"metacritic":{"score":95}}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := &steamClient{http: srv.Client(), base: srv.URL}
	results, err := c.Search(context.Background(), "Portal 2", "game")
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) != 1 || results[0].ID != 620 || results[0].Provider != "steam" {
		t.Fatalf("results = %+v", results)
	}
	if results[0].Poster != "https://x/tiny.jpg" {
		t.Errorf("search poster = %q, want the store thumbnail", results[0].Poster)
	}

	art, err := c.ArtworkByID(context.Background(), 620)
	if err != nil {
		t.Fatalf("ArtworkByID: %v", err)
	}
	if art.Title != "Portal 2" || art.Year != 2011 || art.MediaType != "game" || art.Provider != "steam" {
		t.Fatalf("art = %+v", art)
	}
	if art.Poster == "" || art.Backdrop == "" || art.Rating != 9.5 {
		t.Fatalf("art missing art or rating: %+v", art)
	}
	if len(art.Genres) != 2 {
		t.Fatalf("genres = %v", art.Genres)
	}
}

func TestSteamHelpers(t *testing.T) {
	if got := steamYear("18 Apr, 2011"); got != 2011 {
		t.Errorf("steamYear = %d", got)
	}
	if got := steamMetacritic("95"); got != 9.5 {
		t.Errorf("steamMetacritic = %v", got)
	}
	if got := steamLibraryPoster(620); got == "" {
		t.Error("steamLibraryPoster returned empty")
	}
}
