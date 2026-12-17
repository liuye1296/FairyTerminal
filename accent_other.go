//go:build !darwin && !windows

package main

import "github.com/egoist/mygo/ui"

// systemAccentColor 在非 macOS/Windows 平台上回退为未提供，由主题使用默认强调色。
func systemAccentColor() (ui.Color, bool) {
	return ui.Color{}, false
}
