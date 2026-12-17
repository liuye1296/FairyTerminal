//go:build windows

package main

import (
	"sync"
	"unsafe"

	"github.com/egoist/mygo"
	"golang.org/x/sys/windows"
)

var (
	blurOnce sync.Once
	swca     *windows.LazyProc
)

// Windows 10 1809+/Windows 11 21H2 上系统材质接口不可用，
// 用 SetWindowCompositionAttribute 在窗口后面打开高斯模糊；
// 窗口的逐像素透明由 DirectComposition 负责。
const (
	wcaAccentPolicy        = 19
	accentDisabled         = 0
	accentEnableBlurBehind = 3
)

type accentPolicy struct {
	AccentState   uint32
	AccentFlags   uint32
	GradientColor uint32
	AnimationId   uint32
}

type windowCompositionAttribData struct {
	Attribute  uint32
	Data       uintptr
	SizeOfData uintptr
}

func applyWindowBlur(win *mygo.Window, radius int) {
	if win == nil {
		return
	}
	hwnd := win.NativeHandle()
	if hwnd == 0 {
		return
	}
	blurOnce.Do(func() {
		swca = windows.NewLazySystemDLL("user32.dll").NewProc("SetWindowCompositionAttribute")
	})
	if swca.Find() != nil {
		return
	}
	state := uint32(accentDisabled)
	if clampBlur(radius) > 0 {
		state = accentEnableBlurBehind
	}
	policy := accentPolicy{AccentState: state, AccentFlags: 2}
	data := windowCompositionAttribData{
		Attribute:  wcaAccentPolicy,
		Data:       uintptr(unsafe.Pointer(&policy)),
		SizeOfData: unsafe.Sizeof(policy),
	}
	swca.Call(hwnd, uintptr(unsafe.Pointer(&data)))
}
