package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
)

// UserPolicy overrides the global request defaults for one Jellyfin account.
type UserPolicy struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	AllowRequests bool   `json:"allowRequests"`
	AutoApprove   bool   `json:"autoApprove"`
}

// UserPolicyStore keeps per-user overrides in users.json.
type UserPolicyStore struct {
	mu   sync.Mutex
	path string
	m    map[string]UserPolicy
}

func loadUserPolicyStore(path string) (*UserPolicyStore, error) {
	st := &UserPolicyStore{path: path, m: map[string]UserPolicy{}}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &st.m); err != nil {
		return nil, fmt.Errorf("users.json: %w", err)
	}
	return st, nil
}

func (st *UserPolicyStore) saveLocked() error { return saveJSON(st.path, st.m) }

func (st *UserPolicyStore) Get(id string) (UserPolicy, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	policy, ok := st.m[id]
	return policy, ok
}

func (st *UserPolicyStore) List() []UserPolicy {
	st.mu.Lock()
	defer st.mu.Unlock()
	out := make([]UserPolicy, 0, len(st.m))
	for _, policy := range st.m {
		out = append(out, policy)
	}
	return out
}

func (st *UserPolicyStore) Upsert(policy UserPolicy) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.m[policy.ID] = policy
	return st.saveLocked()
}
