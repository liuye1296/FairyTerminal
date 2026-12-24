package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"gorex/internal/applog"
	"gorex/internal/rex"
)

// Tab is a tab of the window: panes in a tree of splits.
type Tab struct {
	ID   int
	Name string // the name the user gave it, "" to follow its panes
	Root *Node
	// Focus is the pane with the focus, and Zoom the pane that fills the
	// tab, when one does.
	Focus *Pane
	Zoom  *Pane
	// recent lists the panes by when they had the focus last, the latest
	// last: closing a pane gives the focus back to the one before.
	recent []*Pane
}

// Node is a pane, or a split of two nodes.
type Node struct {
	ID     int
	Pane   *Pane
	Parent *Node
	// Vertical stacks A above B; otherwise A is left of B. Ratio is A's
	// share of the room.
	Vertical bool
	Ratio    float32
	A, B     *Node
}

// Pane is a terminal attached to a session of the server.
type Pane struct {
	ID     int
	SID    string
	Tab    *Tab
	Node   *Node
	term   *terminal.Terminal
	stream *rex.Stream

	// info is what the server last said of the session.
	info rex.SessionInfo
	// title is the last title the program set.
	title string
	// lastData is when the session last printed, in Unix nanoseconds.
	lastData atomic.Int64
	// attention marks a pane that rang the bell or whose program finished
	// while it was out of sight; seen clears it.
	attention bool
	// bounds is where the pane's card was in the last frame.
	headerHover    hoverBar
	bounds         ui.Rect
	terminalBounds ui.Rect
	terminalView   ui.Element
	closed         bool
	// restored tells that the session was made anew for a pane of a
	// saved layout whose session was gone.
	restored bool
	startDir string
}

// App is the state of GoRex's window.
type App struct {
	// winID names the window in the saved layouts.
	winID              string
	win                *mygo.Window
	client             *rex.Client
	hello              rex.Hello
	err                string
	settingsLocale     string
	titleHover         hoverBar
	buttonsHidden      bool
	buttonsSynced      bool
	verticalTabsHidden bool

	tabs   []*Tab
	active int
	nextID int

	// focusReq asks the view to give the keyboard focus to a pane's
	// terminal.
	focusReq *Pane

	// The command palette, the host's popover and the tab being renamed.
	paletteOpen  bool
	paletteQuery string
	paletteSel   int
	hostOpen     bool
	renaming     *Tab
	renameText   string

	saveDue      bool
	lastSave     time.Time
	quitting     bool
	closePending bool
	focusedWin   bool
	lastSnapshot string
	title        string

	// Window geometry capture is debounced while the window is dragged or
	// resized; geomGen drops the capture of a timer that was reset.
	geomTimer *time.Timer
	geomGen   int

	// 窗口挂载前先缓存回调，挂载后由界面线程执行。
	postMu          sync.Mutex
	posted          []func()
	context         *ui.Context
	revision        *ui.Signal[int]
	sessionRevision *ui.Signal[int]
	// pet is the pet in the window's corner.
	pet petState
}

func (a *App) later(fn func()) {
	a.postMu.Lock()
	c := a.context
	if c == nil {
		a.posted = append(a.posted, fn)
	}
	a.postMu.Unlock()
	if c != nil {
		c.Post(func() {
			if !a.quitting {
				guard("界面操作", fn)
			}
		})
	}
}

// 会话输出和标题变化只更新相关控件，保留终端选区和正在编辑的输入框。
func (a *App) sessionsChanged() {
	if a.sessionRevision != nil {
		a.sessionRevision.Set(a.sessionRevision.Peek() + 1)
	}
}

func (a *App) sessionView(render func()) {
	if a.sessionRevision == nil {
		render()
		return
	}
	ui.DynamicOn(a.sessionRevision.Get, func(_ int) { render() })
}

func (a *App) refresh() {
	if a.revision != nil {
		a.revision.Set(a.revision.Peek() + 1)
	}
}

func (a *App) id() int {
	a.nextID++
	return a.nextID
}

// windowID is the ID the window's layout is kept under.
func (a *App) windowID() string {
	if a.winID == "" {
		return mainWindowID
	}
	return a.winID
}

// stateKey names where the window keeps its size and position.
func (a *App) stateKey() string {
	if a.windowID() == mainWindowID {
		return "main"
	}
	return "win-" + a.windowID()
}

func (a *App) tab() *Tab {
	if a.active >= 0 && a.active < len(a.tabs) {
		return a.tabs[a.active]
	}
	return nil
}

// panes returns the panes of a node in order, left to right and top to
// bottom.
func (n *Node) panes() []*Pane {
	if n == nil {
		return nil
	}
	if n.Pane != nil {
		return []*Pane{n.Pane}
	}
	return append(n.A.panes(), n.B.panes()...)
}

func (t *Tab) panes() []*Pane { return t.Root.panes() }

// setFocus gives a pane the focus of its tab.
func (t *Tab) setFocus(p *Pane) {
	if p == nil {
		return
	}
	t.Focus = p
	p.attention = false
	t.recent = slices.DeleteFunc(t.recent, func(q *Pane) bool { return q == p })
	t.recent = append(t.recent, p)
}

// newPane makes a pane with a new session in dir.
func (a *App) newPane(dir string, cols, rows int) *Pane {
	if cols <= 0 {
		cols, rows = 80, 24
	}
	info, err := a.client.Create(rex.CreateOptions{Command: shellArgs(prefs.Shell), Dir: dir, Cols: cols, Rows: rows})
	if err != nil {
		applog.Errorf("creating a session: %v", err)
		a.err = err.Error()
		info = rex.SessionInfo{ID: "", Exited: true}
	}
	p := &Pane{ID: a.id(), SID: info.ID, info: info, title: initialPaneTitle(info), startDir: dir}
	if p.info.Dir == "" {
		p.info.Dir = dir
	}
	a.attach(p, cols, rows)
	return p
}

// attach makes the pane's terminal, attached to its session.
func (a *App) attach(p *Pane, cols, rows int) {
	light, dark := terminalThemes()
	copyOnSelect := terminalCopyOnSelect(prefs.CopyOnSelect)
	cursor := terminalCursorStyle(prefs.CursorStyle)
	if p.SID == "" {
		term, err := terminal.New(terminal.Options{ContextMenu: a.terminalMenu(p), Conn: nopConn{}, Transparent: true, Font: termFont, Theme: light, DarkTheme: dark, Cursor: cursor, CopyOnSelect: copyOnSelect})
		if err == nil {
			term.Feed([]byte("\x1b[31mCould not start a session: " + a.err + "\x1b[0m\r\n"))
			p.term = term
		}
		return
	}
	p.stream = a.client.Stream(p.SID, cols, rows)
	p.stream.OnData = func(int) { p.lastData.Store(time.Now().UnixNano()) }
	update := func(fn func()) {
		a.later(func() {
			if !p.closed {
				fn()
				a.sessionsChanged()
			}
		})
	}
	term, err := terminal.New(terminal.Options{
		Conn: p.stream, ContextMenu: a.terminalMenu(p),
		Font:         termFont,
		Theme:        light,
		DarkTheme:    dark,
		Cursor:       cursor,
		Transparent:  true,
		CopyOnSelect: copyOnSelect,
		OnTitle: func(title string) {
			update(func() { p.title = title })
		},
		OnBell: func() {
			update(func() { a.ring(p) })
		},
		OnNotify: func(title, body string) {
			if title == "" {
				title = "FairyTerminal"
			}
			mygo.NewNotification(mygo.NotificationOptions{Title: title, Body: body}).Show()
		},
		OnExit: func(int) {
			update(func() {
				if !p.closed && !a.quitting {
					a.closePaneNow(p)
				}
			})
		},
	})
	if err != nil {
		applog.Errorf("terminal: %v", err)
		a.err = err.Error()
		return
	}
	// Until a view shows it, the terminal has the session's size, so that
	// attaching changes nothing in the session.
	term.Resize(cols, rows)
	p.term = term
}

// nopConn is the Conn of a terminal that only shows what the app feeds it.
type nopConn struct{}

func (nopConn) Read([]byte) (int, error)    { select {} }
func (nopConn) Write(p []byte) (int, error) { return len(p), nil }
func (nopConn) Close() error                { return nil }

func (a *App) ring(p *Pane) {
	if t := a.tab(); t == nil || t.Focus != p || p.Tab != t || !a.focusedWin {
		p.attention = true
	}
}

// newTab opens a tab with a shell in dir, after the active tab.
func (a *App) newTab(dir string) *Tab {
	t := &Tab{ID: a.id()}
	p := a.newPane(dir, 0, 0)
	t.Root = &Node{ID: a.id(), Pane: p}
	p.Tab, p.Node = t, t.Root
	t.setFocus(p)
	at := min(a.active+1, len(a.tabs))
	a.tabs = slices.Insert(a.tabs, at, t)
	a.active = at
	a.focusReq = p
	a.changed()
	return t
}

// currentDir returns the directory new panes open in: the focused pane's.
func (a *App) currentDir() string {
	if t := a.tab(); t != nil && t.Focus != nil {
		if d := t.Focus.info.Dir; d != "" {
			return d
		}
	}
	home, _ := os.UserHomeDir()
	return home
}

// paneDir returns the directory p works in, as the app last saw it.
func (a *App) paneDir(p *Pane) string {
	dir := p.info.Dir
	if dir == "" {
		dir = p.startDir
	}
	if dir == "" {
		dir = a.currentDir()
	}
	return dir
}

// split splits the focused pane, the new pane right of it or below it.
func (a *App) split(vertical bool) {
	if t := a.tab(); t != nil && t.Focus != nil {
		a.splitPane(t.Focus, vertical, false)
	}
}

// splitPane splits p: vertical puts the new pane below p (or above it,
// before), else right of it (or left of it, before).
func (a *App) splitPane(p *Pane, vertical, before bool) {
	if p == nil || p.closed || p.Tab == nil || p.Node == nil {
		return
	}
	t := p.Tab
	t.Zoom = nil
	n := p.Node
	cols, rows := 80, 24
	if p.term != nil {
		cols, rows = p.term.Size()
		if vertical {
			rows = max(rows/2, 2)
		} else {
			cols = max(cols/2, 10)
		}
	}
	np := a.newPane(a.paneDir(p), cols, rows)
	np.Tab = t
	oldNode := &Node{ID: a.id(), Pane: p, Parent: n}
	newNode := &Node{ID: a.id(), Pane: np, Parent: n}
	first, second := oldNode, newNode
	if before {
		first, second = newNode, oldNode
	}
	p.Node, np.Node = oldNode, newNode
	n.Pane, n.A, n.B, n.Vertical, n.Ratio = nil, first, second, vertical, 0.5
	t.setFocus(np)
	a.focusReq = np
	a.changed()
}

func (a *App) closePaneNow(p *Pane) {
	if p.closed {
		return
	}
	p.closed = true
	if p.term != nil {
		p.term.Close()
	}
	if sid := p.SID; sid != "" {
		c := a.client
		go c.Kill(sid)
	}
	t := p.Tab
	if t.Zoom == p {
		t.Zoom = nil
	}
	t.recent = slices.DeleteFunc(t.recent, func(q *Pane) bool { return q == p })
	n := p.Node
	if n.Parent == nil {
		a.removeTab(t)
		return
	}
	parent := n.Parent
	other := parent.A
	if other == n {
		other = parent.B
	}
	// The other side takes the parent's place.
	parent.Pane, parent.A, parent.B, parent.Vertical, parent.Ratio = other.Pane, other.A, other.B, other.Vertical, other.Ratio
	if parent.Pane != nil {
		parent.Pane.Node = parent
	} else {
		parent.A.Parent, parent.B.Parent = parent, parent
	}
	if t.Focus == p {
		next := (*Pane)(nil)
		if k := len(t.recent); k > 0 {
			next = t.recent[k-1]
		} else if ps := t.panes(); len(ps) > 0 {
			next = ps[0]
		}
		t.Focus = nil
		t.setFocus(next)
	}
	if a.tab() == t {
		a.focusReq = t.Focus
	}
	a.changed()
}

func (a *App) removeTab(t *Tab) {
	i := slices.Index(a.tabs, t)
	if i < 0 {
		return
	}
	a.tabs = slices.Delete(a.tabs, i, i+1)
	if a.active > i || a.active >= len(a.tabs) {
		a.active = max(a.active-1, 0)
	}
	if a.renaming == t {
		a.renaming = nil
	}
	if len(a.tabs) == 0 {
		// 等窗口真正关闭后再清理，避免关闭前的最后一帧写回空布局。
		a.saveDue = false
		if win := a.win; win != nil {
			// 标签和窗格的关闭按钮在绘制下一帧时运行，窗口要等这一帧
			// 结束再关，免得在 GTK 还画着它的时候销毁它。
			win.Update(func() {
				if a.win == win && len(a.tabs) == 0 {
					win.Close()
				}
			})
		}
		return
	}
	if nt := a.tab(); nt != nil {
		a.focusReq = nt.Focus
	}
	a.changed()
}

func (a *App) closeTabNow(t *Tab) {
	for _, p := range t.panes() {
		p.closed = true
		if p.term != nil {
			p.term.Close()
		}
		if p.SID != "" {
			go a.client.Kill(p.SID)
		}
	}
	a.removeTab(t)
}

func (a *App) selectTab(i int) {
	if i < 0 || i >= len(a.tabs) {
		return
	}
	a.active = i
	t := a.tabs[i]
	if t.Focus != nil {
		t.Focus.attention = false
	}
	a.focusReq = t.Focus
	a.changed()
}

// moveFocus gives the focus to the pane next to the focused one, toward
// dx, dy.
func (a *App) moveFocus(dx, dy int) {
	t := a.tab()
	if t == nil || t.Focus == nil || t.Zoom != nil {
		return
	}
	from := t.Focus.bounds
	cx, cy := from.X+from.W/2, from.Y+from.H/2
	var best *Pane
	bestScore := float32(1e9)
	for _, p := range t.panes() {
		if p == t.Focus {
			continue
		}
		r := p.bounds
		var dist, overlap float32
		switch {
		case dx > 0:
			dist = r.X - (from.X + from.W)
			overlap = min(r.Y+r.H, from.Y+from.H) - max(r.Y, from.Y)
		case dx < 0:
			dist = from.X - (r.X + r.W)
			overlap = min(r.Y+r.H, from.Y+from.H) - max(r.Y, from.Y)
		case dy > 0:
			dist = r.Y - (from.Y + from.H)
			overlap = min(r.X+r.W, from.X+from.W) - max(r.X, from.X)
		default:
			dist = from.Y - (r.Y + r.H)
			overlap = min(r.X+r.W, from.X+from.W) - max(r.X, from.X)
		}
		if dist < -4 || overlap <= 0 {
			continue
		}
		// The nearest, then the one most in line with the focused pane's
		// center.
		px, py := r.X+r.W/2, r.Y+r.H/2
		off := px - cx
		if dx != 0 {
			off = py - cy
		}
		score := dist*4 + abs(off)
		if score < bestScore {
			best, bestScore = p, score
		}
	}
	if best != nil {
		a.focusPane(t, best)
	}
}

// 已挂载的终端直接取得焦点，避免重新创建正在拖选的视图。
func (a *App) focusPane(t *Tab, p *Pane) {
	t.setFocus(p)
	if !p.terminalView.Valid() {
		a.focusReq = p
		a.refresh()
		return
	}
	a.focusReq = nil
	p.terminalView.Focus()
	a.saveDue = true
	a.sessionsChanged()
}

func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// resizeFocused moves the nearest divider of the focused pane on the
// axis of dx, dy.
func (a *App) resizeFocused(dx, dy int) {
	t := a.tab()
	if t == nil || t.Focus == nil {
		return
	}
	vertical := dy != 0
	for n := t.Focus.Node; n.Parent != nil; n = n.Parent {
		p := n.Parent
		if p.Vertical != vertical {
			continue
		}
		step := float32(0.05)
		if dx < 0 || dy < 0 {
			step = -step
		}
		p.Ratio = min(max(p.Ratio+step, 0.1), 0.9)
		a.changed()
		return
	}
}

// equalize gives every split of the tab equal shares, by the panes on
// either side.
func (a *App) equalize() {
	t := a.tab()
	if t == nil {
		return
	}
	var walk func(n *Node) (cols, rows int)
	walk = func(n *Node) (int, int) {
		if n.Pane != nil {
			return 1, 1
		}
		ac, ar := walk(n.A)
		bc, br := walk(n.B)
		if n.Vertical {
			n.Ratio = float32(ar) / float32(ar+br)
			return max(ac, bc), ar + br
		}
		n.Ratio = float32(ac) / float32(ac+bc)
		return ac + bc, max(ar, br)
	}
	walk(t.Root)
	a.changed()
}

func (a *App) toggleZoom() {
	t := a.tab()
	if t == nil || t.Focus == nil {
		return
	}
	if t.Zoom != nil {
		t.Zoom = nil
	} else if len(t.panes()) > 1 {
		t.Zoom = t.Focus
	}
	a.focusReq = t.Focus
	a.changed()
}

// label 返回窗格的展示名称与副标题：优先采用 OSC 7501 状态标题，其次采用程序设置的 OSC 0/2 标题，
// 最后回退到程序名与工作目录。
func (p *Pane) label() (name, detail string) {
	in := p.info
	prog := programOf(in.Program)
	dir := shortDir(in.Dir)
	if in.Program == "" {
		return in.Shell, shortDir(p.startDir)
	}
	if in.Idle || prog.Shell {
		name := in.Program
		if name == "" {
			name = in.Shell
		}
		return name, dir
	}
	var statusTitle, statusMsg string
	if in.Status != nil {
		statusTitle = cleanProgramTitle(in.Status.Title)
		statusMsg = strings.TrimSpace(in.Status.Msg)
	}
	if statusTitle != "" {
		if statusMsg != "" && statusMsg != statusTitle {
			return statusTitle, statusMsg
		}
		return statusTitle, ""
	}
	if raw := strings.TrimSpace(p.title); raw != "" && !titleOfShell(raw, in) {
		if t := cleanProgramTitle(raw); t != "" && !strings.EqualFold(t, prog.Name) {
			if statusMsg != "" && statusMsg != t {
				return t, statusMsg
			}
			return t, ""
		}
	}
	name = prog.Name
	if statusMsg != "" {
		return name, statusMsg
	}
	if name == "ssh" || in.Program == "ssh" {
		if host := sshHost(in.Args); host != "" {
			return "SSH", host
		}
	}
	return name, dir
}

// initialPaneTitle 返回新建或恢复窗格时可沿用的服务端标题（仅在非空闲时生效）。
func initialPaneTitle(in rex.SessionInfo) string {
	if in.Idle {
		return ""
	}
	return in.Title
}

// cleanProgramTitle 去掉终端程序在 OSC 标题前附带的旋转/状态符号前缀（如 Claude Code 的 ✳ / 盲文旋转符）。
func cleanProgramTitle(title string) string {
	t := strings.TrimSpace(title)
	for t != "" {
		r, n := utf8.DecodeRuneInString(t)
		if !isTitleStatusGlyph(r) {
			break
		}
		rest := t[n:]
		if rest == "" {
			return ""
		}
		next, _ := utf8.DecodeRuneInString(rest)
		if !unicode.IsSpace(next) {
			break
		}
		t = strings.TrimSpace(rest)
	}
	return t
}

func isTitleStatusGlyph(r rune) bool {
	if r >= 0x2800 && r <= 0x28ff {
		return true
	}
	switch r {
	case '✳', '✻', '✽', '✶', '✢', '·':
		return true
	}
	return false
}

// titleOfShell 区分 shell 自动设置的默认标题（程序名、路径、user@host:dir 等）与程序主动设置的会话标题。
func titleOfShell(title string, in rex.SessionInfo) bool {
	l := strings.ToLower(strings.TrimSpace(title))
	if l == "" {
		return true
	}
	home, _ := os.UserHomeDir()
	homeLower := strings.ToLower(home)
	for _, w := range []string{strings.ToLower(in.Program), strings.ToLower(in.Shell)} {
		if w == "" {
			continue
		}
		// Windows's consoles title themselves with the shell's file:
		// "C:\WINDOWS\system32\cmd.exe - ping".
		if l == w || strings.Contains(l, `\`+w+".exe") {
			return true
		}
		if rest, ok := strings.CutPrefix(l, w+" "); ok {
			rest = strings.TrimSpace(rest)
			if w == strings.ToLower(in.Shell) || isPathLikeTitle(rest, homeLower) {
				return true
			}
		}
	}
	if isPathLikeTitle(l, homeLower) {
		return true
	}
	return isUserHostTitle(l)
}

func isPathLikeTitle(s, homeLower string) bool {
	if s == "~" || strings.HasPrefix(s, "~/") || strings.HasPrefix(s, `~\`) || strings.HasPrefix(s, "/") {
		return true
	}
	if homeLower != "" && strings.HasPrefix(s, homeLower) {
		return true
	}
	return false
}

func isUserHostTitle(s string) bool {
	colon := strings.IndexByte(s, ':')
	if colon <= 0 {
		return false
	}
	prefix := s[:colon]
	at := strings.IndexByte(prefix, '@')
	return at > 0 && at < len(prefix)-1 && !strings.ContainsAny(prefix, " \t")
}

func sshHost(args []string) string {
	for i := 1; i < len(args); i++ {
		a := args[i]
		if strings.HasPrefix(a, "-") {
			if len(a) == 2 && strings.Contains("bcDEeFIiJLlmOopQRSWw", a[1:]) {
				i++
			}
			continue
		}
		return a
	}
	return ""
}

// shortDir shows a directory as shells do, from ~, and only its last
// parts when it is deep.
func shortDir(d string) string {
	if d == "" {
		return ""
	}
	sep := string(filepath.Separator)
	if home, _ := os.UserHomeDir(); home != "" {
		if samePath(d, home) {
			return "~"
		}
		if len(d) > len(home) && samePath(d[:len(home)], home) && d[len(home)] == filepath.Separator {
			d = "~" + d[len(home):]
		}
	}
	parts := strings.Split(d, sep)
	if len(parts) > 5 || len(d) > 48 && len(parts) > 3 {
		return "…" + sep + strings.Join(parts[len(parts)-2:], sep)
	}
	return d
}

// samePath reports whether two paths are the same, without case on
// Windows.
func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// tabLabel names a tab: its name, or its focused pane's.
func (t *Tab) label() (name, detail string) {
	if t.Name != "" {
		return t.Name, ""
	}
	if t.Focus == nil {
		return "Shell", ""
	}
	return t.Focus.label()
}

// The saved layout: the tabs, their splits and the sessions of their
// panes, which the server keeps, and the app restores when it starts.
type savedLayout struct {
	Active int        `json:"active"`
	Tabs   []savedTab `json:"tabs"`
}

type savedTab struct {
	Name  string     `json:"name,omitempty"`
	Root  *savedNode `json:"root"`
	Focus int        `json:"focus"`
	Zoom  bool       `json:"zoom,omitempty"`
}

type savedNode struct {
	SID      string     `json:"sid,omitempty"`
	Dir      string     `json:"dir,omitempty"`
	Cols     int        `json:"cols,omitempty"`
	Rows     int        `json:"rows,omitempty"`
	Vertical bool       `json:"vertical,omitempty"`
	Ratio    float32    `json:"ratio,omitempty"`
	A        *savedNode `json:"a,omitempty"`
	B        *savedNode `json:"b,omitempty"`
}

func (a *App) snapshot() savedLayout {
	l := savedLayout{Active: a.active}
	var save func(n *Node) *savedNode
	save = func(n *Node) *savedNode {
		if p := n.Pane; p != nil {
			s := &savedNode{SID: p.SID, Dir: p.info.Dir}
			if s.Dir == "" {
				s.Dir = p.startDir
			}
			if p.term != nil {
				s.Cols, s.Rows = p.term.Size()
			}
			return s
		}
		return &savedNode{Vertical: n.Vertical, Ratio: n.Ratio, A: save(n.A), B: save(n.B)}
	}
	for _, t := range a.tabs {
		st := savedTab{Name: t.Name, Root: save(t.Root), Zoom: t.Zoom != nil}
		st.Focus = max(slices.Index(t.panes(), t.Focus), 0)
		l.Tabs = append(l.Tabs, st)
	}
	return l
}

// changed notes that the layout changed, to save it soon.
func (a *App) changed() { a.saveDue = true; a.refresh() }

// save sends this window's layout to the server, which keeps it on disk.
func (a *App) save() {
	a.saveDue = false
	if a.client == nil || len(a.tabs) == 0 {
		return
	}
	l := a.snapshot()
	b, err := json.Marshal(l)
	if err != nil || string(b) == a.lastSnapshot {
		return
	}
	a.lastSnapshot = string(b)
	a.lastSave = time.Now()
	putWindowLayout(a.client, a.windowID(), l)
}

// restore opens the tabs of this window's saved layout, attaching to the
// sessions the server still has and starting new ones in place of those
// it lost.
func (a *App) restore() bool {
	l, ok := windowLayout(a.client, a.windowID())
	if !ok {
		return false
	}
	return a.restoreLayout(l)
}

func (a *App) restoreLayout(l savedLayout) bool {
	return a.restoreLayoutWith(l, a.liveSessions(), nil, true)
}

// liveSessions returns the sessions the server has running.
func (a *App) liveSessions() map[string]rex.SessionInfo {
	live := map[string]rex.SessionInfo{}
	if a.client == nil {
		return live
	}
	if infos, err := a.client.List(); err == nil {
		for _, in := range infos {
			if !in.Exited {
				live[in.ID] = in
			}
		}
	}
	return live
}

// restoreLayoutWith restores l from the live sessions: reserved names
// sessions another window restores, and adopt adds a tab for each live
// session no window shows.
func (a *App) restoreLayoutWith(l savedLayout, live map[string]rex.SessionInfo, reserved map[string]bool, adopt bool) bool {
	if len(l.Tabs) == 0 {
		return false
	}
	used := map[string]bool{}
	var load func(s *savedNode, t *Tab, parent *Node) *Node
	load = func(s *savedNode, t *Tab, parent *Node) *Node {
		n := &Node{ID: a.id(), Parent: parent}
		if s.A == nil || s.B == nil {
			var p *Pane
			if in, ok := live[s.SID]; ok && !used[s.SID] {
				used[s.SID] = true
				p = &Pane{ID: a.id(), SID: s.SID, info: in, title: initialPaneTitle(in), startDir: s.Dir}
				a.attach(p, in.Cols, in.Rows)
			} else {
				dir := s.Dir
				if st, err := os.Stat(dir); err != nil || !st.IsDir() {
					dir, _ = os.UserHomeDir()
				}
				p = a.newPane(dir, s.Cols, s.Rows)
				p.restored = true
			}
			p.Tab, p.Node = t, n
			n.Pane = p
			return n
		}
		n.Vertical, n.Ratio = s.Vertical, min(max(s.Ratio, 0.05), 0.95)
		n.A, n.B = load(s.A, t, n), load(s.B, t, n)
		return n
	}
	for _, st := range l.Tabs {
		if st.Root == nil {
			continue
		}
		t := &Tab{ID: a.id(), Name: st.Name}
		t.Root = load(st.Root, t, nil)
		ps := t.panes()
		for _, p := range ps {
			t.setFocus(p)
		}
		t.setFocus(ps[min(max(st.Focus, 0), len(ps)-1)])
		if st.Zoom && len(ps) > 1 {
			t.Zoom = t.Focus
		}
		a.tabs = append(a.tabs, t)
	}
	// Sessions no tab shows, as those of another window that crashed or
	// closed, get a tab of their own rather than running unseen.
	if adopt {
		a.adoptOrphans(live, reserved, used)
	}
	if len(a.tabs) == 0 {
		return false
	}
	a.active = min(max(l.Active, 0), len(a.tabs)-1)
	a.focusReq = a.tab().Focus
	return true
}

// adoptOrphans opens a tab for each live session that is neither used by
// the restored layout, nor reserved for another window, and reports
// whether it opened any.
func (a *App) adoptOrphans(live map[string]rex.SessionInfo, reserved, used map[string]bool) bool {
	added := false
	for _, in := range sortedInfos(live) {
		if used[in.ID] || reserved[in.ID] {
			continue
		}
		used[in.ID] = true
		t := &Tab{ID: a.id()}
		p := &Pane{ID: a.id(), SID: in.ID, info: in, title: initialPaneTitle(in), startDir: in.Dir}
		a.attach(p, in.Cols, in.Rows)
		t.Root = &Node{ID: a.id(), Pane: p}
		p.Tab, p.Node = t, t.Root
		t.setFocus(p)
		a.tabs = append(a.tabs, t)
		added = true
	}
	return added
}

func sortedInfos(m map[string]rex.SessionInfo) []rex.SessionInfo {
	out := make([]rex.SessionInfo, 0, len(m))
	for _, in := range m {
		out = append(out, in)
	}
	slices.SortFunc(out, func(a, b rex.SessionInfo) int { return a.Created.Compare(b.Created) })
	return out
}

// 所有窗口共用一个订阅。旧服务端不支持订阅时，保留原来的定时查询。
func pollSessions(client *rex.Client, watch bool) {
	prev := make(map[string]rex.SessionInfo)
	for {
		if !watch || !hasApps() {
			select {
			case <-client.Closed():
			case <-time.After(500 * time.Millisecond):
			}
		}
		select {
		case <-client.Closed():
			mygo.RunOnMain(func() {
				for _, a := range allApps() {
					if a.client == client && a.win != nil && !a.quitting {
						a.err = "Lost the connection to the session server."
						a.refresh()
					}
				}
			})
			return
		default:
		}
		if !hasApps() {
			clear(prev)
			continue
		}
		guard("会话更新", func() {
			var batch rex.SessionBatch
			var err error
			if watch {
				batch, err = client.Watch()
				if err != nil {
					watch = false
					return
				}
			} else {
				batch.Full = true
				batch.Sessions, err = client.List()
				if err != nil {
					return
				}
			}
			byID := make(map[string]rex.SessionInfo, len(batch.Sessions))
			changed := false
			for _, in := range batch.Sessions {
				byID[in.ID] = in
				if old, ok := prev[in.ID]; !ok || !sameSessionInfo(old, in) {
					changed = true
				}
				if !batch.Full {
					prev[in.ID] = in
				}
			}
			if batch.Full {
				prev = byID
			}
			if !changed {
				return
			}
			mygo.RunOnMain(func() {
				for _, a := range allApps() {
					guard("session apply", func() {
						if a.client == client && a.win != nil && !a.quitting && a.apply(byID) {
							a.sessionsChanged()
						}
					})
				}
			})
		})
	}
}

// 直接遍历分屏树，轮询时无需为每个节点创建临时切片。
func (n *Node) walkPanes(yield func(*Pane) bool) bool {
	if n == nil {
		return true
	}
	if n.Pane != nil {
		return yield(n.Pane)
	}
	return n.A.walkPanes(yield) && n.B.walkPanes(yield)
}

func (n *Node) eachPane(yield func(*Pane) bool) {
	n.walkPanes(yield)
}

// sameSessionInfo reports whether two snapshots of a session show the same
// state.
func sameSessionInfo(x, y rex.SessionInfo) bool {
	return x.ID == y.ID && x.PID == y.PID && x.Shell == y.Shell &&
		x.Created.Equal(y.Created) && x.Program == y.Program &&
		slices.Equal(x.Args, y.Args) && x.Idle == y.Idle && x.Dir == y.Dir &&
		x.Title == y.Title && x.LastOutput.Equal(y.LastOutput) &&
		x.LastInput.Equal(y.LastInput) && x.Output == y.Output &&
		x.Bells == y.Bells && x.Exited == y.Exited && x.ExitCode == y.ExitCode &&
		x.Attached == y.Attached && x.Cols == y.Cols && x.Rows == y.Rows &&
		x.StatusAware == y.StatusAware && sameProgramStatus(x.Status, y.Status)
}

// sameProgramStatus reports whether two OSC 7501 statuses show the same state.
func sameProgramStatus(x, y *rex.ProgramStatus) bool {
	if x == nil || y == nil {
		return x == y
	}
	if x.State != y.State || x.Kind != y.Kind || x.App != y.App ||
		x.Title != y.Title || x.Msg != y.Msg {
		return false
	}
	switch {
	case x.Progress == nil && y.Progress == nil:
		return true
	case x.Progress == nil || y.Progress == nil:
		return false
	default:
		return *x.Progress == *y.Progress
	}
}

// apply takes what the server said of the sessions.
func (a *App) apply(byID map[string]rex.SessionInfo) bool {
	changed := false
	for ti, t := range a.tabs {
		for p := range t.Root.eachPane {
			in, ok := byID[p.SID]
			if !ok || sameSessionInfo(p.info, in) {
				continue
			}
			changed = true
			was := p.info
			p.info = in
			// 前台程序退出回到空闲 shell 时清掉它留下的窗口标题，
			// 避免下一个不设置标题的程序沿用上一个程序的标题；
			// 非空闲时若服务端同步了新的 OSC 标题，则同步到本地窗格。
			if !was.Idle && in.Idle {
				p.title = ""
			} else if !in.Idle && in.Title != "" && in.Title != was.Title {
				p.title = in.Title
			}
			// A program that ran a while and finished out of sight
			// asks for attention.
			if !was.Idle && was.Program != "" && in.Idle && was.Program != in.Program {
				seen := ti == a.active && t.Focus == p && a.focusedWin
				if !seen {
					p.attention = true
				}
				if !a.focusedWin && time.Since(was.LastInput) > 8*time.Second {
					prog := programOf(was.Program)
					n := mygo.NewNotification(mygo.NotificationOptions{
						Title: prog.Name + " finished",
						Body:  "in " + shortDir(in.Dir),
					})
					n.Show()
				}
			}
			if was.Dir != in.Dir {
				a.saveDue = true
			}
		}
	}
	if a.saveDue && time.Since(a.lastSave) > time.Second {
		a.save()
	}
	return changed
}
