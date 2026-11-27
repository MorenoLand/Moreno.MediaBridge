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

func TestLocalLibrarySizesFetchedForMatches(t *testing.T) {
	const user = "local-lazy-user"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != `MediaBrowser Token="token"` {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/Shows/series1/Episodes" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Items": []any{
					map[string]any{"Id": "ep1", "IndexNumber": 1, "ParentIndexNumber": 1, "MediaSources": []any{map[string]any{"Size": 100}}},
					map[string]any{"Id": "ep2", "IndexNumber": 2, "ParentIndexNumber": 1, "MediaSources": []any{map[string]any{"Size": 200}}},
				},
			})
			return
		}
		if r.URL.Path == "/Users/"+user+"/Items" && r.URL.Query().Get("Ids") == "movie1" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Items": []any{map[string]any{"Id": "movie1", "MediaSources": []any{map[string]any{"Size": 500}}}},
			})
			return
		}
		if r.URL.Path == "/Users/"+user+"/Items" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"Items": []any{
					map[string]any{"Id": "series1", "Name": "Lazy Show", "Type": "Series", "ProductionYear": 2020, "ProviderIds": map[string]string{"Tvdb": "99"}},
					map[string]any{"Id": "ep1", "Name": "One", "Type": "Episode", "SeriesId": "series1", "ParentIndexNumber": 1, "IndexNumber": 1},
					map[string]any{"Id": "ep2", "Name": "Two", "Type": "Episode", "SeriesId": "series1", "ParentIndexNumber": 1, "IndexNumber": 2},
					map[string]any{"Id": "movie1", "Name": "Lazy Movie", "Type": "Movie", "ProductionYear": 2021, "ProviderIds": map[string]string{"Tmdb": "7"}},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer ts.Close()

	srv := &server{cfg: Config{Jellyfin: JellyfinConfig{URL: ts.URL, APIKey: "token"}}}
	sess := Session{JellyfinUserID: user}
	lib := srv.localLibraryFor(context.Background(), sess)
	if lib == nil {
		t.Fatal("expected a local library")
	}
	found, ok := lib.match("Series", map[string]string{"Tvdb": "99"}, "Lazy Show", 2020)
	if !ok {
		t.Fatal("expected the series to match")
	}
	items := []RemoteItemView{{ID: "rs1", Type: "Series", Name: "Lazy Show", ProductionYear: 2020, ProviderIds: map[string]string{"Tvdb": "99"}}}
	srv.annotateLocalItems(context.Background(), sess, items)
	if !items[0].Local {
		t.Fatal("expected the series to be marked local")
	}
	totals := srv.localSeriesTotals(context.Background(), sess, []string{found.ID})
	if totals[found.ID] != 300 {
		t.Fatalf("series total = %d, want 300", totals[found.ID])
	}
	if sizes := srv.localItemSizes(context.Background(), sess, []string{"movie1"}); sizes["movie1"] != 500 {
		t.Fatalf("movie size = %d, want 500", sizes["movie1"])
	}
	seasons := []RemoteItemView{{IndexNumber: 1}}
	srv.annotateLocalSeasons(context.Background(), sess, remoteItem{Name: "Lazy Show", ProductionYear: 2020, ProviderIds: map[string]string{"Tvdb": "99"}}, seasons)
	if !seasons[0].Local || seasons[0].LocalSize != 300 {
		t.Fatalf("season = %+v, want local 300", seasons[0])
	}
	episodes := []RemoteItemView{{ParentIndexNumber: 1, IndexNumber: 1}, {ParentIndexNumber: 1, IndexNumber: 2}}
	srv.annotateLocalEpisodes(context.Background(), sess, remoteItem{Name: "Lazy Show", ProductionYear: 2020, ProviderIds: map[string]string{"Tvdb": "99"}}, episodes)
	if !episodes[0].Local || episodes[0].LocalSize != 100 || !episodes[1].Local || episodes[1].LocalSize != 200 {
		t.Fatalf("episodes = %+v", episodes)
	}
}
