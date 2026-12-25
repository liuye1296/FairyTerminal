package rex

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
	"gorex/internal/applog"
)

// 同一个控制台的创建、缩放和关闭必须使用同一套接口。
type conptyAPI struct {
	create, resize, close *windows.LazyProc
}

func resolveExecutableDir(exe string) string {
	if real, err := filepath.EvalSymlinks(exe); err == nil && real != "" {
		exe = real
	}
	return filepath.Dir(exe)
}

var bundledConPTY = sync.OnceValue(func() *conptyAPI {
	exe, err := os.Executable()
	if err != nil {
		applog.Warnf("rex: 获取可执行文件路径失败（%v），回退系统 ConPTY", err)
		return nil
	}
	dir := resolveExecutableDir(exe)
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x64"
	}
	hostPath := filepath.Join(dir, arch, "OpenConsole.exe")
	if host, err := os.Stat(hostPath); err != nil || !host.Mode().IsRegular() {
		applog.Infof("rex: 未找到随包 OpenConsole.exe（%s），使用系统 ConPTY", hostPath)
		return nil
	}
	dllPath := filepath.Join(dir, "conpty.dll")
	lib := windows.NewLazyDLL(dllPath)
	api := &conptyAPI{
		create: lib.NewProc("ConptyCreatePseudoConsole"),
		resize: lib.NewProc("ConptyResizePseudoConsole"),
		close:  lib.NewProc("ConptyClosePseudoConsole"),
	}
	if err := api.create.Find(); err != nil {
		applog.Warnf("rex: 加载随包 conpty.dll 失败（%s: %v），回退系统 ConPTY", dllPath, err)
		return nil
	}
	if err := api.resize.Find(); err != nil {
		applog.Warnf("rex: 随包 conpty.dll 缺少缩放接口（%s: %v），回退系统 ConPTY", dllPath, err)
		return nil
	}
	if err := api.close.Find(); err != nil {
		applog.Warnf("rex: 随包 conpty.dll 缺少关闭接口（%s: %v），回退系统 ConPTY", dllPath, err)
		return nil
	}
	applog.Infof("rex: 已启用随包 ConPTY（%s）", dllPath)
	return api
})

// COORD 按值传递，低 16 位是列数，高 16 位是行数。
func packCoord(size windows.Coord) uintptr {
	return uintptr(uint16(size.X)) | uintptr(uint16(size.Y))<<16
}

func createConsole(size windows.Coord, in, out windows.Handle) (windows.Handle, *conptyAPI, error) {
	var console windows.Handle
	if api := bundledConPTY(); api != nil {
		r, _, _ := api.create.Call(packCoord(size), uintptr(in), uintptr(out), 0, uintptr(unsafe.Pointer(&console)))
		if int32(r) >= 0 && console != 0 {
			return console, api, nil
		}
		applog.Warnf("rex: 随包 ConPTY 创建失败（HRESULT=0x%08x），当前会话回退系统 ConPTY", uint32(r))
	}
	err := windows.CreatePseudoConsole(size, in, out, 0, &console)
	return console, nil, err
}

func (api *conptyAPI) resizeConsole(console windows.Handle, size windows.Coord) error {
	if api == nil {
		return windows.ResizePseudoConsole(console, size)
	}
	r, _, _ := api.resize.Call(uintptr(console), packCoord(size))
	if int32(r) < 0 {
		return fmt.Errorf("调整控制台大小失败，HRESULT 为 0x%08x", uint32(r))
	}
	return nil
}

func (api *conptyAPI) closeConsole(console windows.Handle) {
	if api == nil {
		windows.ClosePseudoConsole(console)
		return
	}
	api.close.Call(uintptr(console))
}
