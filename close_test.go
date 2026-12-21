package main

import (
	"path/filepath"
	"slices"
	"testing"

	"gorex/internal/rex"
)

func TestConfirmCloseModes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	for _, tc := range []struct {
		mode        string
		other, last bool
	}{
		{"", true, true}, {"any", true, true}, {"last", false, true}, {"never", false, false}, {"unknown", true, true},
	} {
		if err := writeSettings(path, settings{ConfirmClose: tc.mode}); err != nil {
			t.Fatal(err)
		}
		saved, err := readSettings(path)
		if err != nil || saved.ConfirmClose != tc.mode {
			t.Fatalf("读取关闭设置 %q 失败：%v", tc.mode, err)
		}
		if checkClose(saved.ConfirmClose, false) != tc.other || checkClose(saved.ConfirmClose, true) != tc.last {
			t.Errorf("关闭模式 %q 的提示范围不正确", tc.mode)
		}
	}
}

func TestRunningPrograms(t *testing.T) {
	targets := map[string]int{"a": 1, "b": 1, "c": 2, "d": 2}
	live := []rex.SessionInfo{
		{ID: "a", Program: "zsh", Idle: true},
		{ID: "b", Program: "vim", Exited: true},
		{ID: "e", Program: "ssh"},
	}
	if got := runningPrograms(targets, live, "未知"); len(got) != 0 {
		t.Fatalf("空闲、已退出或其他标签不应触发提示：%v", got)
	}
	live = append(live, rex.SessionInfo{ID: "c", Program: "vim"}, rex.SessionInfo{ID: "d", Program: "node"})
	if got := runningPrograms(targets, live, "未知"); !slices.Equal(got, []string{"2 · node", "2 · vim"}) {
		t.Fatalf("分屏程序列表不正确：%v", got)
	}
}
