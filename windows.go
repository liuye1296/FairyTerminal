package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"slices"
	"sync"

	"github.com/egoist/mygo"

	"gorex/internal/rex"
)

// mainWindowID names the window a single-window layout restores into and
// the first window the app opens.
const mainWindowID = "main"

// The app's windows, one App each. Read from menu callbacks and the
// windows' poll goroutines, so guarded.
var (
	appsMu  sync.Mutex
	appList []*App
)

func registerApp(a *App) {
	appsMu.Lock()
	appList = append(appList, a)
	appsMu.Unlock()
}

func unregisterApp(a *App) {
	appsMu.Lock()
	appList = slices.DeleteFunc(appList, func(x *App) bool { return x == a })
	appsMu.Unlock()
}

func hasApps() bool {
	appsMu.Lock()
	defer appsMu.Unlock()
	return len(appList) != 0
}

func allApps() []*App {
	appsMu.Lock()
	defer appsMu.Unlock()
	return slices.Clone(appList)
}

// focusedApp returns the window that has the keyboard focus, else the
// first window open.
func focusedApp() *App {
	apps := allApps()
	for _, a := range apps {
		if a.win != nil && a.win.IsFocused() {
			return a
		}
	}
	for _, a := range apps {
		if a.win != nil {
			return a
		}
	}
	return nil
}

// appForWin returns the App of w, a window of a menu item, or the focused
// one where the menu is the app's own.
func appForWin(w *mygo.Window) *App {
	if w != nil {
		for _, a := range allApps() {
			if a.win == w {
				return a
			}
		}
	}
	return focusedApp()
}

// appForMenu is appForWin, with an App of no window for the app menu of
// macOS when every window is closed: its items act on the shared settings.
func appForMenu(w *mygo.Window) *App {
	if a := appForWin(w); a != nil {
		return a
	}
	return &App{settingsLocale: uiLocale()}
}

// eachApp runs fn for every window, and for a when no window holds it, as
// in tests of the settings.
func (a *App) eachApp(fn func(*App)) {
	apps := allApps()
	if a != nil && !slices.Contains(apps, a) {
		apps = append(apps, a)
	}
	for _, x := range apps {
		fn(x)
	}
}

// invalidateAll asks every window to draw anew.
func (a *App) invalidateAll() {
	a.eachApp(func(x *App) { x.services.Invalidate() })
}

func newWindowID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "win"
	}
	return hex.EncodeToString(b[:])
}

// newApp makes the state of a window and registers it, without opening it.
func newApp(id string) *App {
	a := &App{winID: id, client: rexClient, hello: rexHello, settingsLocale: uiLocale(), err: serverErr}
	registerApp(a)
	return a
}

// reservedSessions returns the sessions the windows other than self hold,
// which a restored window must not adopt as orphans of its own.
func reservedSessions(self *App) map[string]bool {
	reserved := map[string]bool{}
	for _, x := range allApps() {
		if x == self {
			continue
		}
		for _, t := range x.tabs {
			for _, p := range t.panes() {
				if p.SID != "" {
					reserved[p.SID] = true
				}
			}
		}
	}
	return reserved
}

// 再次启动沿用当前窗格目录。没有窗口时优先使用启动目录，空值回退到主目录。
func launchDir(current *App, wd string) string {
	if current != nil {
		return current.currentDir()
	}
	if info, err := os.Stat(wd); err == nil && info.IsDir() {
		return wd
	}
	return ""
}

// newWindow opens another window, with a tab in dir.
func newWindow(dir string) {
	if rexClient == nil {
		return
	}
	newApp(newWindowID()).openWindow(&openState{dir: dir})
}

// The saved layouts: one for each window, keyed by its ID. Older versions
// kept the layout of one window alone.
type savedWindow struct {
	ID     string      `json:"id"`
	Layout savedLayout `json:"layout"`
}

type savedWindows struct {
	Windows []savedWindow `json:"windows"`
}

var layoutMu sync.Mutex

// decodeSavedWindows reads the layout the server keeps: the windows, or a
// layout of older versions, which becomes the main window's.
func decodeSavedWindows(raw []byte) savedWindows {
	if len(raw) == 0 {
		return savedWindows{}
	}
	var doc savedWindows
	if json.Unmarshal(raw, &doc) == nil && doc.Windows != nil {
		// 旧版本关闭最后一个标签时可能留下空窗口。
		doc.Windows = slices.DeleteFunc(doc.Windows, func(w savedWindow) bool {
			return len(w.Layout.Tabs) == 0
		})
		return doc
	}
	var old savedLayout
	if json.Unmarshal(raw, &old) == nil && len(old.Tabs) > 0 {
		return savedWindows{Windows: []savedWindow{{ID: mainWindowID, Layout: old}}}
	}
	return savedWindows{}
}

func encodeSavedWindows(doc savedWindows) []byte {
	if doc.Windows == nil {
		doc.Windows = []savedWindow{}
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return nil
	}
	return b
}

func readSavedWindows(c *rex.Client) savedWindows {
	if c == nil {
		return savedWindows{}
	}
	raw, err := c.Layout()
	if err != nil {
		return savedWindows{}
	}
	return decodeSavedWindows(raw)
}

// savedWindowsNow returns the layouts of all windows.
func savedWindowsNow(c *rex.Client) savedWindows {
	layoutMu.Lock()
	defer layoutMu.Unlock()
	return readSavedWindows(c)
}

// windowLayout returns the layout kept for a window.
func windowLayout(c *rex.Client, id string) (savedLayout, bool) {
	doc := savedWindowsNow(c)
	for _, w := range doc.Windows {
		if w.ID == id {
			return w.Layout, true
		}
	}
	return savedLayout{}, false
}

// putWindowLayout keeps a window's layout, replacing its last one.
func putWindowLayout(c *rex.Client, id string, l savedLayout) {
	if c == nil {
		return
	}
	layoutMu.Lock()
	defer layoutMu.Unlock()
	doc := readSavedWindows(c)
	found := false
	for i := range doc.Windows {
		if doc.Windows[i].ID == id {
			doc.Windows[i].Layout = l
			found = true
			break
		}
	}
	if !found {
		doc.Windows = append(doc.Windows, savedWindow{ID: id, Layout: l})
	}
	if b := encodeSavedWindows(doc); b != nil {
		_ = c.SetLayout(b)
	}
}

// deleteWindowLayout forgets a window's layout, keeping its sessions.
func deleteWindowLayout(c *rex.Client, id string) {
	if c == nil {
		return
	}
	layoutMu.Lock()
	defer layoutMu.Unlock()
	doc := readSavedWindows(c)
	doc.Windows = slices.DeleteFunc(doc.Windows, func(w savedWindow) bool { return w.ID == id })
	if b := encodeSavedWindows(doc); b != nil {
		_ = c.SetLayout(b)
	}
}

// collectSavedSIDs adds every session the layout names to out.
func collectSavedSIDs(l savedLayout, out map[string]bool) {
	var walk func(n *savedNode)
	walk = func(n *savedNode) {
		if n == nil {
			return
		}
		if n.SID != "" {
			out[n.SID] = true
		}
		walk(n.A)
		walk(n.B)
	}
	for _, t := range l.Tabs {
		walk(t.Root)
	}
}
