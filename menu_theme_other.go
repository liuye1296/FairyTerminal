//go:build !linux || (!amd64 && !arm64)

package main

// syncNativeTheme 在 Linux 之外无事可做：原生控件本来就跟着系统外观。
func syncNativeTheme(bool) {}
