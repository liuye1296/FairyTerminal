package applog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRotatingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")
	if err := os.WriteFile(path+".1", []byte("old backup\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(path+".1", old, old); err != nil {
		t.Fatal(err)
	}
	w, err := OpenRotating(path, 32, 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if _, err := os.Stat(path + ".1"); !os.IsNotExist(err) {
		t.Fatalf("超过 7 天的备份应被清理：%v", err)
	}
	if _, err := w.Write([]byte("first line that fills the log\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("second line\n")); err != nil {
		t.Fatal(err)
	}
	backup, err := os.ReadFile(path + ".1")
	if err != nil || !strings.Contains(string(backup), "first line") {
		t.Fatalf("轮转备份内容不对：%q, %v", backup, err)
	}
	current, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(current), "second line") {
		t.Fatalf("当前日志内容不对：%q, %v", current, err)
	}

	oldBackup := path + ".2"
	if err := os.WriteFile(oldBackup, []byte("stale\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(oldBackup, old, old); err != nil {
		t.Fatal(err)
	}
	w.pruneBackups(time.Now())
	if _, err := os.Stat(oldBackup); !os.IsNotExist(err) {
		t.Fatalf("旧编号备份应被清理：%v", err)
	}
}

func TestRotatingFileReplacesStaleLog(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "server.log")
	if err := os.WriteFile(path, []byte("very old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	w, err := OpenRotating(path, 1024, 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Size() != 0 {
		t.Fatalf("超过保留期的当前日志应重新开始，大小为 %d", fi.Size())
	}
}
