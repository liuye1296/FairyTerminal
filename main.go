// GoRex is a terminal of tabs and split panes, after Superlogical's Rex,
// in MyGo's native UI. Its shells run in a session server of their own,
// so that they outlive the app: quit it, open it again, and every tab and
// pane is back as it was, its programs still running.
//
//	go tool mygo dev    the app, rebuilt as the code changes
//	go run . -server    the session server alone, in the foreground
package main

import (
	"log"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/gorexmenu"
	"github.com/egoist/mygo/ui"

	"gorex/internal/applog"
	"gorex/internal/rex"
)

// The app's connection to its server, shared by its windows, and the
// server's answer to hello.
var (
	rexClient   *rex.Client
	rexHello    rex.Hello
	appQuitting bool
	serverErr   string
)

// openState tells how a window opens: restoring a layout, or a new tab in
// dir. live and reserved are the sessions the server has and those other
// windows restore, and adopt adds a tab for each session no window shows.
type openState struct {
	restore  *savedLayout
	live     map[string]rex.SessionInfo
	reserved map[string]bool
	adopt    bool
	dir      string
}

func main() {
	// -server runs the session server; other arguments are AppKit's, as
	// -NSWindowResizeTime, which it reads itself.
	if len(os.Args) > 1 && os.Args[1] == "-server" {
		rex.ProgramVersion = appVersion()
		applog.Set(applog.Parse(os.Getenv("GOREX_LOG_LEVEL")))
		initServerLogging()
		log.SetPrefix("[server] ")
		if err := rex.Serve(); err != nil {
			log.Fatal(err)
		}
		return
	}
	// The state of the sessions lives in the app's data directory, which
	// the server it starts takes from GOREX_DIR: "GoRex", or "GoRex Dev"
	// under mygo dev, which keeps the installed app's sessions apart.
	if os.Getenv("GOREX_DIR") == "" {
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			os.Setenv("GOREX_DIR", dir)
		}
	}
	initAppLogging()
	registerFonts()
	loadSettings()
	applyLogLevel(prefs.LogLevel)
	applog.Infof("FairyTerminal %s starting (%s/%s, data %s, log level %s)",
		appVersion(), runtime.GOOS, runtime.GOARCH, rex.Dir(), applog.Get())
	mygo.App.WhenReady(func() {
		guard("app ready", func() {
			cleanupOldLogs(time.Now())
			applyLanguage()
			openWindows()
			maybeAutoCheckUpdates()
		})
	})
	mygo.App.OnActivate(func(hasVisibleWindows bool) {
		guard("app activate", func() {
			if hasVisibleWindows {
				return
			}
			if rexClient == nil {
				openWindows()
				return
			}
			if len(allApps()) == 0 {
				live, reserved, opened := openSavedWindows(rexClient)
				if !opened {
					home, _ := os.UserHomeDir()
					newApp(mainWindowID).openWindow(&openState{live: live, reserved: reserved, adopt: true, dir: home})
				}
			}
		})
	})
	mygo.App.OnWindowAllClosed(func() {
		if runtime.GOOS != "darwin" {
			mygo.App.Quit()
		}
	})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		// 退出前把每个窗口的布局都存下来，窗口的会话继续在服务端运行。
		guard("app quit", func() {
			appQuitting = true
			for _, a := range allApps() {
				a.saveNow()
				a.flushGeometry()
			}
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	if rexClient != nil {
		rexClient.Close()
	}
}

// appVersion is the app version a build carries: mygo.json's version in
// builds of mygo build and mygo dev, or "dev" in a plain go run or go
// build.
func appVersion() string {
	if v := strings.TrimSpace(mygo.App.Version()); v != "" {
		return v
	}
	return "dev"
}

// openWindows connects to the server and opens the windows of the saved
// layouts, or one new window when it keeps none.
func openWindows() {
	client, err := rex.Connect()
	if err != nil {
		applog.Errorf("连接会话服务端失败：%v", err)
		mygo.Dialog.Error("FairyTerminal could not start its session server", err.Error())
		mygo.App.Quit()
		return
	}
	hello, err := client.Hello()
	if err == nil && mygo.IsDev() && staleServer(hello) {
		// 开发构建（mygo dev）重新编译后，旧服务端跑的是旧代码：
		// 换成这个版本的服务端，它会结束旧会话。
		if client, err = client.Restart(hello.PID); err == nil {
			hello, err = client.Hello()
		} else {
			applog.Errorf("重启会话服务端失败：%v", err)
			mygo.Dialog.Error("FairyTerminal could not restart its session server", err.Error())
			mygo.App.Quit()
			return
		}
	}
	rexClient, rexHello = client, hello
	go pollSessions(client, hello.Watch)
	if err == nil {
		applyLogLevel(prefs.LogLevel)
		applog.Infof("connected to session server (pid=%d, version=%d)", hello.PID, hello.Version)
		if hello.Version != rex.ProtocolVersion {
			serverErr = "The session server is of another version of FairyTerminal: quit and end all sessions to restart it."
		}
	}
	live, reserved, opened := openSavedWindows(client)
	if !opened {
		home, _ := os.UserHomeDir()
		newApp(mainWindowID).openWindow(&openState{live: live, reserved: reserved, adopt: true, dir: home})
	}
}

// openSavedWindows opens the windows of the saved layouts, returning the
// live sessions and those the saved layouts name so a new window can
// adopt any session no window shows. It reports whether it opened any.
func openSavedWindows(client *rex.Client) (live map[string]rex.SessionInfo, reserved map[string]bool, opened bool) {
	doc := savedWindowsNow(client)
	live = map[string]rex.SessionInfo{}
	if infos, err := client.List(); err == nil {
		for _, in := range infos {
			if !in.Exited {
				live[in.ID] = in
			}
		}
	}
	reserved = map[string]bool{}
	for _, w := range doc.Windows {
		collectSavedSIDs(w.Layout, reserved)
	}
	if len(doc.Windows) == 0 {
		return live, reserved, false
	}
	for i := range doc.Windows {
		w := doc.Windows[i]
		newApp(w.ID).openWindow(&openState{restore: &w.Layout, live: live, reserved: reserved, adopt: i == 0})
	}
	return live, reserved, true
}

func (a *App) openWindow(st *openState) {
	a.reset()
	a.hideTitleBar = prefs.HideTitleBar
	if st == nil {
		st = &openState{}
	}
	opts := mygo.WindowOptions{
		Title:                "FairyTerminal",
		Width:                1000,
		Height:               620,
		MinWidth:             560,
		MinHeight:            340,
		TitleBarStyle:        mygo.TitleBarHidden,
		TrafficLightPosition: &mygo.Point{X: 16, Y: 15},
		// 窗口本身透明，背景由视图按不透明度绘制，才能透出桌面。
		Transparent: true,
		// Linux、Windows 上菜单栏默认画在窗口顶部，自动隐藏后不占空间，
		// 按 Alt 或 F10 才出现；菜单加速键照常可用。
		AutoHideMenuBar: runtime.GOOS != "darwin",
		Content:         gorexmenu.Append(ui.View(a.view), a.terminalMenuItems),
	}
	if ownControls || a.hideTitleBar {
		opts.TitleBarStyle, opts.Frameless = mygo.TitleBarDefault, true
	}
	geom, hasGeom := a.windowGeometry(st.restore == nil)
	if hasGeom {
		opts.X, opts.Y, opts.Width, opts.Height = geom.X, geom.Y, geom.Width, geom.Height
		opts.Maximized, opts.FullScreen = geom.Maximized, geom.FullScreen
		// MyGo centers a window whose X and Y are both zero. For a saved
		// window at the top-left corner, create it hidden and move it
		// before showing it. A maximized or full screen window at the
		// corner is enough one pixel in to skip centering; its normal
		// bounds are one pixel off the corner rather than centered.
		if geom.X == 0 && geom.Y == 0 {
			if geom.Maximized || geom.FullScreen {
				opts.X, opts.Y = 1, 1
			} else {
				opts.Hidden = true
			}
		}
	}
	win := mygo.NewWindow(opts)
	a.win = win
	a.watchWindowGeometry(win)
	applyWindowBlur(win, blur())
	win.OnReadyToShow(func() { applyWindowBlur(win, blur()) })
	win.OnShow(func() { applyWindowBlur(win, blur()) })
	if hasGeom && opts.Hidden {
		win.SetBounds(mygo.Rectangle{X: geom.X, Y: geom.Y, Width: geom.Width, Height: geom.Height})
		win.Show()
	}
	restored := false
	switch {
	case st.restore != nil && st.live != nil:
		restored = a.restoreLayoutWith(*st.restore, st.live, st.reserved, st.adopt)
	case st.restore != nil:
		restored = a.restoreLayoutWith(*st.restore, a.liveSessions(), reservedSessions(a), st.adopt)
	case st.adopt && st.live != nil:
		restored = a.adoptOrphans(st.live, st.reserved, map[string]bool{})
	}
	if !restored {
		dir := st.dir
		if dir == "" {
			dir, _ = os.UserHomeDir()
		}
		a.newTab(dir)
	}
	a.changed()
	done := make(chan struct{})
	a.debugHook(done)
	win.OnClosed(func() {
		close(done)
		a.stopGeometryTimer()
		reopen := a.rebuildingTitleBar
		a.rebuildingTitleBar = false
		var layout savedLayout
		if reopen {
			layout = a.snapshot()
		} else {
			// 关掉一个窗口时若还有别的窗口，就忘掉它的布局，会话继续
			// 留在服务端；退出应用或关掉最后一个窗口时才保留布局。
			others := 0
			for _, o := range allApps() {
				if o != a && o.win != nil {
					others++
				}
			}
			a.finishWindowClose(appQuitting || others == 0, &winGeomStore)
			unregisterApp(a)
		}
		winGeomStore.save()
		a.quitting = true
		for _, t := range a.tabs {
			for _, p := range t.panes() {
				p.closed = true
				if p.term != nil {
					p.term.Close() // detaches: the session goes on
				}
			}
		}
		a.win = nil
		if reopen {
			// 只重建窗口，继续连接原来的会话服务和终端进程。
			a.openWindow(&openState{restore: &layout})
			if settingsWindow != nil {
				settingsWindow.Focus()
			}
		}
	})
}

func (a *App) refreshTitleBar() {
	win := a.win
	if win == nil {
		a.hideTitleBar = prefs.HideTitleBar
		return
	}
	if a.hideTitleBar != prefs.HideTitleBar {
		win.Update(func() {
			if a.win == win && a.hideTitleBar != prefs.HideTitleBar {
				a.rebuildingTitleBar = true
				win.Close()
			}
		})
	}
}

// 在关闭回调采集完位置后再清理。即使是最后一个窗口，空布局也不能恢复。
func (a *App) finishWindowClose(keep bool, geometry *geometryStore) {
	if keep && len(a.tabs) > 0 {
		a.saveNow()
		return
	}
	deleteWindowLayout(a.client, a.windowID())
	geometry.forget(a.stateKey())
}

// saveNow sends this window's layout to the server and waits for it to be
// kept.
func (a *App) saveNow() {
	if a.client == nil || len(a.tabs) == 0 {
		return
	}
	putWindowLayout(a.client, a.windowID(), a.snapshot())
}

// reset forgets the state of a window that closed, keeping the server's
// connection, for the next window.
func (a *App) reset() {
	a.closePending = false
	a.tabs, a.active, a.focusReq = nil, 0, nil
	a.paletteOpen, a.hostOpen, a.renaming = false, false, nil
	a.saveDue, a.quitting, a.lastSnapshot, a.title = false, false, "", ""
}

// staleServer reports whether the server runs another build of the app
// than this one, as after mygo dev rebuilt it.
func staleServer(h rex.Hello) bool {
	exe, at := rex.Executable()
	return h.Exe != exe || !h.ExeTime.Equal(at)
}
