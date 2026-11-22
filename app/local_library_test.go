package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalLibraryMatchesProviderAndSeason(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != `MediaBrowser Token="token"` {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"Items": []any{
				map[string]any{
					"Id": "movie1", "Name": "The Shawshank Redemption", "Type": "Movie",
					"ProductionYear": 1994, "ProviderIds": map[string]string{"Tmdb": "278"},
					"MediaSources": []any{map[string]any{"Size": 1234}},
				},
				map[string]any{
					"Id": "series1", "Name": "The Bear", "Type": "Series",
					"ProductionYear": 2022, "ProviderIds": map[string]string{"Tvdb": "136315"},
				},
				map[string]any{
					"Id": "ep1", "Name": "System", "Type": "Episode", "SeriesId": "series1",
					"ParentIndexNumber": 1, "IndexNumber": 1,
					"MediaSources": []any{map[string]any{"Size": 4321}},
				},
			},
		})
	}))
	defer ts.Close()

	srv := &server{cfg: Config{Jellyfin: JellyfinConfig{URL: ts.URL, APIKey: "token"}}}
	sess := Session{JellyfinUserID: "local-test-user"}
	lib := srv.localLibraryFor(context.Background(), sess)
	if lib == nil {
		t.Fatal("expected a local library")
	}
	movie, ok := lib.match("Movie", map[string]string{"Tmdb": "278"}, "The Shawshank Redemption", 1994)
	if !ok || movie.Size != 1234 {
		t.Fatalf("movie match = %+v, %v", movie, ok)
	}
	series, ok := lib.match("Series", map[string]string{"Tvdb": "136315"}, "The Bear", 2022)
	if !ok || series.Size != 4321 {
		t.Fatalf("series match = %+v, %v", series, ok)
	}
	if size, ok := lib.matchSeason(map[string]string{"Tvdb": "136315"}, "The Bear", 1); !ok || size != 4321 {
		t.Fatalf("season size = %d, %v", size, ok)
	}
	if size, ok := lib.matchEpisode(map[string]string{"Tvdb": "136315"}, "The Bear", 1, 1); !ok || size != 4321 {
		t.Fatalf("episode size = %d, %v", size, ok)
	}
	if size, ok := srv.findrrLocalSize(context.Background(), sess, "movie", torrentioMetaInfo{IMDB: "tt0111161", Name: "The Shawshank Redemption", Year: "1994"}, 0, 0); !ok || size != 1234 {
		t.Fatalf("findrr movie local size = %d, %v", size, ok)
	}
	if size, ok := srv.findrrLocalSize(context.Background(), sess, "series", torrentioMetaInfo{IMDB: "tt14452776", Name: "The Bear", Year: "2022"}, 1, 1); !ok || size != 4321 {
		t.Fatalf("findrr episode local size = %d, %v", size, ok)
	}
}
