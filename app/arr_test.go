package app

import (
	"strings"
	"testing"
)

// The states are joined to Transmission on the torrent hash, so classification
// has to be exactly right about which signal wins. These pin the cases that
// actually occur on a live box.

func TestQueueIsStuck(t *testing.T) {
	cases := []struct {
		name string
		item arrQueueItem
		want bool
	}{
		{"completed importBlocked", arrQueueItem{Status: "completed", TrackedStatus: "warning", TrackedState: "importBlocked"}, true},
		{"completed importPending", arrQueueItem{Status: "completed", TrackedStatus: "warning", TrackedState: "importPending"}, true},
		{"completed ok", arrQueueItem{Status: "completed", TrackedStatus: "ok", TrackedState: "importPending"}, false},
		{"completed healthy", arrQueueItem{Status: "completed", TrackedStatus: "ok"}, false},
		{"still downloading", arrQueueItem{Status: "downloading", TrackedStatus: "ok"}, false},
		{"queued", arrQueueItem{Status: "queued", TrackedStatus: "ok"}, false},
		{"completed with empty status is not treated as healthy", arrQueueItem{Status: "completed"}, false},
		{"completed with error status", arrQueueItem{Status: "completed", TrackedStatus: "error", TrackedState: "importFailed"}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := queueIsStuck(tc.item); got != tc.want {
				t.Fatalf("queueIsStuck(%+v) = %v, want %v", tc.item, got, tc.want)
			}
		})
	}
}

func TestClassifyArr(t *testing.T) {
	const grabbed = "aaaa0000000000000000000000000000000001"
	const stucked = "bbbb0000000000000000000000000000000002"
	const done = "cccc0000000000000000000000000000000003"

	queue := []arrQueueItem{
		{DownloadID: stucked, Title: "Stuck Movie", Status: "completed", TrackedStatus: "warning", TrackedState: "importBlocked"},
		{DownloadID: "dddd0000000000000000000000000000000004", Title: "Healthy", Status: "downloading", TrackedStatus: "ok"},
		{DownloadID: "", Title: "No hash", Status: "completed", TrackedStatus: "warning"},
	}
	history := []arrHistoryRecord{
		{EventType: "grabbed", DownloadID: grabbed, SourceTitle: "Never Imported (2020)"},
		{EventType: "grabbed", DownloadID: done, SourceTitle: "Handled (2019)"},
		{EventType: "downloadFolderImported", DownloadID: done, SourceTitle: "Handled (2019)"},
		// A hash that was grabbed AND imported but is still queued blocked.
		// This is the real-world combination that makes history alone
		// unreliable, so the queue verdict has to win.
		{EventType: "grabbed", DownloadID: stucked, SourceTitle: "Stuck Movie"},
		{EventType: "downloadFolderImported", DownloadID: stucked, SourceTitle: "Stuck Movie"},
		{EventType: "grabbed", DownloadID: "", SourceTitle: "No hash history"},
	}

	got := classifyArr("radarr", queue, history, nil)

	if st := got[grabbed]; st.State != "unimported" {
		t.Errorf("grabbed-without-import = %q, want unimported", st.State)
	}
	if st := got[done]; st.State != "imported" {
		t.Errorf("grabbed-and-imported = %q, want imported", st.State)
	}
	if st, ok := got[stucked]; !ok || st.State != "stuck" {
		t.Errorf("queued importBlocked = %q (present=%v), want stuck", st.State, ok)
	}
	if _, ok := got["dddd0000000000000000000000000000000004"]; ok {
		t.Error("healthy downloading item should not be classified at all")
	}
	if _, ok := got[""]; ok {
		t.Error("empty hash must never become a key")
	}
	if src := got[stucked].Source; src != "radarr" {
		t.Errorf("source = %q, want radarr", src)
	}
}

func TestClassifyArrQueueBeatsHistory(t *testing.T) {
	const h = "eeee0000000000000000000000000000000005"
	queue := []arrQueueItem{{
		DownloadID: h, Status: "completed", TrackedStatus: "warning",
		TrackedState: "importPending",
		StatusMessages: []struct {
			Title string `json:"title"`
			Text  string `json:"text"`
		}{{Title: "warning", Text: "Not a Custom Folder upgrade"}},
	}}
	history := []arrHistoryRecord{{EventType: "downloadFolderImported", DownloadID: h}}

	got := classifyArr("sonarr", queue, history, nil)
	st, ok := got[h]
	if !ok || st.State != "stuck" {
		t.Fatalf("state = %q (present=%v), want stuck", st.State, ok)
	}
	if st.Detail != "Not a Custom Folder upgrade" {
		t.Errorf("detail = %q, want the status message text", st.Detail)
	}
}

// The library is what separates "already imported, nothing to do" from
// "genuinely missing". Without it a blocked queue entry is indistinguishable
// from a download that needs importing, and Re-scan is offered for both.
func TestClassifyArrUsesLibrary(t *testing.T) {
	const blockedButImported = "11110000000000000000000000000000000001"
	const grabbedNoFile = "22220000000000000000000000000000000002"

	queue := []arrQueueItem{
		{DownloadID: blockedButImported, Title: "Blade Runner 2049", Status: "completed", TrackedStatus: "warning", TrackedState: "importBlocked"},
	}
	history := []arrHistoryRecord{
		{EventType: "grabbed", DownloadID: blockedButImported, MovieID: 446, SourceTitle: "Blade.Runner.2049"},
		{EventType: "grabbed", DownloadID: grabbedNoFile, MovieID: 339, SourceTitle: "Speed.Racer"},
	}
	// Radarr already holds both movies, except 339 which is tracked with no file.
	library := map[int]arrMedia{
		446: {ID: 446, Title: "Blade Runner 2049", HasFile: true},
		339: {ID: 339, Title: "Speed Racer", HasFile: false},
	}

	got := classifyArr("radarr", queue, history, library)

	// A blocked download stays blocked even when the library already holds the
	// film. The arr reports the same importBlocked whether the cause is a
	// duplicate, an exclusion or a failure, so a copy in the library says
	// nothing about whether this download was imported. Collapsing the two
	// left genuinely stuck downloads showing no badge at all, indistinguishable
	// from a clean leftover.
	if st := got[blockedButImported]; st.State != "stuck" {
		t.Errorf("blocked with the film already in the library = %q, want stuck", st.State)
	}
	if st := got[blockedButImported]; !strings.Contains(st.Detail, "already in the library") {
		t.Errorf("detail = %q, want it to mention the existing copy", st.Detail)
	}
	if st := got[grabbedNoFile]; st.State != "unimported" {
		t.Errorf("grabbed with no library file = %q, want unimported", st.State)
	}
	if st := got[grabbedNoFile]; st.MediaID != 339 {
		t.Errorf("mediaId = %d, want 339 so the arr can be asked to grab it again", st.MediaID)
	}
}

// With no library to consult, behaviour must fall back to the history-only
// answer rather than inventing one.
func TestClassifyArrWithoutLibrary(t *testing.T) {
	const h = "33330000000000000000000000000000000003"
	history := []arrHistoryRecord{{EventType: "grabbed", DownloadID: h, MovieID: 7, SourceTitle: "X"}}
	got := classifyArr("radarr", nil, history, map[int]arrMedia{})
	if st := got[h]; st.State != "unimported" {
		t.Fatalf("state = %q, want unimported", st.State)
	}
}

// The source-prefix retry exists because some releases lead with a site or
// group name. It must never fire on a genuinely hyphenated title.
func TestStripLeadingSource(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantOK  bool
		wantTtl string
	}{
		{"site prefix is stripped", "KatmovieHD-Pain.and.Gain.2013.720p.BluRay.x264", true, "Pain and Gain"},
		{"domain prefix is stripped", "www.UIndex.org - A Good Day to Die Hard (2013)", true, "A Good Day to Die Hard"},
		{"hyphenated title is kept", "Spider-Man.2002.1080p.BluRay.x264", false, ""},
		{"no prefix", "Blade.Runner.2049.2017.1080p.BluRay.x264", false, ""},
		{"prefix with no year is not cut", "SomeGroup-Movie.Title.1080p", false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := stripLeadingSource(tc.raw)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v (got %q)", ok, tc.wantOK, got.Title)
			}
			if ok && got.Title != tc.wantTtl {
				t.Errorf("title = %q, want %q", got.Title, tc.wantTtl)
			}
		})
	}
}

// Sequels carry subtitle words TMDB does not have. Shortening from the right
// is what recovers "Mulan 2 The Final War" -> "Mulan 2".
func TestShortenTail(t *testing.T) {
	got := shortenTail(parsedTitle{Title: "Mulan 2 The Final War", Year: 2004}, parsedTitle{Title: "Mulan 2 The Final War", Year: 2004})
	want := []string{"Mulan 2 The Final", "Mulan 2"}
	if len(got) != len(want) {
		t.Fatalf("got %d candidates %v, want %d", len(got), got, len(want))
	}
	for i, w := range want {
		if got[i].Title != w {
			t.Errorf("candidate %d = %q, want %q", i, got[i].Title, w)
		}
		if got[i].Year != 2004 {
			t.Errorf("candidate %d year = %d, want 2004 preserved", i, got[i].Year)
		}
	}
	// Never shorten below two words.
	if len(shortenTail(parsedTitle{Title: "Mulan 2", Year: 2004}, parsedTitle{Title: "Mulan 2", Year: 2004})) != 0 {
		t.Error("a two word title must not be shortened")
	}
}

func TestArrTrackerDisabledWithoutKeys(t *testing.T) {
	tr := newArrTracker(Config{
		Radarr: ArrConfig{Host: "127.0.0.1", Port: 7878},
		Sonarr: ArrConfig{Host: "127.0.0.1", Port: 8989},
	})
	if tr.configured() {
		t.Error("tracker with no API keys should report unconfigured")
	}
	if snap := tr.Snapshot(nil); snap != nil {
		t.Error("Snapshot should be nil when nothing is configured")
	}
	if _, err := tr.Refresh(nil, "both"); err == nil {
		t.Error("Refresh should error when nothing is configured")
	}
}

func TestArrEndpointAddsAPIKey(t *testing.T) {
	c := &arrClient{name: "radarr", base: "http://127.0.0.1:7878/api/v3", key: "secret"}
	got := c.endpoint("/queue", nil)
	want := "http://127.0.0.1:7878/api/v3/queue?apikey=secret"
	if got != want {
		t.Errorf("endpoint = %q, want %q", got, want)
	}
	// Existing query values must survive alongside the key.
	withQuery := c.endpoint("/history", map[string][]string{"page": {"2"}})
	if withQuery != "http://127.0.0.1:7878/api/v3/history?apikey=secret&page=2" {
		t.Errorf("endpoint with query = %q", withQuery)
	}
}

func TestArrRefreshRejectsUnknownTarget(t *testing.T) {
	tr := newArrTracker(Config{Radarr: ArrConfig{Host: "h", Port: 1, APIKey: "k"}})
	if _, err := tr.Refresh(nil, "lidarr"); err == nil {
		t.Error("unknown arr name should error rather than silently no-op")
	}
}
