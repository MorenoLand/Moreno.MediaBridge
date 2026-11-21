package app

import (
	"io"
	"log"
	"os"
	"sync"
)

// infoLog is stdout: startup, access lines, and successful operations. The
// standard logger stays on stderr. Both point at the same file once
// setupLogging runs, so the dashboard keeps one log instead of two.
var infoLog = log.New(os.Stdout, "", log.LstdFlags)

// sizeWriter appends to one file and truncates it before a write that would
// push it past the configured cap.
type sizeWriter struct {
	mu   sync.Mutex
	path string
	max  int64
	f    *os.File
	size int64
}

func (w *sizeWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			return 0, err
		}
		w.f = f
		if info, statErr := f.Stat(); statErr == nil {
			w.size = info.Size()
		}
	}
	if w.max > 0 && w.size+int64(len(p)) > w.max {
		if err := w.f.Truncate(0); err != nil {
			return 0, err
		}
		if _, err := w.f.Seek(0, io.SeekStart); err != nil {
			return 0, err
		}
		w.size = 0
	}
	n, err := w.f.Write(p)
	w.size += int64(n)
	return n, err
}

// setupLogging sends both loggers to one file, still echoing to the console
// when the binary runs interactively. maxBytes <= 0 leaves the file uncapped.
func setupLogging(path string, maxBytes int64) {
	if path == "" {
		return
	}
	out := io.MultiWriter(os.Stdout, &sizeWriter{path: path, max: maxBytes})
	infoLog.SetOutput(out)
	log.SetOutput(out)
}
