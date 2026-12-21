package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo"

	"gorex/internal/applog"
	"gorex/internal/rex"
)

var closeModes = []string{"any", "last", "never"}

func checkClose(mode string, last bool) bool {
	return mode != "never" && (mode != "last" || last)
}

func (a *App) closePane(p *Pane) {
	if p.closed {
		return
	}
	if p.Node.Parent == nil {
		a.closeTab(p.Tab)
		return
	}
	a.requestClose([]*Pane{p}, false, func() { a.closePaneNow(p) })
}

func (a *App) closeTab(t *Tab) { a.closeTabs(t) }

func (a *App) closeTabs(tabs ...*Tab) {
	var panes []*Pane
	for _, t := range tabs {
		panes = append(panes, t.panes()...)
	}
	a.requestClose(panes, len(tabs) == len(a.tabs), func() {
		// 等待确认期间可能新增了分屏，不能连带关闭。
		for _, t := range tabs {
			if slices.Contains(a.tabs, t) && slices.ContainsFunc(t.panes(), func(p *Pane) bool { return !slices.Contains(panes, p) }) {
				return
			}
		}
		for _, t := range tabs {
			if slices.Contains(a.tabs, t) {
				a.closeTabNow(t)
			}
		}
	})
}

func runningPrograms(targets map[string]int, live []rex.SessionInfo, unknown string) []string {
	var lines []string
	for _, in := range live {
		n, ok := targets[in.ID]
		if !ok || in.Idle || in.Exited {
			continue
		}
		name := strings.Join(strings.Fields(in.Program), " ")
		if name == "" {
			name = unknown
		}
		lines = append(lines, fmt.Sprintf("%d · %s", n, name))
	}
	slices.Sort(lines)
	return lines
}

func (a *App) requestClose(panes []*Pane, last bool, finish func()) {
	if a.closePending {
		return
	}
	if !checkClose(prefs.ConfirmClose, last) || a.win == nil {
		finish()
		return
	}
	targets := make(map[string]int)
	for _, p := range panes {
		if p.SID != "" && !p.closed {
			targets[p.SID] = slices.Index(a.tabs, p.Tab) + 1
		}
	}
	if len(targets) == 0 {
		finish()
		return
	}
	win, client := a.win, a.client
	t := settingsStringsFor(a.settingsLocale)
	a.closePending = true
	// 关闭时重新查询，避免标签显示的程序信息滞后。
	go func() {
		live, err := client.List()
		lines := runningPrograms(targets, live, t.closeUnknown)
		if err != nil {
			applog.Errorf("查询关闭目标失败：%v", err)
			lines = []string{t.closeUnknown}
		}
		proceed := len(lines) == 0
		if !proceed {
			res, err := mygo.Dialog.Message(mygo.MessageOptions{
				Parent: win, Type: mygo.MessageWarning, Title: t.confirmClose, Message: t.closeWarning,
				Detail: strings.Join(lines, "\n"), Buttons: []string{t.closeAction, t.shortcutCancel},
				DefaultButton: 1, CancelButton: 1, DestructiveButtons: []int{0},
			})
			if err != nil {
				applog.Errorf("显示关闭确认框失败：%v", err)
			}
			proceed = err == nil && res.Button == 0
		}
		win.Update(func() {
			if a.win != win {
				return
			}
			a.closePending = false
			if proceed && !a.quitting {
				finish()
			}
		})
	}()
}
