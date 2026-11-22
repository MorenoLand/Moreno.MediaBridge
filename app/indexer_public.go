package app

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func rrGet(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "MediaBridge/indexer")
	req.Header.Set("Accept", "application/json, application/rss+xml, application/xml;q=0.9, */*;q=0.8")
	resp, err := torrentioHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if readErr != nil {
		return nil, readErr
	}
	if resp.StatusCode == http.StatusOK && !looksLikeChallenge(body) {
		return body, nil
	}
	if activeSolver != nil {
		if solved, solveErr := activeSolver.Solve(ctx, rawURL); solveErr == nil {
			return solved, nil
		}
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("http %s", resp.Status)
	}
	return body, nil
}

func parseHumanSize(s string) int64 {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	if s == "" {
		return 0
	}
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return 0
	}
	value, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	unit := ""
	if len(fields) > 1 {
		unit = strings.ToUpper(fields[1])
	}
	mul := float64(1)
	switch {
	case strings.HasPrefix(unit, "T"):
		mul = 1024 * 1024 * 1024 * 1024
	case strings.HasPrefix(unit, "G"):
		mul = 1024 * 1024 * 1024
	case strings.HasPrefix(unit, "M"):
		mul = 1024 * 1024
	case strings.HasPrefix(unit, "K"):
		mul = 1024
	}
	return int64(value * mul)
}

func releaseMatchesQuery(rel Release, q SearchQuery) bool {
	p := parseReleaseName(rel.Title)
	if q.Year > 0 && p.Year > 0 && p.Year != q.Year && p.Year != q.Year+1 && p.Year != q.Year-1 {
		return false
	}
	if q.MediaType == "tv" && q.Season > 0 {
		if p.Season > 0 && p.Season != q.Season {
			return false
		}
		if q.Episode > 0 && p.Episode > 0 && p.Episode != q.Episode && p.EpisodeEnd < q.Episode {
			return false
		}
	}
	want := normTitle(q.Title)
	got := normTitle(p.Title)
	if want == "" || got == "" {
		return true
	}
	if strings.Contains(got, want) || strings.Contains(want, got) {
		return true
	}
	wt := strings.Fields(want)
	if len(wt) == 0 {
		return true
	}
	hit := 0
	for _, token := range wt {
		if len(token) > 2 && strings.Contains(got, token) {
			hit++
		}
	}
	return float64(hit)/float64(len(wt)) >= 0.6
}

func searchYTS(ctx context.Context, ix Indexer, q SearchQuery, limit int) ([]Release, error) {
	if q.MediaType == "tv" {
		return nil, nil
	}
	base := strings.TrimRight(ix.URL, "/")
	if base == "" {
		base = "https://yts.lt"
	}
	values := url.Values{}
	values.Set("query_term", q.text())
	values.Set("limit", strconv.Itoa(limit))
	values.Set("sort_by", "seeds")
	raw, err := rrGet(ctx, base+"/api/v2/list_movies.json?"+values.Encode())
	if err != nil {
		return nil, err
	}
	var reply struct {
		Data struct {
			Movies []struct {
				TitleLong string `json:"title_long"`
				Title     string `json:"title"`
				Year      int    `json:"year"`
				Torrents  []struct {
					Hash      string `json:"hash"`
					Quality   string `json:"quality"`
					Type      string `json:"type"`
					SizeBytes int64  `json:"size_bytes"`
					Seeds     int    `json:"seeds"`
					Peers     int    `json:"peers"`
				} `json:"torrents"`
			} `json:"movies"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return nil, err
	}
	var out []Release
	for _, movie := range reply.Data.Movies {
		title := movie.TitleLong
		if title == "" {
			title = movie.Title
		}
		for _, tor := range movie.Torrents {
			if tor.Hash == "" {
				continue
			}
			source := "WEB-DL"
			if strings.EqualFold(tor.Type, "bluray") {
				source = "BluRay"
			}
			name := fmt.Sprintf("%s %s %s", title, tor.Quality, source)
			rel := Release{
				Title: name, Hash: tor.Hash, Magnet: buildMagnet(tor.Hash, name),
				Size: tor.SizeBytes, Seeders: tor.Seeds, Leechers: tor.Peers,
				IndexerID: ix.ID, Indexer: ix.Name, Category: 2000,
			}
			rel.Parsed = parseReleaseName(name)
			rel.Parsed.Year = movie.Year
			rel.Quality = qualityFromName(rel.Parsed)
			if !releaseMatchesQuery(rel, q) {
				continue
			}
			out = append(out, rel)
		}
	}
	return out, nil
}

func searchAPIBay(ctx context.Context, ix Indexer, q SearchQuery, limit int) ([]Release, error) {
	base := strings.TrimRight(ix.URL, "/")
	if base == "" {
		base = "https://apibay.org"
	}
	text := q.episodeText()
	if text == "" {
		return nil, nil
	}
	raw, err := rrGet(ctx, base+"/q.php?q="+url.QueryEscape(text)+"&cat=0")
	if err != nil {
		return nil, err
	}
	var rows []struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		InfoHash string `json:"info_hash"`
		Seeders  string `json:"seeders"`
		Leechers string `json:"leechers"`
		Size     string `json:"size"`
		Added    string `json:"added"`
		Category string `json:"category"`
	}
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, err
	}
	var out []Release
	for _, row := range rows {
		if row.ID == "0" || len(row.InfoHash) != 40 {
			continue
		}
		seeders, _ := strconv.Atoi(row.Seeders)
		leechers, _ := strconv.Atoi(row.Leechers)
		size, _ := strconv.ParseInt(row.Size, 10, 64)
		cat, _ := strconv.Atoi(row.Category)
		rel := Release{
			Title: row.Name, Hash: strings.ToLower(row.InfoHash), Magnet: buildMagnet(row.InfoHash, row.Name),
			Size: size, Seeders: seeders, Leechers: leechers, IndexerID: ix.ID, Indexer: ix.Name,
			Category: cat, PublishDate: row.Added,
		}
		releaseQuality(&rel)
		if !releaseMatchesQuery(rel, q) {
			continue
		}
		out = append(out, rel)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

type nyaaRSS struct {
	Channel struct {
		Items []struct {
			Title    string `xml:"title"`
			Link     string `xml:"link"`
			PubDate  string `xml:"pubDate"`
			Seeders  int    `xml:"seeders"`
			Leechers int    `xml:"leechers"`
			Size     string `xml:"size"`
			InfoHash string `xml:"infoHash"`
			Category string `xml:"categoryId"`
		} `xml:"item"`
	} `xml:"channel"`
}

func searchNyaa(ctx context.Context, ix Indexer, q SearchQuery, limit int) ([]Release, error) {
	base := strings.TrimRight(ix.URL, "/")
	if base == "" {
		base = "https://nyaa.si"
	}
	values := url.Values{}
	values.Set("page", "rss")
	values.Set("q", q.episodeText())
	values.Set("c", "1_2")
	values.Set("f", "0")
	raw, err := rrGet(ctx, base+"/?"+values.Encode())
	if err != nil {
		return nil, err
	}
	var reply nyaaRSS
	if err := xml.Unmarshal(raw, &reply); err != nil {
		return nil, err
	}
	var out []Release
	for _, item := range reply.Channel.Items {
		hash := strings.ToLower(strings.TrimSpace(item.InfoHash))
		if len(hash) != 40 {
			continue
		}
		rel := Release{
			Title: item.Title, Hash: hash, Magnet: buildMagnet(hash, item.Title),
			Size: parseHumanSize(item.Size), Seeders: item.Seeders, Leechers: item.Leechers,
			IndexerID: ix.ID, Indexer: ix.Name, PublishDate: item.PubDate, Category: 5000,
		}
		releaseQuality(&rel)
		if !releaseMatchesQuery(rel, q) {
			continue
		}
		out = append(out, rel)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

var errNoResults = errors.New("no results")
