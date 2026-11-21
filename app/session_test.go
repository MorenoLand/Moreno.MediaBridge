package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSessionPersistenceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "sessions.json")

	a := NewSessionStore(file)
	id, _ := a.Create("admin", "u1", true, time.Hour, true)
	if _, ok := a.Get(id); !ok {
		t.Fatalf("fresh persistent session not found")
	}
	// A short session must not survive a restart.
	shortID, _ := a.Create("guest", "u2", false, time.Hour, false)
	if _, ok := a.Get(shortID); !ok {
		t.Fatalf("fresh short session not found")
	}

	// The file must exist and must never contain a raw session ID.
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("sessions file not written: %v", err)
	}
	if strings.Contains(string(raw), id) || strings.Contains(string(raw), shortID) {
		t.Errorf("sessions file leaks a raw session ID")
	}

	// A new store over the same file recovers the persistent session only.
	b := NewSessionStore(file)
	b.Load()
	sess, ok := b.Get(id)
	if !ok {
		t.Fatalf("persistent session lost across restart")
	}
	if sess.Username != "admin" || !sess.IsAdmin {
		t.Errorf("recovered session mangled: %+v", sess)
	}
	if _, ok := b.Get(shortID); ok {
		t.Errorf("short session survived a restart and should not have")
	}
}

func TestSessionPersistenceExpiry(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "sessions.json")

	a := NewSessionStore(file)
	id, _ := a.Create("admin", "u1", true, time.Nanosecond, true)
	time.Sleep(5 * time.Millisecond)

	b := NewSessionStore(file)
	b.Load()
	if _, ok := b.Get(id); ok {
		t.Errorf("expired session loaded and should have been pruned")
	}
}

func TestSessionPersistenceLogout(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "sessions.json")

	a := NewSessionStore(file)
	id, _ := a.Create("admin", "u1", true, time.Hour, true)
	a.Delete(id)

	b := NewSessionStore(file)
	b.Load()
	if _, ok := b.Get(id); ok {
		t.Errorf("logged-out session came back after restart")
	}
}

func TestSessionPersistenceCorruptFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "sessions.json")
	if err := os.WriteFile(file, []byte("{nope"), 0600); err != nil {
		t.Fatal(err)
	}

	s := NewSessionStore(file)
	s.Load() // must not panic, store stays usable
	s.Create("admin", "u1", true, time.Hour, true)
	if got := s.Count(); got != 1 {
		t.Errorf("store unusable after corrupt file: count=%d", got)
	}
}
