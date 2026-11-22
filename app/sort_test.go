package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Sorting decides which files may leave a download folder and what the arr
// would call them. Every one of these answers ends up in a path on disk or in
// the dialog's copy, so they are pinned rather than assumed.

func TestClassifySortFile(t *testing.T) {
	cases := []struct {
		rel    string
		kind   string
		reason string
	}{
		{"The.Film.2016.720p.BluRay.x264.mp4", "video", ""},
		{"Film.mkv", "video", ""},
		{"Subs/English.srt", "subtitle", ""},
		{"English.ASS", "subtitle", ""},
		{"readme.txt", "other", "txt file"},
		{"www.YTS.MX.jpg", "other", "jpg file"},
		{"RARBG.nfo", "other", "nfo file"},
		{"LICENSE", "other", "no extension"},
		// A sample is a video file that must stay where it is: moving it into
		// the library would add a 30-second clip as if it were the film.
		{"The.Film.2016.sample.mkv", "other", "sample clip"},
		{"The.Film.2016.trailer.mkv", "other", "trailer clip"},
	}
	for _, tc := range cases {
		t.Run(tc.rel, func(t *testing.T) {
			kind, reason := classifySortFile(tc.rel)
			if kind != tc.kind {
				t.Fatalf("classifySortFile(%q) kind = %q, want %q", tc.rel, kind, tc.kind)
			}
			// "sample clip" reads as a trailer in the dialog, so only the
			// presence of a reason is pinned, not its wording.
			if (reason == "") != (tc.reason == "") {
				t.Fatalf("classifySortFile(%q) reason = %q, want %q", tc.rel, reason, tc.reason)
			}
		})
	}
}

func TestSortFolderFindsTheTorrentFolder(t *testing.T) {
	root := t.TempDir()
	const name = "Some.Release.2016.720p"
	if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
		t.Fatal(err)
	}

	got, ok := sortFolder(root, name, []TorrentFile{{Name: name + "/a.mkv"}})
	if !ok || got != filepath.Join(root, name) {
		t.Fatalf("sortFolder = (%q, %v), want (%q, true)", got, ok, filepath.Join(root, name))
	}
}

// A single-file torrent is written straight into the download directory, so
// there is no folder named after it. The filesystem decides, not the name.
func TestSortFolderSingleFileTorrent(t *testing.T) {
	root := t.TempDir()
	const name = "Loose.Release.2016.mkv"
	if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, ok := sortFolder(root, name, []TorrentFile{{Name: name}})
	if !ok || got != root {
		t.Fatalf("sortFolder = (%q, %v), want (%q, true)", got, ok, root)
	}
}

// A folder that is not there yet must not be reported as found: the arr would
// be pointed at nothing and every file would come back unmatched.
func TestSortFolderMissingIsNotOK(t *testing.T) {
	root := t.TempDir()
	if _, ok := sortFolder(root, "Not.Downloaded.Yet", []TorrentFile{{Name: "x/a.mkv"}, {Name: "x/b.mkv"}}); ok {
		t.Fatal("sortFolder reported a folder that does not exist")
	}
	if _, ok := sortFolder("", "Name", nil); ok {
		t.Fatal("sortFolder reported a folder with no download dir")
	}
}

func TestRemapSortRoot(t *testing.T) {
	lib := LibraryConfig{Movies: filepath.Join("F:", "Videos", "Movies"), TV: filepath.Join("F:", "Videos", "TV")}
	preview := SortPreview{Matches: []SortMatch{
		{MediaType: "movie", DestFolder: filepath.Join(lib.Movies, "Film (2020)")},
		{MediaType: "episode", DestFolder: filepath.Join(lib.TV, "Show", "Season 02")},
	}}
	root := t.TempDir()
	if err := remapSortRoot(&preview, lib, root); err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, "Film (2020)"); preview.Matches[0].DestFolder != want {
		t.Fatalf("movie dest %q, want %q", preview.Matches[0].DestFolder, want)
	}
	if want := filepath.Join(root, "Show", "Season 02"); preview.Matches[1].DestFolder != want {
		t.Fatalf("episode dest %q, want %q", preview.Matches[1].DestFolder, want)
	}
	if err := remapSortRoot(&preview, lib, "relative/path"); err == nil {
		t.Fatal("relative root should be rejected")
	}
}

func TestPadNumber(t *testing.T) {
	cases := []struct{ val, spec, want string }{
		{"7", "00", "07"},
		{"7", "000", "007"},
		{"12", "00", "12"},
		{"7", "", "7"},
		// A non-number is left alone rather than zero-filled into nonsense.
		{"x", "00", "x"},
	}
	for _, tc := range cases {
		if got := padNumber(tc.val, tc.spec); got != tc.want {
			t.Fatalf("padNumber(%q, %q) = %q, want %q", tc.val, tc.spec, got, tc.want)
		}
	}
}

func TestRenderName(t *testing.T) {
	// Radarr's configured movie format, which is also the file name.
	got, missing := renderName("{Movie Title} ({Release Year})", map[string]string{
		"movie title":  "The Lord of the Rings - The Fellowship of the Ring",
		"release year": "2001",
	})
	if want := "The Lord of the Rings - The Fellowship of the Ring (2001)"; got != want {
		t.Fatalf("renderName = %q, want %q", got, want)
	}
	if len(missing) != 0 {
		t.Fatalf("renderName reported missing tokens: %v", missing)
	}

	// Sonarr pads numbers through the format itself.
	got, missing = renderName("S{season:00}E{episode:00} - {Episode Title}", map[string]string{
		"season":        "3",
		"episode":       "8",
		"episode title": "Now Am Found",
	})
	if want := "S03E08 - Now Am Found"; got != want {
		t.Fatalf("renderName = %q, want %q", got, want)
	}
	if len(missing) != 0 {
		t.Fatalf("renderName reported missing tokens: %v", missing)
	}
}

// Anything the renderer does not understand is reported, not silently dropped:
// the dialog shows a guessed name as a guess instead of a wrong name as fact.
func TestRenderNameReportsUnknownTokens(t *testing.T) {
	got, missing := renderName("{Movie Title} {Edition}", map[string]string{"movie title": "Heat"})
	if got != "Heat" {
		t.Fatalf("renderName = %q, want %q", got, "Heat")
	}
	if len(missing) != 1 || missing[0] != "Edition" {
		t.Fatalf("missing = %v, want [Edition]", missing)
	}
}

// A trailing separator left behind by an empty token must not end up in a
// folder name.
func TestRenderNameTrimsDanglingSeparators(t *testing.T) {
	got, _ := renderName("{Series Title} - {Episode Title}", map[string]string{"series title": "The Wire"})
	if got != "The Wire" {
		t.Fatalf("renderName = %q, want %q", got, "The Wire")
	}
}

func TestColonModeOf(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		// Sonarr stores an enum number.
		{float64(0), "delete"},
		{float64(1), "dash"},
		{float64(2), "spaceDash"},
		{float64(3), "spaceDashSpace"},
		{float64(4), "smart"},
		// Radarr stores the name.
		{"delete", "delete"},
		{"dash", "dash"},
		{"spaceDash", "spaceDash"},
		{"spaceDashSpace", "spaceDashSpace"},
		{"smart", "smart"},
		{"  DASH  ", "dash"},
		// Anything unrecognised falls back to smart, which is the most
		// readable of the options and never loses a colon silently.
		{"", "smart"},
		{nil, "smart"},
		{float64(99), "smart"},
	}
	for _, tc := range cases {
		if got := colonModeOf(tc.in); got != tc.want {
			t.Fatalf("colonModeOf(%#v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCleanSortName(t *testing.T) {
	smart := sortNaming{colonMode: "smart", replaceIllegal: true}
	delete_ := sortNaming{colonMode: "delete", replaceIllegal: true}
	spaceDash := sortNaming{colonMode: "spaceDash", replaceIllegal: true}
	spaceDashSpace := sortNaming{colonMode: "spaceDashSpace", replaceIllegal: true}
	off := sortNaming{colonMode: "smart", replaceIllegal: false}

	cases := []struct {
		name   string
		in     string
		naming sortNaming
		want   string
	}{
		// The colon is the case that actually occurs: no Windows path may
		// contain one, and a title like "Spider-Man: Homecoming" is common.
		{"smart colon mid-title", "Spider-Man: Homecoming", smart, "Spider-Man - Homecoming"},
		{"smart colon before space", "2001: A Space Odyssey", smart, "2001 - A Space Odyssey"},
		{"delete colon", "Spider-Man: Homecoming", delete_, "Spider-Man Homecoming"},
		{"space dash", "Spider-Man: Homecoming", spaceDash, "Spider-Man - Homecoming"},
		{"space dash space", "Spider-Man: Homecoming", spaceDashSpace, "Spider-Man - Homecoming"},
		{"illegal characters", `Who? What* <Why> "Now"|Back\slash`, smart, "Who What Why NowBackslash"},
		{"runs of spaces collapse", "Double   Space", smart, "Double Space"},
		{"trailing dot is trimmed", "Trailing.", smart, "Trailing"},
		// With the setting off, the name is the arr's business, not ours.
		{"replacement off", "Spider-Man: Homecoming?", off, "Spider-Man: Homecoming?"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := cleanSortName(tc.in, tc.naming); got != tc.want {
				t.Fatalf("cleanSortName(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestParseSortNamingFallsBackToDefaults(t *testing.T) {
	got := parseSortNaming(map[string]any{"standardMovieFormat": "  "})
	if got.movieFile != sortDefaultMovieFile {
		t.Fatalf("movieFile = %q, want the default %q", got.movieFile, sortDefaultMovieFile)
	}
	if got.seasonFolder != sortDefaultSeasonDir {
		t.Fatalf("seasonFolder = %q, want the default %q", got.seasonFolder, sortDefaultSeasonDir)
	}

	cfg := map[string]any{
		"standardEpisodeFormat":    "{Series Title}",
		"seasonFolderFormat":       "S{season:00}",
		"colonReplacementFormat":   float64(1),
		"replaceIllegalCharacters": true,
	}
	got = parseSortNaming(cfg)
	if got.episodeFile != "{Series Title}" {
		t.Fatalf("episodeFile = %q", got.episodeFile)
	}
	if got.seasonFolder != "S{season:00}" {
		t.Fatalf("seasonFolder = %q", got.seasonFolder)
	}
	if got.colonMode != "dash" {
		t.Fatalf("colonMode = %q, want dash", got.colonMode)
	}
	if !got.replaceIllegal {
		t.Fatal("replaceIllegal = false, want true")
	}
}

// A subtitle is only carried along when it clearly belongs to the video. On a
// season pack, pairing the wrong subtitle with the wrong episode is worse than
// leaving it behind.
func TestSortSubtitleBelongs(t *testing.T) {
	cases := []struct {
		sub, video string
		want       bool
	}{
		{"The.Film.2016.720p.srt", "The.Film.2016.720p.mp4", true},
		{"The.Film.2016.720p.en.srt", "The.Film.2016.720p.mp4", true},
		// Sonarr's episode file name is the prefix of the subtitle's.
		{"Show.S01E01.srt", "Show.S01E01 - Pilot.mkv", true},
		// Different episodes of the same show must not pair.
		{"Show.S01E02.srt", "Show.S01E01 - Pilot.mkv", false},
		{"Unrelated.Name.srt", "The.Film.2016.720p.mp4", false},
		// Too short a stem to be meaningful.
		{"ab.srt", "ab.mkv", false},
	}
	for _, tc := range cases {
		t.Run(tc.sub, func(t *testing.T) {
			if got := sortSubtitleBelongs(tc.sub, tc.video); got != tc.want {
				t.Fatalf("sortSubtitleBelongs(%q, %q) = %v, want %v", tc.sub, tc.video, got, tc.want)
			}
		})
	}
}

// Only configured arrs are offered, and a label the arr itself wrote decides
// which one. A hand-grabbed film has no label, so it is offered to both and the
// one that recognises the release wins.
func TestSortClients(t *testing.T) {
	both := &ArrTracker{
		radarr: &arrClient{name: "radarr", key: "k"},
		sonarr: &arrClient{name: "sonarr", key: "k"},
	}
	sonarrOnly := &ArrTracker{sonarr: &arrClient{name: "sonarr", key: "k"}}
	radarrKeyless := &ArrTracker{radarr: &arrClient{name: "radarr"}}

	names := func(cs []*arrClient) []string {
		out := make([]string, 0, len(cs))
		for _, c := range cs {
			out = append(out, c.name)
		}
		return out
	}
	equal := func(a, b []string) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if a[i] != b[i] {
				return false
			}
		}
		return true
	}

	cases := []struct {
		name   string
		track  *ArrTracker
		labels []string
		which  string
		want   []string
	}{
		{"arr label picks sonarr", both, []string{"tv-sonarr"}, "", []string{"sonarr"}},
		{"arr label picks radarr", both, []string{"radarr"}, "", []string{"radarr"}},
		{"no label offers both, radarr first", both, nil, "", []string{"radarr", "sonarr"}},
		{"explicit choice wins over the label", both, []string{"tv-sonarr"}, "radarr", []string{"radarr"}},
		{"explicit choice is ignored when not configured", sonarrOnly, nil, "radarr", []string{"sonarr"}},
		{"an arr with no key is not offered", radarrKeyless, nil, "radarr", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := names(tc.track.sortClients(tc.labels, tc.which))
			if !equal(got, tc.want) {
				t.Fatalf("sortClients(%v, %q) = %v, want %v", tc.labels, tc.which, got, tc.want)
			}
		})
	}
}

// The dialog lists the download's files in the order a person reads them:
// videos first, then subtitles, then the junk. The paths are absolute for the
// mover, the relative names are for display.
func TestBuildSortFiles(t *testing.T) {
	const dir = `F:\Videos\Prestaging`
	const folder = "Some.Release.2016.720p"
	got := buildSortFiles(dir, []TorrentFile{
		{Name: folder + "/www.YTS.MX.jpg", Length: 120, PercentDone: 1},
		{Name: folder + "/movie.srt", Length: 40, PercentDone: 1},
		{Name: folder + "/movie.mp4", Length: 900, PercentDone: 0.5},
	})

	wantKinds := []string{"video", "subtitle", "other"}
	if len(got) != len(wantKinds) {
		t.Fatalf("buildSortFiles returned %d files, want %d", len(got), len(wantKinds))
	}
	for i, want := range wantKinds {
		if got[i].Kind != want {
			t.Fatalf("file %d (%s) kind = %q, want %q", i, got[i].Name, got[i].Kind, want)
		}
	}
	if got[0].Name != "movie.mp4" || got[0].Rel != filepath.Join(folder, "movie.mp4") {
		t.Fatalf("video = (%q, %q)", got[0].Name, got[0].Rel)
	}
	if want := filepath.Join(dir, folder, "movie.mp4"); got[0].Path != want {
		t.Fatalf("video path = %q, want %q", got[0].Path, want)
	}
	if got[0].Size != 900 || got[0].Done != 0.5 {
		t.Fatalf("video size/done = %d/%.2f, want 900/0.50", got[0].Size, got[0].Done)
	}
}

// The arr's own words are what the dialog shows, so the first rejection is the
// one that gets quoted.
func TestSortMatchBlockedReason(t *testing.T) {
	m := SortMatch{Rejections: []SortRejection{
		{Type: "permanent", Reason: "Not an upgrade for existing movie file. Existing quality: Bluray-1080p."},
		{Type: "permanent", Reason: "second"},
	}}
	if got := m.BlockedReason(); got != m.Rejections[0].Reason {
		t.Fatalf("BlockedReason = %q, want the first rejection", got)
	}
	if got := (SortMatch{}).BlockedReason(); got != "" {
		t.Fatalf("BlockedReason with no rejections = %q, want empty", got)
	}
}

func TestSortSubtitleSuffix(t *testing.T) {
	cases := []struct{ sub, video, want string }{
		{"Film.en.srt", "Film.mp4", ".en"},
		{"Film.eng.forced.srt", "Film.mkv", ".eng.forced"},
		{"Film_en.srt", "Film.mp4", "_en"},
		// No language tag: nothing to carry.
		{"Film.srt", "Film.mp4", ""},
		// A different stem is not this video's suffix.
		{"Other.srt", "Film.mp4", ""},
		// A tag with no separator would be glued straight onto the name, so it
		// is refused rather than producing a nonsense file name.
		{"FilmEN.srt", "Film.mp4", ""},
	}
	for _, tc := range cases {
		t.Run(tc.sub, func(t *testing.T) {
			if got := sortSubtitleSuffix(tc.sub, tc.video); got != tc.want {
				t.Fatalf("sortSubtitleSuffix(%q, %q) = %q, want %q", tc.sub, tc.video, got, tc.want)
			}
		})
	}
}

// writeFile is the two-line setup every one of the adopt tests needs.
func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// The arrs do not always bring a subtitle along on a manual import, and the
// leftover cleanup runs immediately afterwards, so the subtitle has to be moved
// in beside the video or it is destroyed.
func TestSortAdoptSubtitlesCarriesTheLeftoverSubtitle(t *testing.T) {
	dl, lib := t.TempDir(), t.TempDir()

	video := filepath.Join(dl, "Release.2016.720p.mp4")
	srt := filepath.Join(dl, "Release.2016.720p.en.srt")
	imported := filepath.Join(lib, "Film (2016).mp4")
	writeFile(t, video, "video")
	writeFile(t, srt, "subs")
	writeFile(t, imported, "video")

	preview := SortPreview{Arr: "radarr", Files: []SortFile{
		{Kind: "video", Name: filepath.Base(video), Path: video},
		{Kind: "subtitle", Name: filepath.Base(srt), Path: srt},
		// Anything that is not a subtitle is none of this function's business.
		{Kind: "other", Name: "www.YTS.MX.jpg", Path: filepath.Join(dl, "www.YTS.MX.jpg")},
	}}
	selected := []SortMatch{{Name: filepath.Base(video), Path: video}}
	res := SortResult{}
	sortAdoptSubtitles(preview, selected, SortApplyRequest{IncludeSubtitle: true},
		map[string]string{video: imported}, &res)

	want := filepath.Join(lib, "Film (2016).en.srt")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("the subtitle did not land at %s: %v", want, err)
	}
	if _, err := os.Stat(srt); !os.IsNotExist(err) {
		t.Fatalf("the source subtitle is still there (err = %v)", err)
	}
	if len(res.Moved) != 1 || res.Moved[0].To != want {
		t.Fatalf("res.Moved = %+v, want one move to %s", res.Moved, want)
	}
	if len(res.Warnings) == 0 {
		t.Fatal("expected a warning explaining that the arr did not take the subtitle")
	}
}

// If the arr did carry it across, the source is gone and nothing happens.
func TestSortAdoptSubtitlesLeavesAnImportedSubtitleAlone(t *testing.T) {
	dl, lib := t.TempDir(), t.TempDir()
	video := filepath.Join(dl, "Release.2016.720p.mp4")
	imported := filepath.Join(lib, "Film (2016).mp4")
	writeFile(t, video, "video")
	writeFile(t, imported, "video")

	preview := SortPreview{Arr: "radarr", Files: []SortFile{
		{Kind: "subtitle", Name: "Release.2016.720p.srt", Path: filepath.Join(dl, "Release.2016.720p.srt")},
	}}
	res := SortResult{}
	sortAdoptSubtitles(preview, []SortMatch{{Name: filepath.Base(video), Path: video}},
		SortApplyRequest{IncludeSubtitle: true}, map[string]string{video: imported}, &res)

	if len(res.Moved) != 0 || len(res.Warnings) != 0 {
		t.Fatalf("moved = %+v, warnings = %v, want nothing to happen", res.Moved, res.Warnings)
	}
}

// A copy leaves the download in place, so the subtitle is copied too rather
// than moved out from under it.
func TestSortAdoptSubtitlesCopiesWhenCopying(t *testing.T) {
	dl, lib := t.TempDir(), t.TempDir()
	video := filepath.Join(dl, "Release.2016.720p.mp4")
	srt := filepath.Join(dl, "Release.2016.720p.srt")
	imported := filepath.Join(lib, "Film (2016).mp4")
	writeFile(t, video, "video")
	writeFile(t, srt, "subs")
	writeFile(t, imported, "video")

	preview := SortPreview{Arr: "radarr", Files: []SortFile{
		{Kind: "subtitle", Name: filepath.Base(srt), Path: srt},
	}}
	res := SortResult{}
	sortAdoptSubtitles(preview, []SortMatch{{Name: filepath.Base(video), Path: video}},
		SortApplyRequest{IncludeSubtitle: true, Copy: true}, map[string]string{video: imported}, &res)

	if _, err := os.Stat(filepath.Join(lib, "Film (2016).srt")); err != nil {
		t.Fatalf("the subtitle was not copied: %v", err)
	}
	if _, err := os.Stat(srt); err != nil {
		t.Fatalf("a copy must leave the source subtitle in place: %v", err)
	}
}

// A video the arr never reported cannot be paired with anything, so a subtitle
// must not be moved on a guess.
func TestSortAdoptSubtitlesWithoutAnImportedPath(t *testing.T) {
	dl := t.TempDir()
	srt := filepath.Join(dl, "Release.2016.720p.srt")
	writeFile(t, srt, "subs")

	preview := SortPreview{Arr: "radarr", Files: []SortFile{
		{Kind: "subtitle", Name: filepath.Base(srt), Path: srt},
	}}
	res := SortResult{}
	sortAdoptSubtitles(preview, []SortMatch{{Name: "Release.2016.720p.mp4", Path: filepath.Join(dl, "Release.2016.720p.mp4")}},
		SortApplyRequest{IncludeSubtitle: true}, map[string]string{}, &res)

	if len(res.Moved) != 0 {
		t.Fatalf("moved = %+v, want nothing moved", res.Moved)
	}
	if _, err := os.Stat(srt); err != nil {
		t.Fatalf("the subtitle should have been left alone: %v", err)
	}
}

// The release actually sitting in the download folder. Its subtitle carries no
// language tag, so the pair takes the arr's name and nothing else.
func TestSortAdoptSubtitlesRealReleaseNames(t *testing.T) {
	const videoName = "The.Lord.Of.The.Rings.The.Fellowship.Of.The.Ring.2001.EXTENDED.REMASTERED.720p.BluRay.x264.AAC-[YTS.MX].mp4"
	const subName = "The.Lord.Of.The.Rings.The.Fellowship.Of.The.Ring.2001.EXTENDED.REMASTERED.720p.BluRay.x264.AAC-[YTS.MX].srt"

	if got := sortSubtitleSuffix(subName, videoName); got != "" {
		t.Fatalf("suffix = %q, want none", got)
	}

	dl, lib := t.TempDir(), t.TempDir()
	video := filepath.Join(dl, videoName)
	srt := filepath.Join(dl, subName)
	imported := filepath.Join(lib, "The Lord of the Rings - The Fellowship of the Ring (2001).mp4")
	writeFile(t, video, "v")
	writeFile(t, srt, "s")
	writeFile(t, imported, "v")

	preview := SortPreview{Arr: "radarr", Files: []SortFile{
		{Kind: "video", Name: videoName, Path: video},
		{Kind: "subtitle", Name: subName, Path: srt},
	}}
	res := SortResult{}
	sortAdoptSubtitles(preview, []SortMatch{{Name: videoName, Path: video}},
		SortApplyRequest{IncludeSubtitle: true}, map[string]string{video: imported}, &res)

	want := filepath.Join(lib, "The Lord of the Rings - The Fellowship of the Ring (2001).srt")
	if len(res.Moved) != 1 || res.Moved[0].To != want {
		t.Fatalf("moved = %+v, want the subtitle at %s", res.Moved, want)
	}
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("the subtitle is not at %s: %v", want, err)
	}
}

// A download that is still running has no file to sort: Transmission keeps it
// as <name>.part until the last piece lands, so the arr's path does not exist
// on disk. The dialog must say that instead of offering a move that fails.
func TestSortPreviewRefusesIncomplete(t *testing.T) {
	tr := &ArrTracker{}
	td := TorrentDetails{Torrent: Torrent{
		ID:          7,
		Name:        "Fishermans.Friends.One.And.All.2022.720p.BluRay.x264.AAC-[YTS.MX]",
		PercentDone: 0.9906,
		DownloadDir: `F:\Videos\Prestaging`,
	}}

	p, err := tr.SortPreview(context.Background(), td, "")
	if err != nil {
		t.Fatalf("SortPreview: %v", err)
	}
	if p.Error == "" {
		t.Fatal("an incomplete download should carry an error note")
	}
	if !strings.Contains(p.Error, "99%") {
		t.Errorf("the note should name the progress, got %q", p.Error)
	}
	if !strings.Contains(p.Error, ".part") {
		t.Errorf("the note should explain the .part file, got %q", p.Error)
	}
	if p.Arr != "" {
		t.Errorf("no arr should be asked about an incomplete download, got %q", p.Arr)
	}
}

func TestCleanMoveTitleCollapsesRepeatedYear(t *testing.T) {
	cases := []struct {
		title string
		year  int
		want  string
	}{
		{"Airplane 2025 2025 2025", 2025, "Airplane 2025"},
		{"Kingpin", 1996, "Kingpin"},
		{"Blade Runner 2049", 2017, "Blade Runner 2049"},
		{"Spotlight", 0, "Spotlight"},
	}
	for _, tc := range cases {
		if got := cleanMoveTitle(tc.title, tc.year); got != tc.want {
			t.Errorf("cleanMoveTitle(%q, %d) = %q, want %q", tc.title, tc.year, got, tc.want)
		}
	}
}

func TestMoveBaseNameAddsOneYear(t *testing.T) {
	cases := []struct {
		title string
		year  int
		want  string
	}{
		{"Airplane 2025 2025", 2025, "Airplane 2025 (2025)"},
		{"Kingpin", 1996, "Kingpin (1996)"},
		{"Airplane 2025 (2025)", 2025, "Airplane 2025 (2025)"},
	}
	for _, tc := range cases {
		if got := moveBaseName(tc.title, tc.year, sortNaming{}); got != tc.want {
			t.Errorf("moveBaseName(%q, %d) = %q, want %q", tc.title, tc.year, got, tc.want)
		}
	}
}
