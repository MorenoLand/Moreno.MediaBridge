package app

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type fsEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func (s *server) handleFSList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	roots := []fsEntry{}
	seen := map[string]bool{}
	addRoot := func(path string) {
		path = strings.TrimSpace(path)
		if path == "" {
			return
		}
		path = filepath.Clean(path)
		if seen[path] {
			return
		}
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			seen[path] = true
			roots = append(roots, fsEntry{Name: path, Path: path})
		}
	}
	addRoot(s.cfg.Library.Movies)
	addRoot(s.cfg.Library.TV)
	if matches, err := filepath.Glob("[A-Z]:\\"); err == nil {
		for _, drive := range matches {
			addRoot(drive)
		}
	}
	sort.SliceStable(roots, func(i, j int) bool { return roots[i].Path < roots[j].Path })

	path := strings.TrimSpace(r.URL.Query().Get("path"))
	if path == "" {
		writeJSON(w, http.StatusOK, map[string]any{"path": "", "parent": "", "dirs": []fsEntry{}, "roots": roots, "recent": s.cfg.Library.RecentSortRoots})
		return
	}
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path must be absolute"})
		return
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "folder not found"})
		return
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	dirs := make([]fsEntry, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dirs = append(dirs, fsEntry{Name: entry.Name(), Path: filepath.Join(path, entry.Name())})
		if len(dirs) >= 1000 {
			break
		}
	}
	sort.SliceStable(dirs, func(i, j int) bool { return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name) })
	parent := filepath.Dir(path)
	if parent == path {
		parent = ""
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path": path, "parent": parent, "dirs": dirs, "roots": roots,
		"recent": s.cfg.Library.RecentSortRoots,
	})
}

func (s *server) handleFSRecent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if _, ok := s.requireAdmin(w, r); !ok {
		return
	}
	var body struct {
		Path string `json:"path"`
	}
	if !decodeJSON(w, r, 8<<10, &body) {
		return
	}
	path := strings.TrimSpace(body.Path)
	if path == "" || !filepath.IsAbs(path) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path must be absolute"})
		return
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "folder not found"})
		return
	}
	s.rememberSortRoot(path)
	writeJSON(w, http.StatusOK, map[string]any{"recent": s.cfg.Library.RecentSortRoots})
}
