package app

import (
	"testing"
)

// Parser tests use real release names from the live Transmission queue.
func TestCleanReleaseName(t *testing.T) {
	cases := []struct {
		raw   string
		title string
		year  int
		isTV  bool
	}{
		{
			"The.Hobbit.An.Unexpected.Journey.2012.EXTENDED.720p.BluRay.x264-NeZu",
			"The Hobbit An Unexpected Journey", 2012, false,
		},
		{
			"True.Detective.S03E07.iNTERNAL.720p.HDTV.x264-TURBO[eztv].mkv",
			"True Detective", 0, true,
		},
		{
			"Pan+(2015)+720p+BRRip+999MB+-+MkvCage",
			"Pan", 2015, false,
		},
		{
			"Pete&#039;s+Dragon+(2016)+720p+BluRay+x264+Eng+Subs+[Dual+Audio]+[Hindi]",
			"Pete's Dragon", 2016, false,
		},
		{
			"50-50 (2011)",
			"50-50", 2011, false,
		},
		{
			"American Pie 2 (2001) [YTS.AG]",
			"American Pie 2", 2001, false,
		},
		{
			"Chicken Run (2000)",
			"Chicken Run", 2000, false,
		},
		{
			"+Pain+and+Gain+2013+720p+BluRay+x264+999MB+Hon3",
			"Pain and Gain", 2013, false,
		},
		{
			"Ralph.Breaks.the.Internet.2018.720p.BluRay.x264-NeZu",
			"Ralph Breaks the Internet", 2018, false,
		},
		{
			"www.UIndex.org - Dune Part One 2021 720p BluRay x264",
			"Dune Part One", 2021, false,
		},
		{
			"Rick.and.Morty.S08E02.1080p.BluRay.AV1.DDP.5.1-dAV1nci.mkv",
			"Rick and Morty", 0, true,
		},
		{
			"The.Santa.Clause.1994.720p.BluRay.H264.AAC-RARBG",
			"The Santa Clause", 1994, false,
		},
	}

	for _, c := range cases {
		p := cleanReleaseName(c.raw)
		if p.Title != c.title || p.Year != c.year || p.IsTV != c.isTV {
			t.Errorf("cleanReleaseName(%q) = %+v, want title=%q year=%d tv=%v",
				c.raw, p, c.title, c.year, c.isTV)
		}
	}
}

// cleanName is what the copy actions put on the clipboard, so it is the shape
// of the line that matters here rather than the parse behind it.
func TestCleanName(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{
			"The.Hobbit.An.Unexpected.Journey.2012.EXTENDED.720p.BluRay.x264-NeZu",
			"The Hobbit An Unexpected Journey (2012)",
		},
		{"Pan+(2015)+720p+BRRip+999MB+-+MkvCage", "Pan (2015)"},
		{"American Pie 2 (2001) [YTS.AG]", "American Pie 2 (2001)"},
		{"True.Detective.S03E07.iNTERNAL.720p.HDTV.x264-TURBO[eztv].mkv", "True Detective S03E07"},
		{"The.Chosen.S05.1080p.WEB-DL.x264", "The Chosen S05"},
		{"Rick.and.Morty.1080p.BluRay.mkv", "Rick and Morty"},
		// Nothing recognisable left: the caller falls back to the release name.
		{"2015", ""},
		{"", ""},
	}
	for _, c := range cases {
		if got := cleanName(c.raw); got != c.want {
			t.Errorf("cleanName(%q) = %q, want %q", c.raw, got, c.want)
		}
	}
}

func TestMediaTypeFor(t *testing.T) {
	cases := []struct {
		raw    string
		labels []string
		want   string
	}{
		// These two come from the live queue: no labels at all, and a season
		// marker is the only thing that says they are a series.
		{"Digimon - Digital Monsters (1999) S02 (1080p BluRay x265 10bit PCM 2.0 Bluespots)", nil, "tv"},
		{"Digimon - Digital Monsters (1999) Season 1 S01 (1080p BluRay x265 HEVC 10bit PCM 2.0 Bluespots)", nil, "tv"},
		{"True.Detective.S03E07.720p.HDTV.x264-TURBO", nil, "tv"},
		// A film whose name also says Digimon stays a film.
		{"Digimon The Movie (2000) 720p BluRay-WORLD", []string{"radarr"}, "movie"},
		{"Pan+(2015)+720p+BRRip+999MB+-+MkvCage", nil, "movie"},
		// A label still decides when the name says nothing either way.
		{"Something.Unknown.1080p.WEB-DL", []string{"tv-sonarr"}, "tv"},
		// The label wins even against the name: a film the arr tagged as a
		// movie stays a movie, and a tagged series stays a series.
		{"Movie.With.An.S01.In.The.Name.1080p", []string{"radarr"}, "movie"},
		{"Some.Show.1080p.WEB-DL", []string{"tv-sonarr"}, "tv"},
	}
	for _, c := range cases {
		if got := mediaTypeFor(cleanReleaseName(c.raw), c.labels); got != c.want {
			t.Errorf("mediaTypeFor(%q, %v) = %q, want %q", c.raw, c.labels, got, c.want)
		}
	}
}

func TestMediaTypeFromLabels(t *testing.T) {
	if got := mediaTypeFromLabels([]string{"radarr"}); got != "movie" {
		t.Errorf("radarr -> %q, want movie", got)
	}
	if got := mediaTypeFromLabels([]string{"tv-sonarr"}); got != "tv" {
		t.Errorf("tv-sonarr -> %q, want tv", got)
	}
	if got := mediaTypeFromLabels(nil); got != "" {
		t.Errorf("no labels -> %q, want empty so the name decides", got)
	}
	if got := mediaTypeFromLabels([]string{"", "  "}); got != "" {
		t.Errorf("blank labels -> %q, want empty", got)
	}
}

// A release named after a well-known film must not inherit a different
// film's poster just because TMDB lists that older one first.
func TestPickResultMatchesYearBeforePopularity(t *testing.T) {
	results := []tmdbSearchResult{
		{ID: 813, Title: "Airplane!", ReleaseDate: "1980-06-27", PosterPath: "/old.jpg", VoteCount: 9000},
		{ID: 1498014, Title: "Airplane 2025", ReleaseDate: "2025-04-18", PosterPath: "/new.jpg", VoteCount: 12},
	}

	art, ok := pickResult(results, "movie", parsedTitle{Title: "Airplane", Year: 2025})
	if !ok {
		t.Fatal("the 2025 release should match")
	}
	if art.Year != 2025 || art.Title != "Airplane 2025" {
		t.Fatalf("got %q (%d), want the 2025 film", art.Title, art.Year)
	}

	art, ok = pickResult(results, "movie", parsedTitle{Title: "Airplane", Year: 1980})
	if !ok || art.Year != 1980 {
		t.Fatalf("1980 release matched %q (%d), want the original", art.Title, art.Year)
	}
}

func TestPickResultRejectsWrongYear(t *testing.T) {
	results := []tmdbSearchResult{
		{ID: 813, Title: "Airplane!", ReleaseDate: "1980-06-27", PosterPath: "/old.jpg"},
	}
	if _, ok := pickResult(results, "movie", parsedTitle{Title: "Airplane", Year: 2025}); ok {
		t.Fatal("a 1980 result must not stand in for a 2025 release")
	}
}

func TestPickResultPrefersExactTitle(t *testing.T) {
	results := []tmdbSearchResult{
		{ID: 1, Title: "Airplane Mode", ReleaseDate: "2025-01-01", PosterPath: "/mode.jpg", VoteCount: 500},
		{ID: 2, Title: "Airplane", ReleaseDate: "2025-04-18", PosterPath: "/air.jpg", VoteCount: 5},
	}
	art, ok := pickResult(results, "movie", parsedTitle{Title: "Airplane", Year: 2025})
	if !ok || art.Title != "Airplane" {
		t.Fatalf("got %q, want the exact title", art.Title)
	}
}

func TestPickResultIgnoresPunctuation(t *testing.T) {
	results := []tmdbSearchResult{
		{ID: 1, Title: "Hot Shots!", ReleaseDate: "1991-07-31", PosterPath: "/hot.jpg"},
	}
	art, ok := pickResult(results, "movie", parsedTitle{Title: "Hot Shots", Year: 1991})
	if !ok || art.Title != "Hot Shots!" {
		t.Fatalf("got %q, want Hot Shots!", art.Title)
	}
}

func TestNormTitleFoldsVulgarFractions(t *testing.T) {
	got := normTitle("Naked Gun 33⅓: The Final Insult")
	want := "naked gun 33 1 3 the final insult"
	if got != want {
		t.Fatalf("normTitle = %q, want %q", got, want)
	}
}

func TestPickResultMatchesFractionTitle(t *testing.T) {
	results := []tmdbSearchResult{{
		ID:          36593,
		Title:       "Naked Gun 33⅓: The Final Insult",
		ReleaseDate: "1994-03-18",
		PosterPath:  "/naked.jpg",
	}}
	art, ok := pickResult(results, "movie", parsedTitle{Title: "Naked Gun 33 1 3 The Final Insult", Year: 1994})
	if !ok {
		t.Fatal("the fraction title should match")
	}
	if art.ID != 36593 || art.Year != 1994 {
		t.Fatalf("got %+v, want the 1994 film", art)
	}
}
