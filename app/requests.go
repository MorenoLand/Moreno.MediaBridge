package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

// MediaRequest is a user's ask for a movie or whole/partial season.
type MediaRequest struct {
	ID        string    `json:"id"`
	MediaType string    `json:"mediaType"`
	TMDBID    int64     `json:"tmdbId"`
	Title     string    `json:"title"`
	Year      int       `json:"year"`
	Poster    string    `json:"poster,omitempty"`
	Seasons   []int     `json:"seasons,omitempty"`
	UserID    string    `json:"userId"`
	UserName  string    `json:"userName"`
	Status    string    `json:"status"`
	Note      string    `json:"note,omitempty"`
	Created   time.Time `json:"created"`
	Updated   time.Time `json:"updated"`
}

// RequestStore keeps requests in requests.json.
type RequestStore struct {
	mu    sync.Mutex
	path  string
	items []MediaRequest
}

func loadRequestStore(path string) (*RequestStore, error) {
	st := &RequestStore{path: path}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &st.items); err != nil {
		return nil, fmt.Errorf("requests.json: %w", err)
	}
	return st, nil
}

func (st *RequestStore) saveLocked() error { return saveJSON(st.path, st.items) }

func (st *RequestStore) List() []MediaRequest {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make([]MediaRequest, len(st.items))
	copy(out, st.items)
	return out
}

func (st *RequestStore) Get(id string) (MediaRequest, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for _, req := range st.items {
		if req.ID == id {
			return req, true
		}
	}
	return MediaRequest{}, false
}

func (st *RequestStore) Add(req MediaRequest) (MediaRequest, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	req.ID = fmt.Sprintf("req-%d", time.Now().UnixNano())
	req.Created, req.Updated = time.Now().UTC(), time.Now().UTC()
	st.items = append(st.items, req)
	return req, st.saveLocked()
}

func (st *RequestStore) Update(id string, fn func(*MediaRequest)) (MediaRequest, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	for i := range st.items {
		if st.items[i].ID != id {
			continue
		}
		fn(&st.items[i])
		st.items[i].Updated = time.Now().UTC()
		_ = st.saveLocked()
		return st.items[i], true
	}
	return MediaRequest{}, false
}

func (st *RequestStore) Remove(id string) error {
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
