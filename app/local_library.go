package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// localCopy is one item in our own Jellyfin library, used to tell the remote
// browser what is already here before it queues a download.
type localCopy struct {
	ID        string
	Name      string
	Type      string
	Year      int
	Size      int64
	Providers map[string]string
}

type localLibrary struct {
	at         time.Time
	token      string
	byProvider map[string]localCopy
	byName     map[string]localCopy
	byNameOnly map[string]localCopy
	seriesSize map[string]int64
	seasonSize map[string]map[int]int64
	episodes   map[string]localCopy
}

var (
	localMu    sync.Mutex
	localCache = map[string]*localLibrary{}
)

func localProviderKey(kind, key, value string) string {
	return strings.ToLower(kind) + "|" + strings.ToLower(key) + "|" + strings.ToLower(value)
}

func localNameKey(kind, name string, year int) string {
	return strings.ToLower(kind) + "|" + strings.ToLower(strings.TrimSpace(name)) + "|" + strconv.Itoa(year)
}

func (s *server) localLibraryFor(ctx context.Context, sess Session) *localLibrary {
	token := sess.JellyfinToken
	if token == "" {
		token = s.cfg.Jellyfin.APIKey
	}
	if token == "" || sess.JellyfinUserID == "" {
		return nil
	}
	key := sess.JellyfinUserID
	localMu.Lock()
	if hit, ok := localCache[key]; ok && hit.token == token && time.Since(hit.at) < 3*time.Minute {
		localMu.Unlock()
		return hit
	}
	localMu.Unlock()

	u := strings.TrimRight(s.cfg.Jellyfin.URL, "/") + "/Users/" + url.PathEscape(sess.JellyfinUserID) +
		"/Items?Recursive=true&IncludeItemTypes=Movie,Series,Episode&Fields=ProviderIds,MediaSources,SeriesId,SeasonId&Limit=10000&EnableTotalRecordCount=false"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Authorization", `MediaBrowser Token="`+token+`"`)
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	var reply struct {
		Items []struct {
			ID                string            `json:"Id"`
			Name              string            `json:"Name"`
			Type              string            `json:"Type"`
			ProductionYear    int               `json:"ProductionYear"`
			SeriesID          string            `json:"SeriesId"`
			SeasonID          string            `json:"SeasonId"`
			IndexNumber       int               `json:"IndexNumber"`
			ParentIndexNumber int               `json:"ParentIndexNumber"`
			ProviderIds       map[string]string `json:"ProviderIds"`
			MediaSources      []struct {
				Size int64 `json:"Size"`
			} `json:"MediaSources"`
		} `json:"Items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		return nil
	}

	lib := &localLibrary{
		at: time.Now(), token: token,
		byProvider: map[string]localCopy{},
		byName:     map[string]localCopy{},
		byNameOnly: map[string]localCopy{},
		seriesSize: map[string]int64{},
		seasonSize: map[string]map[int]int64{},
		episodes:   map[string]localCopy{},
	}
	for _, item := range reply.Items {
		var size int64
		for _, source := range item.MediaSources {
			size += source.Size
		}
		copy := localCopy{ID: item.ID, Name: item.Name, Type: item.Type, Year: item.ProductionYear, Size: size, Providers: item.ProviderIds}
		switch item.Type {
		case "Movie", "Series":
			for provider, value := range item.ProviderIds {
				lib.byProvider[localProviderKey(item.Type, provider, value)] = copy
			}
			lib.byName[localNameKey(item.Type, item.Name, item.ProductionYear)] = copy
			lib.byNameOnly[strings.ToLower(item.Type)+"|"+strings.ToLower(strings.TrimSpace(item.Name))] = copy
		case "Episode":
			if item.SeriesID != "" {
				lib.seriesSize[item.SeriesID] += size
				if lib.seasonSize[item.SeriesID] == nil {
					lib.seasonSize[item.SeriesID] = map[int]int64{}
				}
				lib.seasonSize[item.SeriesID][item.ParentIndexNumber] += size
				lib.episodes[item.SeriesID+"|"+strconv.Itoa(item.ParentIndexNumber)+"|"+strconv.Itoa(item.IndexNumber)] = copy
			}
		}
	}

	localMu.Lock()
	if len(localCache) > 8 {
		localCache = map[string]*localLibrary{}
	}
	localCache[key] = lib
	localMu.Unlock()
	return lib
}

func (li *localLibrary) match(kind string, providers map[string]string, name string, year int) (localCopy, bool) {
	for provider, value := range providers {
		if found, ok := li.byProvider[localProviderKey(kind, provider, value)]; ok {
			return li.withSize(found), true
		}
	}
	if found, ok := li.byName[localNameKey(kind, name, year)]; ok {
		return li.withSize(found), true
	}
	if found, ok := li.byNameOnly[strings.ToLower(kind)+"|"+strings.ToLower(strings.TrimSpace(name))]; ok {
		return li.withSize(found), true
	}
	return localCopy{}, false
}

func (li *localLibrary) withSize(item localCopy) localCopy {
	if item.Type == "Series" {
		item.Size = li.seriesSize[item.ID]
	}
	return item
}

func (li *localLibrary) matchSeason(providers map[string]string, seriesName string, season int) (int64, bool) {
	series, ok := li.match("Series", providers, seriesName, 0)
	if !ok {
		return 0, false
	}
	bySeason, ok := li.seasonSize[series.ID]
	if !ok {
		return 0, false
	}
	size, ok := bySeason[season]
	return size, ok
}

func (li *localLibrary) matchEpisode(providers map[string]string, seriesName string, season, episode int) (int64, bool) {
	series, ok := li.match("Series", providers, seriesName, 0)
	if !ok {
		return 0, false
	}
	found, ok := li.episodes[series.ID+"|"+strconv.Itoa(season)+"|"+strconv.Itoa(episode)]
	return found.Size, ok
}

func (s *server) annotateLocalItems(ctx context.Context, sess Session, items []RemoteItemView) {
	lib := s.localLibraryFor(ctx, sess)
	if lib == nil {
		return
	}
	for i := range items {
		if found, ok := lib.match(items[i].Type, items[i].ProviderIds, items[i].Name, items[i].ProductionYear); ok {
			items[i].Local = true
			items[i].LocalSize = found.Size
		}
	}
}

func (s *server) annotateLocalSeasons(ctx context.Context, sess Session, series remoteItem, seasons []RemoteItemView) {
	lib := s.localLibraryFor(ctx, sess)
	if lib == nil {
		return
	}
	for i := range seasons {
		if size, ok := lib.matchSeason(series.ProviderIds, series.Name, seasons[i].IndexNumber); ok {
			seasons[i].Local = true
			seasons[i].LocalSize = size
		}
	}
}

func (s *server) annotateLocalEpisodes(ctx context.Context, sess Session, series remoteItem, episodes []RemoteItemView) {
	lib := s.localLibraryFor(ctx, sess)
	if lib == nil {
		return
	}
	for i := range episodes {
		if size, ok := lib.matchEpisode(series.ProviderIds, series.Name, episodes[i].ParentIndexNumber, episodes[i].IndexNumber); ok {
			episodes[i].Local = true
			episodes[i].LocalSize = size
		}
	}
}
