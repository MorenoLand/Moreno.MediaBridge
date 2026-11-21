package app

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// steamClient uses the public Steam Store endpoints. They need no API key and
// cover games and the software sold on Steam.
type steamClient struct {
	http *http.Client
	base string
}

func newSteamClient() *steamClient {
	return &steamClient{
		http: &http.Client{Timeout: 15 * time.Second},
		base: "https://store.steampowered.com",
	}
}

type steamSearchItem struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	TinyImage string `json:"tiny_image"`
	Metascore string `json:"metascore"`
}

// Search returns store matches for a game or software title.
func (c *steamClient) Search(ctx context.Context, query, mediaType string) ([]TitleResult, error) {
	q := url.Values{}
	q.Set("term", query)
	q.Set("l", "english")
	q.Set("cc", "US")
	u := strings.TrimRight(c.base, "/") + "/api/storesearch/?" + q.Encode()
	var res struct {
		Items []steamSearchItem `json:"items"`
	}
	if err := c.getJSON(ctx, u, &res); err != nil {
		return nil, err
	}
	out := make([]TitleResult, 0, len(res.Items))
	for _, it := range res.Items {
		if it.ID == 0 || strings.TrimSpace(it.Name) == "" {
			continue
		}
		poster := it.TinyImage
		if poster == "" {
			poster = steamLibraryPoster(it.ID)
		}
		out = append(out, TitleResult{
			ID:        it.ID,
			Title:     it.Name,
			MediaType: mediaType,
			Provider:  "steam",
			Poster:    poster,
			Rating:    steamMetacritic(it.Metascore),
		})
	}
	if len(out) > 24 {
		out = out[:24]
	}
	return out, nil
}

type steamAppDetails struct {
	Type             string `json:"type"`
	Name             string `json:"name"`
	ShortDescription string `json:"short_description"`
	HeaderImage      string `json:"header_image"`
	CapsuleImage     string `json:"capsule_image"`
	Background       string `json:"background"`
	ReleaseDate      struct {
		Date string `json:"date"`
	} `json:"release_date"`
	Genres []struct {
		Description string `json:"description"`
	} `json:"genres"`
	Metacritic struct {
		Score int `json:"score"`
	} `json:"metacritic"`
}

// ArtworkByID loads the full store record for a chosen app.
func (c *steamClient) ArtworkByID(ctx context.Context, appID int64) (Artwork, error) {
	u := fmt.Sprintf("%s/api/appdetails?appids=%d&l=english", strings.TrimRight(c.base, "/"), appID)
	var res map[string]struct {
		Success bool            `json:"success"`
		Data    steamAppDetails `json:"data"`
	}
	if err := c.getJSON(ctx, u, &res); err != nil {
		return Artwork{}, err
	}
	item, ok := res[strconv.FormatInt(appID, 10)]
	if !ok || !item.Success || item.Data.Name == "" {
		return Artwork{}, fmt.Errorf("steam: app %d not found", appID)
	}
	d := item.Data
	kind := "game"
	if d.Type == "software" {
		kind = "software"
	}
	backdrop := d.Background
	if backdrop == "" {
		backdrop = d.HeaderImage
	}
	poster := steamLibraryPoster(appID)
	if !c.imageExists(ctx, poster) {
		poster = d.HeaderImage
		if poster == "" {
			poster = d.CapsuleImage
		}
	}
	genres := make([]string, 0, len(d.Genres))
	for _, g := range d.Genres {
		if g.Description != "" {
			genres = append(genres, g.Description)
		}
	}
	return Artwork{
		ID:        appID,
		Title:     d.Name,
		Year:      steamYear(d.ReleaseDate.Date),
		MediaType: kind,
		Provider:  "steam",
		Poster:    poster,
		Backdrop:  backdrop,
		Overview:  html.UnescapeString(d.ShortDescription),
		Rating:    float64(d.Metacritic.Score) / 10,
		Genres:    genres,
	}, nil
}

// imageExists checks the optional library capsule before using it, because
// many smaller store entries only have the wide header image.
func (c *steamClient) imageExists(ctx context.Context, u string) bool {
	if u == "" {
		return false
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, u, nil)
	if err != nil {
		return false
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func (c *steamClient) getJSON(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("steam: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("steam: %s", resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(out); err != nil {
		return fmt.Errorf("steam: bad reply: %w", err)
	}
	return nil
}

func steamLibraryPoster(appID int64) string {
	if appID <= 0 {
		return ""
	}
	return fmt.Sprintf("https://shared.fastly.steamstatic.com/store_item_assets/steam/apps/%d/library_600x900.jpg", appID)
}

func steamMetacritic(score string) float64 {
	n, _ := strconv.Atoi(strings.TrimSpace(score))
	return float64(n) / 10
}

func steamYear(date string) int {
	m := yearRe.FindString(date)
	if m == "" {
		return 0
	}
	y, _ := strconv.Atoi(m)
	return y
}
