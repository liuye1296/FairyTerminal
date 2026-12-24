//go:build linux && (amd64 || arm64)

package main

import (
	"fmt"
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
	s "github.com/egoist/mygo/style"
)

var (
	nativeThemeOnce   sync.Once
	nativeThemeOK     bool
	nativeThemeSynced bool
	nativeThemeDark   bool
	cssProvider       uintptr

	gdkScreenGetDefault                 func() uintptr
	gtkCssProviderNew                   func() uintptr
	gtkCssProviderLoadFromData          func(p uintptr, data *byte, length int, err *uintptr) bool
	gtkStyleContextAddProviderForScreen func(screen, provider uintptr, priority uint32)
)

// syncNativeTheme 让 GTK 自己的菜单栏、右键菜单跟着窗口当前画出的浅色
// 或深色走：用 CSS 覆盖菜单颜色，深浅与终端一致。须在主线程调用。
func syncNativeTheme(dark bool) {
	nativeThemeOnce.Do(func() {
		gtk, err := purego.Dlopen("libgtk-3.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		gdk, err := purego.Dlopen("libgdk-3.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		purego.RegisterLibFunc(&gtkCssProviderNew, gtk, "gtk_css_provider_new")
		purego.RegisterLibFunc(&gtkCssProviderLoadFromData, gtk, "gtk_css_provider_load_from_data")
		purego.RegisterLibFunc(&gtkStyleContextAddProviderForScreen, gtk, "gtk_style_context_add_provider_for_screen")
		purego.RegisterLibFunc(&gdkScreenGetDefault, gdk, "gdk_screen_get_default")
		nativeThemeOK = true
	})
	if !nativeThemeOK || (nativeThemeSynced && nativeThemeDark == dark) {
		return
	}
	screen := gdkScreenGetDefault()
	if screen == 0 {
		return
	}
	if cssProvider == 0 {
		cssProvider = gtkCssProviderNew()
		if cssProvider == 0 {
			return
		}
		gtkStyleContextAddProviderForScreen(screen, cssProvider, 800) // GTK_STYLE_PROVIDER_PRIORITY_USER
	}
	css := menuCSS(dark)
	data := append([]byte(css), 0)
	gtkCssProviderLoadFromData(cssProvider, &data[0], len(css), nil)
	runtime.KeepAlive(data)
	nativeThemeSynced, nativeThemeDark = true, dark
}

// menuCSS 是菜单栏和右键菜单的样式，颜色取自窗口同一套浅色/深色配色。
func menuCSS(dark bool) string {
	c := lightColors
	if dark {
		c = darkColors
	}
	// 弹出菜单的窗口不一定带透明，底色用不透明的面板色。
	panel := fmt.Sprintf("#%02x%02x%02x", c.panel.R, c.panel.G, c.panel.B)
	rgba := func(col s.Color) string {
		return fmt.Sprintf("rgba(%d,%d,%d,%.3f)", col.R, col.G, col.B, float32(col.A)/255)
	}
	return fmt.Sprintf(`
menubar {
	background-color: %s;
	color: %s;
	border-bottom: 1px solid %s;
	padding: 0;
	min-height: 0;
}
menubar > menuitem {
	color: %s;
	padding: 4px 10px;
	min-height: 0;
}
menubar > menuitem:hover {
	background-color: %s;
	color: %s;
}
menu {
	background-color: %s;
	color: %s;
	border: 1px solid %s;
	border-radius: 8px;
	padding: 4px 0;
}
menu menuitem {
	color: %s;
	padding: 5px 12px;
	min-height: 0;
}
menu menuitem:hover {
	background-color: %s;
	color: %s;
}
menu menuitem:disabled {
	color: %s;
}
menu menuitem accelerator {
	color: %s;
}
menu separator {
	background-color: %s;
	min-height: 1px;
	margin: 4px 8px;
}
menu menuitem arrow, menu menuitem check, menu menuitem radio {
	color: %s;
}
`, panel, rgba(c.text), rgba(c.panelBorder),
		rgba(c.text), rgba(c.hover), rgba(c.text),
		panel, rgba(c.text), rgba(c.panelBorder),
		rgba(c.text), rgba(c.hover), rgba(c.text),
		rgba(c.textFaint), rgba(c.textMuted), rgba(c.panelBorder), rgba(c.textMuted))
}
