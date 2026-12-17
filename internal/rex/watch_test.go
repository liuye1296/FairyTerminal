//go:build darwin || linux || windows

package rex

import (
	"net"
	"runtime"
	"testing"
	"time"
)

func TestWatchSessions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("测试命令使用本地 Unix 解释器")
	}
	s := &Server{sessions: make(map[string]*session), hostDone: make(chan struct{}), quit: make(chan struct{})}
	close(s.hostDone)
	local, remote := net.Pipe()
	c := &Client{conn: local, pending: make(map[int64]chan Response), closed: make(chan struct{})}
	go c.read()
	stopped := make(chan struct{})
	go func() { defer close(stopped); s.handle(remote) }()
	defer func() {
		c.Close()
		<-stopped
		s.mu.Lock()
		defer s.mu.Unlock()
		if len(s.watches) != 0 {
			t.Error("连接关闭后仍保留订阅")
		}
	}()
	h, err := c.Hello()
	if err != nil || !h.Watch {
		t.Fatalf("服务端未声明订阅支持：%v", err)
	}
	create := func() string {
		t.Helper()
		in, err := c.Create(CreateOptions{Command: []string{"/bin/sh", "-c", `read x; printf '\033]7501;state=working\007'; read y`}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			ss, err := s.session(in.ID)
			if err == nil {
				ss.kill()
			}
		})
		return in.ID
	}
	first := create()
	create()
	watch := func() SessionBatch {
		t.Helper()
		b, err := c.Watch()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if b := watch(); !b.Full || len(b.Sessions) != 2 {
		t.Fatalf("首次订阅应返回两个会话：%+v", b)
	}
	// 没有任何输出时只在核对期限到达后返回。
	start := time.Now()
	if b := watch(); !b.Full || len(b.Sessions) != 2 || time.Since(start) < reconcileEvery/2 {
		t.Fatalf("空闲核对异常，等待 %v，收到 %+v", time.Since(start), b)
	}
	ss, err := s.session(first)
	if err != nil {
		t.Fatal(err)
	}
	ss.input([]byte("开始\n"))
	for range 100 {
		s.notify(first)
	}
	b := watch()
	if b.Full || len(b.Sessions) != 1 || b.Sessions[0].ID != first {
		t.Fatalf("变化未按会话合并：%+v", b)
	}
	if b.Sessions[0].Status == nil {
		b = watch()
	}
	if b.Full || len(b.Sessions) != 1 || b.Sessions[0].Status == nil || b.Sessions[0].Status.State != "working" {
		t.Fatalf("未收到程序状态：%+v", b)
	}
	type result struct {
		batch SessionBatch
		err   error
	}
	waiting := make(chan result, 1)
	go func() { batch, err := c.Watch(); waiting <- result{batch, err} }()
	deadline := time.Now().Add(time.Second)
	for {
		s.mu.Lock()
		busy := false
		for w := range s.watches {
			busy = w.busy
		}
		s.mu.Unlock()
		if busy {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("订阅未进入等待状态")
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := c.List(); err != nil || time.Now().After(deadline) {
		t.Fatalf("订阅阻塞其他请求：%v", err)
	}
	ss.input([]byte("退出\n"))
	r := <-waiting
	if r.err != nil || r.batch.Full || len(r.batch.Sessions) != 1 {
		t.Fatalf("退出增量异常：%+v", r)
	}
	if !r.batch.Sessions[0].Exited {
		b = watch()
		if b.Full || len(b.Sessions) != 1 || !b.Sessions[0].Exited {
			t.Fatalf("未收到退出通知：%+v", b)
		}
	}
}

func TestProgramChangeSignal(t *testing.T) {
	var r ProgramRecords
	for _, tc := range []struct {
		data string
		want bool
	}{
		{"普通输出", false}, {"\x1b]7501;?", false}, {"\a", false},
		{"\x1b]7501;state=work", false}, {"ing\a", true}, {"\x1b]7501;state=clear\a", true},
	} {
		if _, got := r.feed([]byte(tc.data)); got != tc.want {
			t.Fatalf("输出 %q 的变化标记为 %v", tc.data, got)
		}
	}
}
