package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// RemoteAccount is one Jellyfin server the user has signed in to. Tokens live
// in remote.json next to config.json, which is created owner-only; passwords
// are never persisted.
type RemoteAccount struct {
	ID       string    `json:"id"`
	Label    string    `json:"label"`
	URL      string    `json:"url"`
	Username string    `json:"username"`
	UserID   string    `json:"userId"`
	Token    string    `json:"token"`
	AddedAt  time.Time `json:"addedAt"`
}

type RemoteAccountView struct {
	ID       string    `json:"id"`
	Label    string    `json:"label"`
	URL      string    `json:"url"`
	Username string    `json:"username"`
	AddedAt  time.Time `json:"addedAt"`
}

func (a RemoteAccount) View() RemoteAccountView {
	return RemoteAccountView{ID: a.ID, Label: a.Label, URL: a.URL, Username: a.Username, AddedAt: a.AddedAt}
}

type RemoteStore struct {
	mu       sync.Mutex
	file     string
	accounts []RemoteAccount
}

func NewRemoteStore(file string) *RemoteStore { return &RemoteStore{file: file} }

func (s *RemoteStore) Load() {
	if s == nil || s.file == "" {
		return
	}
	data, err := os.ReadFile(s.file)
	if err != nil {
		return
	}
	var accounts []RemoteAccount
	if json.Unmarshal(data, &accounts) != nil {
		return
	}
	s.mu.Lock()
	s.accounts = accounts
	s.mu.Unlock()
}

func (s *RemoteStore) List() []RemoteAccountView {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]RemoteAccountView, 0, len(s.accounts))
	for _, a := range s.accounts {
		out = append(out, a.View())
	}
	return out
}

func (s *RemoteStore) Get(id string) (RemoteAccount, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.accounts {
		if a.ID == id {
			return a, true
		}
	}
	return RemoteAccount{}, false
}

func (s *RemoteStore) Add(a RemoteAccount) (RemoteAccount, error) {
	if a.ID == "" {
		a.ID = remoteID()
	}
	if a.AddedAt.IsZero() {
		a.AddedAt = time.Now()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.accounts {
		if strings.EqualFold(strings.TrimRight(s.accounts[i].URL, "/"), strings.TrimRight(a.URL, "/")) &&
			strings.EqualFold(s.accounts[i].Username, a.Username) {
			s.accounts[i] = a
			return a, s.saveLocked()
		}
	}
	s.accounts = append(s.accounts, a)
	return a, s.saveLocked()
}

func (s *RemoteStore) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.accounts[:0]
	for _, a := range s.accounts {
		if a.ID != id {
			out = append(out, a)
		}
	}
	s.accounts = out
	return s.saveLocked()
}

func (s *RemoteStore) saveLocked() error {
	if s.file == "" {
		return nil
	}
	data, err := json.MarshalIndent(s.accounts, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.file + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, s.file)
}

func remoteID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

const remoteAuthHeader = `MediaBrowser Client="MediaBridge", Device="MediaBridge", DeviceId="moreno-mediabridge", Version="0.1.0"`

func normalizeRemoteURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", errors.New("enter an http:// or https:// server address")
	}
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawQuery = ""
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/"), nil
}

func remoteLogin(ctx context.Context, base, username, password string) (RemoteAccount, error) {
	body, _ := json.Marshal(map[string]string{"Username": username, "Pw": password})
	u := strings.TrimRight(base, "/") + "/Users/AuthenticateByName"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(string(body)))
	if err != nil {
		return RemoteAccount{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", remoteAuthHeader)
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return RemoteAccount{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return RemoteAccount{}, errors.New("the remote server rejected that username or password")
	}
	if resp.StatusCode != http.StatusOK {
		return RemoteAccount{}, fmt.Errorf("remote login: %s", resp.Status)
	}
	var out struct {
		User struct {
			ID   string `json:"Id"`
			Name string `json:"Name"`
		} `json:"User"`
		AccessToken string `json:"AccessToken"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return RemoteAccount{}, fmt.Errorf("remote login: bad reply: %w", err)
	}
	if out.AccessToken == "" || out.User.ID == "" {
		return RemoteAccount{}, errors.New("the remote server did not return a session")
	}
	return RemoteAccount{
		ID:       remoteID(),
		Label:    out.User.Name + " @ " + strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://"),
		URL:      base,
		Username: out.User.Name,
		UserID:   out.User.ID,
		Token:    out.AccessToken,
		AddedAt:  time.Now(),
	}, nil
}

type remoteMediaSource struct {
	ID        string `json:"Id"`
	Path      string `json:"Path"`
	Container string `json:"Container"`
	Name      string `json:"Name"`
	Size      int64  `json:"Size"`
}

type remoteItem struct {
	ID                string              `json:"Id"`
	Name              string              `json:"Name"`
	Type              string              `json:"Type"`
	CollectionType    string              `json:"CollectionType"`
	ProductionYear    int                 `json:"ProductionYear"`
	IndexNumber       int                 `json:"IndexNumber"`
	ParentIndexNumber int                 `json:"ParentIndexNumber"`
	SeriesID          string              `json:"SeriesId"`
	SeasonID          string              `json:"SeasonId"`
	SeriesName        string              `json:"SeriesName"`
	Overview          string              `json:"Overview"`
	ImageTags         map[string]string   `json:"ImageTags"`
	ProviderIds       map[string]string   `json:"ProviderIds"`
	MediaSources      []remoteMediaSource `json:"MediaSources"`
}

type remoteItemsReply struct {
	Items            []remoteItem `json:"Items"`
	TotalRecordCount int          `json:"TotalRecordCount"`
}

// RemoteItemView is the browser-facing shape. Jellyfin uses PascalCase; the
// dashboard speaks lower camel case like the rest of its API.
type RemoteItemView struct {
	ID                string            `json:"id"`
	Name              string            `json:"name"`
	Type              string            `json:"type"`
	CollectionType    string            `json:"collectionType,omitempty"`
	ProductionYear    int               `json:"productionYear,omitempty"`
	IndexNumber       int               `json:"indexNumber,omitempty"`
	ParentIndexNumber int               `json:"parentIndexNumber,omitempty"`
	SeriesID          string            `json:"seriesId,omitempty"`
	SeriesName        string            `json:"seriesName,omitempty"`
	Image             bool              `json:"image,omitempty"`
	Size              int64             `json:"size,omitempty"`
	ProviderIds       map[string]string `json:"providerIds,omitempty"`
	Local             bool              `json:"local,omitempty"`
	LocalSize         int64             `json:"localSize,omitempty"`
}

type remoteSizeEntry struct {
	at    time.Time
	sizes map[string]int64
}

func remoteItemSize(i remoteItem) int64 {
	var n int64
	for _, src := range i.MediaSources {
		n += src.Size
	}
	return n
}

func (i remoteItem) View() RemoteItemView {
	return RemoteItemView{
		ID: i.ID, Name: i.Name, Type: i.Type, CollectionType: i.CollectionType,
		ProductionYear: i.ProductionYear, IndexNumber: i.IndexNumber,
		ParentIndexNumber: i.ParentIndexNumber, SeriesID: i.SeriesID, SeriesName: i.SeriesName,
		Image: i.ImageTags["Primary"] != "", Size: remoteItemSize(i), ProviderIds: i.ProviderIds,
	}
}

func remoteGet(ctx context.Context, acc RemoteAccount, path string, q url.Values, out any) error {
	u := strings.TrimRight(acc.URL, "/") + path
	if q != nil && len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", `MediaBrowser Token="`+acc.Token+`"`)
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return errors.New("the remote session expired; sign in again")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("remote: %s", resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out); err != nil {
		return fmt.Errorf("remote: bad reply: %w", err)
	}
	return nil
}

func remoteViews(ctx context.Context, acc RemoteAccount) ([]RemoteItemView, error) {
	var out remoteItemsReply
	if err := remoteGet(ctx, acc, "/Users/"+url.PathEscape(acc.UserID)+"/Views", nil, &out); err != nil {
		return nil, err
	}
	return remoteViewList(out.Items), nil
}

func remoteViewList(items []remoteItem) []RemoteItemView {
	out := make([]RemoteItemView, 0, len(items))
	for _, item := range items {
		out = append(out, item.View())
	}
	return out
}

// remoteChildSizes sums the playable sizes under parent, grouped by series or
// season. Jellyfin has no aggregate size on a Series or Season, so it pages
// through episodes; the first page carries the total and the rest are fetched
// concurrently because every page does its own scan.
func remoteChildSizes(ctx context.Context, acc RemoteAccount, parent, group string) map[string]int64 {
	const pageSize = 200
	const workers = 6
	sizes := map[string]int64{}
	var mu sync.Mutex
	collect := func(items []remoteItem) {
		mu.Lock()
		defer mu.Unlock()
		for _, item := range items {
			key := item.SeriesID
			if group == "season" {
				key = item.SeasonID
			}
			if key != "" {
				sizes[key] += remoteItemSize(item)
			}
		}
	}
	fetch := func(start int, withCount bool) ([]remoteItem, int) {
		q := url.Values{}
		q.Set("ParentId", parent)
		q.Set("Recursive", "true")
		q.Set("IncludeItemTypes", "Episode")
		q.Set("Fields", "MediaSources,SeriesId,SeasonId")
		q.Set("Limit", strconv.Itoa(pageSize))
		q.Set("StartIndex", strconv.Itoa(start))
		q.Set("EnableTotalRecordCount", strconv.FormatBool(withCount))
		var out remoteItemsReply
		if err := remoteGet(ctx, acc, "/Users/"+url.PathEscape(acc.UserID)+"/Items", q, &out); err != nil {
			return nil, 0
		}
		return out.Items, out.TotalRecordCount
	}
	first, total := fetch(0, true)
	collect(first)
	if len(first) < pageSize {
		return sizes
	}
	if total <= 0 {
		for start := len(first); ; start += pageSize {
			page, _ := fetch(start, false)
			collect(page)
			if len(page) < pageSize {
				break
			}
		}
		return sizes
	}
	starts := make([]int, 0, total/pageSize)
	for start := pageSize; start < total; start += pageSize {
		starts = append(starts, start)
	}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for _, start := range starts {
		wg.Add(1)
		go func(start int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			page, _ := fetch(start, false)
			collect(page)
		}(start)
	}
	wg.Wait()
	return sizes
}

func remoteItems(ctx context.Context, acc RemoteAccount, parent string) ([]RemoteItemView, error) {
	// Aggregating every episode's size made the library request scale with the
	// whole episode count, which Jellyfin's own page never does. Movies carry
	// their size directly; series sizes are resolved separately.
	return remoteItemsWithFields(ctx, acc, parent, "ProductionYear,Overview,MediaSources,ImageTags,ProviderIds")
}

func remoteItemsLite(ctx context.Context, acc RemoteAccount, parent string) ([]RemoteItemView, error) {
	return remoteItemsWithFields(ctx, acc, parent, "ProductionYear,ProviderIds")
}

func remoteItemsWithFields(ctx context.Context, acc RemoteAccount, parent, fields string) ([]RemoteItemView, error) {
	q := url.Values{}
	q.Set("ParentId", parent)
	q.Set("Recursive", "true")
	q.Set("IncludeItemTypes", "Series,Movie")
	q.Set("Fields", fields)
	q.Set("SortBy", "SortName")
	q.Set("Limit", "500")
	var out remoteItemsReply
	if err := remoteGet(ctx, acc, "/Users/"+url.PathEscape(acc.UserID)+"/Items", q, &out); err != nil {
		return nil, err
	}
	return remoteViewList(out.Items), nil
}

func remoteSeasons(ctx context.Context, acc RemoteAccount, seriesID string) ([]RemoteItemView, error) {
	q := url.Values{"userId": {acc.UserID}}
	var out remoteItemsReply
	if err := remoteGet(ctx, acc, "/Shows/"+url.PathEscape(seriesID)+"/Seasons", q, &out); err != nil {
		return nil, err
	}
	views := remoteViewList(out.Items)
	sizes := remoteChildSizes(ctx, acc, seriesID, "season")
	for i := range views {
		if views[i].Size == 0 {
			views[i].Size = sizes[views[i].ID]
		}
	}
	return views, nil
}

func remoteEpisodes(ctx context.Context, acc RemoteAccount, seriesID, seasonID string) ([]RemoteItemView, error) {
	q := url.Values{"userId": {acc.UserID}, "seasonId": {seasonID}, "Fields": {"MediaSources,Overview,ImageTags"}}
	var out remoteItemsReply
	if err := remoteGet(ctx, acc, "/Shows/"+url.PathEscape(seriesID)+"/Episodes", q, &out); err != nil {
		return nil, err
	}
	return remoteViewList(out.Items), nil
}

func remoteItemByID(ctx context.Context, acc RemoteAccount, id string) (remoteItem, error) {
	q := url.Values{"Fields": {"MediaSources,Overview,ProductionYear,ImageTags,ProviderIds"}}
	var item remoteItem
	if err := remoteGet(ctx, acc, "/Users/"+url.PathEscape(acc.UserID)+"/Items/"+url.PathEscape(id), q, &item); err != nil {
		return item, err
	}
	return item, nil
}

func safeRemoteName(s string) string {
	s = strings.Map(func(r rune) rune {
		switch r {
		case '<', '>', ':', '"', '/', '\\', '|', '?', '*':
			return -1
		}
		if r < 32 {
			return -1
		}
		return r
	}, s)
	return strings.TrimSpace(strings.TrimRight(s, " ."))
}

func remoteDest(root string, item remoteItem) (dest, scan string) {
	ext := ""
	if len(item.MediaSources) > 0 {
		ext = filepath.Ext(item.MediaSources[0].Path)
		if ext == "" && item.MediaSources[0].Container != "" {
			ext = "." + item.MediaSources[0].Container
		}
	}
	if ext == "" {
		ext = ".mkv"
	}
	if item.Type == "Episode" {
		series := safeRemoteName(item.SeriesName)
		if series == "" {
			series = safeRemoteName(item.Name)
		}
		season := item.ParentIndexNumber
		if season == 0 {
			season = 1
		}
		episode := item.IndexNumber
		if episode == 0 {
			episode = 1
		}
		name := fmt.Sprintf("%s - S%02dE%02d", series, season, episode)
		if title := safeRemoteName(item.Name); title != "" && !strings.EqualFold(title, series) {
			name += " - " + title
		}
		scan = filepath.Join(root, series)
		dest = filepath.Join(scan, fmt.Sprintf("Season %02d", season), name+ext)
		return dest, scan
	}
	title := safeRemoteName(item.Name)
	if title == "" {
		title = "Unknown"
	}
	folder := title
	if item.ProductionYear > 0 {
		folder = fmt.Sprintf("%s (%d)", title, item.ProductionYear)
	}
	scan = filepath.Join(root, folder)
	return filepath.Join(scan, folder+ext), scan
}

func uniqueRemotePath(path string) string {
	if _, err := os.Stat(path); err != nil {
		return path
	}
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for i := 2; i < 1000; i++ {
		next := fmt.Sprintf("%s (%d)%s", base, i, ext)
		if _, err := os.Stat(next); err != nil {
			return next
		}
	}
	return path
}

type RemoteJob struct {
	ID          string    `json:"id"`
	AccountID   string    `json:"accountId"`
	BatchID     string    `json:"batchId,omitempty"`
	BatchTitle  string    `json:"batchTitle,omitempty"`
	ImageItem   string    `json:"imageItem,omitempty"`
	ItemID      string    `json:"itemId"`
	Title       string    `json:"title"`
	MediaType   string    `json:"mediaType"`
	Season      int       `json:"season,omitempty"`
	Episode     int       `json:"episode,omitempty"`
	Dest        string    `json:"dest"`
	ScanPath    string    `json:"scanPath"`
	Total       int64     `json:"total"`
	Done        int64     `json:"done"`
	Status      string    `json:"status"`
	Error       string    `json:"error,omitempty"`
	Imported    bool      `json:"imported"`
	Replace     bool      `json:"replace,omitempty"`
	ImportedAt  time.Time `json:"importedAt,omitempty"`
	ImportError string    `json:"importError,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	FinishedAt  time.Time `json:"finishedAt,omitempty"`
}

type RemoteManager struct {
	mu      sync.Mutex
	file    string
	jobs    map[string]*RemoteJob
	order   []string
	cancels map[string]context.CancelFunc
	workers map[string]bool
	wakes   map[string]chan struct{}
	sem     chan struct{}
}

func NewRemoteManager(file string) *RemoteManager {
	return &RemoteManager{
		file:    file,
		jobs:    map[string]*RemoteJob{},
		cancels: map[string]context.CancelFunc{},
		workers: map[string]bool{},
		wakes:   map[string]chan struct{}{},
		sem:     make(chan struct{}, 2),
	}
}

func (m *RemoteManager) Load() {
	if m == nil || m.file == "" {
		return
	}
	data, err := os.ReadFile(m.file)
	if err != nil {
		return
	}
	var jobs []RemoteJob
	if json.Unmarshal(data, &jobs) != nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, job := range jobs {
		if job.Status == "downloading" || job.Status == "queued" {
			job.Status = "queued"
		}
		copy := job
		m.jobs[copy.ID] = &copy
		m.order = append(m.order, copy.ID)
	}
}

func (m *RemoteManager) saveLocked() {
	if m.file == "" {
		return
	}
	jobs := make([]RemoteJob, 0, len(m.order))
	for _, id := range m.order {
		if job := m.jobs[id]; job != nil {
			jobs = append(jobs, *job)
		}
	}
	data, err := json.MarshalIndent(jobs, "", "  ")
	if err != nil {
		return
	}
	tmp := m.file + ".tmp"
	if os.WriteFile(tmp, data, 0600) == nil {
		_ = os.Rename(tmp, m.file)
	}
}

func (m *RemoteManager) Pending() []RemoteJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []RemoteJob
	for _, id := range m.order {
		if job := m.jobs[id]; job != nil && job.Status == "queued" {
			out = append(out, *job)
		}
	}
	return out
}

func (m *RemoteManager) Resume(acc RemoteAccount, job RemoteJob) {
	m.mu.Lock()
	if existing, ok := m.jobs[job.ID]; ok && (existing.Status == "done" || existing.Status == "cancelled") {
		m.mu.Unlock()
		return
	}
	copy := job
	copy.Status = "queued"
	m.jobs[copy.ID] = &copy
	found := false
	for _, id := range m.order {
		if id == copy.ID {
			found = true
			break
		}
	}
	if !found {
		m.order = append(m.order, copy.ID)
	}
	m.saveLocked()
	m.mu.Unlock()
	m.launch(acc, remoteItem{ID: copy.ItemID, Type: copy.MediaType}, &copy)
}

func (m *RemoteManager) launch(acc RemoteAccount, item remoteItem, job *RemoteJob) {
	m.mu.Lock()
	if m.workers[job.ID] {
		m.mu.Unlock()
		return
	}
	m.workers[job.ID] = true
	wake := make(chan struct{}, 1)
	m.wakes[job.ID] = wake
	m.mu.Unlock()
	go func() {
		defer func() {
			m.mu.Lock()
			delete(m.workers, job.ID)
			delete(m.wakes, job.ID)
			m.mu.Unlock()
		}()
		m.downloadWithRetry(acc, item, job, wake)
	}()
}

func (m *RemoteManager) wake(id string) {
	m.mu.Lock()
	wake := m.wakes[id]
	m.mu.Unlock()
	if wake != nil {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
}

func (m *RemoteManager) downloadWithRetry(acc RemoteAccount, item remoteItem, job *RemoteJob, wake <-chan struct{}) {
	delay := 5 * time.Second
	for {
		m.mu.Lock()
		status := ""
		if current := m.jobs[job.ID]; current != nil {
			status = current.Status
		}
		m.mu.Unlock()
		if status == "done" || status == "cancelled" || status == "paused" {
			return
		}
		m.download(acc, item, job)
		m.mu.Lock()
		if current := m.jobs[job.ID]; current != nil {
			status = current.Status
		}
		if status == "error" {
			m.jobs[job.ID].Error = fmt.Sprintf("retrying in %s: %s", delay, m.jobs[job.ID].Error)
			m.jobs[job.ID].FinishedAt = time.Now()
		}
		m.saveLocked()
		m.mu.Unlock()
		if status != "error" {
			return
		}
		timer := time.NewTimer(delay)
		select {
		case <-timer.C:
		case <-wake:
			timer.Stop()
		}
		if delay < 60*time.Second {
			delay *= 2
			if delay > 60*time.Second {
				delay = 60 * time.Second
			}
		}
	}
}

func (m *RemoteManager) Retry(acc RemoteAccount, id string) bool {
	m.mu.Lock()
	job := m.jobs[id]
	if job == nil || job.Status != "error" {
		m.mu.Unlock()
		return false
	}
	job.Status = "queued"
	job.Error = ""
	job.Done = 0
	job.FinishedAt = time.Time{}
	copy := *job
	m.saveLocked()
	m.mu.Unlock()
	m.launch(acc, remoteItem{ID: copy.ItemID, Type: copy.MediaType}, &copy)
	m.wake(id)
	return true
}

func (m *RemoteManager) RetryBatch(acc RemoteAccount, batchID string) int {
	m.mu.Lock()
	var ids []string
	for _, id := range m.order {
		if job := m.jobs[id]; job != nil && job.BatchID == batchID && job.Status == "error" {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()
	n := 0
	for _, id := range ids {
		if m.Retry(acc, id) {
			n++
		}
	}
	return n
}

func (m *RemoteManager) StartJob(acc RemoteAccount, id string) bool {
	m.mu.Lock()
	job := m.jobs[id]
	if job == nil || (job.Status != "paused" && job.Status != "error") {
		m.mu.Unlock()
		return false
	}
	job.Status = "queued"
	job.Error = ""
	job.Done = 0
	job.FinishedAt = time.Time{}
	copy := *job
	m.saveLocked()
	m.mu.Unlock()
	m.launch(acc, remoteItem{ID: copy.ItemID, Type: copy.MediaType}, &copy)
	m.wake(id)
	return true
}

func (m *RemoteManager) StartJobs(acc RemoteAccount, batchID string) int {
	m.mu.Lock()
	var ids []string
	for _, id := range m.order {
		if job := m.jobs[id]; job != nil && job.BatchID == batchID && (job.Status == "paused" || job.Status == "error") {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()
	n := 0
	for _, id := range ids {
		if m.StartJob(acc, id) {
			n++
		}
	}
	return n
}

func (m *RemoteManager) PauseJob(id string) bool {
	m.mu.Lock()
	job := m.jobs[id]
	if job == nil || (job.Status != "queued" && job.Status != "downloading" && job.Status != "error") {
		m.mu.Unlock()
		return false
	}
	job.Status = "paused"
	cancel := m.cancels[id]
	m.saveLocked()
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	m.wake(id)
	return true
}

func (m *RemoteManager) PauseJobs(batchID string) int {
	m.mu.Lock()
	var ids []string
	for _, id := range m.order {
		if job := m.jobs[id]; job != nil && job.BatchID == batchID {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()
	n := 0
	for _, id := range ids {
		if m.PauseJob(id) {
			n++
		}
	}
	return n
}

func (m *RemoteManager) RemoveBatch(batchID string, deleteData bool) int {
	jobs := m.BatchJobs(batchID)
	for _, job := range jobs {
		m.Cancel(job.ID)
		if deleteData {
			_ = os.Remove(job.Dest)
			_ = os.Remove(job.Dest + ".part")
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	kept := m.order[:0]
	for _, id := range m.order {
		if job := m.jobs[id]; job != nil && job.BatchID == batchID {
			delete(m.jobs, id)
			continue
		}
		kept = append(kept, id)
	}
	m.order = kept
	m.saveLocked()
	return len(jobs)
}

// PruneStaging removes the now-empty folders a sorted batch leaves behind.
func (m *RemoteManager) PruneStaging(scanPath string) {
	if scanPath == "" {
		return
	}
	var dirs []string
	_ = filepath.WalkDir(scanPath, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, path)
		}
		return nil
	})
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, dir := range dirs {
		_ = os.Remove(dir)
	}
}

// ScanPath is the staging folder this batch was downloaded into.
func (m *RemoteManager) ScanPath(batchID string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range m.order {
		if job := m.jobs[id]; job != nil && job.BatchID == batchID && job.ScanPath != "" {
			return job.ScanPath
		}
	}
	return ""
}

func (m *RemoteManager) BatchJobs(batchID string) []RemoteJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []RemoteJob
	for _, id := range m.order {
		if job := m.jobs[id]; job != nil && job.BatchID == batchID {
			out = append(out, *job)
		}
	}
	return out
}

func (m *RemoteManager) CancelBatch(batchID string) {
	m.mu.Lock()
	var ids []string
	for _, id := range m.order {
		if job := m.jobs[id]; job != nil && job.BatchID == batchID {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Cancel(id)
	}
}

func (m *RemoteManager) Start(acc RemoteAccount, item remoteItem, root string) RemoteJob {
	jobs := m.StartBatch(acc, []remoteItem{item}, root, item.Name, item.ID, false)
	if len(jobs) == 0 {
		return RemoteJob{}
	}
	return jobs[0]
}

func (m *RemoteManager) StartBatch(acc RemoteAccount, items []remoteItem, root, title, imageItem string, replace bool) []RemoteJob {
	batchID := remoteID()
	if strings.TrimSpace(title) == "" {
		if len(items) > 0 {
			title = items[0].SeriesName
			if title == "" {
				title = items[0].Name
			}
		}
	}
	out := make([]RemoteJob, 0, len(items))
	for _, item := range items {
		dest, scan := remoteDest(root, item)
		job := &RemoteJob{
			ID:         remoteID(),
			AccountID:  acc.ID,
			BatchID:    batchID,
			BatchTitle: title,
			ImageItem:  imageItem,
			ItemID:     item.ID,
			Title:      item.Name,
			MediaType:  "movie",
			Dest:       dest,
			ScanPath:   scan,
			Status:     "queued",
			Replace:    replace,
			CreatedAt:  time.Now(),
		}
		if item.Type == "Episode" {
			job.MediaType = "episode"
			job.Season = item.ParentIndexNumber
			job.Episode = item.IndexNumber
			job.Title = item.SeriesName + " " + fmt.Sprintf("S%02dE%02d", item.ParentIndexNumber, item.IndexNumber)
		}
		if len(item.MediaSources) > 0 {
			job.Total = item.MediaSources[0].Size
		}
		if info, err := os.Stat(dest); err == nil && !info.IsDir() && (job.Total <= 0 || info.Size() == job.Total) {
			job.Status = "done"
			job.Done = info.Size()
			job.Total = info.Size()
			job.FinishedAt = time.Now()
		} else {
			job.Dest = uniqueRemotePath(dest)
		}
		m.mu.Lock()
		m.jobs[job.ID] = job
		m.order = append(m.order, job.ID)
		m.saveLocked()
		m.mu.Unlock()
		out = append(out, *job)
		if job.Status != "done" {
			m.launch(acc, item, job)
		}
	}
	return out
}

func (m *RemoteManager) download(acc RemoteAccount, item remoteItem, job *RemoteJob) {
	m.sem <- struct{}{}
	defer func() { <-m.sem }()
	m.mu.Lock()
	paused := m.jobs[job.ID] != nil && (m.jobs[job.ID].Status == "cancelled" || m.jobs[job.ID].Status == "paused")
	m.mu.Unlock()
	if paused {
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	m.mu.Lock()
	m.cancels[job.ID] = cancel
	m.jobs[job.ID].Status = "downloading"
	m.jobs[job.ID].Done = 0
	m.jobs[job.ID].Error = ""
	m.mu.Unlock()
	defer func() {
		cancel()
		m.mu.Lock()
		delete(m.cancels, job.ID)
		m.mu.Unlock()
	}()

	if err := os.MkdirAll(filepath.Dir(job.Dest), 0o755); err != nil {
		m.fail(job.ID, err)
		return
	}
	if info, err := os.Stat(job.Dest); err == nil && !info.IsDir() && (job.Total <= 0 || info.Size() == job.Total) {
		m.markDone(job.ID, info.Size())
		return
	}
	tmp := job.Dest + ".part"
	offset := int64(0)
	if info, err := os.Stat(tmp); err == nil && info.Size() > 0 {
		offset = info.Size()
	}
	if job.Total > 0 && offset == job.Total {
		if os.Rename(tmp, job.Dest) == nil {
			m.markDone(job.ID, offset)
			return
		}
	}

	u := strings.TrimRight(acc.URL, "/") + "/Items/" + url.PathEscape(item.ID) + "/Download"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		m.fail(job.ID, err)
		return
	}
	req.Header.Set("Authorization", `MediaBrowser Token="`+acc.Token+`"`)
	if offset > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
	}
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		if ctx.Err() == nil {
			m.fail(job.ID, err)
		}
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && offset > 0 {
		if os.Rename(tmp, job.Dest) == nil {
			m.markDone(job.ID, offset)
			return
		}
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		m.fail(job.ID, fmt.Errorf("remote download: %s", resp.Status))
		return
	}
	if resp.StatusCode == http.StatusOK && offset > 0 {
		offset = 0
	}
	flags := os.O_CREATE | os.O_WRONLY
	if offset > 0 {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(tmp, flags, 0600)
	if err != nil {
		m.fail(job.ID, err)
		return
	}
	m.mu.Lock()
	if resp.ContentLength > 0 && offset == 0 {
		m.jobs[job.ID].Total = resp.ContentLength
	}
	m.jobs[job.ID].Done = offset
	m.mu.Unlock()
	_, copyErr := io.Copy(&remoteProgress{m: m, id: job.ID, w: f}, resp.Body)
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		if ctx.Err() == nil {
			if copyErr == nil {
				copyErr = closeErr
			}
			m.fail(job.ID, copyErr)
		}
		return
	}
	if err := os.Rename(tmp, job.Dest); err != nil {
		m.fail(job.ID, err)
		return
	}
	m.markDone(job.ID, 0)
}

func (m *RemoteManager) markDone(id string, size int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.jobs[id]
	if j == nil || j.Status == "cancelled" {
		return
	}
	j.Status = "done"
	if size > 0 {
		j.Done = size
	}
	if j.Total < j.Done {
		j.Total = j.Done
	}
	j.FinishedAt = time.Now()
	m.saveLocked()
}

type remoteProgress struct {
	m  *RemoteManager
	id string
	w  io.Writer
}

func (p *remoteProgress) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	if n > 0 {
		p.m.mu.Lock()
		if j := p.m.jobs[p.id]; j != nil {
			j.Done += int64(n)
		}
		p.m.mu.Unlock()
	}
	return n, err
}

func (m *RemoteManager) fail(id string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if j := m.jobs[id]; j != nil && j.Status != "cancelled" {
		j.Status = "error"
		j.Error = err.Error()
		j.FinishedAt = time.Now()
	}
	m.saveLocked()
}

func (m *RemoteManager) Cancel(id string) {
	m.mu.Lock()
	cancel := m.cancels[id]
	if j := m.jobs[id]; j != nil && (j.Status == "queued" || j.Status == "downloading" || j.Status == "error" || j.Status == "paused") {
		j.Status = "cancelled"
		j.FinishedAt = time.Now()
	}
	m.saveLocked()
	m.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	m.wake(id)
}

func (m *RemoteManager) ForgetAccount(accountID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var order []string
	for _, id := range m.order {
		if j := m.jobs[id]; j != nil && j.AccountID == accountID {
			delete(m.jobs, id)
			continue
		}
		order = append(order, id)
	}
	m.order = order
	m.saveLocked()
}

func (m *RemoteManager) CancelAccount(accountID string) {
	var ids []string
	m.mu.Lock()
	for id, j := range m.jobs {
		if j.AccountID == accountID {
			ids = append(ids, id)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Cancel(id)
	}
}

type RemoteBatch struct {
	ID        string    `json:"id"`
	AccountID string    `json:"accountId"`
	Title     string    `json:"title"`
	ImageItem string    `json:"imageItem,omitempty"`
	Path      string    `json:"path,omitempty"`
	Total     int64     `json:"total"`
	Done      int64     `json:"done"`
	Jobs      int       `json:"jobs"`
	DoneJobs  int       `json:"doneJobs"`
	Failed    int       `json:"failed"`
	Imported  int       `json:"imported"`
	Cancelled int       `json:"cancelled,omitempty"`
	Paused    int       `json:"paused,omitempty"`
	Status    string    `json:"status"`
	Seasons   string    `json:"seasons,omitempty"`
	Replace   bool      `json:"replace,omitempty"`
	MediaType string    `json:"mediaType,omitempty"`
	Poster    string    `json:"poster,omitempty"`
	Backdrop  string    `json:"backdrop,omitempty"`
	Overview  string    `json:"overview,omitempty"`
	Year      int       `json:"year,omitempty"`
	Manual    bool      `json:"manual,omitempty"`
	CreatedAt time.Time `json:"createdAt"`

	seasonFrom int
	seasonTo   int
}

// Batches bundles the per-episode jobs back into the season or movie the user
// actually asked for, so the dashboard can show one progress bar per request.
func (m *RemoteManager) Batches() []RemoteBatch {
	m.mu.Lock()
	defer m.mu.Unlock()
	changed := false
	unsettled := map[string]bool{}
	for _, job := range m.jobs {
		if !job.Imported || job.Dest == "" {
			continue
		}
		key := job.BatchID
		if key == "" {
			key = job.ID
		}
		// The arr command returns as soon as it accepts the scan. If the file
		// is still in staging after a grace period, the import did not happen.
		if !job.ImportedAt.IsZero() && time.Since(job.ImportedAt) < time.Minute {
			unsettled[key] = true
			continue
		}
		if _, err := os.Stat(job.Dest); err == nil {
			job.Imported = false
			job.ImportedAt = time.Time{}
			job.ImportError = "the file is still in staging"
			changed = true
		}
	}
	if changed {
		m.saveLocked()
	}
	index := map[string]*RemoteBatch{}
	var out []RemoteBatch
	for _, id := range m.order {
		job := m.jobs[id]
		if job == nil {
			continue
		}
		key := job.BatchID
		if key == "" {
			key = job.ID
		}
		b := index[key]
		if b == nil {
			b = &RemoteBatch{
				ID: key, AccountID: job.AccountID, Title: job.BatchTitle,
				ImageItem: job.ImageItem, Path: job.ScanPath, CreatedAt: job.CreatedAt,
			}
			if b.Title == "" {
				b.Title = job.Title
			}
			index[key] = b
		}
		b.Jobs++
		b.Total += job.Total
		b.Done += job.Done
		if s := remoteJobSeason(job); s > 0 {
			if b.seasonFrom == 0 || s < b.seasonFrom {
				b.seasonFrom = s
			}
			if s > b.seasonTo {
				b.seasonTo = s
			}
		}
		if job.Status == "done" || (job.Total > 0 && job.Done >= job.Total) {
			b.DoneJobs++
		}
		if job.Status == "error" {
			b.Failed++
		}
		if job.Status == "cancelled" {
			b.Cancelled++
		}
		if job.Status == "paused" {
			b.Paused++
		}
		if job.MediaType == "episode" {
			b.MediaType = "episode"
		}
		if job.Imported {
			b.Imported++
		}
		if job.Replace {
			b.Replace = true
		}
	}
	// A fully imported batch is finished. A sorted torrent leaves the list, so
	// the batch leaves it too, but only once every import has settled.
	for key, b := range index {
		if b.Jobs == 0 || b.Imported < b.Jobs || unsettled[key] {
			continue
		}
		kept := m.order[:0]
		for _, id := range m.order {
			job := m.jobs[id]
			if job == nil {
				continue
			}
			jobKey := job.BatchID
			if jobKey == "" {
				jobKey = job.ID
			}
			if jobKey == key {
				delete(m.jobs, id)
				continue
			}
			kept = append(kept, id)
		}
		m.order = kept
		delete(index, key)
		changed = true
	}
	if changed {
		m.saveLocked()
	}
	for _, b := range index {
		switch {
		case b.DoneJobs == b.Jobs && b.Failed == 0:
			b.Status = "done"
		case b.Cancelled > 0 && b.DoneJobs+b.Failed+b.Cancelled+b.Paused == b.Jobs:
			b.Status = "cancelled"
		case b.Paused > 0 && b.DoneJobs+b.Failed+b.Cancelled+b.Paused == b.Jobs:
			b.Status = "paused"
		case b.Failed > 0 && b.DoneJobs+b.Failed == b.Jobs:
			b.Status = "error"
		default:
			b.Status = "downloading"
		}
		switch {
		case b.seasonFrom > 0 && b.seasonTo > b.seasonFrom:
			b.Seasons = fmt.Sprintf("S%d-S%d", b.seasonFrom, b.seasonTo)
		case b.seasonFrom > 0:
			b.Seasons = fmt.Sprintf("S%d", b.seasonFrom)
		}
		out = append(out, *b)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > 50 {
		out = out[:50]
	}
	return out
}

func remoteJobSeason(job *RemoteJob) int {
	if job.Season > 0 {
		return job.Season
	}
	if n := digitsAfter(job.Title, "S", "E"); n > 0 {
		return n
	}
	return digitsAfter(filepath.Base(filepath.Dir(job.Dest)), "Season ", "")
}

func digitsAfter(s, prefix, suffix string) int {
	for i := 0; i+len(prefix) <= len(s); i++ {
		if !strings.EqualFold(s[i:i+len(prefix)], prefix) {
			continue
		}
		j := i + len(prefix)
		start := j
		n := 0
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			n = n*10 + int(s[j]-'0')
			j++
		}
		if j == start {
			continue
		}
		if suffix == "" || (j+len(suffix) <= len(s) && strings.EqualFold(s[j:j+len(suffix)], suffix)) {
			return n
		}
	}
	return 0
}

func (m *RemoteManager) List() []RemoteJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]RemoteJob, 0, len(m.order))
	for i := len(m.order) - 1; i >= 0; i-- {
		if j := m.jobs[m.order[i]]; j != nil {
			out = append(out, *j)
		}
	}
	if len(out) > 100 {
		out = out[:100]
	}
	return out
}

func (m *RemoteManager) Get(id string) (RemoteJob, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return RemoteJob{}, false
	}
	return *j, true
}

// MarkSorted records a file the sorter has already moved out of staging. The
// move is synchronous, so the import needs no settling period.
func (m *RemoteManager) MarkSorted(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if j := m.jobs[id]; j != nil {
		j.Imported = true
		j.ImportedAt = time.Now().Add(-2 * time.Minute)
		j.ImportError = ""
		m.saveLocked()
	}
}

func (m *RemoteManager) MarkImported(id string, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if j := m.jobs[id]; j != nil {
		j.ImportError = ""
		if err != nil {
			j.ImportError = err.Error()
			j.Imported = false
			j.ImportedAt = time.Time{}
		} else {
			j.Imported = true
			j.ImportedAt = time.Now()
			j.ImportError = ""
		}
		m.saveLocked()
	}
}
