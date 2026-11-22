package app

import "testing"

func TestParseReleaseName(t *testing.T) {
	cases := []struct {
		raw    string
		season int
		ep     int
		year   int
		qual   int
	}{
		{"Movie.Title.2023.1080p.WEB-DL.DDP5.1.x264-GROUP", 0, 0, 2023, 3},
		{"Show.Name.S02E05.2160p.WEB-DL.H265-GROUP", 2, 5, 0, 18},
		{"Show.Name.S03.1080p.BluRay.x264-GRP", 3, 0, 0, 7},
		{"Film.2019.720p.HDTV.x264", 0, 0, 2019, 4},
		{"Old.Movie.1999.480p.DVDRip.XviD", 0, 0, 1999, 2},
		{"Show.1x04.1080p.WEBRip.x264", 1, 4, 0, 15},
		{"Movie.2022.1080p.REMUX.AVC-GRP", 0, 0, 2022, 30},
	}
	for _, tc := range cases {
		parsed := parseReleaseName(tc.raw)
		quality := qualityFromName(parsed)
		if parsed.Season != tc.season || parsed.Episode != tc.ep || parsed.Year != tc.year {
			t.Fatalf("%s parsed %+v", tc.raw, parsed)
		}
		if quality.ID != tc.qual {
			t.Fatalf("%s quality %+v, want id %d", tc.raw, quality, tc.qual)
		}
	}
}

func TestEvaluateReleaseHonorsLimits(t *testing.T) {
	item := CatalogItem{ID: "movie:1", MediaType: "movie", TMDBID: 1, Title: "Film", Year: 2020}
	profile := profileFor("hd-720p")
	lib := &librarySnapshot{movies: map[int64]bool{}, series: map[int64]map[int]int{}, byTVDB: map[int64]map[int]int{}}
	base := Release{
		Title: "Film.2020.1080p.WEB-DL.x264-GRP", Hash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Size: 2 << 30, Seeders: 10, Quality: qualityFor(3), Parsed: parseReleaseName("Film.2020.1080p.WEB-DL.x264-GRP"),
	}
	if got := evaluateRelease(base, item, profile, lib, rrLimits{MaxResolution: 720, MinSeeders: 1}); got.Rejected == "" {
		t.Fatal("1080p should be rejected by a 720p cap")
	}
	hd := base
	hd.Quality = qualityFor(5)
	hd.Parsed = parseReleaseName("Film.2020.720p.WEB-DL.x264-GRP")
	if got := evaluateRelease(hd, item, profile, lib, rrLimits{MaxResolution: 720, MinSeeders: 1}); got.Rejected != "" {
		t.Fatalf("720p should pass: %s", got.Rejected)
	}
	big := hd
	big.Size = 6 << 30
	if got := evaluateRelease(big, item, profile, lib, rrLimits{MovieMaxBytes: 5 << 30, MinSeeders: 1}); got.Rejected == "" {
		t.Fatal("6 GB movie should be rejected by a 5 GB cap")
	}
}

func TestEvaluateReleaseRejectsDisallowedLanguage(t *testing.T) {
	item := CatalogItem{ID: "movie:1", MediaType: "movie", TMDBID: 1, Title: "Film", Year: 2020}
	profile := profileFor("hd-720p")
	lib := &librarySnapshot{movies: map[int64]bool{}, series: map[int64]map[int]int{}, byTVDB: map[int64]map[int]int{}}
	rel := Release{
		Title: "Film.2020.720p.RUS.WEB-DL.x264-GRP", Hash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Size: 2 << 30, Seeders: 10, Quality: qualityFor(5), Parsed: parseReleaseName("Film.2020.720p.RUS.WEB-DL.x264-GRP"),
	}
	limits := rrLimits{MinSeeders: 1, Languages: map[string]bool{"en": true}}
	if got := evaluateRelease(rel, item, profile, lib, limits); got.Rejected == "" {
		t.Fatal("russian audio should be rejected when only English is allowed")
	}
	limits.Languages = map[string]bool{"en": true, "ru": true}
	if got := evaluateRelease(rel, item, profile, lib, limits); got.Rejected != "" {
		t.Fatalf("russian audio should pass when allowed: %s", got.Rejected)
	}
}

func TestLooksAdult(t *testing.T) {
	if !looksAdult("MomXXX 26 11 10 Kitana Lure And Emily Bright XXX", 0) {
		t.Fatal("XXX title not flagged")
	}
	if !looksAdult("Some Film", 6000) {
		t.Fatal("adult category not flagged")
	}
	if looksAdult("xXx.2002.720p.WEB-DL", 2000) {
		t.Fatal("the movie xXx must not be flagged")
	}
}

func TestProfileAllows(t *testing.T) {
	hd := profileFor("hd-1080p")
	if !hd.allows(7) || hd.allows(31) {
		t.Fatalf("hd-1080p allows 1080 bluray but not 2160 remux: %+v", hd)
	}
	ultra := profileFor("ultra-hd")
	if !ultra.allows(31) {
		t.Fatalf("ultra-hd should allow 2160 remux")
	}
}

func TestEvaluateReleaseRejectsWrongYearAndQuality(t *testing.T) {
	item := CatalogItem{ID: "movie:1", MediaType: "movie", TMDBID: 1, Title: "Film", Year: 2020}
	profile := profileFor("hd-1080p")
	lib := &librarySnapshot{movies: map[int64]bool{}, series: map[int64]map[int]int{}, byTVDB: map[int64]map[int]int{}}
	good := Release{Title: "Film.2020.1080p.WEB-DL.x264-GRP", Hash: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", Size: 4 << 30, Seeders: 10, Quality: qualityFor(3), Parsed: parseReleaseName("Film.2020.1080p.WEB-DL.x264-GRP")}
	if got := evaluateRelease(good, item, profile, lib, rrLimits{MinSeeders: 1}); got.Rejected != "" {
		t.Fatalf("good release rejected: %s", got.Rejected)
	}
	wrongYear := good
	wrongYear.Parsed.Year = 2010
	if got := evaluateRelease(wrongYear, item, profile, lib, rrLimits{MinSeeders: 1}); got.Rejected != "wrong year" {
		t.Fatalf("wrong year not rejected: %q", got.Rejected)
	}
	wrongQuality := good
	wrongQuality.Quality = qualityFor(31)
	if got := evaluateRelease(wrongQuality, item, profile, lib, rrLimits{MinSeeders: 1}); got.Rejected == "" {
		t.Fatal("2160p should be rejected by hd-1080p")
	}
}
