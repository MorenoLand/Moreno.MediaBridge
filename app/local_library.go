package app

import (
	"context"
	"encoding/json"
	"io"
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

type localEpisodeSize struct {
	Season int
	Index  int
	Size   int64
}

type localEpisodeEntry struct {
	at    time.Time
	items []localEpisodeSize
}

type localItemSizeEntry struct {
	at   time.Time
	size int64
}

var (
	localSizeMu        sync.Mutex
	localEpisodeCache  = map[string]localEpisodeEntry{}
	localItemSizeCache = map[string]localItemSizeEntry{}
)

func (s *server) localJellyfinAuth(sess Session) (base, token, userID string, ok bool) {
	base = strings.TrimRight(s.cfg.Jellyfin.URL, "/")
	token = sess.JellyfinToken
	if token == "" {
		token = s.cfg.Jellyfin.APIKey
	}
	userID = sess.JellyfinUserID
	if base == "" || token == "" || userID == "" {
		return "", "", "", false
	}
	return base, token, userID, true
}

func (s *server) localJellyfinGet(ctx context.Context, sess Session, path string, out any) bool {
	base, token, _, ok := s.localJellyfinAuth(sess)
	if !ok {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", `MediaBrowser Token="`+token+`"`)
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(out) == nil
}

func localProviderKey(kind, key, value string) string {
	return strings.ToLower(kind) + "|" + strings.ToLower(key) + "|" + strings.ToLower(value)
}

func localNameKey(kind, name string, year int) string {
	return strings.ToLower(kind) + "|" + strings.ToLower(strings.TrimSpace(name)) + "|" + strconv.Itoa(year)
}

func (s *server) localLibraryFor(ctx context.Context, sess Session) *localLibrary {
	_, token, userID, ok := s.localJellyfinAuth(sess)
	if !ok {
		return nil
	}
	key := userID
	localMu.Lock()
	if hit, ok := localCache[key]; ok && hit.token == token && time.Since(hit.at) < 10*time.Minute {
		localMu.Unlock()
		return hit
	}
	localMu.Unlock()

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
	path := "/Users/" + url.PathEscape(userID) +
		"/Items?Recursive=true&IncludeItemTypes=Movie,Series,Episode&Fields=ProviderIds,SeriesId,SeasonId&Limit=10000&EnableTotalRecordCount=false"
	if !s.localJellyfinGet(ctx, sess, path, &reply) {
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

func (s *server) localSeriesEpisodes(ctx context.Context, sess Session, seriesID string) ([]localEpisodeSize, bool) {
	_, _, userID, ok := s.localJellyfinAuth(sess)
	if !ok || seriesID == "" {
		return nil, false
	}
	key := userID + "|" + seriesID
	localSizeMu.Lock()
	if hit, ok := localEpisodeCache[key]; ok && time.Since(hit.at) < 10*time.Minute {
		items := append([]localEpisodeSize(nil), hit.items...)
		localSizeMu.Unlock()
		return items, true
	}
	localSizeMu.Unlock()
	var reply struct {
		Items []struct {
			IndexNumber       int `json:"IndexNumber"`
			ParentIndexNumber int `json:"ParentIndexNumber"`
			MediaSources      []struct {
				Size int64 `json:"Size"`
			} `json:"MediaSources"`
		} `json:"Items"`
	}
	path := "/Shows/" + url.PathEscape(seriesID) + "/Episodes?userId=" + url.QueryEscape(userID) + "&Fields=MediaSources&Limit=10000&EnableTotalRecordCount=false"
	if !s.localJellyfinGet(ctx, sess, path, &reply) {
		return nil, false
	}
	items := make([]localEpisodeSize, 0, len(reply.Items))
	for _, item := range reply.Items {
		var size int64
		for _, source := range item.MediaSources {
			size += source.Size
		}
		items = append(items, localEpisodeSize{Season: item.ParentIndexNumber, Index: item.IndexNumber, Size: size})
	}
	localSizeMu.Lock()
	if len(localEpisodeCache) > 512 {
		localEpisodeCache = map[string]localEpisodeEntry{}
	}
	localEpisodeCache[key] = localEpisodeEntry{at: time.Now(), items: items}
	localSizeMu.Unlock()
	return append([]localEpisodeSize(nil), items...), true
}

func (s *server) localSeriesTotals(ctx context.Context, sess Session, ids []string) map[string]int64 {
	out := map[string]int64{}
	seen := map[string]bool{}
	var mu sync.Mutex
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			items, ok := s.localSeriesEpisodes(ctx, sess, id)
			if !ok {
				return
			}
			var total int64
			for _, item := range items {
				total += item.Size
			}
			mu.Lock()
			out[id] = total
			mu.Unlock()
		}(id)
	}
	wg.Wait()
	return out
}

func (s *server) localItemSizes(ctx context.Context, sess Session, ids []string) map[string]int64 {
	out := map[string]int64{}
	_, _, userID, ok := s.localJellyfinAuth(sess)
	if !ok {
		return out
	}
	missing := make([]string, 0, len(ids))
	seen := map[string]bool{}
	localSizeMu.Lock()
	for _, id := range ids {
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		if hit, ok := localItemSizeCache[userID+"|item|"+id]; ok && time.Since(hit.at) < 10*time.Minute {
			out[id] = hit.size
			continue
		}
		missing = append(missing, id)
	}
	localSizeMu.Unlock()
	for start := 0; start < len(missing); start += 100 {
		end := start + 100
		if end > len(missing) {
			end = len(missing)
		}
		chunk := missing[start:end]
		var reply struct {
			Items []struct {
				ID           string `json:"Id"`
				MediaSources []struct {
					Size int64 `json:"Size"`
				} `json:"MediaSources"`
			} `json:"Items"`
		}
		q := url.Values{}
		q.Set("Fields", "MediaSources")
		q.Set("Ids", strings.Join(chunk, ","))
		q.Set("Limit", "1000")
		path := "/Users/" + url.PathEscape(userID) + "/Items?" + q.Encode()
		if !s.localJellyfinGet(ctx, sess, path, &reply) {
			continue
		}
		found := map[string]int64{}
		for _, item := range reply.Items {
			var size int64
			for _, source := range item.MediaSources {
				size += source.Size
			}
			found[item.ID] = size
		}
		localSizeMu.Lock()
		if len(localItemSizeCache) > 4096 {
			localItemSizeCache = map[string]localItemSizeEntry{}
		}
		for _, id := range chunk {
			size := found[id]
			out[id] = size
			localItemSizeCache[userID+"|item|"+id] = localItemSizeEntry{at: time.Now(), size: size}
		}
		localSizeMu.Unlock()
	}
	return out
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
	found, ok := lib.match("Series", series.ProviderIds, series.Name, series.ProductionYear)
	if !ok {
		return
	}
	sums := map[int]int64{}
	if episodes, ok := s.localSeriesEpisodes(ctx, sess, found.ID); ok {
		for _, episode := range episodes {
			sums[episode.Season] += episode.Size
		}
	} else if bySeason, ok := lib.seasonSize[found.ID]; ok {
		sums = bySeason
	}
	for i := range seasons {
		if size, ok := sums[seasons[i].IndexNumber]; ok {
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
	found, ok := lib.match("Series", series.ProviderIds, series.Name, series.ProductionYear)
	if !ok {
		return
	}
	sizes := map[string]int64{}
	if local, ok := s.localSeriesEpisodes(ctx, sess, found.ID); ok {
		for _, episode := range local {
			sizes[strconv.Itoa(episode.Season)+"|"+strconv.Itoa(episode.Index)] = episode.Size
		}
	} else {
		for key, copy := range lib.episodes {
			prefix := found.ID + "|"
			if strings.HasPrefix(key, prefix) {
				sizes[strings.TrimPrefix(key, prefix)] = copy.Size
			}
		}
	}
	for i := range episodes {
		key := strconv.Itoa(episodes[i].ParentIndexNumber) + "|" + strconv.Itoa(episodes[i].IndexNumber)
		if size, ok := sizes[key]; ok {
			episodes[i].Local = true
			episodes[i].LocalSize = size
		}
	}
}
