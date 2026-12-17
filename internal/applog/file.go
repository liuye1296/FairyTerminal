package applog

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Defaults for log files: at most 1 MiB per file, and retained for 7 days.
const (
	DefaultMaxSize   = int64(1 << 20)
	DefaultRetention = 7 * 24 * time.Hour
)

// RotatingFile is a log file that rotates to path+".1" when it would grow
// past maxSize. Rotated backups older than retention are removed when the
// file is opened and periodically as it is written.
type RotatingFile struct {
	mu        sync.Mutex
	path      string
	maxSize   int64
	retention time.Duration
	f         *os.File
	size      int64
	lastPrune time.Time
}

// OpenRotating opens path for appended logging, rotating or discarding a
// file older than retention, and removing old rotated backups.
func OpenRotating(path string, maxSize int64, retention time.Duration) (*RotatingFile, error) {
	if maxSize <= 0 {
		maxSize = DefaultMaxSize
	}
	if retention <= 0 {
		retention = DefaultRetention
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	w := &RotatingFile{path: path, maxSize: maxSize, retention: retention}
	now := time.Now()
	if fi, err := os.Stat(path); err == nil {
		switch {
		case now.Sub(fi.ModTime()) > retention:
			// 所有内容都已超过保留期，直接重新开始。
			_ = os.Remove(path)
		case fi.Size() >= maxSize:
			backup := path + ".1"
			_ = os.Remove(backup)
			if err := os.Rename(path, backup); err != nil && !os.IsNotExist(err) {
				return nil, err
			}
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	w.f = f
	if fi, err := f.Stat(); err == nil {
		w.size = fi.Size()
	}
	w.lastPrune = now
	w.pruneBackups(now)
	return w, nil
}

// Write appends p, rotating first when it would pass maxSize.
func (w *RotatingFile) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return 0, os.ErrClosed
	}
	now := time.Now()
	if w.lastPrune.IsZero() || now.Sub(w.lastPrune) >= time.Hour {
		w.pruneBackups(now)
		w.lastPrune = now
	}
	if w.size > 0 && w.size+int64(len(p)) > w.maxSize {
		if err := w.rotate(); err != nil {
			// 轮转失败时继续写当前文件，别丢日志。
			w.reopen()
		}
	}
	n, err := w.f.Write(p)
	w.size += int64(n)
	return n, err
}

// Close closes the file.
func (w *RotatingFile) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.f == nil {
		return nil
	}
	err := w.f.Close()
	w.f = nil
	return err
}

// File returns the underlying file, or nil before OpenRotating succeeds.
func (w *RotatingFile) File() *os.File {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.f
}

// rotate moves the current file to path+".1" and starts a fresh one.
func (w *RotatingFile) rotate() error {
	if w.f != nil {
		w.f.Close()
		w.f = nil
	}
	backup := w.path + ".1"
	_ = os.Remove(backup)
	if err := os.Rename(w.path, backup); err != nil && !os.IsNotExist(err) {
		w.reopen()
		return err
	}
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	w.f = f
	w.size = 0
	w.lastPrune = time.Now()
	w.pruneBackups(time.Now())
	return nil
}

// reopen reopens the current path for writing after a failed rotation.
func (w *RotatingFile) reopen() {
	if w.f != nil {
		return
	}
	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	w.f = f
	if fi, err := f.Stat(); err == nil {
		w.size = fi.Size()
	}
}

// pruneBackups removes numbered backups of the log that are older than
// retention.
func (w *RotatingFile) pruneBackups(now time.Time) {
	dir := filepath.Dir(w.path)
	base := filepath.Base(w.path)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := now.Add(-w.retention)
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, base+".") {
			continue
		}
		suffix := strings.TrimPrefix(name, base+".")
		if suffix == "" || !allDigits(suffix) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(cutoff) {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
