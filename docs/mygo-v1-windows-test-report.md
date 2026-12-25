# Windows 适配方案与实施结果（MyGo v1 beta 测试结论）

> [!NOTE]
> 本文为早期 Windows 实机排查与方案草稿，保留作根因参考。最终落地实现（含 x64/arm64 双架构随包资源、按会话独立回退与日志、软链接路径解析、快照末尾及实时重置后恢复 `?9001h`）请以仓库代码与 [升级进度](mygo-v1-beta.md) 为准。

## 测试环境

- Windows 11 build 22000.2538 x64 + WSL2 Ubuntu
- MyGo `v1.0.0-beta.15`
- `beta` 分支，基线提交 `f2d4bcd`（`c2730e0` 升级 MyGo v1.0.0-beta.15 并迁移界面）
- Windows 开发版用 `go tool mygo dev` 构建；重连验证用同一 dev exe 直接启动

## 问题与根因

### 1. 方向键 / win32-input-mode

**现象**：在 pi 中普通字符可以输入，但上下左右方向键无效；原生 Windows 会话和 WSL2 会话均可复现。pi 启动时会发送 `\x1b[>7u\x1b[?u` 开启 Kitty keyboard protocol，终端插件随后会把方向键编码成 CSI-u（如 `\x1b[1;1:1D`）。

**复现步骤（基线 `f2d4bcd`）**：

1. 在 Windows 11 build 22000 上运行开发版
2. 打开原生 Windows 或 WSL 会话
3. 执行 `pi`
4. 按上下左右方向键 ⇒ 无反应

**根因**：

- MyGo `plugins/terminal` 只有在输出里看到 `\x1b[?9001h` 时才会启用 win32-input-mode，按键改走 Win32 `KEY_EVENT_RECORD`（`win32input.go` 的 `win32InputMode` + `encodeWin32Key`，PR #3280）。
- 旧版系统 ConPTY（本机 build 22000）启动时不发 `\x1b[?9001h`。
- MyGo v1.0.0-beta.15 的 `Terminal.Snapshot()` 不重放 9001 模式。实测喂入 `\x1b[?9001h` 后取快照，快照输出中不含 `9001`。
- 客户端终端通过 `Options.Conn` attach 到 rex 会话服务端：`Stream` 延迟 400ms 才 attach（`internal/rex/client.go`），服务端启动时的 ConPTY 输出已经被消费；attach 收到的快照又没有 9001，终端插件始终不进入 win32-input-mode。
- 结果按键仍走 Kitty CSI-u，被 ConPTY 丢弃。

**探针验证**：向 ConPTY 输入写入 Win32 按键记录（如 Left `\x1b[37;0;0;1;256;1_`），子进程的 VT 输入能收到 `\x1b[D`，说明 ConPTY 本身支持解析 Win32 输入记录（系统旧版和随包新版都验证过）。

### 2. 终端颜色查询乱码

**现象**：pi 首次启动或反复退出/启动时，输入框出现 `1;rgb:ffff/e0e0/8c8c` 之类文本；不是每次启动都出现。

**根因**：

- MyGo 终端插件知道本机主题颜色（`terminal.Options.Theme` / `DarkTheme`），会针对 pi 的 OSC 4/10/11 查询生成 OSC 回复。
- 回复经 `Options.Conn` → rex 服务端 → ConPTY 输入端：
  - **旧版 ConPTY（本机 build 22000）**：不识别 OSC 颜色回复，回复被吞掉或泄露成输入文本，必须过滤查询。
  - **新版 ConPTY**：Windows Terminal PR [#17729](https://github.com/microsoft/terminal/pull/17729)（2024-08-21 合并）已让 ConPTY 在 `InputStateMachineEngine` 中透传输入端的 OSC 序列，可正确回传颜色回复。
- 本机探针：向系统旧版 ConPTY 输入写 OSC 4 回复（BEL 和 ST 两种结尾）都被吞掉；写入 Win32 记录/DSR 回复正常。

## 本次实施的解决方案

### 1. 随包携带微软官方新版 ConPTY

使用 `Microsoft.Windows.Console.ConPTY 1.25.261221001`（Windows Terminal `v1.25.3551.0` 发布资产，MIT，支持 Windows 10 1809+）：

```
resources/windows-amd64/conpty.dll            # 约 120 KB
resources/windows-amd64/x64/OpenConsole.exe   # 约 1.1 MB
resources/windows-amd64/LICENSE-conpty.txt    # MIT 许可证
```

- `go tool mygo build` 会自动把平台资源（`resources/windows-amd64/`）复制到 exe 同目录并打进 Windows 安装包，增加约 1.2 MB，无需运行时下载。
- exe 同目录布局：`conpty.dll` 在 exe 旁，`OpenConsole.exe` 在 `x64\` 子目录。已实测该布局可加载（只保留 `x64\OpenConsole.exe` 时也正常）。
- 资源来源：从 release 的 nupkg 中取 `runtimes/win-x64/native/conpty.dll` 和 `build/native/runtimes/x64/OpenConsole.exe`。

### 2. rex 优先使用随包 ConPTY，失败回退系统 ConPTY

新增 `internal/rex/conpty_dll_windows.go`：

```go
//go:build windows

type conptyAPI struct {
	create *windows.LazyProc
	resize *windows.LazyProc
	close  *windows.LazyProc
}

func bundledConPTY() *conptyAPI {
	conptyOnce.Do(func() {
		exe, err := os.Executable()
		if err != nil {
			return
		}
		dll := filepath.Join(filepath.Dir(exe), "conpty.dll")
		if _, err := os.Stat(dll); err != nil {
			return
		}
		lib := windows.NewLazyDLL(dll)
		api := &conptyAPI{
			create: lib.NewProc("ConptyCreatePseudoConsole"),
			resize: lib.NewProc("ConptyResizePseudoConsole"),
			close:  lib.NewProc("ConptyClosePseudoConsole"),
		}
		if api.create.Find() != nil || api.resize.Find() != nil || api.close.Find() != nil {
			return
		}
		conptyLib = api
	})
	return conptyLib
}

func useBundledConPTY() bool { return bundledConPTY() != nil }
```

新增 `internal/rex/conpty_dll_other.go`（非 Windows 桩函数）：

```go
//go:build !windows

func useBundledConPTY() bool { return false }
```

修改 `internal/rex/pty_windows.go`：

- 新增 `packCoord` 把 `COORD`（两个 int16）压成一个机器字，调用 `conpty.dll` 按值传 `COORD` 的导出函数。
- `pty` 增加 `bundled bool` 标记当前 console 是否来自随包 dll。
- `startPTY` 优先调用 `ConptyCreatePseudoConsole`；与已有逻辑一致，`r == 0` 为成功，否则回退 `windows.CreatePseudoConsole`：

```go
var console windows.Handle
bundled := false
if api := bundledConPTY(); api != nil {
	r, _, _ := api.create.Call(packCoord(cols, rows), uintptr(inR), uintptr(outW), 0, uintptr(unsafe.Pointer(&console)))
	bundled = r == 0
}
var err error
if !bundled {
	err = windows.CreatePseudoConsole(coord(cols, rows), inR, outW, 0, &console)
}
...
p := &pty{console: console, bundled: bundled, ...}
```

- `close()` / `resize()` 按 `p.bundled` 分别走 `ConptyClosePseudoConsole` / `ConptyResizePseudoConsole` 或系统 API。

### 3. 快照注入 `\x1b[?9001h`（Windows 下始终保留）

修改 `internal/rex/session.go` 的 `snapshot()`：

```go
func (s *session) snapshot() []byte {
	snap := s.vt.Snapshot()
	if filterConPTYOutput {
		var filter conptyFilter
		snap = filter.feed(snap, true)
	}
	if runtime.GOOS == "windows" {
		// ConPTY 启动时不一定发送 ?9001h；终端插件只有看到它才会用 win32
		// 输入记录，否则 Kitty CSI-u 按键会被 ConPTY 丢弃。
		snap = append([]byte("\x1b[?9001h"), snap...)
	}
	return snap
}
```

- attach、重连和 resize resync 都经过 `snapshot()`。
- **即使使用新版 ConPTY 也保留注入**：新版 ConPTY 启动虽然会发 `?9001h`，但 `Stream` 延迟 400ms attach、服务端已消费启动输出，且 MyGo `Snapshot()` 不重放 9001；否则客户端仍看不到该模式。

### 4. 颜色查询过滤按 ConPTY 来源切换

修改 `internal/rex/session.go`：

```go
// MyGo v1-beta.15 实测：方向键需靠快照注入的 win32-input-mode 恢复。
// 颜色查询回复只有旧系统 ConPTY 会泄露；使用随包新版 conpty.dll 时
// ConPTY 会正确透传 OSC 回复，此时不再需要过滤。
var filterConPTYOutput = runtime.GOOS == "windows" && !useBundledConPTY()
```

- 使用随包新版 ConPTY 时 `filterConPTYOutput == false`：不过滤 OSC 查询，让 MyGo 正常回复颜色，恢复 pi `system` 主题的终端配色适配。
- 回退旧系统 ConPTY 时保留过滤（`internal/rex/conpty.go` 只匹配 OSC 4/10/11 查询），避免乱码。

`internal/rex/conpty.go`、`conpty_test.go` 同步收窄过滤：

```go
// 只匹配单项颜色查询；Kitty 键盘协议由 win32-input-mode 处理
var conptyUnsupported = regexp.MustCompile(`^\x1b\](?:10|11|4;[0-9]{1,3});\?(?:\x07|\x1b\\)`)
```

- 移除对 Kitty 协议序列（`CSI >…u` / `=…u` / `<…u` / `?u` / `>4;2m`）的过滤和 `keyboardRequested` 状态。
- `conptyPrefix` 也只保留 OSC 颜色查询前缀；测试预期同步更新（Kitty 序列保持原样，只删除 OSC 4/10/11 查询）。

## 探针与实机验证结果

### 新版 `conpty.dll` 探针结果（Windows 11 build 22000）

使用放在 `F:\conptytest` 的 `conpty.dll` + `x64\OpenConsole.exe`，用临时 Windows 测试程序通过 `ConptyCreatePseudoConsole` 启动子进程（`CONIN$` 开启 `ENABLE_VIRTUAL_TERMINAL_INPUT`）：

- 启动输出：`\x1b[1t\x1b[c\x1b[?1004h\x1b[?9001hREADY\r\n`（自动请求 win32-input-mode）
- 写入 OSC 4 回复 `\x1b]4;1;rgb:aaaa/bbbb/cccc\x07` ⇒ 子进程原样收到
- 写入 OSC 10 ST 回复 `\x1b]10;rgb:1111/2222/3333\x1b\\` ⇒ 子进程原样收到
- 写入 OSC 11 BEL 回复 `\x1b]11;rgb:4444/5555/6666\x07` ⇒ 子进程原样收到
- 写入 Win32 按键记录 `\x1b[37;0;0;1;256;1_` ⇒ 子进程收到 `\x1b[D`
- 写入 DSR 回复 `\x1b[1;1R` ⇒ 子进程收到；DA1 回复 `\x1b[?62;1;2c` 由 ConPTY 自行消费；普通文本 `X` 正常收到

### Windows dev 实机验证

- `go tool mygo dev` 构建成功；资源已复制到 `.mygo\dev\windows-amd64\conpty.dll` 与 `x64\OpenConsole.exe`
- 服务端进程确认加载了 `F:\FairyTerminal-dev\.mygo\dev\windows-amd64\conpty.dll`
- 启动的 `OpenConsole.exe` 路径为 `F:\FairyTerminal-dev\.mygo\dev\windows-amd64\x64\OpenConsole.exe`
- 原生 Windows 会话与 WSL 会话运行 pi：
  - 上下左右方向键正常
  - 反复退出/启动 pi 不再出现 `1;rgb:...` 乱码
  - 输入法候选框位置正常
- 重连验证：关闭 FairyTerminal Dev 窗口（服务端保留会话），直接启动同一个 exe（不重新编译）后，原标签/pi 会话恢复，方向键、输入法、颜色查询均正常。
  - 注意：`go tool mygo dev` 每次重建会更新 exe mtime，`main.go` 的 `staleServer` 会重启旧服务端并结束会话，所以重连测试必须直接启动未变化的 exe。

### 验证命令

```sh
go test -count=1 ./internal/rex/...
go build ./...
GOOS=windows GOARCH=amd64 go build ./...
```

Windows 侧：

```powershell
go tool mygo dev
```

## 当前改动文件

新增：

- `internal/rex/conpty_dll_windows.go`：加载 exe 同目录 `conpty.dll` 的三个导出函数
- `internal/rex/conpty_dll_other.go`：非 Windows 桩函数
- `resources/windows-amd64/conpty.dll`
- `resources/windows-amd64/x64/OpenConsole.exe`
- `resources/windows-amd64/LICENSE-conpty.txt`
- `docs/mygo-v1-windows-test-report.md`

修改：

- `internal/rex/pty_windows.go`：优先随包 ConPTY，失败回退系统 ConPTY；resize/close 对应分支
- `internal/rex/session.go`：快照注入 `?9001h`；按是否随包 conpty.dll 决定颜色过滤
- `internal/rex/conpty.go`、`internal/rex/conpty_test.go`：颜色过滤收窄为仅 OSC 4/10/11 查询
- `docs/mygo-v1-beta.md`：测试与进度记录

## 注意事项与后续

- 回退旧系统 ConPTY 的逻辑保留；本次未在无 `conpty.dll` 状态下重复实机回归。
- 运行 `go tool mygo dev` 后若要确认加载了新版 ConPTY，可用 PowerShell 检查服务端模块与 OpenConsole 路径：

```powershell
$server = Get-CimInstance Win32_Process | Where-Object { $_.CommandLine -like '*-server*' -and $_.Name -like 'FairyTerminal Dev*' }
Get-Process -Id $server.ProcessId | Select-Object -ExpandProperty Modules | Where-Object { $_.ModuleName -like '*conpty*' }
Get-Process OpenConsole | Select-Object Id, Path
```

- MyGo 上游 issue 降为可选（不阻塞）：可建议 `plugins/terminal` 在 `Snapshot()` 重放 9001 或提供 `Options.ConPTY`，以及按 ConPTY 能力处理查询回复；当前方案已闭环。
