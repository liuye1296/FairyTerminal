//go:build darwin || linux || windows

package rex

import (
	"bytes"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"gorex/internal/applog"
)

// scrollback is about how many bytes of output a session keeps above its
// screen, for the windows that attach to it.
const scrollback = 8 << 20

// ProgramVersion is the app version sessions report as
// TERM_PROGRAM_VERSION. main sets it from the build's version (mygo.json
// through MyGo's ldflags); builds that do not carry one report "dev".
var ProgramVersion = "dev"

func programVersion() string {
	if v := strings.TrimSpace(ProgramVersion); v != "" {
		return v
	}
	return "dev"
}

// session is a pseudo-terminal of the server and its shell.
type session struct {
	id        string
	shell     string
	created   time.Time
	p         *pty
	directRun bool

	mu sync.Mutex
	// vt is the session's screen, kept by the terminal emulator of the
	// app's terminals without a view: a window attaching gets a snapshot
	// of it at its size, as the session shows it now.
	vt         *terminal.Terminal
	vtIn       *io.PipeWriter
	output     uint64
	bells      atomic.Int64
	clients    map[*attached]struct{}
	lastOutput time.Time
	lastInput  time.Time
	resync     *time.Timer
	exited     bool
	code       int
	cols, rows int
	done       chan struct{}
	// program keeps what programs reported through OSC 7501.
	program ProgramRecords
	notify  func(string)
}

// attached is a connection attached to a session, whose output a
// goroutine writes so that a slow client never holds up the others.
type attached struct {
	conn net.Conn
	out  chan []byte
	once sync.Once
}

func (a *attached) send(p []byte) bool {
	select {
	case a.out <- p:
		return true
	default:
		return false // too far behind: drop it, it attaches again
	}
}

func (a *attached) finish() { a.once.Do(func() { close(a.out) }) }

func (a *attached) writer() {
	for p := range a.out {
		if _, err := a.conn.Write(p); err != nil {
			break
		}
	}
	a.conn.Close()
	for range a.out {
	}
}

func newSession(id string, o CreateOptions, notify func(string)) (*session, error) {
	path, argv, name, err := shellCommand(o.Command)
	if err != nil {
		return nil, err
	}
	cols, rows := o.Cols, o.Rows
	if cols <= 0 || rows <= 0 {
		cols, rows = 80, 24
	}
	dir := o.Dir
	if dir == "" {
		dir, _ = os.UserHomeDir()
	}
	env := sessionEnv(id, o.Env)
	p, err := startPTY(path, argv, dir, env, cols, rows)
	if err != nil {
		return nil, err
	}
	s := &session{
		notify: notify, id: id, shell: name, created: time.Now(), p: p,
		// 设置页只传入交互式 Shell 的路径，带参数的命令可以直接在主进程中执行脚本。
		directRun: len(o.Command) > 1,
		clients:   map[*attached]struct{}{},
		cols:      cols, rows: rows, done: make(chan struct{}),
	}
	// The emulator's Conn reads nothing, and what it would answer programs
	// is dropped: the windows' terminals answer them.
	pr, pw := io.Pipe()
	vt, err := terminal.New(terminal.Options{Conn: discard{pr}, Scrollback: scrollback, OnBell: func() { s.bells.Add(1) }})
	if err != nil {
		p.hangup()
		return nil, err
	}
	vt.Resize(cols, rows)
	s.vt, s.vtIn = vt, pw
	read := make(chan struct{})
	go func() {
		defer close(read)
		guard("session read", s.read)
	}()
	go guard("session wait", func() {
		code := p.wait()
		applog.Debugf("rex: session %s exited with code %d", s.id, code)
		// What it printed last is still to read; then hang up whatever
		// else holds the terminal, as terminal apps do.
		select {
		case <-read:
			p.close()
		case <-time.After(150 * time.Millisecond):
			p.close()
			<-read
		}
		s.mu.Lock()
		s.exited, s.code = true, code
		if s.resync != nil {
			s.resync.Stop()
		}
		for a := range s.clients {
			a.finish()
		}
		clear(s.clients)
		s.mu.Unlock()
		s.notify(s.id)
		close(s.done)
		s.vtIn.Close()
		s.vt.Close()
	})
	return s, nil
}

// sessionEnv returns the environment of a session's shell: the server's,
// without what other terminals set, and what terminal apps set.
func sessionEnv(id string, extra []string) []string {
	// FairyTerminal 的 Starship 配置只传给本应用创建的终端会话（兼容旧版 ~/.gorex）。
	var starshipConfig string
	if home, err := os.UserHomeDir(); err == nil {
		for _, dir := range []string{".fairyterminal", ".gorex"} {
			path := filepath.Join(home, dir, "starship.toml")
			if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
				starshipConfig = path
				break
			}
		}
	}
	var env []string
	hasLang := false
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch {
		case starshipConfig != "" && strings.EqualFold(k, "STARSHIP_CONFIG"):
			continue
		case k == "TERM", k == "COLORTERM", k == "TERM_PROGRAM", k == "TERM_PROGRAM_VERSION",
			k == "TERM_SESSION_ID", k == "TMUX", k == "TMUX_PANE", k == "STY", k == "WINDOWID",
			k == "COLUMNS", k == "LINES", k == "SHLVL", k == "OLDPWD", k == "PWD", k == "_",
			// 这些 PI_* 变量描述的是外层终端能力，不能把宿主终端的值带进来。
			k == "PI_HYPERLINKS", k == "PI_IMAGE_PROTOCOL", k == "PI_PROGRAM_STATUS", k == "PI_TRUE_COLOR",
			strings.HasPrefix(k, "ITERM_"), strings.HasPrefix(k, "GHOSTTY_"), strings.HasPrefix(k, "KITTY_"),
			strings.HasPrefix(k, "VSCODE_"), strings.HasPrefix(k, "WEZTERM_"), strings.HasPrefix(k, "ALACRITTY_"),
			strings.HasPrefix(k, "GOREX_"), strings.HasPrefix(k, "MYGO_"):
			continue
		case k == "LANG" || k == "LC_ALL" || k == "LC_CTYPE":
			hasLang = true
		}
		env = append(env, kv)
	}
	env = append(env,
		"TERM=xterm-256color",
		"COLORTERM=truecolor",
		// 保留 FairyTerminal 身份；下面用 PI_* 能力变量兼容 Pi 的能力探测。
		"TERM_PROGRAM=FairyTerminal",
		"TERM_PROGRAM_VERSION="+programVersion(),
		// FairyTerminal 已实现这些协议，显式声明，避免应用的保守能力探测误判。
		"PI_HYPERLINKS=1",
		"PI_IMAGE_PROTOCOL=kitty",
		"PI_PROGRAM_STATUS=1",
		"PI_TRUE_COLOR=1",
		"GOREX_SESSION="+id,
	)
	if !hasLang {
		env = append(env, "LANG=en_US.UTF-8")
	}
	if starshipConfig != "" {
		env = append(env, "STARSHIP_CONFIG="+starshipConfig)
	}
	env = append(env, extra...)
	if runtime.GOOS == "windows" {
		env = conptyEnv(env)
	}
	return env
}

// #14：暂时让 MyGo 原生处理 Kitty 键盘协商和终端颜色查询。
// 实时输出、重连快照、握手和旧服务端回退必须一起切换。
// const filterConPTYOutput = runtime.GOOS == "windows"
const filterConPTYOutput = false

func (s *session) read() {
	buf := make([]byte, 64<<10)
	var filter conptyFilter
	for {
		n, err := s.p.read(buf)
		data := buf[:n]
		if filterConPTYOutput {
			data = filter.feed(data, err != nil)
		}
		if len(data) > 0 {
			reply, changed := s.program.feed(data)
			if len(reply) > 0 {
				if _, err := s.p.write(reply); err != nil {
					applog.Debugf("rex: answering OSC 7501 in %s: %v", s.id, err)
				}
			}
			s.mu.Lock()
			prevTitle := s.vt.Title()
			s.vt.Feed(data)
			titleChanged := s.vt.Title() != prevTitle
			s.output += uint64(len(data))
			// 连续输出已有终端数据流驱动界面，只在新一轮输出、状态报告或标题变化时通知。
			now := time.Now()
			changed = changed || titleChanged || now.Sub(s.lastOutput) >= 500*time.Millisecond
			s.lastOutput = now
			// 后台会话可直接复用读取缓冲区。异步发送时所有窗口共用一份副本。
			if len(s.clients) > 0 {
				data = bytes.Clone(data)
			}
			for a := range s.clients {
				if !a.send(data) {
					a.finish()
					delete(s.clients, a)
				}
			}
			s.mu.Unlock()
			if changed {
				s.notify(s.id)
			}
		}
		if err != nil {
			return
		}
	}
}

// 快照会重新生成终端模式。单独过滤，避免和实时流中未收齐的序列拼接。
func (s *session) snapshot() []byte {
	snap := s.vt.Snapshot()
	if filterConPTYOutput {
		var filter conptyFilter
		return filter.feed(snap, true)
	}
	return snap
}

// attach attaches a connection: it gets a snapshot of the session's
// screen and scrollback at its size, then what the session prints, and
// what it sends is typed.
func (s *session) attach(conn net.Conn, cols, rows int) {
	a := &attached{conn: conn, out: make(chan []byte, 2048)}
	s.mu.Lock()
	if cols > 0 && rows > 0 {
		// The screen reflows to the window's size, which the program
		// learns next.
		s.vt.Resize(cols, rows)
	}
	snap := s.snapshot()
	if title := s.vt.Title(); title != "" {
		snap = append([]byte("\x1b]2;"+title+"\x07"), snap...)
	}
	a.out <- snap
	exited := s.exited
	if exited {
		a.finish()
	} else {
		s.clients[a] = struct{}{}
	}
	s.mu.Unlock()
	go a.writer()
	if exited {
		return
	}
	if cols > 0 && rows > 0 {
		s.resize(cols, rows)
	}
	buf := make([]byte, 32<<10)
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			s.input(buf[:n])
		}
		if err != nil {
			break
		}
	}
	s.mu.Lock()
	if _, ok := s.clients[a]; ok {
		delete(s.clients, a)
		a.finish()
	}
	s.mu.Unlock()
}

func (s *session) input(p []byte) {
	changed := s.program.Seen()
	s.mu.Lock()
	s.lastInput = time.Now()
	exited := s.exited
	s.mu.Unlock()
	if !exited {
		s.p.write(p)
		if changed || bytes.ContainsAny(p, "\r\n\x03") {
			s.notify(s.id)
		}
	}
}

// resize sets the size of the terminal and reports whether it changed.
func (s *session) resize(cols, rows int) bool {
	s.mu.Lock()
	if s.exited || cols <= 0 || rows <= 0 {
		s.mu.Unlock()
		return false
	}
	changed := cols != s.cols || rows != s.rows
	s.cols, s.rows = cols, rows
	if changed {
		s.vt.Resize(cols, rows)
		// Once the program drew its screen at the new size, the windows
		// get it again.
		if s.resync == nil {
			s.resync = time.AfterFunc(resyncDelay, s.resyncScreen)
		} else {
			s.resync.Reset(resyncDelay)
		}
	}
	s.mu.Unlock()
	if changed {
		s.p.resize(cols, rows)
	}
	return changed
}

// resyncDelay is how long after the last resize the screen of a
// full-screen program is sent again.
const resyncDelay = 150 * time.Millisecond

// resyncScreen sends the windows the screen of a full-screen program as
// the session has it. A window resizes its terminal as it draws, and the
// session as the request reaches it, while the program's output is on its
// way: what the program drew for one size may land in a screen of
// another, which full-screen programs, redrawing only what changed, do
// not mend. Shells' scrollback reflows alike in both and needs nothing.
func (s *session) resyncScreen() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.exited || len(s.clients) == 0 {
		return
	}
	snap := s.snapshot()
	if !bytes.Contains(snap, []byte("\x1b[?1049h")) {
		return
	}
	// Clear the alternate screen the window shows, then draw it anew.
	msg := append([]byte("\x1b[?1049h\x1b[H\x1b[2J"), snap...)
	for a := range s.clients {
		if !a.send(msg) {
			a.finish()
			delete(s.clients, a)
		}
	}
}

// kill hangs up the session and waits a little for it to end.
func (s *session) kill() {
	s.mu.Lock()
	exited := s.exited
	s.mu.Unlock()
	if !exited {
		s.p.hangup()
	}
	select {
	case <-s.done:
	case <-time.After(time.Second):
		s.p.kill()
	}
}

// info describes the session and what runs in its foreground.
func (s *session) info() SessionInfo {
	s.mu.Lock()
	in := SessionInfo{
		ID: s.id, Shell: s.shell, Created: s.created,
		Title: s.vt.Title(), LastOutput: s.lastOutput, LastInput: s.lastInput,
		Output: s.output, Bells: int(s.bells.Load()), Exited: s.exited, ExitCode: s.code,
		Attached: len(s.clients), Cols: s.cols, Rows: s.rows,
	}
	s.mu.Unlock()
	in.PID = s.p.pid()
	if in.Exited {
		in.Status = s.program.Shown()
		return in
	}
	fg := s.p.foreground()
	if fg <= 0 {
		fg = in.PID
	}
	in.Idle = fg == in.PID && !s.directRun
	// 回到 shell 提示符说明上报的程序已经退出，不再沿用它的上报表。
	if in.Idle && s.program.Aware() {
		s.program.Disarm()
	}
	in.Status = s.program.Shown()
	in.StatusAware = s.program.Aware()
	p := inspect(fg)
	in.Program, in.Args, in.Dir = p.programName(), p.args, p.dir
	if in.Program == "" {
		in.Program = s.shell
	}
	if in.Dir == "" && !in.Idle {
		in.Dir = inspect(in.PID).dir
	}
	return in
}

// discard is the Conn of a session's emulator: it reads from a pipe that
// closes with the session, and drops what it writes.
type discard struct{ r *io.PipeReader }

func (d discard) Read(p []byte) (int, error)  { return d.r.Read(p) }
func (d discard) Write(p []byte) (int, error) { return len(p), nil }
func (d discard) Close() error                { return d.r.Close() }
