package main

import "github.com/ebitengine/purego/objc"

var (
	selWindowButton = objc.RegisterName("standardWindowButton:")
	selSetHidden    = objc.RegisterName("setHidden:")
)

// 保留原生窗口框架，只改变三个系统按钮的可见性。
func (a *App) syncWindowButtons(hidden bool) {
	if a.win == nil || (a.buttonsSynced && a.buttonsHidden == hidden) || a.win.IsFullScreen() {
		return
	}
	handle := a.win.NativeHandle()
	if handle == 0 {
		return
	}
	for i := uintptr(0); i < 3; i++ {
		button := objc.Send[objc.ID](objc.ID(handle), selWindowButton, i)
		if button != 0 {
			objc.Send[uintptr](button, selSetHidden, hidden)
		}
	}
	a.buttonsSynced, a.buttonsHidden = true, hidden
}
