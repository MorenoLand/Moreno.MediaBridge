package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSearchTorznabParsesFeed(t *testing.T) {
	feed := `<?xml version="1.0"?><rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>
	<item><title>Film.2021.1080p.WEB-DL.x264-GRP</title><guid>abc</guid>
	<link>https://example.test/download/1</link><size>4294967296</size>
	<torznab:attr name="infohash" value="bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"/>
	<torznab:attr name="seeders" value="42"/><torznab:attr name="peers" value="50"/>
	<torznab:attr name="category" value="2000"/></item>
	</channel></rss>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("t") != "movie" || r.URL.Query().Get("q") != "Film" {
			t.Errorf("query %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(feed))
	}))
	defer srv.Close()
	ix := Indexer{ID: "t", Name: "Test", Kind: "torznab", URL: srv.URL, APIPath: "/api", Enabled: true}
	rels, err := searchTorznab(context.Background(), ix, SearchQuery{Title: "Film", MediaType: "movie"}, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(rels) != 1 || rels[0].Seeders != 42 || rels[0].Quality.ID != 3 || rels[0].Size != 4294967296 {
		t.Fatalf("parsed %+v", rels)
	}
	if rels[0].Magnet == "" {
		t.Fatal("no magnet built")
	}
}

func TestSearchYTSAndAPIBay(t *testing.T) {
	yts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"movies":[{"title_long":"Film (2021)","year":2021,"torrents":[{"hash":"cccccccccccccccccccccccccccccccccccccccc","quality":"1080p","type":"web","size_bytes":3221225472,"seeds":12,"peers":3}]}]}}`))
	}))
	defer yts.Close()
	rels, err := searchYTS(context.Background(), Indexer{ID: "yts", Name: "YTS", Kind: "yts", URL: yts.URL}, SearchQuery{Title: "Film", MediaType: "movie", Year: 2021}, 50)
	if err != nil || len(rels) != 1 || rels[0].Seeders != 12 {
		t.Fatalf("yts %v %+v", err, rels)
	}
	apibay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"7","name":"Film 2021 1080p WEB-DL x264-GRP","info_hash":"DDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD","leechers":"3","seeders":"17","size":"3221225472","added":"1700000000","category":"207"}]`))
	}))
	defer apibay.Close()
	rels, err = searchAPIBay(context.Background(), Indexer{ID: "apibay", Name: "TPB", Kind: "apibay", URL: apibay.URL}, SearchQuery{Title: "Film", MediaType: "movie", Year: 2021}, 50)
	if err != nil || len(rels) != 1 || rels[0].Seeders != 17 || rels[0].Hash != "dddddddddddddddddddddddddddddddddddddddd" {
		t.Fatalf("apibay %v %+v", err, rels)
	}
}

func TestSearchReleasesReturnsEarlyAndCaches(t *testing.T) {
	feed := `<?xml version="1.0"?><rss xmlns:torznab="http://torznab.com/schemas/2015/feed"><channel>
	<item><title>Film.2021.1080p.WEB-DL.x264-GRP</title><guid>abc</guid>
	<link>https://example.test/download/1</link><size>4294967296</size>
	<torznab:attr name="infohash" value="bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"/>
	<torznab:attr name="seeders" value="42"/><torznab:attr name="category" value="2000"/></item>
	</channel></rss>`
	fast := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(feed))
	}))
	defer fast.Close()
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer slow.Close()
	indexers := &IndexerStore{items: []Indexer{
		{ID: "fast", Name: "Fast", Kind: "torznab", URL: fast.URL, APIPath: "/api", Enabled: true},
		{ID: "slow", Name: "Slow", Kind: "torznab", URL: slow.URL, APIPath: "/api", Enabled: true},
	}}
	s := &server{indexers: indexers}
	start := time.Now()
	rels, errs := s.searchReleases(context.Background(), SearchQuery{Title: "Film", MediaType: "movie"}, 50)
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Fatalf("search waited %s for the slow indexer", elapsed)
	}
	if len(rels) != 1 || rels[0].Seeders != 42 {
		t.Fatalf("releases = %+v, errs = %v", rels, errs)
	}
	cached, ok := s.releaseByHash(rels[0].Hash)
	if !ok || cached.Title != rels[0].Title || cached.Magnet == "" {
		t.Fatalf("cached release = %+v, %v", cached, ok)
	}
}

func TestSearchNyaaParsesRSS(t *testing.T) {
	feed := `<?xml version="1.0"?><rss xmlns:nyaa="https://nyaa.si/xmlns/nyaa"><channel>
	<item><title>[Group] Show - 05 (1080p) [ABCD1234].mkv</title><link>https://nyaa.si/view/1</link>
	<nyaa:seeders>9</nyaa:seeders><nyaa:leechers>1</nyaa:leechers><nyaa:infoHash>eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee</nyaa:infoHash>
	<nyaa:size>1.5 GiB</nyaa:size></item></channel></rss>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(feed)) }))
	defer srv.Close()
	rels, err := searchNyaa(context.Background(), Indexer{ID: "nyaa", Name: "Nyaa", Kind: "nyaa", URL: srv.URL}, SearchQuery{Title: "Show", MediaType: "tv", Season: 1, Episode: 5}, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(rels) != 1 || rels[0].Seeders != 9 || rels[0].Size != int64(1.5*1024*1024*1024) {
		t.Fatalf("nyaa %+v", rels)
	}
}
