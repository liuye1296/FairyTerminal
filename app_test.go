package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
)

func TestTransparentBackgroundHasNoSeams(t *testing.T) {
	view := func() {
		c := ui.Current()
		c.Root().Style(style.Background(style.Transparent))
		ui.Box().Style(style.Width(style.Fill), style.Height(style.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			paintBackground(p, r, &lightColors)
		})
	}
	for _, scale := range []float32{1, 1.25, 2} {
		img := ui.Render(view, 160, 463, scale)
		x := img.Bounds().Dx() / 4
		want := img.RGBAAt(x, 20).A
		for y := 21; y < img.Bounds().Dy()-1; y++ {
			if got := img.RGBAAt(x, y).A; got != want {
				t.Fatalf("缩放 %g 时第 %d 行的不透明度为 %d，预期为 %d", scale, y, got, want)
			}
		}
	}
}

func TestTerminalMenuUsesClickedPane(t *testing.T) {
	a, tt := newTestApp(t)
	a.settingsLocale = "zh-CN"
	a.split(false)
	tt.Frame()
	tab := a.tab()
	left, right := tab.panes()[0], tab.panes()[1]
	for _, p := range []*Pane{left, right} {
		r := p.terminalBounds
		if r.W == 0 || r.H == 0 {
			t.Fatal("终端区域没有完成布局")
		}
		x, y := r.X+r.W/2, r.Y+r.H/2
		tt.RightClickAt(ui.Point{X: x, Y: y})
		labels := tt.Menu()
		offset := len(labels) - 6
		if offset < 4 || !slices.Equal(labels[offset:], []string{"-", "分屏", "标签", "-", "打开目录", "打开配置"}) {
			t.Fatalf("终端原有操作或扩展分组缺失：%v", labels)
		}
		for i, want := range [][]string{{"更改标题", "向上分屏", "向下分屏", "向左分屏", "向右分屏", "关闭分屏"}, {"更新标签标题", "关闭标签", "新建标签"}} {
			submenu := tt.SystemMenu().Items[offset+1+i].Submenu
			if submenu == nil {
				t.Fatal("缺少子菜单")
			}
			var got []string
			for _, it := range submenu.Items {
				got = append(got, it.Label)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("子菜单为 %q，预期 %q", got, want)
			}
		}
		tt.CloseMenu()
	}
	tt.RightClickAt(ui.Point{X: left.bounds.X + 10, Y: left.bounds.Y + 10})
	if slices.Contains(tt.Menu(), "分屏") {
		t.Fatal("标题栏不应显示终端菜单")
	}
	tt.CloseMenu()
	previous, startY := prefs.PaneTitleMode, left.terminalBounds.Y
	t.Cleanup(func() { prefs.PaneTitleMode = previous })
	prefs.PaneTitleMode = barHidden
	a.refresh()
	tt.Frame()
	if moved := startY - left.terminalBounds.Y; moved < headerMinH {
		t.Fatalf("隐藏窗格标题栏后，终端正文仅上移 %v 点", moved)
	}
	a.focusPane(tab, right)
	tt.Frame()
	point := ui.Point{X: left.terminalBounds.X + 20, Y: left.terminalBounds.Y + 50}
	tt.RightClickAt(point)
	if err := tt.ChooseMenuItem("分屏", "向下分屏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(tab.panes()) != 3 || left.Node.Parent == nil || !left.Node.Parent.Vertical || right.Node.Parent != tab.Root {
		t.Fatal("右键应拆分点中的左侧窗格")
	}
	tab.Zoom = right
	a.refresh()
	tt.Frame()
	tt.RightClickAt(point)
	if err := tt.ChooseMenuItem("分屏", "向上分屏"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(tab.panes()) != 4 || right.Node.Parent == tab.Root || !right.Node.Parent.Vertical {
		t.Fatal("放大后应操作当前可见窗格")
	}
}

func TestSplitDirections(t *testing.T) {
	a, tt := newTestApp(t)
	tab := a.tab()
	p := tab.Focus
	a.splitPane(p, false, true) // 向左
	tt.Frame()
	if tab.Root.Vertical || tab.Root.A.Pane == p || tab.Root.B.Pane != p {
		t.Fatal("向左分屏应把新窗格放在左边")
	}
	newPane := tab.Root.A.Pane
	if tab.Focus != newPane {
		t.Fatal("新窗格应获得焦点")
	}
	a.splitPane(p, true, true) // 向上
	tt.Frame()
	n := p.Node.Parent
	if n == nil || !n.Vertical || n.B.Pane != p || n.A.Pane == p {
		t.Fatal("向上分屏应把新窗格放在上边、原窗格放在下边")
	}
	if got := len(tab.panes()); got != 3 {
		t.Fatalf("分屏后有 %d 个窗格", got)
	}
}

// testShell is the shell of the tests: its prompt ends with prompt, and
// typing run runs program for a while in dir.
var testShell = func() (s struct{ path, prompt, run, program, dir string }) {
	if runtime.GOOS == "windows" {
		s.path, s.prompt, s.program, s.dir = "cmd.exe", ">", "PING", os.Getenv("SystemRoot")
		s.run = `cd /d ` + s.dir + ` && ping -n 4 127.0.0.1 >nul`
		return
	}
	s.path, s.prompt, s.run, s.program, s.dir = "/bin/sh", "$", "cd /usr/bin && sleep 3", "sleep", "/usr/bin"
	return
}()

// testDir is a directory of the tests' own: in /tmp, whose path is short
// enough for the socket, on macOS.
func testDir(t *testing.T) string {
	base := "/tmp"
	if runtime.GOOS == "windows" {
		base = ""
	}
	dir, err := os.MkdirTemp(base, "gorex")
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// newTestApp starts a session server of its own and an app on it, whose
// view runs without a window.
func newTestApp(t *testing.T) (*App, *ui.Tester) {
	t.Helper()
	dir := testDir(t)
	t.Setenv("GOREX_DIR", dir)
	t.Setenv("SHELL", testShell.path)
	go rex.Serve()
	var client *rex.Client
	for i := 0; i < 100; i++ {
		if _, err := os.Stat(rex.SocketPath()); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	client, err := rex.Connect()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		client.Shutdown()
		time.Sleep(100 * time.Millisecond)
		os.RemoveAll(dir)
	})
	registerFonts()
	a := &App{client: client}
	a.newTab(os.TempDir())
	tt := ui.NewTester(a.view, 1000, 620)
	t.Cleanup(tt.Close)
	return a, tt
}

// refresh asks the server what runs in the sessions, as the window does
// every half second.
func refresh(a *App) {
	infos, _ := a.client.List()
	byID := map[string]rex.SessionInfo{}
	for _, in := range infos {
		byID[in.ID] = in
	}
	a.apply(byID)
}

// waitFor runs frames until cond holds, or fails after a few seconds.
func waitFor(t *testing.T, tt *ui.Tester, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s; texts %q", what, tt.Texts())
		}
		time.Sleep(20 * time.Millisecond)
		tt.Frame()
	}
}

func TestConfiguredShellStartsNewPane(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test script needs a POSIX shell")
	}
	oldPrefs := prefs
	t.Cleanup(func() { prefs = oldPrefs })
	dir := t.TempDir()
	shell := filepath.Join(dir, "custom-shell")
	if err := os.WriteFile(shell, []byte("#!/bin/sh\necho CUSTOM-SHELL-READY\nsleep 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	prefs.Shell = shell
	a, tt := newTestApp(t)
	p := a.tab().Focus
	waitFor(t, tt, "the configured shell", func() bool {
		return p.term != nil && strings.Contains(p.term.Text(), "CUSTOM-SHELL-READY")
	})
	if p.info.Shell != "custom-shell" {
		t.Fatalf("shell is %q, want custom-shell", p.info.Shell)
	}
}

func TestPaneEdgeKeepsKeyboardFocus(t *testing.T) {
	a, tt := newTestApp(t)
	p := a.tab().Focus
	waitFor(t, tt, "终端提示符", func() bool {
		return p.term != nil && strings.Contains(p.term.Text(), testShell.prompt)
	})
	r := p.terminalBounds
	if r.X-2 <= p.bounds.X || r.H <= 0 {
		t.Fatal("窗格左侧没有可点击的内边距")
	}
	tt.ClickAt(ui.Point{X: r.X - 2, Y: r.Y + r.H/2})
	tt.Type("edgeinput")
	waitFor(t, tt, "点击窗格左侧空白后直接输入", func() bool {
		return strings.Contains(p.term.Text(), "edgeinput")
	})

	a.split(false)
	tt.Frame()
	tt.Frame()
	if a.tab().Focus == p {
		t.Fatal("分屏后应选中新窗格")
	}
	r = p.terminalBounds
	tt.ClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H + 2})
	tt.Type("backinput")
	waitFor(t, tt, "点击原窗格底部空白后切回并输入", func() bool {
		return a.tab().Focus == p && strings.Contains(p.term.Text(), "backinput")
	})
}

func TestSessionUpdateKeepsInput(t *testing.T) {
	a, tt := newTestApp(t)
	pane := a.tab().Focus
	a.startRename()
	tt.Frame()
	tt.Type("项目")
	a.sessionsChanged()
	tt.Frame()
	tt.Type("一")
	tt.Key(0, ui.KeyEnter)
	if a.tab().Name != "项目一" {
		t.Fatalf("后台更新打断重命名，得到 %q", a.tab().Name)
	}
	tt.Frame()
	terminal := pane.terminalView
	a.sessionsChanged()
	tt.Frame()
	if !terminal.Valid() || terminal != pane.terminalView {
		t.Fatalf("会话更新前终端编号 %d，更新后 %d，有效 %v", terminal.ID(), pane.terminalView.ID(), terminal.Valid())
	}
}

func TestPanesAndTabs(t *testing.T) {
	a, tt := newTestApp(t)
	tab := a.tab()
	p := tab.Focus
	waitFor(t, tt, "the shell", func() bool { return p.term != nil && strings.Contains(p.term.Text(), testShell.prompt) })

	// The command palette splits the pane.
	a.openPalette()
	tt.Frame()
	tt.Type("split right")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if n := len(tab.panes()); n != 2 {
		t.Fatalf("%d panes after Split Right", n)
	}
	if a.paletteOpen {
		t.Error("the palette stays open")
	}
	right := tab.Focus
	if right == p {
		t.Fatal("the new pane does not have the focus")
	}

	// The header's buttons split down and zoom.
	if err := tt.Click("Split Down"); err != nil {
		t.Fatal(err)
	}
	if n := len(tab.panes()); n != 3 || !tab.Root.B.Vertical {
		t.Fatalf("%d panes after Split Down", n)
	}
	if err := tt.Click("Zoom"); err != nil {
		t.Fatal(err)
	}
	if tab.Zoom == nil {
		t.Fatal("not zoomed")
	}
	a.toggleZoom()

	// Focus moves between panes by where they are: the frame after the one
	// that lays them out anew knows where.
	tt.Frame()
	tt.Frame()
	a.moveFocus(-1, 0)
	if tab.Focus != p {
		t.Errorf("focus left went to pane %d, not %d", tab.Focus.ID, p.ID)
	}
	a.moveFocus(1, 0)
	if tab.Focus == p {
		t.Error("focus right stayed")
	}

	// Typing reaches the shell, and the header follows its directory.
	a.moveFocus(-1, 0)
	tt.Frame()
	tt.Type(testShell.run)
	tt.Key(0, ui.KeyEnter)
	waitFor(t, tt, testShell.program+" in the header", func() bool {
		refresh(a)
		name, detail := p.label()
		return strings.EqualFold(name, testShell.program) && samePath(detail, shortDir(testShell.dir))
	})

	// A second tab, renamed, then closed with its pane.
	a.newTab(os.TempDir())
	if len(a.tabs) != 2 || a.active != 1 {
		t.Fatalf("%d tabs, active %d", len(a.tabs), a.active)
	}
	a.startRename()
	tt.Frame()
	tt.Type("logs")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.tabs[1].Name != "logs" {
		t.Errorf("tab named %q", a.tabs[1].Name)
	}
	a.closeFocused()
	if len(a.tabs) != 1 || a.active != 0 {
		t.Fatalf("%d tabs, active %d, after closing the last pane of a tab", len(a.tabs), a.active)
	}

	// A shell that exits closes its pane.
	a.selectTab(0)
	tab.setFocus(right)
	right.term.Send([]byte("exit\r"))
	waitFor(t, tt, "the pane to close", func() bool { return len(tab.panes()) == 2 })
}

func TestRestore(t *testing.T) {
	a, tt := newTestApp(t)
	a.split(false)
	a.tab().Root.Ratio = 0.3
	a.newTab(testShell.dir)
	a.tabs[1].Name = "second"
	tt.Frame()
	a.saveNow()
	sids := map[string]bool{}
	for _, tab := range a.tabs {
		for _, p := range tab.panes() {
			sids[p.SID] = true
			p.term.Close() // detach, as when the app quits
		}
	}
	// Another app, as the next launch, finds them all.
	b := &App{client: a.client}
	if !b.restore() {
		t.Fatal("nothing restored")
	}
	if len(b.tabs) != 2 || b.tabs[1].Name != "second" || b.active != 1 {
		t.Fatalf("restored %d tabs, active %d", len(b.tabs), b.active)
	}
	if r := b.tabs[0].Root; r.Pane != nil || r.Ratio != 0.3 {
		t.Errorf("first tab's root %+v", r)
	}
	for _, tab := range b.tabs {
		for _, p := range tab.panes() {
			if !sids[p.SID] || p.restored {
				t.Errorf("pane of session %q not attached again", p.SID)
			}
		}
	}
}

func TestLabels(t *testing.T) {
	home, _ := os.UserHomeDir()
	site, short := filepath.Join(home, "Sites", "rex-snake"), filepath.Join("~", "Sites", "rex-snake")
	p := &Pane{info: rex.SessionInfo{Shell: "zsh", Program: "zsh", Idle: true, Dir: site}}
	if n, d := p.label(); n != "zsh" || d != short {
		t.Errorf("shell label %q %q", n, d)
	}
	p.info = rex.SessionInfo{Shell: "fish", Program: "lazygit", Dir: site}
	p.title = "lazygit ~/Sites/rex-snake"
	if n, d := p.label(); n != "Git Changes" || d != short {
		t.Errorf("lazygit label %q %q", n, d)
	}
	p.info.Program = "codex"
	p.title = "Stress-test Snake demo | rex-snake"
	if n, d := p.label(); n != p.title || d != "" {
		t.Errorf("codex label %q %q", n, d)
	}
	p.info, p.title = rex.SessionInfo{Shell: "zsh", Program: "ssh", Args: []string{"ssh", "-p", "22", "box.local"}}, ""
	if n, d := p.label(); n != "SSH" || d != "box.local" {
		t.Errorf("ssh label %q %q", n, d)
	}
	// Windows's consoles name the shell in their title as a program runs.
	p.info, p.title = rex.SessionInfo{Shell: "cmd", Program: "node", Dir: site}, `C:\WINDOWS\system32\cmd.exe - node app.js`
	if n, d := p.label(); n != "Node" || d != short {
		t.Errorf("node label %q %q", n, d)
	}
	if d := shortDir(filepath.FromSlash("/private/tmp/a/b/c/d/e")); d != filepath.FromSlash("…/d/e") {
		t.Errorf("short dir %q", d)
	}

	// OSC 7501 上报的 title 与 msg 应优先显示。
	p.info = rex.SessionInfo{
		Shell: "zsh", Program: "claude", Dir: site,
		Status: &rex.ProgramStatus{State: "working", Title: "“请前往首页”界面扫描接口", Msg: "列出 demo-cli 可用工具"},
	}
	p.title = "✳ 旧标题"
	if n, d := p.label(); n != "“请前往首页”界面扫描接口" || d != "列出 demo-cli 可用工具" {
		t.Errorf("osc 7501 title+msg label = (%q, %q)", n, d)
	}

	// Claude Code 的 OSC 0/2 标题带状态图标前缀时应自动清洗，并保留 OSC 7501 的 msg。
	p.info = rex.SessionInfo{
		Shell: "zsh", Program: "claude", Dir: site,
		Status: &rex.ProgramStatus{State: "working", Msg: "列出 demo-cli 可用工具"},
	}
	p.title = "✳ “请前往首页”界面扫描接口"
	if n, d := p.label(); n != "“请前往首页”界面扫描接口" || d != "列出 demo-cli 可用工具" {
		t.Errorf("claude osc title + msg label = (%q, %q)", n, d)
	}
	p.info.Status = nil
	p.title = "⠐ “请前往首页”界面扫描接口"
	if n, d := p.label(); n != "“请前往首页”界面扫描接口" || d != "" {
		t.Errorf("claude braille spinner title label = (%q, %q)", n, d)
	}

	// 清洗后若只是默认程序名（如 "✳ Claude Code"），应回退显示程序名 + 目录。
	p.title = "✳ Claude Code"
	if n, d := p.label(); n != "Claude Code" || d != short {
		t.Errorf("claude default title label = (%q, %q), want (%q, %q)", n, d, "Claude Code", short)
	}

	// 含 ~、user@host:port 或 claude.md 的真实会话标题不应被 titleOfShell 误杀。
	for _, want := range []string{"修复 ~/config 读取问题", "排查 user@domain.com:8080 超时", "claude.md 规则优化"} {
		p.title = want
		if n, d := p.label(); n != want || d != "" {
			t.Errorf("session title %q 被误判为 shell 标题: (%q, %q)", want, n, d)
		}
	}

	// 仅上报 OSC 7501 msg 时，主标题用程序名、副标题用 msg。
	p.title = ""
	p.info.Status = &rex.ProgramStatus{State: "working", Msg: "正在分析依赖"}
	if n, d := p.label(); n != "Claude Code" || d != "正在分析依赖" {
		t.Errorf("osc 7501 msg-only label = (%q, %q)", n, d)
	}
}

func TestApplyClearsTitleOnIdle(t *testing.T) {
	home, _ := os.UserHomeDir()
	dir, short := filepath.Join(home, "Sites", "demo-app"), filepath.Join("~", "Sites", "demo-app")
	p := &Pane{
		SID:   "s1",
		title: "π - demo-app",
		info:  rex.SessionInfo{ID: "s1", Shell: "zsh", Program: "pi", Idle: false, Dir: dir, LastInput: time.Now()},
	}
	a := &App{focusedWin: true, tabs: []*Tab{{Root: &Node{Pane: p}, Focus: p}}}

	// 程序退出回到空闲 shell，应清掉上一个程序设置的窗口标题。
	a.apply(map[string]rex.SessionInfo{
		"s1": {ID: "s1", Shell: "zsh", Program: "zsh", Idle: true, Dir: dir},
	})
	if p.title != "" {
		t.Fatalf("回到空闲 shell 后应清空标题，得到 %q", p.title)
	}

	// 接着启动不设置 OSC 标题的 agy，应显示 Antigravity 而不是残留的 pi 标题。
	a.apply(map[string]rex.SessionInfo{
		"s1": {ID: "s1", Shell: "zsh", Program: "agy", Idle: false, Dir: dir},
	})
	if n, d := p.label(); n != "Antigravity" || d != short {
		t.Fatalf("agy label = (%q, %q), want (%q, %q)", n, d, "Antigravity", short)
	}

	// 若新程序从空闲态启动时先发了标题、后被轮询到非空闲，不应被误清。
	a.apply(map[string]rex.SessionInfo{
		"s1": {ID: "s1", Shell: "zsh", Program: "zsh", Idle: true, Dir: dir},
	})
	p.title = "π - demo-app"
	a.apply(map[string]rex.SessionInfo{
		"s1": {ID: "s1", Shell: "zsh", Program: "pi", Idle: false, Dir: dir},
	})
	if n, d := p.label(); n != "π - demo-app" || d != "" {
		t.Fatalf("新程序刚上报的标题不应被清空，得到 (%q, %q)", n, d)
	}

	// 非空闲时若服务端同步了新的 OSC 标题，应自动更新到本地窗格。
	a.apply(map[string]rex.SessionInfo{
		"s1": {ID: "s1", Shell: "zsh", Program: "claude", Idle: false, Dir: dir, Title: "✳ “请前往首页”界面扫描接口"},
	})
	if n, d := p.label(); n != "“请前往首页”界面扫描接口" || d != "" {
		t.Fatalf("服务端同步的新标题未生效，得到 (%q, %q)", n, d)
	}
}

// TestCloseButtons presses and releases the close buttons that show while
// the pointer is over a tab or a pane, with a frame between: pressing one
// must not hide it.
func TestCloseButtons(t *testing.T) {
	a, tt := newTestApp(t)
	first := a.tabs[0]
	a.newTab(os.TempDir())
	tt.Frame()
	track, ok := tt.Find("Tabs")
	if !ok {
		t.Fatal("no tab bar")
	}
	// The pointer over the first tab shows its close button.
	tt.MoveTo(ui.Point{X: track.X + 40, Y: track.Y + track.H/2})
	tt.Frame()
	x, ok := tt.Find("Close Tab")
	if !ok {
		t.Fatalf("no close button over the tab; texts %q", tt.Texts())
	}
	tt.Press(ui.Point{X: x.X + x.W/2, Y: x.Y + x.H/2}, 0)
	tt.Frame()
	tt.Release(ui.Point{X: x.X + x.W/2, Y: x.Y + x.H/2})
	tt.Frame()
	if len(a.tabs) != 1 || slices.Contains(a.tabs, first) {
		t.Fatalf("%d tabs after clicking the first one's close button", len(a.tabs))
	}

	// A pane without the focus shows its buttons under the pointer.
	a.split(false)
	tt.Frame()
	tab := a.tab()
	left := tab.panes()[0]
	if tab.Focus == left {
		t.Fatal("the left pane has the focus")
	}
	b := left.bounds
	tt.MoveTo(ui.Point{X: b.X + 60, Y: b.Y + headerMinH/2})
	tt.Frame()
	cx, cy := b.X+b.W-8-13, b.Y+headerMinH/2 // the last button of the header
	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	tt.Frame()
	tt.Release(ui.Point{X: cx, Y: cy})
	tt.Frame()
	if ps := tab.panes(); len(ps) != 1 || ps[0] == left {
		t.Fatalf("%d panes after clicking the left pane's close button", len(ps))
	}
}

// TestPaletteScrolls checks that the wheel scrolls a palette longer than
// it shows, and that the keys bring the selection back into view.
func TestPaletteScrolls(t *testing.T) {
	registerFonts()
	a := &App{}
	tab := &Tab{ID: 1}
	for i := range 20 {
		n := &Node{Pane: &Pane{ID: i, Tab: tab, info: rex.SessionInfo{Shell: fmt.Sprintf("shell%02d", i)}}}
		n.Pane.Node = n
		if tab.Root == nil {
			tab.Root = n
		} else {
			tab.Root = &Node{A: tab.Root, B: n, Ratio: 0.5}
		}
	}
	a.tabs = []*Tab{tab}
	a.openPalette()
	tt := ui.NewTester(func() { a.palette(applyWindowTheme()) }, 1000, 620)
	tt.Frame()
	// A row out of sight finds an empty box.
	top, _ := tt.Find("shell00")
	row10, _ := tt.Find("shell10")
	tt.MoveTo(ui.Point{X: top.X, Y: top.Y + 100})
	tt.Scroll(ui.Point{X: top.X, Y: top.Y + 100}, 0, 300)
	tt.Frame()
	if r, _ := tt.Find("shell10"); r.Y != row10.Y-300 {
		t.Errorf("scrolled 300: a row moved from %v to %v", row10.Y, r.Y)
	}
	if r, _ := tt.Find("shell00"); r.H > 0 && r.Y+r.H > top.Y {
		t.Errorf("scrolled 300: the first row still shows, at %v", r.Y)
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if r, _ := tt.Find("shell01"); r.H == 0 || r.Y < top.Y-1 || r.Y > top.Y+384 {
		t.Error("the keys chose a row out of sight")
	}
}

func TestHoverBars(t *testing.T) {
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs.TitleBarMode, prefs.PaneTitleMode = barHover, barHover
	a, tt := newTestApp(t)
	left := a.tab().Focus
	a.split(false)
	tt.Frame()
	right := a.tab().Focus
	before, term := left.terminalBounds, left.term
	if tt.HasText("Command Palette") || tt.HasText("Close Pane") {
		t.Fatal("悬停前应收起两栏")
	}
	tt.MoveTo(ui.Point{X: 200, Y: titleHoverHeight(runtime.GOOS) - 1})
	tt.Advance(200 * time.Millisecond)
	if !tt.HasText("Command Palette") || tt.HasText("Close Pane") {
		t.Fatal("窗口上边缘应仅展开窗口顶栏")
	}
	tt.MoveTo(ui.Point{X: 200, Y: 25})
	tt.Advance(time.Second)
	if !tt.HasText("Command Palette") || left.headerHover.open {
		t.Fatal("鼠标进入顶栏后应保持展开且不穿透到窗格")
	}
	tt.MoveTo(ui.Point{X: 200, Y: 200})
	tt.Advance(250 * time.Millisecond)
	if !tt.HasText("Command Palette") {
		t.Fatal("移出后应延时收起")
	}
	tt.Advance(300 * time.Millisecond)
	if tt.HasText("Command Palette") {
		t.Fatal("窗口顶栏未收起")
	}
	tt.MoveTo(ui.Point{X: 200, Y: titleHoverHeight(runtime.GOOS) + 1})
	tt.Advance(200 * time.Millisecond)
	if tt.HasText("Command Palette") {
		t.Fatal("鼠标在触发范围外时不应展开窗口顶栏")
	}
	tt.MoveTo(ui.Point{X: left.bounds.X + 80, Y: left.bounds.Y + 33})
	tt.Advance(200 * time.Millisecond)
	if left.headerHover.open {
		t.Fatal("距窗格顶部 33 像素不应触发标题栏")
	}
	tt.Press(ui.Point{X: left.bounds.X + 120, Y: left.bounds.Y + 45}, 0)
	tt.MoveTo(ui.Point{X: left.bounds.X + 80, Y: left.bounds.Y + 10})
	tt.Advance(200 * time.Millisecond)
	if left.headerHover.open {
		t.Fatal("按住鼠标向上拖选时不应展开窗格标题栏")
	}
	tt.Release(ui.Point{X: left.bounds.X + 80, Y: left.bounds.Y + 10})
	tt.MoveTo(ui.Point{X: left.bounds.X + 80, Y: left.bounds.Y + 15})
	tt.Advance(200 * time.Millisecond)
	if !left.headerHover.open || right.headerHover.open || !tt.HasText("Close Pane") {
		t.Fatalf("应仅展开左侧窗格标题栏，左 %v，右 %v", left.headerHover, right.headerHover)
	}
	if left.terminalBounds != before || left.term != term {
		t.Fatal("浮层改变了终端尺寸或连接")
	}
	tt.RightClickAt(ui.Point{X: left.bounds.X + 80, Y: left.bounds.Y + 15})
	if slices.Contains(tt.Menu(), settingsStringsFor(a.settingsLocale).split) {
		t.Fatal("浮层不应触发终端菜单")
	}
	tt.MoveTo(ui.Point{X: right.bounds.X + 80, Y: right.bounds.Y + 31})
	tt.Advance(550 * time.Millisecond)
	if left.headerHover.open || !right.headerHover.open {
		t.Fatal("悬停应跟随窗格切换")
	}
}

func TestHoverBarBackground(t *testing.T) {
	for _, tc := range []struct{ height, gap, trigger, mouseY float32 }{
		{titleH, gap, 5, 2},
		{titleH, gap, titleHoverHeight("windows"), 12}, // 位于顶部缩放边框下方
		{headerMinH, 0, 32, 2},
	} {
		var bar hoverBar
		tt := ui.NewTester(func() {
			c := ui.Current()
			c.Root().Style(style.Background(style.Transparent))
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(style.RGBA(32, 64, 96, 0.4))).Children(func() {
				ui.Box().Style(style.Height(tc.gap))
				content := ui.Box().Style(style.Grow(1), style.Width(style.Fill), style.Background(style.Hex("#ff0000")))
				bar.draw(content, barHover, tc.trigger, tc.height, tc.gap, func() {
					ui.Box().Style(style.Height(tc.height))
				})
			})
		}, 120, 100)
		before := tt.Image().RGBAAt(60, 50)
		tt.MoveTo(ui.Point{X: 60, Y: tc.mouseY})
		tt.Advance(200 * time.Millisecond)
		img := tt.Image()
		if got := img.RGBAAt(60, int(tc.height)-1); got.A < 100 || got.A > 104 || got.R >= got.B {
			t.Fatalf("高度 %v 的悬停栏应透出原背景且不叠加正文，实际为 %v", tc.height, got)
		}
		if got := img.RGBAAt(60, int(tc.height)); got != before {
			t.Fatalf("标题栏下方的正文不应被裁掉，得到 %v，期望 %v", got, before)
		}
	}
}
