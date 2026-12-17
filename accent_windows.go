//go:build windows

package main

import (
	"sync"
	"time"
	"unsafe"

	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"
)

var (
	dwmAccentOnce  sync.Once
	dwmColorProc   *windows.LazyProc
	accentCacheMu  sync.Mutex
	accentCacheVal ui.Color
	accentCacheOK  bool
	accentCacheAt  time.Time
)

// systemAccentColor 读取 Windows 当前系统主题强调色（DwmGetColorizationColor）。
func systemAccentColor() (ui.Color, bool) {
	accentCacheMu.Lock()
	defer accentCacheMu.Unlock()
	if time.Since(accentCacheAt) < 2*time.Second && !accentCacheAt.IsZero() {
		return accentCacheVal, accentCacheOK
	}
	dwmAccentOnce.Do(func() {
		dwmColorProc = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmGetColorizationColor")
	})
	accentCacheAt = time.Now()
	if dwmColorProc == nil || dwmColorProc.Find() != nil {
		accentCacheOK = false
		return ui.Color{}, false
	}
	var colorization uint32
	var opaqueBlend int32
	r1, _, _ := dwmColorProc.Call(
		uintptr(unsafe.Pointer(&colorization)),
		uintptr(unsafe.Pointer(&opaqueBlend)),
	)
	if r1 != 0 {
		accentCacheOK = false
		return ui.Color{}, false
	}
	// DwmGetColorizationColor 返回 0xAARRGGBB 格式。
	r := uint8((colorization >> 16) & 0xff)
	g := uint8((colorization >> 8) & 0xff)
	b := uint8(colorization & 0xff)
	accentCacheVal = ui.RGBA(r, g, b, 1)
	accentCacheOK = true
	return accentCacheVal, true
}
