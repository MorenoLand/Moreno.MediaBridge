package app

import (
	"strings"
	"testing"
)

func TestTorrentioParseQuerySeparatesSeason(t *testing.T) {
	cases := []struct {
		query   string
		clean   string
		season  int
		episode int
	}{
		{"black jesus s03", "black jesus", 3, 0},
		{"black jesus S03E05", "black jesus", 3, 5},
		{"The Bear season 2 episode 3", "The Bear", 2, 3},
		{"Black Jesus 3x05", "Black Jesus", 3, 5},
		{"8 Mile", "8 Mile", 0, 0},
	}
	for _, tc := range cases {
		clean, season, episode := torrentioParseQuery(tc.query)
		if clean != tc.clean || season != tc.season || episode != tc.episode {
			t.Fatalf("torrentioParseQuery(%q) = %q, %d, %d; want %q, %d, %d", tc.query, clean, season, episode, tc.clean, tc.season, tc.episode)
		}
	}
}

func TestTorrentioSizeBytes(t *testing.T) {
	cases := map[string]int64{
		"👤 157 💾 6.91 GB ⚙️ YTS": 7419556003,
		"💾 1.5 MB":               1572864,
		"💾 512 KB":               524288,
	}
	for input, want := range cases {
		if got := torrentioSizeBytes(input); got != want {
			t.Fatalf("torrentioSizeBytes(%q) = %d, want %d", input, got, want)
		}
	}
}

func TestTorrentioParseStream(t *testing.T) {
	stream := torrentioReplyStream{
		Title:    "The Shawshank Redemption 1994 2160p BluRay\n👤 157 💾 6.91 GB ⚙️ YTS",
		InfoHash: "c3da9a3dc2ce14d0d4fc0e87d1b2023502f8dcd6",
		Sources:  []string{"tracker:udp://tracker.example:1337/announce", "dht:x"},
	}
	item := torrentioParseStream(stream, "movie")
	if item == nil {
		t.Fatal("expected an item")
	}
	if item.Title != "The Shawshank Redemption 1994 2160p BluRay" {
		t.Fatalf("title = %q", item.Title)
	}
	if item.Category != 2000 {
		t.Fatalf("category = %d", item.Category)
	}
	if item.Seeders != 157 {
		t.Fatalf("seeders = %d", item.Seeders)
	}
	if item.Provider != "YTS" {
		t.Fatalf("provider = %q", item.Provider)
	}
	if !strings.Contains(item.Magnet, stream.InfoHash) {
		t.Fatalf("magnet missing hash: %s", item.Magnet)
	}
	if !strings.Contains(item.Magnet, "tracker.example") {
		t.Fatalf("magnet missing tracker: %s", item.Magnet)
	}
}

func TestTorrentioSeriesUsesFilename(t *testing.T) {
	stream := torrentioReplyStream{
		Title:    "Медведь / The Bear\n👤 26 💾 3.74 GB ⚙️ Rutracker",
		InfoHash: "4602a9d5627433d31b3e07f66074c3b43cb625ae",
		FileIdx:  6,
	}
	stream.BehaviorHints.Filename = "The.Bear.S04E01.WEB-DL.2160p.DV.HDR10.mkv"
	item := torrentioParseStream(stream, "series")
	if item == nil {
		t.Fatal("expected an item")
	}
	if item.Title != "The.Bear.S04E01.WEB-DL.2160p.DV.HDR10" {
		t.Fatalf("title = %q", item.Title)
	}
	if item.Category != 5000 {
		t.Fatalf("category = %d", item.Category)
	}
}

func TestTorrentioFeedEscapesAndCategorises(t *testing.T) {
	feed := torrentioFeed([]torrentioItem{{
		Title:    "A & B <test>",
		Hash:     "c3da9a3dc2ce14d0d4fc0e87d1b2023502f8dcd6",
		Size:     1024,
		Seeders:  7,
		Category: 2000,
		Magnet:   "magnet:?xt=urn:btih:c3da9a3dc2ce14d0d4fc0e87d1b2023502f8dcd6&dn=a&b",
	}})
	for _, want := range []string{"A &amp; B &lt;test&gt;", "<category>2000</category>", `name="seeders" value="7"`, "a&amp;b"} {
		if !strings.Contains(feed, want) {
			t.Fatalf("feed missing %q: %s", want, feed)
		}
	}
}

func TestTorrentioCapsHasCategories(t *testing.T) {
	caps := torrentioCaps()
	for _, want := range []string{`id="2000"`, `id="5000"`, `id="8000"`, "tv-search"} {
		if !strings.Contains(caps, want) {
			t.Fatalf("caps missing %q", want)
		}
	}
}
