package app

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"sync"
	"time"
)

// Session is what we know about a logged-in user. We deliberately do NOT keep
// the Jellyfin access token: it is used once at login to prove the credentials
// were good, then discarded. The cookie only ever carries the random ID below.
type Session struct {
	Username       string
	JellyfinUserID string
	IsAdmin        bool
	Expires        time.Time
	// Persistent marks remember-me sessions, the only ones written to disk.
	// A restart keeps those logins alive; anything else stays memory-only.
	Persistent bool
	// Method records how the session was established: "jelly" or "trans".
	Method string
	// JellyfinToken is kept in memory only for library lookups; it is never
	// written to sessions.json.
	JellyfinToken string `json:"-"`
}

// SessionStore is a session table backed by memory, with remember-me sessions
// additionally persisted to disk (as hashes, never raw IDs) so they survive
// restarts. Short sessions deliberately do not survive: a restart signs
// those out, and there is no credential material on disk either way.
type SessionStore struct {
	mu   sync.Mutex
	m    map[string]Session
	file string
}

func NewSessionStore(file string) *SessionStore {
	return &SessionStore{m: make(map[string]Session), file: file}
}

// hashID maps a raw session ID to its storage key. The file holds hashes
// only, so stealing it yields no usable session.
func hashID(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}

// Create mints a new session with a cryptographically random ID and the
// given lifetime. When persistent it is also written to disk.
func (s *SessionStore) Create(username, jellyfinUserID string, isAdmin bool, ttl time.Duration, persistent bool) (string, Session) {
	return s.CreateWithMethod(username, jellyfinUserID, isAdmin, ttl, persistent, "")
}

// CreateWithMethod is Create plus the sign-in method that produced the
// session, so the UI can tell a Transmission login from a Jellyfin one.
func (s *SessionStore) CreateWithMethod(username, jellyfinUserID string, isAdmin bool, ttl time.Duration, persistent bool, method string) (string, Session) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		// crypto/rand failing means the system is unusable; a predictable ID
		// would be worse than a hard failure.
		panic("crypto/rand unavailable: " + err.Error())
	}
	id := hex.EncodeToString(raw)

	sess := Session{
		Username:       username,
		JellyfinUserID: jellyfinUserID,
		IsAdmin:        isAdmin,
		Expires:        time.Now().Add(ttl),
		Persistent:     persistent,
		Method:         method,
	}

	s.mu.Lock()
	s.m[hashID(id)] = sess
	changed := persistent
	s.mu.Unlock()

	if changed {
		s.save()
	}

	return id, sess
}

// SetJellyfinToken attaches the Jellyfin access token to a session. It is
// memory-only and disappears on restart, like the credential it came from.
func (s *SessionStore) SetJellyfinToken(id, token string) {
	key := hashID(id)
	s.mu.Lock()
	if sess, ok := s.m[key]; ok {
		sess.JellyfinToken = token
		s.m[key] = sess
	}
	s.mu.Unlock()
}

// Get returns the session for a raw cookie ID if it exists and has not
// expired. Expired entries are dropped on access.
func (s *SessionStore) Get(id string) (Session, bool) {
	if id == "" {
		return Session{}, false
	}

	key := hashID(id)

	s.mu.Lock()
	defer s.mu.Unlock()

	sess, ok := s.m[key]
	if !ok {
		return Session{}, false
	}
	if time.Now().After(sess.Expires) {
		delete(s.m, key)
		return Session{}, false
	}
	return sess, true
}

// Delete removes a session (logout).
func (s *SessionStore) Delete(id string) {
	if id == "" {
		return
	}

	s.mu.Lock()
	_, ok := s.m[hashID(id)]
	delete(s.m, hashID(id))
	s.mu.Unlock()

	if ok {
		s.save()
	}
}

// Sweep drops expired sessions. Call periodically from a goroutine.
func (s *SessionStore) Sweep() {
	now := time.Now()
	s.mu.Lock()
	changed := false
	for key, sess := range s.m {
		if now.After(sess.Expires) {
			delete(s.m, key)
			changed = changed || sess.Persistent
		}
	}
	s.mu.Unlock()

	if changed {
		s.save()
	}
}

// Count reports the number of live sessions. Used by /api/health.
func (s *SessionStore) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.m)
}

type persistedSession struct {
	IDHash         string    `json:"idHash"`
	Username       string    `json:"username"`
	JellyfinUserID string    `json:"jellyfinUserId"`
	IsAdmin        bool      `json:"isAdmin"`
	Expires        time.Time `json:"expires"`
}

// save writes remember-me sessions to disk. The file holds hashes only and
// is created owner-read-only.
func (s *SessionStore) save() {
	if s.file == "" {
		return
	}

	s.mu.Lock()
	var out []persistedSession
	now := time.Now()
	for key, sess := range s.m {
		if !sess.Persistent || now.After(sess.Expires) {
			continue
		}
		out = append(out, persistedSession{
			IDHash:         key,
			Username:       sess.Username,
			JellyfinUserID: sess.JellyfinUserID,
			IsAdmin:        sess.IsAdmin,
			Expires:        sess.Expires,
		})
	}
	s.mu.Unlock()

	data, err := json.Marshal(out)
	if err != nil {
		return
	}
	tmp := s.file + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return
	}
	_ = os.Rename(tmp, s.file)
}

// Load reads persisted sessions back. A missing file is normal (first run);
// a corrupt one is discarded with a clean slate rather than a crash.
// Call once at startup, before serving.
func (s *SessionStore) Load() {
	if s.file == "" {
		return
	}
	data, err := os.ReadFile(s.file)
	if err != nil {
		return
	}
	var stored []persistedSession
	if err := json.Unmarshal(data, &stored); err != nil {
		return
	}
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range stored {
		if p.IDHash == "" || now.After(p.Expires) {
			continue
		}
		s.m[p.IDHash] = Session{
			Username:       p.Username,
			JellyfinUserID: p.JellyfinUserID,
			IsAdmin:        p.IsAdmin,
			Expires:        p.Expires,
			Persistent:     true,
		}
	}
}

const sessionCookieName = "mediabridge_session"

// setSessionCookie writes the session cookie. secure should be true whenever
// the app is reachable over HTTPS, including via a reverse proxy.
func setSessionCookie(w http.ResponseWriter, id string, secure bool, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    id,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(ttl),
		MaxAge:   int(ttl.Seconds()),
	})
}

func clearSessionCookie(w http.ResponseWriter, secure bool) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
	})
}
