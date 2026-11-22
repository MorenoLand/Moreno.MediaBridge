package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// CatalogItem is one monitored movie or series.
type CatalogItem struct {
	ID          string          `json:"id"`
	MediaType   string          `json:"mediaType"`
	TMDBID      int64           `json:"tmdbId"`
	TVDBID      int64           `json:"tvdbId,omitempty"`
	IMDBID      string          `json:"imdbId,omitempty"`
	Title       string          `json:"title"`
	Year        int             `json:"year"`
	Overview    string          `json:"overview,omitempty"`
	Poster      string          `json:"poster,omitempty"`
	RootFolder  string          `json:"rootFolder"`
	ProfileID   string          `json:"profileId"`
	Monitored   bool            `json:"monitored"`
	Added       time.Time       `json:"added"`
	Seasons     []CatalogSeason `json:"seasons,omitempty"`
	FileQuality int             `json:"fileQuality,omitempty"`
	LastSearch  time.Time       `json:"lastSearch,omitempty"`
	LastImport  time.Time       `json:"lastImport,omitempty"`
	Source      string          `json:"source,omitempty"`
	Path        string          `json:"path,omitempty"`
}

// CatalogSeason carries per-season monitoring and the episode target.
type CatalogSeason struct {
	Number    int  `json:"seasonNumber"`
	Monitored bool `json:"monitored"`
	Episodes  int  `json:"episodeCount"`
	Aired     bool `json:"aired"`
}

// CatalogStore keeps the catalog in catalog.json.
type CatalogStore struct {
	mu    sync.Mutex
	path  string
	items []CatalogItem
}

func loadCatalogStore(path string) (*CatalogStore, error) {
	st := &CatalogStore{path: path}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &st.items); err != nil {
		return nil, fmt.Errorf("catalog.json: %w", err)
	}
	return st, nil
}

func (st *CatalogStore) saveLocked() error { return saveJSON(st.path, st.items) }

func (st *CatalogStore) List() []CatalogItem {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make([]CatalogItem, len(st.items))
	copy(out, st.items)
	return out
}

func (st *CatalogStore) Get(id string) (CatalogItem, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, item := range st.items {
		if item.ID == id {
			return item, true
		}
	}
	return CatalogItem{}, false
}

func (st *CatalogStore) Upsert(item CatalogItem) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	for i := range st.items {
		if st.items[i].ID == item.ID {
			st.items[i] = item
			return st.saveLocked()
		}
	}
	st.items = append(st.items, item)
	return st.saveLocked()
}

func (st *CatalogStore) Update(id string, fn func(*CatalogItem)) (CatalogItem, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for i := range st.items {
		if st.items[i].ID != id {
			continue
		}
		fn(&st.items[i])
		_ = st.saveLocked()
		return st.items[i], true
	}
	return CatalogItem{}, false
}

func (st *CatalogStore) Remove(id string) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	for i := range st.items {
		if st.items[i].ID == id {
			st.items = append(st.items[:i], st.items[i+1:]...)
			return st.saveLocked()
		}
	}
	return nil
}

func (st *CatalogStore) Count() int {
	st.mu.Lock()
	defer st.mu.Unlock()
	return len(st.items)
}

// tmdbDetails is the subset of a movie/series document the catalog needs.
type tmdbDetails struct {
	ID             int64   `json:"id"`
	Title          string  `json:"title"`
	Name           string  `json:"name"`
	Overview       string  `json:"overview"`
	PosterPath     string  `json:"poster_path"`
	BackdropPath   string  `json:"backdrop_path"`
	ReleaseDate    string  `json:"release_date"`
	FirstAirDate   string  `json:"first_air_date"`
	Tagline        string  `json:"tagline"`
	Status         string  `json:"status"`
	VoteAverage    float64 `json:"vote_average"`
	VoteCount      int     `json:"vote_count"`
	Runtime        int     `json:"runtime"`
	EpisodeRuntime []int   `json:"episode_run_time"`
	Genres         []struct {
		Name string `json:"name"`
	} `json:"genres"`
	Networks []struct {
		Name string `json:"name"`
	} `json:"networks"`
	ProductionCompanies []struct {
		Name string `json:"name"`
	} `json:"production_companies"`
	NumberOfSeasons  int    `json:"number_of_seasons"`
	NumberOfEpisodes int    `json:"number_of_episodes"`
	LastAirDate      string `json:"last_air_date"`
	OriginalLanguage string `json:"original_language"`
	Homepage         string `json:"homepage"`
	Credits          struct {
		Cast []struct {
			ID          int64  `json:"id"`
			Name        string `json:"name"`
			Character   string `json:"character"`
			ProfilePath string `json:"profile_path"`
		} `json:"cast"`
	} `json:"credits"`
	Recommendations struct {
		Results []tmdbSearchResult `json:"results"`
	} `json:"recommendations"`
	ExternalIDs struct {
		IMDB string `json:"imdb_id"`
		TVDB int64  `json:"tvdb_id"`
	} `json:"external_ids"`
	Seasons []struct {
		SeasonNumber int    `json:"season_number"`
		EpisodeCount int    `json:"episode_count"`
		AirDate      string `json:"air_date"`
	} `json:"seasons"`
}

func tmdbYear(date string) int {
	if len(date) < 4 {
		return 0
	}
	year, _ := strconv.Atoi(date[:4])
	return year
}

func (t *TMDBClient) Details(ctx context.Context, mediaType string, id int64) (CatalogItem, error) {
	endpoint := "movie"
	if mediaType == "tv" {
		endpoint = "tv"
	}
	var doc tmdbDetails
	path := fmt.Sprintf("/%s/%d?append_to_response=external_ids", endpoint, id)
	if err := t.getJSON(ctx, path, &doc); err != nil {
		return CatalogItem{}, err
	}
	title := doc.Title
	date := doc.ReleaseDate
	if mediaType == "tv" {
		title = doc.Name
		date = doc.FirstAirDate
	}
	if strings.TrimSpace(title) == "" {
		return CatalogItem{}, errors.New("tmdb returned no title")
	}
	item := CatalogItem{
		ID: fmt.Sprintf("%s:%d", mediaType, id), MediaType: mediaType, TMDBID: id,
		TVDBID: doc.ExternalIDs.TVDB, IMDBID: doc.ExternalIDs.IMDB,
		Title: title, Year: tmdbYear(date), Overview: doc.Overview,
		Poster: PosterURL(doc.PosterPath, "w342"), Monitored: true, Added: time.Now().UTC(),
	}
	if mediaType == "tv" {
		now := time.Now()
		for _, season := range doc.Seasons {
			if season.SeasonNumber == 0 {
				continue
			}
			aired := true
			if len(season.AirDate) >= 10 {
				if air, err := time.Parse("2006-01-02", season.AirDate[:10]); err == nil && air.After(now) {
					aired = false
				}
			}
			item.Seasons = append(item.Seasons, CatalogSeason{
				Number: season.SeasonNumber, Monitored: aired, Episodes: season.EpisodeCount, Aired: aired,
			})
		}
	}
	return item, nil
}

// librarySnapshot is what Jellyfin already holds, keyed by provider id.
type librarySnapshot struct {
	movies     map[int64]bool
	movieNames map[string]bool
	series     map[int64]map[int]int
	byTVDB     map[int64]map[int]int
	byName     map[string]map[int]int
	at         time.Time
}

func (s *server) jellyfinLibrary(ctx context.Context) (*librarySnapshot, error) {
	s.libMu.Lock()
	defer s.libMu.Unlock()
	if s.libSnap != nil && time.Since(s.libSnap.at) < time.Minute {
		return s.libSnap, nil
	}
	key := strings.TrimSpace(s.cfg.Jellyfin.APIKey)
	if key == "" {
		return &librarySnapshot{
			movies: map[int64]bool{}, movieNames: map[string]bool{},
			series: map[int64]map[int]int{}, byTVDB: map[int64]map[int]int{}, byName: map[string]map[int]int{},
			at: time.Now(),
		}, nil
	}
	base := strings.TrimRight(s.cfg.Jellyfin.URL, "/")
	u := base + "/Items?Recursive=true&IncludeItemTypes=Movie,Series,Episode&Fields=ProviderIds,ParentIndexNumber,IndexNumber,PremiereDate,ProductionYear&api_key=" + key
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Emby-Token", key)
	resp, err := s.jellyfin.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("jellyfin: %s", resp.Status)
	}
	var reply struct {
		Items []struct {
			ID          string            `json:"Id"`
			Name        string            `json:"Name"`
			Type        string            `json:"Type"`
			Year        int               `json:"ProductionYear"`
			ParentIndex int               `json:"ParentIndexNumber"`
			ProviderIDs map[string]string `json:"ProviderIds"`
			SeriesID    string            `json:"SeriesId"`
		} `json:"Items"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&reply); err != nil {
		return nil, err
	}
	snap := &librarySnapshot{
		movies:     map[int64]bool{},
		movieNames: map[string]bool{},
		series:     map[int64]map[int]int{},
		byTVDB:     map[int64]map[int]int{},
		byName:     map[string]map[int]int{},
		at:         time.Now(),
	}
	seriesTmdb := map[string]int64{}
	seriesTvdb := map[string]int64{}
	seriesName := map[string]string{}
	for _, item := range reply.Items {
		tmdb, _ := strconv.ParseInt(item.ProviderIDs["Tmdb"], 10, 64)
		tvdb, _ := strconv.ParseInt(item.ProviderIDs["Tvdb"], 10, 64)
		switch item.Type {
		case "Movie":
			if tmdb > 0 {
				snap.movies[tmdb] = true
			}
			snap.movieNames[libraryNameKey(item.Name, item.Year)] = true
		case "Series":
			if tmdb > 0 {
				seriesTmdb[item.ID] = tmdb
			}
			if tvdb > 0 {
				seriesTvdb[item.ID] = tvdb
			}
			seriesName[item.ID] = libraryNameKey(item.Name, item.Year)
		}
	}
	for _, item := range reply.Items {
		if item.Type != "Episode" {
			continue
		}
		if tmdb, ok := seriesTmdb[item.SeriesID]; ok {
			if snap.series[tmdb] == nil {
				snap.series[tmdb] = map[int]int{}
			}
			snap.series[tmdb][item.ParentIndex]++
		}
		if tvdb, ok := seriesTvdb[item.SeriesID]; ok {
			if snap.byTVDB[tvdb] == nil {
				snap.byTVDB[tvdb] = map[int]int{}
			}
			snap.byTVDB[tvdb][item.ParentIndex]++
		}
		if key, ok := seriesName[item.SeriesID]; ok {
			if snap.byName[key] == nil {
				snap.byName[key] = map[int]int{}
			}
			snap.byName[key][item.ParentIndex]++
		}
	}
	s.libSnap = snap
	return snap, nil
}

func libraryNameKey(name string, year int) string {
	return normTitle(name) + ":" + strconv.Itoa(year)
}

func (snap *librarySnapshot) hasMovie(item CatalogItem) bool {
	if snap == nil {
		return false
	}
	if item.TMDBID > 0 && snap.movies[item.TMDBID] {
		return true
	}
	return snap.movieNames[libraryNameKey(item.Title, item.Year)]
}

func (snap *librarySnapshot) seasons(item CatalogItem) map[int]int {
	if snap == nil {
		return nil
	}
	if item.TMDBID > 0 {
		if seasons, ok := snap.series[item.TMDBID]; ok {
			return seasons
		}
	}
	if item.TVDBID > 0 {
		if seasons, ok := snap.byTVDB[item.TVDBID]; ok {
			return seasons
		}
	}
	return snap.byName[libraryNameKey(item.Title, item.Year)]
}
