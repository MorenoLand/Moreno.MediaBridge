package app

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// ImageCache stores remote thumbnails on disk up to a configured size cap.
type ImageCache struct {
	mu      sync.Mutex
	dir     string
	maxSize int64
}

func newImageCache(dir string, maxMB int) *ImageCache {
	cache := &ImageCache{dir: dir, maxSize: int64(maxMB) << 20}
	if cache.maxSize > 0 {
		_ = os.MkdirAll(dir, 0700)
	}
	return cache
}

func imageCacheKey(accountID, item, kind string) string {
	sum := sha256.Sum256([]byte(accountID + "|" + item + "|" + kind))
	return hex.EncodeToString(sum[:])
}

func (c *ImageCache) SetLimit(maxMB int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.maxSize = int64(maxMB) << 20
	if c.maxSize <= 0 {
		entries, _ := os.ReadDir(c.dir)
		for _, entry := range entries {
			_ = os.Remove(filepath.Join(c.dir, entry.Name()))
		}
		return
	}
	_ = os.MkdirAll(c.dir, 0700)
	c.trimLocked()
}

func (c *ImageCache) Get(key string) ([]byte, bool) {
	if c.maxSize <= 0 {
		return nil, false
	}
	path := filepath.Join(c.dir, key)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	now := time.Now()
	_ = os.Chtimes(path, now, now)
	return data, true
}

func (c *ImageCache) Put(key string, data []byte) {
	if c.maxSize <= 0 || len(data) == 0 || len(data) > 8<<20 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := os.WriteFile(filepath.Join(c.dir, key), data, 0600); err != nil {
		return
	}
	c.trimLocked()
}

type cacheEntry struct {
	path    string
	size    int64
	modTime time.Time
}

func (c *ImageCache) trimLocked() {
	entries, err := os.ReadDir(c.dir)
	if err != nil {
		return
	}
	var files []cacheEntry
	var total int64
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, cacheEntry{
			path: filepath.Join(c.dir, entry.Name()), size: info.Size(), modTime: info.ModTime(),
		})
		total += info.Size()
	}
	if total <= c.maxSize {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].modTime.Before(files[j].modTime) })
	for _, file := range files {
		if total <= c.maxSize {
			break
		}
		if err := os.Remove(file.path); err == nil {
			total -= file.size
		}
	}
}

// ensure io stays available for callers using cached readers.
