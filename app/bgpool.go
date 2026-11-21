package app

import (
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// bgPool serves rotating login backgrounds from a directory tree, e.g. a
// Jellyfin metadata folder full of backdrop art. Only cinematic landscape
// files are eligible: names starting with backdrop or fanart, still images,
// at least 100KB (which skips thumbnails and icons).
//
// The tree is walked in the background and the list refreshes every 15
// minutes, so library additions show up without a restart and no request
// ever blocks on a filesystem walk.
type bgPool struct {
	mu       sync.Mutex
	dir      string
	files    []string
	scanned  time.Time
	scanning bool
}

func newBGPool(dir string) *bgPool {
	p := &bgPool{dir: dir}
	go p.rescan()
	return p
}

func (p *bgPool) get() string {
	p.mu.Lock()
	files := p.files
	stale := time.Since(p.scanned) > 15*time.Minute
	if stale && !p.scanning {
		p.scanning = true
		go p.rescan()
	}
	p.mu.Unlock()

	if len(files) == 0 {
		return ""
	}
	return files[rand.Intn(len(files))]
}

func (p *bgPool) rescan() {
	files := scanBackgrounds(p.dir)

	p.mu.Lock()
	p.files = files
	p.scanned = time.Now()
	p.scanning = false
	p.mu.Unlock()

	if len(files) == 0 {
		infoLog.Printf("loginBackground: no usable images under %s", p.dir)
	} else {
		infoLog.Printf("loginBackground: %d images under %s", len(files), p.dir)
	}
}

func scanBackgrounds(dir string) []string {
	var out []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if len(out) >= 2000 {
			return filepath.SkipAll
		}
		name := strings.ToLower(d.Name())
		if !strings.HasPrefix(name, "backdrop") && !strings.HasPrefix(name, "fanart") {
			return nil
		}
		switch filepath.Ext(name) {
		case ".jpg", ".jpeg", ".png", ".webp":
		default:
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() < 100<<10 {
			return nil
		}
		out = append(out, path)
		return nil
	})
	return out
}

// backgroundPoolFor decides whether loginBackground names a directory pool.
// Remote URLs and single files are handled elsewhere; this returns nil for
// both, plus for anything unreadable.
func backgroundPoolFor(bg string) *bgPool {
	bg = strings.TrimSpace(bg)
	if bg == "" || isRemoteURL(bg) {
		return nil
	}
	info, err := os.Stat(bg)
	if err != nil || !info.IsDir() {
		return nil
	}
	return newBGPool(bg)
}
