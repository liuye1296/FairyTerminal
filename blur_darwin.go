//go:build darwin

package main

import (
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"

	"gorex/internal/applog"
)

var (
	blurOnce                         sync.Once
	blurReady                        bool
	selWindowNumber                  objc.SEL
	cgsMainConnectionID              func() uint32
	cgsSetWindowBackgroundBlurRadius func(cid uint32, wid int32, radius int32) int32
)

func initWindowBlur() {
	blurOnce.Do(func() {
		var lastErr error
		for _, path := range []string{
			"/System/Library/PrivateFrameworks/SkyLight.framework/SkyLight",
			"/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics",
		} {
			lib, err := purego.Dlopen(path, purego.RTLD_LAZY|purego.RTLD_GLOBAL)
			if err != nil {
				lastErr = err
				continue
			}
			connSym, err := purego.Dlsym(lib, "CGSMainConnectionID")
			if err != nil {
				lastErr = err
				continue
			}
			blurSym, err := purego.Dlsym(lib, "CGSSetWindowBackgroundBlurRadius")
			if err != nil {
				lastErr = err
				continue
			}
			purego.RegisterFunc(&cgsMainConnectionID, connSym)
			purego.RegisterFunc(&cgsSetWindowBackgroundBlurRadius, blurSym)
			selWindowNumber = objc.RegisterName("windowNumber")
			blurReady = true
			return
		}
		applog.Warnf("加载 macOS 窗口模糊接口失败：%v", lastErr)
	})
}

func applyWindowBlur(win *mygo.Window, radius int) {
	if win == nil {
		return
	}
	initWindowBlur()
	if !blurReady {
		return
	}
	handle := win.NativeHandle()
	if handle == 0 {
		return
	}
	wid := objc.Send[int64](objc.ID(handle), selWindowNumber)
	if wid <= 0 {
		return
	}
	cid := cgsMainConnectionID()
	if cid == 0 {
		return
	}
	cgsSetWindowBackgroundBlurRadius(cid, int32(wid), int32(clampBlur(radius)))
}
