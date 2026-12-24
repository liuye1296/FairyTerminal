//go:build !darwin && !windows

package main

import s "github.com/egoist/mygo/style"

// systemAccentColor 在非 macOS/Windows 平台上回退为未提供，由主题使用默认强调色。
func systemAccentColor() (s.Color, bool) {
	return s.Color{}, false
}
