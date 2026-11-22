package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRemoteStorePersistsAndRemoves(t *testing.T) {
	file := filepath.Join(t.TempDir(), "remote.json")
	s := NewRemoteStore(file)
	acc, err := s.Add(RemoteAccount{URL: "https://example.test", Username: "u", UserID: "1", Token: "tok"})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if acc.ID == "" {
		t.Fatal("account needs an id")
	}
	if got := s.List(); len(got) != 1 || got[0].Username != "u" {
		t.Fatalf("List = %+v", got)
	}
	loaded := NewRemoteStore(file)
	loaded.Load()
	if _, ok := loaded.Get(acc.ID); !ok {
		t.Fatal("account did not survive a reload")
	}
	if err := loaded.Remove(acc.ID); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, ok := loaded.Get(acc.ID); ok {
		t.Fatal("account was not removed")
	}
}

func TestRemoteLoginAndBrowse(t *testing.T) {
	srv := remoteTestServer(t)
	defer srv.Close()
	acc, err := remoteLogin(context.Background(), srv.URL, "u", "p")
	if err != nil {
		t.Fatalf("remoteLogin: %v", err)
	}
	if acc.Token != "token" || acc.UserID != "u1" {
		t.Fatalf("account = %+v", acc)
	}
	views, err := remoteViews(context.Background(), acc)
	if err != nil || len(views) != 1 || views[0].Name != "TV" || !views[0].Image {
		t.Fatalf("views = %+v, %v", views, err)
	}
	items, err := remoteItems(context.Background(), acc, "v1")
	if err != nil || len(items) != 1 || items[0].Name != "Test Show" {
		t.Fatalf("items = %+v, %v", items, err)
	}
	seasons, err := remoteSeasons(context.Background(), acc, "s1")
	if err != nil || len(seasons) != 1 || seasons[0].IndexNumber != 1 {
		t.Fatalf("seasons = %+v, %v", seasons, err)
	}
	episodes, err := remoteEpisodes(context.Background(), acc, "s1", "sea1")
	if err != nil || len(episodes) != 1 || episodes[0].Name != "Episode Two" {
		t.Fatalf("episodes = %+v, %v", episodes, err)
	}
	item, err := remoteItemByID(context.Background(), acc, "e1")
	if err != nil || item.Name != "Episode Two" || item.SeriesName != "Test Show" {
		t.Fatalf("item = %+v, %v", item, err)
	}
}

func TestRemoteDestAndSafeName(t *testing.T) {
	root := t.TempDir()
	ep := remoteItem{Type: "Episode", Name: "Episode Two", SeriesName: "Test Show", ParentIndexNumber: 1, IndexNumber: 2, MediaSources: []remoteMediaSource{{Path: "/x/e.mkv", Container: "mkv"}}}
	dest, scan := remoteDest(root, ep)
	want := filepath.Join(root, "Test Show", "Season 01", "Test Show - S01E02 - Episode Two.mkv")
	if dest != want || scan != filepath.Join(root, "Test Show") {
		t.Fatalf("episode dest = %q, scan = %q", dest, scan)
	}
	movie := remoteItem{Type: "Movie", Name: "Movie: Part 1", ProductionYear: 2020, MediaSources: []remoteMediaSource{{Path: "/x/m.mp4"}}}
	dest, scan = remoteDest(root, movie)
	want = filepath.Join(root, "Movie Part 1 (2020)", "Movie Part 1 (2020).mp4")
	if dest != want || scan != filepath.Join(root, "Movie Part 1 (2020)") {
		t.Fatalf("movie dest = %q, scan = %q", dest, scan)
	}
}

func TestRemoteManagerDownloads(t *testing.T) {
	srv := remoteTestServer(t)
	defer srv.Close()
	acc, err := remoteLogin(context.Background(), srv.URL, "u", "p")
	if err != nil {
		t.Fatalf("remoteLogin: %v", err)
	}
	item, err := remoteItemByID(context.Background(), acc, "e1")
	if err != nil {
		t.Fatalf("item: %v", err)
	}
	m := NewRemoteManager("")
	root := t.TempDir()
	job := m.Start(acc, item, root)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		got, _ := m.Get(job.ID)
		if got.Status == "done" || got.Status == "error" {
			if got.Status != "done" {
				t.Fatalf("job failed: %+v", got)
			}
			body, err := os.ReadFile(got.Dest)
			if err != nil || string(body) != "episode-bytes" {
				t.Fatalf("download body = %q, %v; dest=%s", body, err, got.Dest)
			}
			batches := m.Batches()
			if len(batches) != 1 || batches[0].Jobs != 1 || batches[0].Status != "done" {
				t.Fatalf("batches = %+v", batches)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("download did not finish: %+v", m.List())
}

func remoteTestServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/Users/AuthenticateByName" &&
			(strings.HasPrefix(r.URL.Path, "/Users/") || strings.HasPrefix(r.URL.Path, "/Shows/") || strings.HasPrefix(r.URL.Path, "/Items/")) {
			if r.Header.Get("Authorization") != `MediaBrowser Token="token"` {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		}
		switch r.URL.Path {
		case "/Users/AuthenticateByName":
			if !strings.HasPrefix(r.Header.Get("Authorization"), "MediaBrowser ") {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"User":{"Id":"u1","Name":"u"},"AccessToken":"token"}`))
		case "/Users/u1/Views":
			_, _ = w.Write([]byte(`{"Items":[{"Id":"v1","Name":"TV","CollectionType":"tvshows","ImageTags":{"Primary":"t"}}]}`))
		case "/Users/u1/Items":
			_, _ = w.Write([]byte(`{"Items":[{"Id":"s1","Name":"Test Show","Type":"Series"}]}`))
		case "/Shows/s1/Seasons":
			_, _ = w.Write([]byte(`{"Items":[{"Id":"sea1","Name":"Season 1","IndexNumber":1}]}`))
		case "/Shows/s1/Episodes":
			_, _ = w.Write([]byte(`{"Items":[{"Id":"e1","Name":"Episode Two","Type":"Episode","SeriesName":"Test Show","SeriesId":"s1","SeasonId":"sea1","ParentIndexNumber":1,"IndexNumber":2,"MediaSources":[{"Path":"/x/e.mkv","Container":"mkv","Size":13}]}]}`))
		case "/Users/u1/Items/e1":
			_, _ = w.Write([]byte(`{"Id":"e1","Name":"Episode Two","Type":"Episode","SeriesName":"Test Show","SeriesId":"s1","SeasonId":"sea1","ParentIndexNumber":1,"IndexNumber":2,"MediaSources":[{"Path":"/x/e.mkv","Container":"mkv","Size":13}]}`))
		case "/Items/e1/Download":
			_, _ = w.Write([]byte("episode-bytes"))
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestRemoteStartSkipsExistingCompleteFile(t *testing.T) {
	root := t.TempDir()
	item := remoteItem{ID: "m1", Name: "Movie", Type: "Movie", ProductionYear: 2020, MediaSources: []remoteMediaSource{{Path: "/x/m.mp4", Size: 5}}}
	dest, _ := remoteDest(root, item)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, []byte("12345"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := NewRemoteManager("")
	jobs := m.StartBatch(RemoteAccount{ID: "a"}, []remoteItem{item}, root, "Movie", "m1", false)
	if len(jobs) != 1 || jobs[0].Status != "done" || jobs[0].Dest != dest {
		t.Fatalf("jobs = %+v, want the existing file marked done", jobs)
	}
}
