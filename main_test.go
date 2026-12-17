package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// TestMain 让测试进程用临时的主目录：有用例会在设置里保存配置，不能
// 覆盖用户真实的 ~/.fairyterminal/config.json。真实缓存里已有的
// libghostty-vt 仍指给 MyGo，免得换主目录后每次重新下载。
func TestMain(m *testing.M) {
	if os.Getenv("MYGO_GHOSTTY_VT") == "" {
		if dir, err := os.UserCacheDir(); err == nil {
			if found, _ := filepath.Glob(filepath.Join(dir, "mygo", "natives", "*", "libghostty-vt*")); len(found) > 0 {
				os.Setenv("MYGO_GHOSTTY_VT", found[0])
			}
		}
	}
	home, err := os.MkdirTemp("", "fairyterminal-test-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "测试主目录创建失败：", err)
		os.Exit(1)
	}
	os.Setenv("HOME", home)
	os.Setenv("USERPROFILE", home)
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}
