package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"

	"github.com/egoist/mygo/ui"

	"gorex/internal/applog"
)

// 终端在自带菜单末尾调用此函数，操作始终指向发起右键的窗格。
func (a *App) terminalMenu(p *Pane) func(*ui.Menu) {
	return func(m *ui.Menu) {
		text := settingsStringsFor(a.settingsLocale)
		run := func(fn func()) func() {
			return func() {
				a.later(func() {
					if !p.closed && p.Tab == a.tab() {
						fn()
					}
				})
			}
		}
		m.Separator()
		m.Submenu(text.split, func(menu *ui.Menu) {
			menu.Item(text.renameTitle).OnClick(run(a.startRename))
			menu.Item(text.splitUp).OnClick(run(func() { a.splitPane(p, true, true) }))
			menu.Item(text.splitDown).OnClick(run(func() { a.splitPane(p, true, false) }))
			menu.Item(text.splitLeft).OnClick(run(func() { a.splitPane(p, false, true) }))
			menu.Item(text.splitRight).OnClick(run(func() { a.splitPane(p, false, false) }))
			menu.Item(text.closePane).OnClick(run(func() { a.closePane(p) }))
		})
		m.Submenu(text.tab, func(menu *ui.Menu) {
			menu.Item(text.renameTabTitle).OnClick(run(a.startRename))
			menu.Item(text.closeTab).OnClick(run(func() { a.closeTab(p.Tab) }))
			menu.Item(text.newTab).OnClick(run(func() { a.newTab(a.paneDir(p)) }))
		})
		m.Separator()
		m.Item(text.openDirectory).OnClick(run(func() { a.openPaneDirectory(p, text) }))
		m.Item(text.openConfig).OnClick(run(func() { cmdSettings.Run(a) }))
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
