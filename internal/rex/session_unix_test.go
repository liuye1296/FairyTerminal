//go:build darwin || linux

package rex

import (
	"testing"
	"time"
)

func TestSessionNormalExitClosesPTY(t *testing.T) {
	s, err := newSession("exit", CreateOptions{Command: []string{"/bin/sh", "-c", "printf 完成"}}, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.done:
	case <-time.After(5 * time.Second):
		s.kill()
		t.Fatal("等待会话退出超时")
	}
	if s.code != 0 || s.output < uint64(len("完成")) {
		t.Fatalf("退出码 %d，读取到 %d 字节", s.code, s.output)
	}
	if _, err := s.p.master.Stat(); err == nil {
		s.p.close()
		t.Fatal("会话退出后伪终端仍然打开")
	}
}

func TestSessionRejectsInvalidResize(t *testing.T) {
	s := session{cols: 80, rows: 24}
	if s.resize(0, 30) || s.resize(100, -1) {
		t.Fatal("接受了无效尺寸")
	}
	s.exited = true
	if s.resize(100, 30) || s.cols != 80 || s.rows != 24 {
		t.Fatal("会话尺寸被意外修改")
	}
}
