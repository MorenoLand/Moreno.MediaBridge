package app

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// nativeProfile maps an arr profile name onto the built-in ladder.
func nativeProfile(name string) string {
	lower := strings.ToLower(strings.TrimSpace(name))
	switch {
	case strings.Contains(lower, "ultra"), strings.Contains(lower, "2160"), strings.Contains(lower, "4k"):
		return "ultra-hd"
	case strings.Contains(lower, "720") && strings.Contains(lower, "1080"):
		return "hd-720p"
	case strings.Contains(lower, "1080"):
		return "hd-1080p"
	case strings.Contains(lower, "720"):
		return "hd-720p"
	case strings.Contains(lower, "sd"):
		return "sd"
	}
	return "any"
}

// importFromArrs copies the Radarr/Sonarr catalogs into catalog.json once.
func (s *server) importFromArrs(ctx context.Context) (int, int, error) {
	movies, series := 0, 0
	if client := s.arrs.radarr; client != nil && client.enabled() {
		var profiles []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		}
		_ = client.get(ctx, "/qualityprofile", nil, &profiles)
		profileName := map[int]string{}
		for _, p := range profiles {
			profileName[p.ID] = p.Name
		}
		var rows []struct {
			ID         int    `json:"id"`
			Title      string `json:"title"`
			Year       int    `json:"year"`
			TMDBID     int64  `json:"tmdbId"`
			IMDBID     string `json:"imdbId"`
			Monitored  bool   `json:"monitored"`
			HasFile    bool   `json:"hasFile"`
			Path       string `json:"path"`
			RootFolder string `json:"rootFolderPath"`
			ProfileID  int    `json:"qualityProfileId"`
			Images     []struct {
				CoverType string `json:"coverType"`
				URL       string `json:"url"`
				RemoteURL string `json:"remoteUrl"`
			} `json:"images"`
			MovieFile struct {
				Quality struct {
					Quality struct {
						ID   int    `json:"id"`
						Name string `json:"name"`
					} `json:"quality"`
				} `json:"quality"`
			} `json:"movieFile"`
		}
		if err := client.get(ctx, "/movie", nil, &rows); err != nil {
			return 0, 0, err
		}
		for _, row := range rows {
			if row.TMDBID <= 0 || strings.TrimSpace(row.Title) == "" {
				continue
			}
			item := CatalogItem{
				ID: "movie:" + strconv.FormatInt(row.TMDBID, 10), MediaType: "movie", TMDBID: row.TMDBID,
				IMDBID: row.IMDBID, Title: row.Title, Year: row.Year, Monitored: row.Monitored,
				RootFolder: row.RootFolder, Path: row.Path, Added: time.Now().UTC(), Source: "radarr",
				ProfileID: nativeProfile(profileName[row.ProfileID]),
			}
			if item.RootFolder == "" {
				item.RootFolder = s.cfg.Library.Movies
			}
			if row.MovieFile.Quality.Quality.ID > 0 {
				item.FileQuality = row.MovieFile.Quality.Quality.ID
			}
			for _, image := range row.Images {
				if strings.EqualFold(image.CoverType, "poster") {
					if image.RemoteURL != "" {
						item.Poster = image.RemoteURL
					} else {
						item.Poster = image.URL
					}
					break
				}
			}
			if err := s.catalog.Upsert(item); err == nil {
				movies++
			}
		}
	}
	if client := s.arrs.sonarr; client != nil && client.enabled() {
		var profiles []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		}
		_ = client.get(ctx, "/qualityprofile", nil, &profiles)
		profileName := map[int]string{}
		for _, p := range profiles {
			profileName[p.ID] = p.Name
		}
		var rows []struct {
			ID         int    `json:"id"`
			Title      string `json:"title"`
			Year       int    `json:"year"`
			TVDBID     int64  `json:"tvdbId"`
			TMDBID     int64  `json:"tmdbId"`
			IMDBID     string `json:"imdbId"`
			Monitored  bool   `json:"monitored"`
			Path       string `json:"path"`
			RootFolder string `json:"rootFolderPath"`
			ProfileID  int    `json:"qualityProfileId"`
			Images     []struct {
				CoverType string `json:"coverType"`
				URL       string `json:"url"`
				RemoteURL string `json:"remoteUrl"`
			} `json:"images"`
			Seasons []struct {
				SeasonNumber int  `json:"seasonNumber"`
				Monitored    bool `json:"monitored"`
				Statistics   struct {
					EpisodeCount      int `json:"episodeCount"`
					TotalEpisodeCount int `json:"totalEpisodeCount"`
				} `json:"statistics"`
			} `json:"seasons"`
		}
		if err := client.get(ctx, "/series", nil, &rows); err != nil {
			return movies, series, err
		}
		for _, row := range rows {
			if row.TVDBID <= 0 && row.TMDBID <= 0 {
				continue
			}
			id := row.TMDBID
			if id <= 0 {
				id = row.TVDBID
			}
			item := CatalogItem{
				ID: "tv:" + strconv.FormatInt(id, 10), MediaType: "tv", TMDBID: row.TMDBID, TVDBID: row.TVDBID,
				IMDBID: row.IMDBID, Title: row.Title, Year: row.Year, Monitored: row.Monitored,
				RootFolder: row.RootFolder, Path: row.Path, Added: time.Now().UTC(), Source: "sonarr",
				ProfileID: nativeProfile(profileName[row.ProfileID]),
			}
			if item.RootFolder == "" {
				item.RootFolder = s.cfg.Library.TV
			}
			for _, image := range row.Images {
				if strings.EqualFold(image.CoverType, "poster") {
					if image.RemoteURL != "" {
						item.Poster = image.RemoteURL
					} else {
						item.Poster = image.URL
					}
					break
				}
			}
			for _, season := range row.Seasons {
				if season.SeasonNumber == 0 {
					continue
				}
				item.Seasons = append(item.Seasons, CatalogSeason{
					Number: season.SeasonNumber, Monitored: season.Monitored,
					Episodes: season.Statistics.TotalEpisodeCount, Aired: true,
				})
			}
			if err := s.catalog.Upsert(item); err == nil {
				series++
			}
		}
	}
	return movies, series, nil
}

func (s *server) handleRRImportArrs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	movies, series, err := s.importFromArrs(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error(), "movies": movies, "series": series})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"movies": movies, "series": series})
}
