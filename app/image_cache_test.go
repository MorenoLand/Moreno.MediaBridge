package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestImageCacheStoresAndEvicts(t *testing.T) {
	dir := t.TempDir()
	cache := newImageCache(dir, 1)
	data := bytes.Repeat([]byte("x"), 700<<10)
	cache.Put("one", data)
	if got, ok := cache.Get("one"); !ok || len(got) != len(data) {
		t.Fatal("cache miss for first image")
	}
	cache.Put("two", data)
	cache.Put("three", data)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var total int64
	for _, entry := range entries {
		info, _ := entry.Info()
		total += info.Size()
	}
	if total > 1<<20 {
		t.Fatalf("cache over cap: %d", total)
	}
	if _, err := os.Stat(filepath.Join(dir, "one")); err == nil {
		t.Fatal("oldest entry should have been evicted")
	}
}

func TestImageCacheDisabled(t *testing.T) {
	cache := newImageCache(t.TempDir(), 0)
	cache.Put("one", []byte("data"))
	if _, ok := cache.Get("one"); ok {
		t.Fatal("disabled cache returned data")
	}
}
