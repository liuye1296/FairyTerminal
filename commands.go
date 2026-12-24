package main

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/applog"
)

// command is an action of the menus and the command palette.
type command struct {
	Title string
	// Name is the command's key in the shortcuts setting: stable across
	// releases and translated titles.
	Name string
	// Accel is the menu item's shortcut, and Keys how the palette shows it.
	Accel, Keys string
	// Other is the shortcut elsewhere than on macOS, which gives Accel and
	// Keys there: Control and a letter are the terminal's, so Shift comes
	// with it, as when copying and pasting; Alt and Control-Alt make
	// characters (AltGr), and Alt and a letter open the menus on Windows.
	Other shortcut
	Run   func(a *App)
	// Hidden keeps it out of the palette.
	Hidden bool
}

var (
	cmdNewTab       = command{Name: "new_tab", Title: "New Tab", Accel: "CmdOrCtrl+T", Keys: "⌘T", Other: ctrlShift(ui.KeyT), Run: func(a *App) { a.newTab(a.currentDir()) }}
	cmdNewWindow    = command{Name: "new_window", Title: "New Window", Accel: "CmdOrCtrl+N", Keys: "⌘N", Other: ctrlShift(ui.KeyN)}
	cmdSplitRight   = command{Name: "split_right", Title: "Split Right", Accel: "CmdOrCtrl+D", Keys: "⌘D", Other: ctrlShift(ui.KeyD), Run: func(a *App) { a.split(false) }}
	cmdSplitDown    = command{Name: "split_down", Title: "Split Down", Accel: "CmdOrCtrl+Shift+D", Keys: "⇧⌘D", Other: ctrlShift(ui.KeyE), Run: func(a *App) { a.split(true) }}
	cmdClosePane    = command{Name: "close_pane", Title: "Close Pane", Accel: "CmdOrCtrl+W", Keys: "⌘W", Other: ctrlShift(ui.KeyW), Run: func(a *App) { a.closeFocused() }}
	cmdCloseTab     = command{Name: "close_tab", Title: "Close Tab", Accel: "CmdOrCtrl+Shift+W", Keys: "⇧⌘W", Run: func(a *App) { a.closeActiveTab() }}
	cmdZoom         = command{Name: "zoom_pane", Title: "Zoom Pane", Accel: "CmdOrCtrl+Shift+Enter", Keys: "⇧⌘↩", Other: ctrlShift(ui.KeyEnter), Run: func(a *App) { a.toggleZoom() }}
	cmdEqualize     = command{Name: "equalize_panes", Title: "Equalize Panes", Accel: "CmdOrCtrl+Ctrl+=", Keys: "⌃⌘=", Run: func(a *App) { a.equalize() }}
	cmdNextTab      = command{Name: "next_tab", Title: "Next Tab", Accel: "CmdOrCtrl+Shift+]", Keys: "⇧⌘]", Other: shortcut{ui.Ctrl, ui.KeyPageDown}, Run: func(a *App) { a.cycleTab(1) }}
	cmdPrevTab      = command{Name: "previous_tab", Title: "Previous Tab", Accel: "CmdOrCtrl+Shift+[", Keys: "⇧⌘[", Other: shortcut{ui.Ctrl, ui.KeyPageUp}, Run: func(a *App) { a.cycleTab(-1) }}
	cmdRenameTab    = command{Name: "rename_tab", Title: "Rename Tab…", Accel: "CmdOrCtrl+Shift+R", Keys: "⇧⌘R", Other: ctrlShift(ui.KeyR), Run: func(a *App) { a.startRename() }}
	cmdPalette      = command{Name: "command_palette", Title: "Command Palette…", Accel: "CmdOrCtrl+Shift+P", Keys: "⇧⌘P", Other: ctrlShift(ui.KeyP), Run: func(a *App) { a.openPalette() }, Hidden: true}
	cmdPalette2     = command{Name: "go_to_pane", Title: "Go to Pane…", Accel: "CmdOrCtrl+P", Keys: "⌘P", Run: func(a *App) { a.openPalette() }, Hidden: true}
	cmdFocusLeft    = command{Name: "focus_left", Title: "Focus Pane Left", Accel: "CmdOrCtrl+Alt+Left", Keys: "⌥⌘←", Other: shortcut{ui.Alt, ui.KeyLeft}, Run: func(a *App) { a.moveFocus(-1, 0) }}
	cmdFocusRight   = command{Name: "focus_right", Title: "Focus Pane Right", Accel: "CmdOrCtrl+Alt+Right", Keys: "⌥⌘→", Other: shortcut{ui.Alt, ui.KeyRight}, Run: func(a *App) { a.moveFocus(1, 0) }}
	cmdFocusUp      = command{Name: "focus_up", Title: "Focus Pane Above", Accel: "CmdOrCtrl+Alt+Up", Keys: "⌥⌘↑", Other: shortcut{ui.Alt, ui.KeyUp}, Run: func(a *App) { a.moveFocus(0, -1) }}
	cmdFocusDown    = command{Name: "focus_down", Title: "Focus Pane Below", Accel: "CmdOrCtrl+Alt+Down", Keys: "⌥⌘↓", Other: shortcut{ui.Alt, ui.KeyDown}, Run: func(a *App) { a.moveFocus(0, 1) }}
	cmdGrowLeft     = command{Name: "grow_left", Title: "Move Divider Left", Accel: "CmdOrCtrl+Ctrl+Left", Keys: "⌃⌘←", Other: shortcut{ui.Alt | ui.Shift, ui.KeyLeft}, Run: func(a *App) { a.resizeFocused(-1, 0) }}
	cmdGrowRight    = command{Name: "grow_right", Title: "Move Divider Right", Accel: "CmdOrCtrl+Ctrl+Right", Keys: "⌃⌘→", Other: shortcut{ui.Alt | ui.Shift, ui.KeyRight}, Run: func(a *App) { a.resizeFocused(1, 0) }}
	cmdGrowUp       = command{Name: "grow_up", Title: "Move Divider Up", Accel: "CmdOrCtrl+Ctrl+Up", Keys: "⌃⌘↑", Other: shortcut{ui.Alt | ui.Shift, ui.KeyUp}, Run: func(a *App) { a.resizeFocused(0, -1) }}
	cmdGrowDown     = command{Name: "grow_down", Title: "Move Divider Down", Accel: "CmdOrCtrl+Ctrl+Down", Keys: "⌃⌘↓", Other: shortcut{ui.Alt | ui.Shift, ui.KeyDown}, Run: func(a *App) { a.resizeFocused(0, 1) }}
	cmdClear        = command{Name: "clear", Title: "Clear Screen and Scrollback", Accel: "CmdOrCtrl+K", Keys: "⌘K", Other: ctrlShift(ui.KeyK), Run: func(a *App) { a.clearFocused() }, Hidden: true}
	cmdClearScroll  = command{Name: "clear_scroll", Title: "Clear Scrollback", Run: func(a *App) { a.clearFocused() }}
	cmdRestart      = command{Name: "restart_shell", Title: "Restart Shell in Pane", Run: func(a *App) { a.restartFocused() }}
	cmdBigger       = command{Name: "bigger_text", Title: "Bigger Text", Accel: "CmdOrCtrl+=", Keys: "⌘+", Other: shortcut{ui.Ctrl, ui.KeyEqual}, Run: func(a *App) { a.setFontSize(termFont.Size + 1) }}
	cmdSmaller      = command{Name: "smaller_text", Title: "Smaller Text", Accel: "CmdOrCtrl+-", Keys: "⌘−", Other: shortcut{ui.Ctrl, ui.KeyMinus}, Run: func(a *App) { a.setFontSize(termFont.Size - 1) }}
	cmdActualSize   = command{Name: "actual_size", Title: "Actual Size", Accel: "CmdOrCtrl+0", Keys: "⌘0", Other: shortcut{ui.Ctrl, ui.Key0}, Run: func(a *App) { a.setFontSize(defaultFontSize) }}
	cmdLight        = command{Name: "appearance_light", Title: "Appearance: Light", Run: func(a *App) { a.setAppearance("light") }}
	cmdDark         = command{Name: "appearance_dark", Title: "Appearance: Dark", Run: func(a *App) { a.setAppearance("dark") }}
	cmdSystem       = command{Name: "appearance_system", Title: "Appearance: System", Run: func(a *App) { a.setAppearance("") }}
	cmdMoreOpaque   = command{Name: "more_opaque", Title: "Less Transparent Background", Run: func(a *App) { a.setOpacity(opacity() + 0.1) }}
	cmdMoreClear    = command{Name: "more_transparent", Title: "More Transparent Background", Run: func(a *App) { a.setOpacity(opacity() - 0.1) }}
	cmdEndAll       = command{Name: "quit_all", Title: "Quit and End All Sessions", Accel: "CmdOrCtrl+Alt+Q", Keys: "⌥⌘Q", Run: func(a *App) { a.quitAndEnd() }}
	cmdSettings     = command{Name: "settings", Title: "Settings…", Accel: "CmdOrCtrl+,", Keys: "⌘,", Other: shortcut{ui.Ctrl, ui.KeyComma}, Hidden: true}
	cmdCheckUpdates = command{Name: "check_updates", Title: "Check for Updates…", Run: func(*App) { checkForUpdatesManual() }}
	cmdReportLogs   = command{Name: "report_logs", Title: "Report Logs…", Run: func(a *App) { a.reportLogs() }}
)

// tabCommands show the nth tab, from 1; 9 is the last.
var tabCommands = func() []*command {
	cmds := make([]*command, 9)
	for i := 1; i <= 9; i++ {
		i := i
		cmds[i-1] = &command{
			Name: fmt.Sprintf("show_tab_%d", i), Title: fmt.Sprintf("Show Tab %d", i),
			Accel: fmt.Sprintf("CmdOrCtrl+%d", i), Keys: fmt.Sprintf("⌘%d", i),
			Other: showTabKey(i), Run: func(a *App) { a.showTab(i) },
		}
	}
	return cmds
}()

// paletteCommands are those the command palette lists, before the tabs.
var paletteCommands = []*command{
	&cmdNewTab, &cmdNewWindow, &cmdSplitRight, &cmdSplitDown, &cmdZoom, &cmdEqualize, &cmdClosePane, &cmdCloseTab,
	&cmdNextTab, &cmdPrevTab, &cmdRenameTab,
	&cmdFocusLeft, &cmdFocusRight, &cmdFocusUp, &cmdFocusDown,
	&cmdGrowLeft, &cmdGrowRight, &cmdGrowUp, &cmdGrowDown,
	&cmdBigger, &cmdSmaller, &cmdActualSize, &cmdLight, &cmdDark, &cmdSystem,
	&cmdMoreOpaque, &cmdMoreClear,
	&cmdClearScroll, &cmdRestart, &cmdEndAll, &cmdCheckUpdates, &cmdReportLogs,
}

// commands are all of them, those in the palette and those only in the
// menus or the shortcuts settings.
var commands = func() []*command {
	all := append(slices.Clone(paletteCommands), &cmdPalette, &cmdPalette2, &cmdClear, &cmdSettings)
	return append(all, tabCommands...)
}()

func init() {
	cmdNewWindow.Run = func(a *App) { newWindow(a.currentDir()) }
	cmdSettings.Run = func(a *App) { a.openSettings() }
	if runtime.GOOS == "darwin" {
		return
	}
	for _, cmd := range commands {
		cmd.Accel, cmd.Keys = "", ""
		if cmd.Other != (shortcut{}) {
			cmd.Accel = cmd.Other.String()
			cmd.Keys = cmd.Accel
		}
	}
}

// shortcut is a key with modifiers, elsewhere than on macOS.
type shortcut struct {
	Mods ui.Modifiers
	Key  ui.Key
}

func ctrlShift(k ui.Key) shortcut { return shortcut{ui.Ctrl | ui.Shift, k} }

// showTabKey is the shortcut of the nth tab, from 1 to 9.
func showTabKey(n int) shortcut { return ctrlShift(ui.Key0 + ui.Key(n)) }

// appearanceItems are the radio items of the appearance submenu, shared
// by all windows' menu bars.
var appearanceItems [3]*mygo.MenuItem

// logLevelItems are the radio items of the Developer menu's log level
// submenu, shared by all windows' menu bars.
var logLevelItems [4]*mygo.MenuItem

// menuTitle returns the localized title of cmd for the app's language.
func (a *App) menuTitle(cmd *command) string {
	t := settingsStringsFor(a.settingsLocale)
	for i, tabCmd := range tabCommands {
		if cmd == tabCmd {
			return fmt.Sprintf(t.menuShowTab, i+1)
		}
	}
	switch cmd {
	case &cmdNewTab:
		return t.menuNewTab
	case &cmdNewWindow:
		return t.menuNewWindow
	case &cmdSplitRight:
		return t.menuSplitRight
	case &cmdSplitDown:
		return t.menuSplitDown
	case &cmdClosePane:
		return t.menuClosePane
	case &cmdCloseTab:
		return t.menuCloseTab
	case &cmdZoom:
		return t.menuZoom
	case &cmdEqualize:
		return t.menuEqualize
	case &cmdNextTab:
		return t.menuNextTab
	case &cmdPrevTab:
		return t.menuPrevTab
	case &cmdRenameTab:
		return t.menuRenameTab
	case &cmdPalette:
		return t.menuPalette
	case &cmdPalette2:
		return t.menuGoToPane
	case &cmdFocusLeft:
		return t.menuFocusLeft
	case &cmdFocusRight:
		return t.menuFocusRight
	case &cmdFocusUp:
		return t.menuFocusUp
	case &cmdFocusDown:
		return t.menuFocusDown
	case &cmdGrowLeft:
		return t.menuGrowLeft
	case &cmdGrowRight:
		return t.menuGrowRight
	case &cmdGrowUp:
		return t.menuGrowUp
	case &cmdGrowDown:
		return t.menuGrowDown
	case &cmdClear:
		return t.menuClear
	case &cmdClearScroll:
		return t.menuClearScroll
	case &cmdRestart:
		return t.menuRestart
	case &cmdBigger:
		return t.menuBigger
	case &cmdSmaller:
		return t.menuSmaller
	case &cmdActualSize:
		return t.menuActualSize
	case &cmdLight:
		return t.menuLight
	case &cmdDark:
		return t.menuDark
	case &cmdSystem:
		return t.menuSystem
	case &cmdMoreOpaque:
		return t.menuMoreOpaque
	case &cmdMoreClear:
		return t.menuMoreClear
	case &cmdEndAll:
		return t.menuEndAll
	case &cmdSettings:
		return t.menu
	case &cmdCheckUpdates:
		return t.menuCheckUpdates
	case &cmdReportLogs:
		return t.menuReportLogs
	}
	return cmd.Title
}

// menu builds the menu bar, whose items run commands in the window they
// were chosen in.
func (a *App) menu() *mygo.Menu {
	copy := settingsStringsFor(a.settingsLocale)
	item := func(cmd *command) *mygo.MenuItem {
		return &mygo.MenuItem{Label: a.menuTitle(cmd), Accelerator: commandAccel(cmd), Click: func(_ *mygo.MenuItem, w *mygo.Window) {
			appForMenu(w).run(cmd)
		}}
	}
	tabItems := []*mygo.MenuItem{item(&cmdNextTab), item(&cmdPrevTab), mygo.Separator()}
	for _, cmd := range tabCommands {
		tabItems = append(tabItems, item(cmd))
	}
	for i, label := range []string{copy.system, copy.light, copy.dark} {
		value := appearanceChoices[i]
		appearanceItems[i] = &mygo.MenuItem{Label: label, Type: mygo.MenuItemRadio, Checked: i == appearanceIndex(prefs.Appearance), Click: func(_ *mygo.MenuItem, w *mygo.Window) {
			appForMenu(w).setAppearance(value)
		}}
	}
	for i, label := range []string{copy.logLevelError, copy.logLevelWarn, copy.logLevelInfo, copy.logLevelDebug} {
		value := logLevelChoices[i]
		logLevelItems[i] = &mygo.MenuItem{Label: label, Type: mygo.MenuItemRadio, Checked: i == logLevelIndex(prefs.LogLevel), Click: func(_ *mygo.MenuItem, w *mygo.Window) {
			appForMenu(w).setLogLevel(value)
		}}
	}
	// 背景不透明度的预设档位，方便从菜单直接选。
	opacityPreset := func(v float32) *mygo.MenuItem {
		return &mygo.MenuItem{
			Label:   fmt.Sprintf("%d%%", int(v*100+0.5)),
			Type:    mygo.MenuItemRadio,
			Checked: opacity() > v-0.005 && opacity() < v+0.005,
			Click: func(_ *mygo.MenuItem, w *mygo.Window) {
				appForMenu(w).setOpacity(v)
			},
		}
	}
	settingsItem := item(&cmdSettings)
	checkUpdatesItem := item(&cmdCheckUpdates)
	reportItem := item(&cmdReportLogs)
	// editItem 返回编辑菜单项：非 macOS 上 Control 加字母属于终端
	// （Ctrl+C、Ctrl+A、Ctrl+Z…），所以这些菜单项改用 Ctrl+Shift。
	editItem := func(role mygo.MenuRole, key string) *mygo.MenuItem {
		it := &mygo.MenuItem{Role: role}
		if runtime.GOOS != "darwin" {
			it.Accelerator = "Ctrl+Shift+" + key
		}
		return it
	}
	quitItem := &mygo.MenuItem{Role: mygo.RoleQuit}
	if runtime.GOOS != "darwin" {
		// 默认的 Ctrl+Q 是终端的 XON。
		quitItem.Accelerator = "Ctrl+Shift+Q"
	}
	appMenu := &mygo.MenuItem{Label: "FairyTerminal", Submenu: []*mygo.MenuItem{settingsItem, checkUpdatesItem, reportItem, mygo.Separator(), quitItem}}
	if runtime.GOOS == "darwin" {
		appMenu.Role, appMenu.Label = mygo.RoleAppMenu, ""
		appMenu.Submenu = []*mygo.MenuItem{
			{Role: mygo.RoleAbout}, mygo.Separator(), settingsItem, checkUpdatesItem, reportItem, mygo.Separator(),
			{Role: mygo.RoleServices}, mygo.Separator(),
			{Role: mygo.RoleHide}, {Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide},
			mygo.Separator(), {Role: mygo.RoleQuit},
		}
	}
	// 非 macOS 上 RoleWindowMenu 里 RoleMinimize、RoleClose 默认的
	// Ctrl+M、Ctrl+W 都是终端的键，所以换成不带加速键的菜单项。
	windowMenu := &mygo.MenuItem{Role: mygo.RoleWindowMenu}
	if runtime.GOOS != "darwin" {
		windowMenu = &mygo.MenuItem{Label: copy.menuWindow, Submenu: []*mygo.MenuItem{
			{Label: copy.menuMinimize, Click: func(_ *mygo.MenuItem, w *mygo.Window) {
				if w != nil {
					w.Minimize()
				}
			}},
			{Label: copy.menuClose, Click: func(_ *mygo.MenuItem, w *mygo.Window) {
				if w != nil {
					w.Close()
				}
			}},
			{Label: copy.menuCloseAll, Click: func(_ *mygo.MenuItem, w *mygo.Window) {
				if app := appForMenu(w); app != nil && app.client != nil {
					app.quitAndEnd()
				}
			}},
		}}
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		appMenu,
		{Label: copy.menuShell, Submenu: []*mygo.MenuItem{
			item(&cmdNewTab),
			item(&cmdNewWindow),
			mygo.Separator(),
			item(&cmdSplitRight),
			item(&cmdSplitDown),
			mygo.Separator(),
			item(&cmdClosePane),
			item(&cmdCloseTab),
			mygo.Separator(),
			item(&cmdRestart),
			item(&cmdEndAll),
		}},
		{Label: copy.menuEdit, Submenu: []*mygo.MenuItem{
			editItem(mygo.RoleUndo, "Z"),
			editItem(mygo.RoleRedo, "Y"),
			mygo.Separator(),
			editItem(mygo.RoleCut, "X"),
			editItem(mygo.RoleCopy, "C"),
			editItem(mygo.RolePaste, "V"),
			editItem(mygo.RoleSelectAll, "A"),
			mygo.Separator(),
			item(&cmdClear),
		}},
		{Label: copy.menuView, Submenu: []*mygo.MenuItem{
			item(&cmdPalette),
			item(&cmdPalette2),
			mygo.Separator(),
			item(&cmdZoom),
			item(&cmdEqualize),
			mygo.Separator(),
			{Label: copy.menuFocus, Submenu: []*mygo.MenuItem{item(&cmdFocusLeft), item(&cmdFocusRight), item(&cmdFocusUp), item(&cmdFocusDown)}},
			{Label: copy.menuResize, Submenu: []*mygo.MenuItem{item(&cmdGrowLeft), item(&cmdGrowRight), item(&cmdGrowUp), item(&cmdGrowDown)}},
			mygo.Separator(),
			item(&cmdBigger),
			item(&cmdSmaller),
			item(&cmdActualSize),
			{Label: copy.appearance, Submenu: appearanceItems[:]},
			{Label: copy.opacity, Submenu: []*mygo.MenuItem{
				opacityPreset(1), opacityPreset(0.9), opacityPreset(0.8),
				opacityPreset(0.75), opacityPreset(0.6), opacityPreset(0.4),
				mygo.Separator(),
				item(&cmdMoreOpaque), item(&cmdMoreClear),
			}},
			mygo.Separator(),
			{Role: mygo.RoleToggleFullScreen},
			{Role: mygo.RoleToggleDevTools, Label: copy.menuInspector, Hidden: !mygo.IsDev()},
		}},
		{Label: copy.menuTabs, Submenu: append(tabItems, mygo.Separator(), item(&cmdRenameTab))},
		{Label: copy.menuDeveloper, Submenu: []*mygo.MenuItem{
			{Label: copy.logLevel, Submenu: logLevelItems[:]},
			mygo.Separator(),
			reportItem,
		}},
		windowMenu,
	})
}

// do changes the state on the main thread, from a menu, and draws.
func (a *App) do(fn func()) {
	if a.win == nil {
		return
	}
	a.win.Update(func() { guard("app update", fn) })
}

// run runs a command of the menus, on the main thread. New Tab opens the
// window again when it was closed.
func (a *App) run(cmd *command) {
	if a.win == nil {
		if cmd == &cmdNewTab {
			// 没有窗口时新建标签就开一个新窗口。
			mygo.RunOnMain(func() {
				guard("new tab", func() {
					if rexClient == nil {
						openWindows()
						return
					}
					home, _ := os.UserHomeDir()
					newApp(newWindowID()).openWindow(&openState{dir: home})
				})
			})
		}
		return
	}
	a.do(func() {
		if a.win != nil {
			applog.Debugf("running command %s", cmd.Name)
			cmd.Run(a)
		}
	})
}

func (a *App) closeFocused() {
	if t := a.tab(); t != nil && t.Focus != nil {
		a.closePane(t.Focus)
	}
}

func (a *App) closeActiveTab() {
	if t := a.tab(); t != nil {
		a.closeTab(t)
	}
}

// showTab shows the nth tab, from 1; 9 is the last.
func (a *App) showTab(n int) {
	if n == 9 {
		a.selectTab(len(a.tabs) - 1)
	} else {
		a.selectTab(n - 1)
	}
}

func (a *App) cycleTab(d int) {
	if n := len(a.tabs); n > 1 {
		a.selectTab(((a.active+d)%n + n) % n)
	}
}

func (a *App) startRename() {
	if t := a.tab(); t != nil {
		a.renaming, a.renameText = t, t.Name
		a.focusReq = nil
		a.refresh()
	}
}

func (a *App) clearFocused() {
	if t := a.tab(); t != nil && t.Focus != nil && t.Focus.term != nil {
		// Clear the scrollback and the screen, and have the shell draw
		// its prompt again, as Command-K does in Terminal.
		t.Focus.term.Feed([]byte("\x1b[H\x1b[2J\x1b[3J"))
		if t.Focus.info.Idle {
			t.Focus.term.Send([]byte{0x0c})
		}
	}
}

// restartFocused ends the focused pane's session and starts a shell in
// its place, in the same directory.
func (a *App) restartFocused() {
	t := a.tab()
	if t == nil || t.Focus == nil {
		return
	}
	old := t.Focus
	cols, rows := 80, 24
	if old.term != nil {
		cols, rows = old.term.Size()
	}
	p := a.newPane(a.currentDir(), cols, rows)
	p.Tab, p.Node = t, old.Node
	old.Node.Pane = p
	old.closed = true
	if old.term != nil {
		old.term.Close()
	}
	go a.client.Kill(old.SID)
	if t.Zoom == old {
		t.Zoom = p
	}
	t.Focus = nil
	t.setFocus(p)
	a.focusReq = p
	a.changed()
}

func (a *App) quitAndEnd() {
	appQuitting = true
	a.eachApp(func(x *App) {
		x.quitting = true
		for _, t := range x.tabs {
			for _, p := range t.panes() {
				p.closed = true
			}
		}
	})
	c := a.client
	go func() {
		c.Shutdown()
		mygo.App.Quit()
	}()
}

func (a *App) openPalette() {
	a.paletteOpen, a.paletteQuery, a.paletteSel = true, "", 0
	a.focusReq = nil
	a.refresh()
}

// shortcuts handles Control-Tab between tabs and every command's keys. The
// native menus handle their accelerators too; where they do not, as in
// Windows' native UI, or for commands with no menu item, this does. The
// window's shortcuts come before the terminal's keys.
func (a *App) shortcuts() {
	ui.Shortcut(ui.Ctrl, ui.KeyTab, func() {
		a.cycleTab(1)
	})
	ui.Shortcut(ui.Ctrl|ui.Shift, ui.KeyTab, func() {
		a.cycleTab(-1)
	})
	keymap := keymapNow()
	for _, cmd := range commands {
		for _, b := range keymap[cmd.Name] {
			ui.Shortcut(b.Mods, b.Key, func() { a.later(func() { cmd.Run(a) }) })
		}
	}
}

// paletteItem is a row of the command palette: a command, or a pane to
// go to.
type paletteItem struct {
	title, detail, keys string
	glyph               string
	run                 func()
}

func (a *App) paletteItems() []paletteItem {
	var items []paletteItem
	q := strings.ToLower(strings.TrimSpace(a.paletteQuery))
	match := func(s string) bool { return q == "" || fuzzy(strings.ToLower(s), q) }
	for ti, t := range a.tabs {
		for _, p := range t.panes() {
			name, detail := p.label()
			if !match(fmt.Sprintf("%s %s tab %d", name, detail, ti+1)) {
				continue
			}
			ti, t, p := ti, t, p
			items = append(items, paletteItem{
				title: name, detail: detail, glyph: paneProgram(p).Glyph,
				keys: fmt.Sprintf("Tab %d", ti+1),
				run: func() {
					a.selectTab(ti)
					t.setFocus(p)
					a.focusReq = p
				},
			})
		}
	}
	for _, cmd := range paletteCommands {
		title := a.menuTitle(cmd)
		if cmd.Hidden || !match(title+" "+cmd.Title) {
			continue
		}
		cmd := cmd
		items = append(items, paletteItem{title: title, keys: commandKeys(cmd), glyph: "command", run: func() {
			applog.Debugf("running command %s", cmd.Name)
			cmd.Run(a)
		}})
	}
	return items
}

// fuzzy reports whether the letters of q appear in s, in order.
func fuzzy(s, q string) bool {
	if strings.Contains(s, q) {
		return true
	}
	i := 0
	for _, r := range s {
		if i < len(q) && byte(r) == q[i] {
			i++
		}
	}
	return i == len(q)
}

// palette draws the command palette, over the window.
func (a *App) palette(k *colors) {
	if !a.paletteOpen {
		return
	}
	open := ui.NewSignal(true)
	query := ui.NewSignal(a.paletteQuery)
	selection := ui.NewSignal(a.paletteSel)
	ui.Effect(func() {
		if !open.Get() && a.paletteOpen {
			a.paletteOpen = false
			if t := a.tab(); t != nil {
				a.focusReq = t.Focus
			}
			a.refresh()
		}
	})
	execute := func(it paletteItem) { a.paletteOpen = false; it.run(); a.refresh() }
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(style.Background(k.backdrop), style.Justify(style.Start), style.Padding(78, 0, 0, 0))
		panel.Style(style.Width(560), style.MaxHeight(440), style.Radius(16), style.Background(k.panel), style.BorderWidth(1), style.BorderColor(k.panelBorder), style.Shadow(style.BoxShadow{Y: 24, Blur: 60, Spread: -8, Color: style.RGBA(0, 0, 0, 0.28)}, style.BoxShadow{Y: 2, Blur: 6, Color: style.RGBA(0, 0, 0, 0.06)}), style.Overflow(style.Clip))
		ui.Row().Style(style.Padding(12, 16), style.Gap(10), style.Align(style.Center), style.BorderColor(k.panelBorder), style.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Icon(icon("search")).Style(style.Width(17), style.Height(17), style.TextColor(k.textFaint))
			in := ui.TextInputBase(query)
			in.Placeholder("Type a command, or the name of a pane…").Style(style.Grow(1), style.FontSize(uiFontSize(15)), style.TextColor(k.text)).AutoFocus()
			in.OnChange(func() { selection.Set(0) })
			in.OnShortcut(0, ui.KeyDown, func() { selection.Set(max(0, min(selection.Peek()+1, len(a.paletteItems())-1))) })
			in.OnShortcut(0, ui.KeyUp, func() { selection.Set(max(selection.Peek()-1, 0)) })
			in.OnSubmit(func() {
				items := a.paletteItems()
				if len(items) > 0 {
					execute(items[min(a.paletteSel, len(items)-1)])
				}
			})
		})
		ui.Dynamic(func() {
			a.paletteQuery = query.Get()
			items := a.paletteItems()
			a.paletteSel = min(selection.Get(), max(0, len(items)-1))
			listH := float32(min(max(len(items), 1)*34+12, 384))
			ui.ScrollView().Style(style.Height(listH), style.Padding(6)).Children(func() {
				if len(items) == 0 {
					ui.Text("No matches").Style(style.FontSize(uiFontSize(13)), style.TextColor(k.textFaint), style.Padding(14))
				}
				for i, it := range items {
					row := ui.Row().Key(i).Style(style.Height(34), style.Padding(0, 10), style.Gap(10), style.Radius(8), style.Align(style.Center), style.Cursor(style.CursorPointer))
					if i == a.paletteSel {
						row.Style(style.Background(k.panelSel))
						row.ScrollIntoView(ui.ScrollIntoViewOptions{})
					} else {
						row.Style(style.Hover(style.Background(k.hover)))
					}
					row.OnClick(func() { execute(it) })
					row.Children(func() {
						ui.Icon(icon(it.glyph)).Style(style.Width(15), style.Height(15), style.TextColor(k.textMuted))
						ui.Text(it.title).Style(style.FontSize(uiFontSize(13.5)), style.FontWeight(500), style.TextColor(k.text), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(0.3), style.MinWidth(0))
						if it.detail != "" {
							ui.Text(it.detail).Style(style.FontSize(uiFontSize(13)), style.TextColor(k.textFaint), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1), style.MinWidth(0))
						}
						ui.Spacer()
						if it.keys != "" {
							ui.Text(it.keys).Style(style.FontSize(uiFontSize(12)), style.TextColor(k.textFaint), style.Padding(2, 7), style.Radius(6), style.Background(k.hover), style.NoShrink(true))
						}
					})
				}
			})
		})
	})
}
