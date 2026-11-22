package app

import (
	"fmt"
	"strings"
)

// rrLimits is the hard cap applied on top of the quality profile.
type rrLimits struct {
	MaxResolution int
	MovieMaxBytes int64
	TVMaxBytes    int64
	MinSeeders    int
	Languages     map[string]bool
	AllowMulti    bool
	BlockAdult    bool
}

func (s *server) rrLimits() rrLimits {
	limits := rrLimits{
		MaxResolution: s.cfg.RR.MaxResolution,
		MinSeeders:    s.cfg.RR.MinSeeders,
		AllowMulti:    s.cfg.RR.AllowMultiAudio,
		BlockAdult:    s.cfg.RR.BlockAdult,
		Languages:     map[string]bool{},
	}
	for _, code := range s.cfg.RR.AllowedLanguages {
		if code = strings.ToLower(strings.TrimSpace(code)); code != "" {
			limits.Languages[code] = true
		}
	}
	if limits.MinSeeders <= 0 {
		limits.MinSeeders = 1
	}
	if s.cfg.RR.MovieMaxSizeGB > 0 {
		limits.MovieMaxBytes = int64(s.cfg.RR.MovieMaxSizeGB * (1 << 30))
	}
	if s.cfg.RR.TVMaxSizeGB > 0 {
		limits.TVMaxBytes = int64(s.cfg.RR.TVMaxSizeGB * (1 << 30))
	}
	return limits
}

// evaluateRelease marks a release rejected or leaves it clean when acceptable.
func evaluateRelease(rel Release, item CatalogItem, profile QualityProfile, lib *librarySnapshot, limits rrLimits) Release {
	rel.Rejected = ""
	reject := func(reason string) Release {
		rel.Rejected = reason
		return rel
	}
	if strings.TrimSpace(rel.Title) == "" || rel.Hash == "" {
		return reject("missing title or hash")
	}
	if rel.Quality.ID == 0 {
		return reject("unknown quality")
	}
	if !profile.allows(rel.Quality.ID) {
		return reject(fmt.Sprintf("%s is not allowed by the %s profile", rel.Quality.Name, profile.Name))
	}
	if limits.BlockAdult && looksAdult(rel.Title, rel.Category) {
		return reject("adult or XXX release")
	}
	if limits.MaxResolution > 0 && rel.Quality.Resolution > limits.MaxResolution {
		return reject(fmt.Sprintf("%dp is above the %dp cap", rel.Quality.Resolution, limits.MaxResolution))
	}
	if len(limits.Languages) > 0 && !limits.Languages["any"] {
		for _, code := range releaseLanguages(rel.Title) {
			if code == "multi" {
				if !limits.AllowMulti {
					return reject("multi-audio release")
				}
				continue
			}
			if !limits.Languages[code] {
				return reject(fmt.Sprintf("%s audio is not allowed", code))
			}
		}
	}
	if rel.Size > 0 && rel.Size < 50<<20 {
		return reject("smaller than 50 MB")
	}
	if rel.Size > 60<<30 {
		return reject("larger than 60 GB")
	}
	maxBytes := limits.TVMaxBytes
	if item.MediaType == "movie" {
		maxBytes = limits.MovieMaxBytes
	}
	if maxBytes > 0 && rel.Size > maxBytes {
		return reject(fmt.Sprintf("larger than the %.1f GB cap", float64(maxBytes)/(1<<30)))
	}
	if rel.Seeders < limits.MinSeeders {
		return reject(fmt.Sprintf("fewer than %d seeders", limits.MinSeeders))
	}
	parsed := rel.Parsed
	if parsed.Year > 0 && item.Year > 0 && parsed.Year != item.Year && parsed.Year != item.Year+1 && parsed.Year != item.Year-1 {
		return reject("wrong year")
	}
	if item.MediaType == "movie" {
		if lib.hasMovie(item) {
			return reject("already in the library")
		}
		if item.FileQuality > 0 && rel.Quality.Rank <= qualityFor(item.FileQuality).Rank {
			return reject("not an upgrade")
		}
		return rel
	}
	if parsed.Season == 0 {
		return reject("no season found in the name")
	}
	if len(item.Seasons) > 0 {
		monitored := false
		target := 0
		for _, season := range item.Seasons {
			if season.Number == parsed.Season {
				monitored = season.Monitored
				target = season.Episodes
				break
			}
		}
		if !monitored {
			return reject("season is not monitored")
		}
		if lib != nil {
			have := lib.seasons(item)[parsed.Season]
			if target > 0 && have >= target && parsed.Episode == 0 {
				return reject("season is already complete")
			}
		}
	}
	if parsed.Episode > 0 && rel.Seeders == 0 {
		return reject("no seeders")
	}
	return rel
}

// pickRelease returns the best acceptable release, preferring season packs.
func pickRelease(list []Release, preferPack bool) (Release, bool) {
	var best Release
	found := false
	for _, rel := range list {
		if rel.Rejected != "" {
			continue
		}
		if preferPack && rel.Parsed.Episode > 0 {
			continue
		}
		if !found || betterRelease(rel, best) {
			best, found = rel, true
		}
	}
	return best, found
}

func betterRelease(a, b Release) bool {
	if a.Quality.Rank != b.Quality.Rank {
		return a.Quality.Rank > b.Quality.Rank
	}
	if a.Seeders != b.Seeders {
		return a.Seeders > b.Seeders
	}
	return a.Size > b.Size
}

// wantedSeasons lists monitored seasons whose Jellyfin episode count is below
// the TMDB target.
func wantedSeasons(item CatalogItem, have map[int]int) []CatalogSeason {
	var out []CatalogSeason
	for _, season := range item.Seasons {
		if !season.Monitored || !season.Aired || season.Episodes == 0 {
			continue
		}
		if have[season.Number] >= season.Episodes {
			continue
		}
		out = append(out, season)
	}
	return out
}
