package app

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

var rrTrackers = []string{
	"udp://tracker.opentrackr.org:1337/announce",
	"udp://open.stealth.si:80/announce",
	"udp://tracker.torrent.eu.org:451/announce",
	"udp://exodus.desync.com:6969/announce",
}

func buildMagnet(hash, name string) string {
	hash = strings.ToLower(strings.TrimSpace(hash))
	if hash == "" {
		return ""
	}
	parts := []string{"magnet:?xt=urn:btih:" + hash}
	if name != "" {
		parts = append(parts, "dn="+url.QueryEscape(name))
	}
	for _, tr := range rrTrackers {
		parts = append(parts, "tr="+url.QueryEscape(tr))
	}
	return strings.Join(parts, "&")
}

func releaseQuality(rel *Release) {
	rel.Parsed = parseReleaseName(rel.Title)
	rel.Quality = qualityFromName(rel.Parsed)
}

func (s *server) searchTorrentio(ctx context.Context, ix Indexer, q SearchQuery) ([]Release, error) {
	cfg := s.cfg.Torrentio
	if strings.TrimSpace(ix.URL) != "" {
		cfg.BaseURL = ix.URL
	}
	kind := "movie"
	if q.MediaType == "tv" {
		kind = "series"
	}
	imdb := q.IMDB
	if imdb == "" {
		imdb = torrentioResolveImdb(ctx, cfg, q.Title, kind, strconv.Itoa(q.Year))
	}
	if imdb == "" {
		return nil, errors.New("no IMDb match")
	}
	season, episode := "1", "1"
	if q.Season > 0 {
		season = strconv.Itoa(q.Season)
	}
	if q.Episode > 0 {
		episode = strconv.Itoa(q.Episode)
	}
	streams := torrentioStreams(ctx, cfg, imdb, kind, season, episode)
	items := torrentioCollect(streams, kind)
	out := make([]Release, 0, len(items))
	for _, item := range items {
		rel := Release{
			Title: item.Title, Hash: item.Hash, Magnet: item.Magnet, Size: item.Size,
			Seeders: item.Seeders, IndexerID: ix.ID, Indexer: ix.Name, Category: item.Category,
		}
		releaseQuality(&rel)
		out = append(out, rel)
	}
	return out, nil
}

type torznabAttr struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type torznabItem struct {
	Title   string `xml:"title"`
	GUID    string `xml:"guid"`
	Link    string `xml:"link"`
	PubDate string `xml:"pubDate"`
	Size    int64  `xml:"size"`
	Enclose struct {
		URL    string `xml:"url,attr"`
		Length int64  `xml:"length,attr"`
	} `xml:"enclosure"`
	Attrs []torznabAttr `xml:"attr"`
}

type torznabReply struct {
	Channel struct {
		Items []torznabItem `xml:"item"`
	} `xml:"channel"`
}

func torznabValue(item torznabItem, name string) string {
	for _, a := range item.Attrs {
		if strings.EqualFold(a.Name, name) {
			return a.Value
		}
	}
	return ""
}

func searchTorznab(ctx context.Context, ix Indexer, q SearchQuery, limit int) ([]Release, error) {
	base := strings.TrimRight(strings.TrimSpace(ix.URL), "/")
	if base == "" {
		return nil, errors.New("no url")
	}
	apiPath := strings.TrimSpace(ix.APIPath)
	if apiPath == "" {
		apiPath = "/api"
	}
	if !strings.HasPrefix(apiPath, "/") {
		apiPath = "/" + apiPath
	}
	values := url.Values{}
	t := "search"
	switch q.MediaType {
	case "movie":
		t = "movie"
	case "tv":
		t = "tvsearch"
	}
	values.Set("t", t)
	if text := q.text(); text != "" {
		values.Set("q", text)
	}
	if q.IMDB != "" {
		values.Set("imdbid", strings.TrimPrefix(q.IMDB, "tt"))
	}
	if q.TMDB > 0 {
		values.Set("tmdbid", strconv.FormatInt(q.TMDB, 10))
	}
	if q.TVDB > 0 {
		values.Set("tvdbid", strconv.FormatInt(q.TVDB, 10))
	}
	if q.Season > 0 {
		values.Set("season", strconv.Itoa(q.Season))
	}
	if q.Episode > 0 {
		values.Set("ep", strconv.Itoa(q.Episode))
	}
	if ix.APIKey != "" {
		values.Set("apikey", ix.APIKey)
	}
	if len(ix.Categories) > 0 {
		cats := make([]string, len(ix.Categories))
		for i, c := range ix.Categories {
			cats[i] = strconv.Itoa(c)
		}
		values.Set("cat", strings.Join(cats, ","))
	}
	values.Set("limit", strconv.Itoa(limit))
	values.Set("extended", "1")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+apiPath+"?"+values.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "MediaBridge/indexer")
	resp, err := torrentioHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("http %s", resp.Status)
	}
	var reply torznabReply
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&reply); err != nil {
		return nil, fmt.Errorf("bad xml: %w", err)
	}
	out := make([]Release, 0, len(reply.Channel.Items))
	for _, item := range reply.Channel.Items {
		title := strings.TrimSpace(item.Title)
		if title == "" {
			continue
		}
		hash := torznabValue(item, "infohash")
		magnet := torznabValue(item, "magneturl")
		if magnet == "" && strings.HasPrefix(item.Link, "magnet:") {
			magnet = item.Link
		}
		download := item.Enclose.URL
		if download == "" {
			download = item.Link
		}
		if hash == "" {
			hash = hashFromMagnet(magnet)
		}
		if hash == "" && download != "" {
			hash = hashFromMagnet(download)
		}
		size := item.Size
		if size == 0 {
			size = item.Enclose.Length
		}
		if size == 0 {
			if v := torznabValue(item, "size"); v != "" {
				size, _ = strconv.ParseInt(v, 10, 64)
			}
		}
		seeders, _ := strconv.Atoi(torznabValue(item, "seeders"))
		leechers, _ := strconv.Atoi(torznabValue(item, "peers"))
		if leechers >= seeders && seeders > 0 {
			leechers -= seeders
		}
		rel := Release{
			Title: title, Hash: hash, Magnet: magnet, DownloadURL: download, Size: size,
			Seeders: seeders, Leechers: leechers, IndexerID: ix.ID, Indexer: ix.Name,
			PublishDate: item.PubDate,
		}
		if rel.Magnet == "" {
			rel.Magnet = buildMagnet(hash, title)
		}
		releaseQuality(&rel)
		out = append(out, rel)
	}
	return out, nil
}

func hashFromMagnet(link string) string {
	if link == "" {
		return ""
	}
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	for _, xt := range u.Query()["xt"] {
		if strings.HasPrefix(strings.ToLower(xt), "urn:btih:") {
			h := strings.TrimPrefix(strings.ToLower(xt), "urn:btih:")
			if len(h) == 40 {
				return h
			}
		}
	}
	return ""
}
