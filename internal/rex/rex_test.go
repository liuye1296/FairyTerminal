//go:build darwin || linux || windows

package rex

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSessionStarshipConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	inherited := "STARSHIP_CONFIG=" + filepath.Join(home, "starship.toml")
	t.Setenv("STARSHIP_CONFIG", filepath.Join(home, "starship.toml"))
	if env := sessionEnv("test", nil); !slices.Contains(env, inherited) {
		t.Fatal("没有 GoRex 专用配置时应继承 Starship 配置")
	}
	dir := filepath.Join(home, ".fairyterminal")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "starship.toml")
	if err := os.WriteFile(path, []byte("add_newline = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if env := sessionEnv("test", nil); slices.Contains(env, inherited) || !slices.Contains(env, "STARSHIP_CONFIG="+path) {
		t.Fatal("GoRex 终端应使用自己的 Starship 配置")
	}
	if "STARSHIP_CONFIG="+os.Getenv("STARSHIP_CONFIG") != inherited {
		t.Fatal("会话设置不应修改进程继承的 Starship 配置")
	}
}

func TestSessionEnvSetsOurTermProgram(t *testing.T) {
	t.Setenv("TERM_PROGRAM", "elyterminal")
	t.Setenv("TERM_PROGRAM_VERSION", "0.2.4")
	t.Setenv("PI_HYPERLINKS", "0")
	t.Setenv("PI_IMAGE_PROTOCOL", "none")
	t.Setenv("PI_PROGRAM_STATUS", "0")
	t.Setenv("PI_TRUE_COLOR", "0")
	old := ProgramVersion
	ProgramVersion = "1.2.3"
	t.Cleanup(func() { ProgramVersion = old })

	env := sessionEnv("test", nil)
	for _, want := range []string{
		"TERM_PROGRAM=FairyTerminal",
		"TERM_PROGRAM_VERSION=1.2.3",
		"PI_HYPERLINKS=1",
		"PI_IMAGE_PROTOCOL=kitty",
		"PI_PROGRAM_STATUS=1",
		"PI_TRUE_COLOR=1",
	} {
		if !slices.Contains(env, want) {
			t.Fatalf("会话环境应设置 %s，得到 %q", want, env)
		}
	}
	for _, inherited := range []string{
		"TERM_PROGRAM=elyterminal",
		"TERM_PROGRAM_VERSION=0.2.4",
		"PI_HYPERLINKS=0",
		"PI_IMAGE_PROTOCOL=none",
		"PI_PROGRAM_STATUS=0",
		"PI_TRUE_COLOR=0",
	} {
		if slices.Contains(env, inherited) {
			t.Fatalf("不应继承外部终端的 %s", inherited)
		}
	}
}

func TestServer(t *testing.T) {
	// A short path, for the socket: macOS's temporary directory is long.
	base, shell, work := "/tmp", "/bin/sh", "/tmp"
	// The command prints "hello" without the line typed showing it, and
	// runs a program for a while.
	typed, sleeper := "echo he''llo; sleep 1\n", "sleep"
	if runtime.GOOS == "windows" {
		base, shell, work = "", "cmd.exe", os.TempDir()
		typed, sleeper = "echo he^llo & ping -n 3 127.0.0.1 >nul\r", "ping"
	}
	dir, err := os.MkdirTemp(base, "rex")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	t.Setenv("GOREX_DIR", dir)
	go Serve()
	var c *Client
	for i := 0; i < 100; i++ {
		if _, err := os.Stat(filepath.Join(dir, "server.sock")); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	c, err = Connect()
	if err != nil {
		t.Fatal(err)
	}
	defer c.Shutdown()
	h, err := c.Hello()
	if err != nil || h.Version != ProtocolVersion {
		t.Fatalf("hello %+v %v", h, err)
	}
	t.Logf("host %+v", h.Host)
	info, err := c.Create(CreateOptions{Command: []string{shell}, Dir: work, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	s := c.Stream(info.ID, 80, 24)
	s.Resize(100, 30)
	s.Write([]byte(typed))
	var out bytes.Buffer
	buf := make([]byte, 4096)
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(out.String(), "hello") && time.Now().Before(deadline) {
		n, err := s.Read(buf)
		out.Write(buf[:n])
		if err != nil {
			break
		}
	}
	if !strings.Contains(out.String(), "hello") {
		t.Fatalf("output %q", out.String())
	}
	time.Sleep(200 * time.Millisecond)
	list, err := c.List()
	if err != nil || len(list) != 1 {
		t.Fatalf("list %+v %v", list, err)
	}
	in := list[0]
	t.Logf("info %+v", in)
	if !strings.EqualFold(in.Program, sleeper) || in.Idle || in.Cols != 100 {
		t.Errorf("info %+v", in)
	}
	if !strings.HasSuffix(strings.ToLower(in.Dir), strings.ToLower(work)) {
		t.Errorf("dir %q", in.Dir)
	}
	s.Close()
	// Attaching again replays what it printed.
	s2 := c.Stream(info.ID, 100, 30)
	s2.Resize(100, 30)
	n, _ := s2.Read(buf)
	if !strings.Contains(string(buf[:n]), "hello") {
		t.Errorf("replay %q", buf[:n])
	}
	if err := c.Kill(info.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := c.List(); len(list) != 0 {
		t.Errorf("sessions left %+v", list)
	}
}
