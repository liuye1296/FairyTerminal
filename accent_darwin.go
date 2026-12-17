//go:build darwin

package main

import (
	"math"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo/ui"
)

var (
	accentInitOnce   sync.Once
	accentReady      bool
	clsNSColor       objc.Class
	clsNSColorSpace  objc.Class
	selControlAccent objc.SEL
	selSRGBSpace     objc.SEL
	selUsingSpace    objc.SEL
	selRedComp       objc.SEL
	selGreenComp     objc.SEL
	selBlueComp      objc.SEL

	accentCacheMu   sync.Mutex
	accentCacheVal  ui.Color
	accentCacheOK   bool
	accentCacheTime time.Time
)

func initSystemAccent() {
	accentInitOnce.Do(func() {
		_, _ = purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		clsNSColor = objc.GetClass("NSColor")
		clsNSColorSpace = objc.GetClass("NSColorSpace")
		if clsNSColor == 0 || clsNSColorSpace == 0 {
			return
		}
		selControlAccent = objc.RegisterName("controlAccentColor")
		selSRGBSpace = objc.RegisterName("sRGBColorSpace")
		selUsingSpace = objc.RegisterName("colorUsingColorSpace:")
		selRedComp = objc.RegisterName("redComponent")
		selGreenComp = objc.RegisterName("greenComponent")
		selBlueComp = objc.RegisterName("blueComponent")
		accentReady = true
	})
}

// systemAccentColor 读取 macOS 当前系统强调色，结果短暂缓存以避免每帧重复跨桥调用。
func systemAccentColor() (ui.Color, bool) {
	accentCacheMu.Lock()
	defer accentCacheMu.Unlock()
	if time.Since(accentCacheTime) < 2*time.Second && !accentCacheTime.IsZero() {
		return accentCacheVal, accentCacheOK
	}
	initSystemAccent()
	accentCacheTime = time.Now()
	if !accentReady {
		accentCacheOK = false
		return ui.Color{}, false
	}
	accent := objc.ID(clsNSColor).Send(selControlAccent)
	if accent == 0 {
		accentCacheOK = false
		return ui.Color{}, false
	}
	space := objc.ID(clsNSColorSpace).Send(selSRGBSpace)
	if space == 0 {
		accentCacheOK = false
		return ui.Color{}, false
	}
	srgb := accent.Send(selUsingSpace, space)
	if srgb == 0 {
		accentCacheOK = false
		return ui.Color{}, false
	}
	clampByte := func(v float64) uint8 {
		if v <= 0 {
			return 0
		}
		if v >= 1 {
			return 255
		}
		return uint8(math.Round(v * 255))
	}
	r := clampByte(objc.Send[float64](srgb, selRedComp))
	g := clampByte(objc.Send[float64](srgb, selGreenComp))
	b := clampByte(objc.Send[float64](srgb, selBlueComp))
	accentCacheVal = ui.RGBA(r, g, b, 1)
	accentCacheOK = true
	return accentCacheVal, true
}
