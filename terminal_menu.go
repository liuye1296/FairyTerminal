package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/gorexmenu"

	"gorex/internal/applog"
)

func (a *App) terminalMenuPane(x, y float32) *Pane {
	tab := a.tab()
	if tab == nil || a.titleHover.bounds.Contains(x, y) || a.paletteOpen || a.hostOpen {
		return nil
	}
	for _, pane := range tab.panes() {
		if !pane.closed && (tab.Zoom == nil || tab.Zoom == pane) && !pane.headerHover.bounds.Contains(x, y) && pane.terminalBounds.Contains(x, y) {
			return pane
		}
	}
	return nil
}

// terminalMenuItems returns the app's groups of items of the context menu
// at x, y: a Split submenu and a Tab submenu acting on the pane there in
// one group, then Open Directory in a group of its own.
func (a *App) terminalMenuItems(x, y float32) [][]gorexmenu.Item {
	if a.petContains(x, y) {
		return nil
	}
	pane := a.terminalMenuPane(x, y)
	if pane == nil {
		return nil
	}
	text := settingsStringsFor(a.settingsLocale)
	splitItem := gorexmenu.Item{
		Label: text.split, Submenu: []gorexmenu.Item{
			{Label: text.renameTitle, Run: func() {
				a.do(func() { a.startRename() })
			}},
			{Label: text.splitUp, Run: func() {
				a.do(func() { a.splitPane(pane, true, true) })
			}},
			{Label: text.splitDown, Run: func() {
				a.do(func() { a.splitPane(pane, true, false) })
			}},
			{Label: text.splitLeft, Run: func() {
				a.do(func() { a.splitPane(pane, false, true) })
			}},
			{Label: text.splitRight, Run: func() {
				a.do(func() { a.splitPane(pane, false, false) })
			}},
			{Label: text.closePane, Run: func() {
				a.do(func() { a.closePane(pane) })
			}},
		},
	}
	tabItem := gorexmenu.Item{
		Label: text.tab, Submenu: []gorexmenu.Item{
			{Label: text.renameTabTitle, Run: func() {
				a.do(func() { a.startRename() })
			}},
			{Label: text.closeTab, Run: func() {
				a.do(func() { a.closeTab(pane.Tab) })
			}},
			{Label: text.newTab, Run: func() {
				a.do(func() { a.newTab(a.paneDir(pane)) })
			}},
		},
	}
	return [][]gorexmenu.Item{
		{splitItem, tabItem},
		{
			{Label: text.openDirectory, Run: func() { a.openPaneDirectory(pane, text) }},
			{Label: text.openConfig, Run: func() { a.openSettings() }},
		},
	}
}

// openConfigFile 用系统默认程序打开配置文件，没有就先按当前设置写一份。
func (a *App) openConfigFile(text settingsStrings) {
	win := settingsWindow
	if win == nil {
		win = a.win
	}
	path, err := settingsPath()
	if err == nil {
		if _, statErr := os.Stat(path); errors.Is(statErr, os.ErrNotExist) {
			err = writeSettings(path, prefs)
		}
	}
	if err != nil {
		applog.Errorf("打开配置文件失败：%v", err)
		_, _ = mygo.Dialog.Message(mygo.MessageOptions{
			Parent: win, Type: mygo.MessageError, Title: text.openConfig,
			Message: text.openConfigError, Detail: err.Error(),
		})
		return
	}
	go func() {
		if err := mygo.Shell.OpenPath(path); err != nil {
			applog.Errorf("打开配置文件失败：%v", err)
			_, _ = mygo.Dialog.Message(mygo.MessageOptions{
				Parent: win, Type: mygo.MessageError, Title: text.openConfig,
				Message: text.openConfigError, Detail: path,
			})
		}
	}()
}

func (a *App) openPaneDirectory(pane *Pane, text settingsStrings) {
	if pane.closed {
		return
	}
	win, client, id := a.win, a.client, pane.SID
	dir := pane.info.Dir
	if dir == "" {
		dir = pane.startDir
	}
	go func() {
		// 刚执行 cd 时，界面上的目录可能还没等到下一次刷新。
		if client != nil && id != "" {
			if sessions, err := client.List(); err == nil {
				for _, session := range sessions {
					if session.ID == id && session.Dir != "" {
						dir = session.Dir
						break
					}
				}
			}
		}
		if filepath.IsAbs(dir) {
			if info, err := os.Stat(dir); err == nil && info.IsDir() {
				if err := mygo.Shell.OpenPath(dir); err == nil {
					return
				} else {
					applog.Errorf("打开终端目录失败：%v", err)
				}
			}
		}
		_, _ = mygo.Dialog.Message(mygo.MessageOptions{
			Parent: win, Type: mygo.MessageError, Title: text.openDirectory,
			Message: text.openDirectoryError, Detail: dir,
		})
	}()
}
