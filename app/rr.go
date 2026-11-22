package app

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Quality is one rung on the release ladder. IDs follow Radarr's so a migrated
// catalog keeps meaning if the arrs come back.
type Quality struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	Resolution int    `json:"resolution"`
	Rank       int    `json:"rank"`
}

var qualityLadder = []Quality{
	{1, "SDTV", "sdtv", 480, 10},
	{8, "WEBDL-480p", "webdl", 480, 20},
	{12, "WEBRip-480p", "webrip", 480, 21},
	{20, "Bluray-480p", "bluray", 480, 22},
	{2, "DVD", "dvd", 480, 25},
	{4, "HDTV-720p", "hdtv", 720, 30},
	{5, "WEBDL-720p", "webdl", 720, 40},
	{14, "WEBRip-720p", "webrip", 720, 41},
	{6, "Bluray-720p", "bluray", 720, 42},
	{9, "HDTV-1080p", "hdtv", 1080, 50},
	{3, "WEBDL-1080p", "webdl", 1080, 60},
	{15, "WEBRip-1080p", "webrip", 1080, 61},
	{7, "Bluray-1080p", "bluray", 1080, 62},
	{30, "Remux-1080p", "remux", 1080, 70},
	{16, "HDTV-2160p", "hdtv", 2160, 80},
	{18, "WEBDL-2160p", "webdl", 2160, 90},
	{17, "WEBRip-2160p", "webrip", 2160, 91},
	{19, "Bluray-2160p", "bluray", 2160, 92},
	{31, "Remux-2160p", "remux", 2160, 100},
}

var qualityByID = func() map[int]Quality {
	m := make(map[int]Quality, len(qualityLadder))
	for _, q := range qualityLadder {
		m[q.ID] = q
	}
	return m
}()

func qualityFor(id int) Quality {
	if q, ok := qualityByID[id]; ok {
		return q
	}
	return Quality{ID: 0, Name: "Unknown", Rank: 0}
}

// QualityProfile is the allowed set and the point where upgrades stop.
type QualityProfile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Allowed  []int  `json:"allowed"`
	Cutoff   int    `json:"cutoff"`
	Upgrades bool   `json:"upgrades"`
}

var qualityProfiles = []QualityProfile{
	{ID: "any", Name: "Any", Allowed: qualityIDs(), Cutoff: 31, Upgrades: true},
	{ID: "sd", Name: "SD", Allowed: []int{1, 8, 12, 20, 2}, Cutoff: 2, Upgrades: true},
	{ID: "hd-720p", Name: "HD-720p", Allowed: []int{4, 5, 14, 6, 9, 3, 15, 7}, Cutoff: 7, Upgrades: true},
	{ID: "hd-1080p", Name: "HD-1080p", Allowed: []int{9, 3, 15, 7, 30}, Cutoff: 30, Upgrades: true},
	{ID: "ultra-hd", Name: "Ultra-HD", Allowed: []int{9, 3, 15, 7, 30, 16, 18, 17, 19, 31}, Cutoff: 31, Upgrades: true},
}

func qualityIDs() []int {
	ids := make([]int, 0, len(qualityLadder))
	for _, q := range qualityLadder {
		ids = append(ids, q.ID)
	}
	return ids
}

func profileFor(id string) QualityProfile {
	for _, p := range qualityProfiles {
		if p.ID == id {
			return p
		}
	}
	return qualityProfiles[3]
}

func (p QualityProfile) allows(id int) bool {
	for _, allowed := range p.Allowed {
		if allowed == id {
			return true
		}
	}
	return false
}

// Release is one normalized search result from any indexer.
type Release struct {
	Title       string     `json:"title"`
	Hash        string     `json:"hash"`
	Magnet      string     `json:"magnet,omitempty"`
	DownloadURL string     `json:"downloadUrl,omitempty"`
	Size        int64      `json:"size"`
	Seeders     int        `json:"seeders"`
	Leechers    int        `json:"leechers"`
	IndexerID   string     `json:"indexerId"`
	Indexer     string     `json:"indexer"`
	Category    int        `json:"category"`
	PublishDate string     `json:"publishDate,omitempty"`
	Quality     Quality    `json:"quality"`
	Rejected    string     `json:"rejected,omitempty"`
	Parsed      ParsedName `json:"parsed"`
}

// ParsedName is what can be read out of a release title.
type ParsedName struct {
	Title      string `json:"title"`
	Year       int    `json:"year"`
	Season     int    `json:"season"`
	Episode    int    `json:"episode"`
	EpisodeEnd int    `json:"episodeEnd,omitempty"`
	Resolution int    `json:"resolution"`
	Source     string `json:"source"`
	Codec      string `json:"codec"`
	Group      string `json:"group"`
	Proper     bool   `json:"proper"`
	Repack     bool   `json:"repack"`
	Extended   bool   `json:"extended"`
}

var (
	rrSeasonEpRE = regexp.MustCompile(`(?i)\bS(\d{1,3})E(\d{1,4})(?:E(\d{1,4}))?\b`)
	rrSeasonRE   = regexp.MustCompile(`(?i)\bS(\d{1,3})\b`)
	rrCrossRE    = regexp.MustCompile(`(?i)\b(\d{1,2})x(\d{1,4})\b`)
	rrAbsoluteRE = regexp.MustCompile(`(?i)\s-\s(\d{1,4})(?:v\d)?(?:\s|\[|$)`)
	rrYearRE     = regexp.MustCompile(`\b(19\d{2}|20\d{2})\b`)
	rrResRE      = regexp.MustCompile(`(?i)\b(2160p|4k|1080p|720p|576p|480p)\b`)
	rrGroupRE    = regexp.MustCompile(`-([A-Za-z0-9][A-Za-z0-9._-]{1,})$`)
	rrCodecRE    = regexp.MustCompile(`(?i)\b(x264|x265|h\.?264|h\.?265|hevc|av1|xvid|divx)\b`)
	rrStripRE    = regexp.MustCompile(`(?i)[\._]+`)
	rrJunkRE     = regexp.MustCompile(`(?i)\b(proper|repack|real|extended|uncut|imax|remastered|limited|internal|dubbed|subbed|multi|complete)\b`)
)

// parseReleaseName pulls quality, season, and title hints out of a scene name.
func parseReleaseName(raw string) ParsedName {
	name := strings.TrimSpace(raw)
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	for _, ext := range []string{".mkv", ".mp4", ".avi", ".torrent"} {
		if strings.HasSuffix(strings.ToLower(name), ext) {
			name = name[:len(name)-len(ext)]
		}
	}
	p := ParsedName{Title: cleanName(strings.TrimSpace(rrStripRE.ReplaceAllString(name, " ")))}
	if m := rrSeasonEpRE.FindStringSubmatch(name); m != nil {
		p.Season, _ = strconv.Atoi(m[1])
		p.Episode, _ = strconv.Atoi(m[2])
		if m[3] != "" {
			p.EpisodeEnd, _ = strconv.Atoi(m[3])
		}
	} else if m := rrCrossRE.FindStringSubmatch(name); m != nil {
		p.Season, _ = strconv.Atoi(m[1])
		p.Episode, _ = strconv.Atoi(m[2])
	} else if m := rrSeasonRE.FindStringSubmatch(name); m != nil {
		p.Season, _ = strconv.Atoi(m[1])
	} else if m := rrAbsoluteRE.FindStringSubmatch(name); m != nil {
		p.Episode, _ = strconv.Atoi(m[1])
	}
	if m := rrYearRE.FindStringSubmatch(name); m != nil {
		p.Year, _ = strconv.Atoi(m[1])
	}
	if m := rrResRE.FindStringSubmatch(name); m != nil {
		switch strings.ToLower(m[1]) {
		case "2160p", "4k":
			p.Resolution = 2160
		case "1080p":
			p.Resolution = 1080
		case "720p":
			p.Resolution = 720
		case "576p":
			p.Resolution = 576
		case "480p":
			p.Resolution = 480
		}
	}
	lower := strings.ToLower(name)
	switch {
	case strings.Contains(lower, "remux"):
		p.Source = "remux"
	case strings.Contains(lower, "bluray"), strings.Contains(lower, "blu-ray"), strings.Contains(lower, "bdrip"), strings.Contains(lower, "brrip"):
		p.Source = "bluray"
	case strings.Contains(lower, "web-dl"), strings.Contains(lower, "webdl"):
		p.Source = "webdl"
	case strings.Contains(lower, "webrip"), strings.Contains(lower, "web rip"):
		p.Source = "webrip"
	case strings.Contains(lower, "web"):
		p.Source = "webdl"
	case strings.Contains(lower, "hdtv"):
		p.Source = "hdtv"
	case strings.Contains(lower, "dvdrip"), strings.Contains(lower, "dvd"):
		p.Source = "dvd"
	case strings.Contains(lower, "xvid"), strings.Contains(lower, "divx"):
		p.Source = "sdtv"
	}
	if m := rrCodecRE.FindStringSubmatch(name); m != nil {
		p.Codec = strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(m[1], ".", ""), "h264", "x264"))
		p.Codec = strings.ReplaceAll(p.Codec, "h265", "x265")
		p.Codec = strings.ReplaceAll(p.Codec, "hevc", "x265")
	}
	if m := rrGroupRE.FindStringSubmatch(name); m != nil {
		p.Group = strings.TrimSpace(m[1])
	}
	lowerJunk := strings.ToLower(name)
	p.Proper = strings.Contains(lowerJunk, "proper")
	p.Repack = strings.Contains(lowerJunk, "repack")
	p.Extended = strings.Contains(lowerJunk, "extended") || strings.Contains(lowerJunk, "uncut") || strings.Contains(lowerJunk, "imax")
	return p
}

// qualityFromName maps a parsed release onto the ladder.
func qualityFromName(p ParsedName) Quality {
	source := p.Source
	switch p.Resolution {
	case 2160:
		switch source {
		case "remux":
			return qualityFor(31)
		case "bluray":
			return qualityFor(19)
		case "webdl":
			return qualityFor(18)
		case "webrip":
			return qualityFor(17)
		default:
			return qualityFor(16)
		}
	case 1080:
		switch source {
		case "remux":
			return qualityFor(30)
		case "bluray":
			return qualityFor(7)
		case "webdl":
			return qualityFor(3)
		case "webrip":
			return qualityFor(15)
		default:
			return qualityFor(9)
		}
	case 720:
		switch source {
		case "bluray":
			return qualityFor(6)
		case "webdl":
			return qualityFor(5)
		case "webrip":
			return qualityFor(14)
		default:
			return qualityFor(4)
		}
	case 480, 576:
		switch source {
		case "bluray":
			return qualityFor(20)
		case "webdl":
			return qualityFor(8)
		case "webrip":
			return qualityFor(12)
		case "dvd":
			return qualityFor(2)
		default:
			return qualityFor(1)
		}
	}
	if source == "dvd" {
		return qualityFor(2)
	}
	if source == "sdtv" {
		return qualityFor(1)
	}
	return qualityFor(0)
}

// sortReleases orders best-first by seeders, then size, then quality.
func sortReleases(list []Release) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Seeders != b.Seeders {
			return a.Seeders > b.Seeders
		}
		if a.Quality.Rank != b.Quality.Rank {
			return a.Quality.Rank > b.Quality.Rank
		}
		return a.Size > b.Size
	})
}
