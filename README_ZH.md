# FairyTerminal

[![License: MITNC-1.0](https://img.shields.io/badge/License-MITNC--1.0-red.svg)](LICENSE)

[English](README.md) | [简体中文](README_ZH.md)

一款致敬 [Superlogical Rex](https://www.superlogical.com/updates/public-testing-beginning) 的原生跨平台终端，使用 Go 与 [MyGo](https://mygo.egoist.dev) 原生界面框架及其终端插件（基于 Ghostty 的 `libghostty-vt`）构建。无需 WebView、无需 CGO，单个安装包约 15 MB。

> 由 **liuye1296** 与 **Antigravity (AGY / Gemini)** 共同创作。

| 深色 · 毛玻璃模糊 | 深色 · 垂直标签与隐藏顶栏 |
| :---: | :---: |
| ![深色毛玻璃模糊](docs/1.png) | ![垂直标签与隐藏顶栏](docs/2.png) |
| **深色 · 半透明背景** | **浅色 · 渐变主题** |
| ![深色半透明背景](docs/3.png) | ![浅色渐变主题](docs/4.png) |

## 下载与安装

项目已接入 GitHub Actions 自动构建，支持 **macOS**、**Windows**、**Debian/Ubuntu（`.deb`）** 和 **Fedora/RHEL（`.rpm`）**，可直接前往 [GitHub Releases](https://github.com/liuye1296/FairyTerminal/releases) 下载对应安装包。

### macOS（未签名提示）

> [!IMPORTANT]
> 本开源版本目前**未使用 Apple 开发者证书签名与公证**，首次打开时 macOS Gatekeeper 可能会提示“无法验证开发者”或“应用已损坏，无法打开”。

将 `FairyTerminal.app` 拖入 `/Applications` 后，在终端执行以下命令即可正常打开：

```sh
xattr -cr /Applications/FairyTerminal.app
```

也可以前往「系统设置 -> 隐私与安全性」底部点击「仍要打开」。

### Windows

前往 [Releases](https://github.com/liuye1296/FairyTerminal/releases) 下载并运行 `fairyterminal-setup-<version>-<arch>.exe`。
由于安装包未做商业代码签名，若 Windows SmartScreen 弹出提示，点击「更多信息」->「仍要运行」即可。

### Debian / Ubuntu

```sh
sudo apt install ./fairyterminal_*.deb
```

### Fedora / RHEL

```sh
sudo dnf install ./fairyterminal-*.rpm
```

### Linux 通用版（支持应用内自动更新）

下载 `fairyterminal-<version>-linux-<arch>.tar.gz` 解压后运行其中的 `./install.sh`，会将应用安装到 `~/.local` 目录，并支持应用内一键自动更新。

## 自动更新

- 在 **设置 -> 通用 -> 软件更新** 中可开关「每天首次打开时自动检查更新」（默认开启，按本地日期记录，每天首次启动时自动检查一次）。
- 也可以随时在设置页、应用菜单或命令面板中点击「检查新版本」手动检测。
- macOS、Windows 以及 Linux `~/.local` 安装版支持 MyGo 原生签名校验、增量补丁下载与自动重启；Debian `.deb` 与 Fedora `.rpm` 安装版在发现新版本时会弹窗提醒并一键打开发布页。

## 核心特性

- **多标签与自由分屏**：每个终端窗格都是渐变背景上的独立卡片，标题栏展示当前运行程序的图标、名称与工作目录，支持向右/向下分屏、放大窗格、关闭及拖拽分隔线调整比例（双击分隔线恢复均分）。
- **持久化会话**：所有 Shell 运行在独立的后台会话服务进程（`FairyTerminal -server`）中。关闭窗口甚至退出应用后会话依然存活，重新打开即可无损恢复所有标签、分屏以及 `lazygit`、`vim`、`htop` 等全屏程序状态。
- **实时程序活动感知**：自动识别每个终端的前台进程（如 `Node`、`Git Changes`、`Antigravity`、`Codex`、`SSH` 等）与工作目录；绿点表示正在输出，橙点表示后台窗格命令已完成或触发响铃；窗口处于后台时，长耗时命令结束会推送系统通知。
- **状态桌面宠物**：右下角内置来自 [dsh-pet](https://github.com/PC2005-cloud/dsh-pet) 的鲸鱼女仆桌宠，可跟随当前焦点窗格并通过 OSC 7501 协议实时切换工作、等待、报错、完成与待机动画。支持拖拽位置、右键切换动作，并可在「设置 -> 宠物」中导入自定义动画 WebP / 文件夹宠物包。
- **智能标签图标与主机信息**：标签页自动堆叠展示内部程序的品牌图标，支持拖拽排序与双击重命名；顶栏主机芯片可弹出查看本机芯片、内存、系统及会话服务状态。
- **命令面板**：按 `⇧⌘P`（Windows / Linux 为 `Ctrl+Shift+P`）即可模糊搜索所有命令与终端窗格并快速跳转。
- **丰富的主题与设置**（`⌘,` 或 `Ctrl+,`）：内置中英双语设置界面，支持跟随系统/浅色/深色外观、多套内置主题（**春、夏、秋、冬、霓光粉紫、琉璃、随影**）、导入 Ghostty 主题（`~/.gorex/themes/`）、自定义字体与后备字体（内置 JetBrains Mono）、背景透明度与毛玻璃模糊（macOS）、光标样式、垂直标签页布局以及选中即复制。
- **终端右键菜单**：支持「打开目录」，一键在系统文件管理器中打开当前终端的工作目录。
- **独立 Starship 配置**：如果存在 `~/.gorex/starship.toml`，FairyTerminal 启动的会话会自动通过 `STARSHIP_CONFIG` 加载它，不影响系统其他终端。

## 常用快捷键

| macOS | Windows / Linux | 功能 |
|---|---|---|
| ⌘T | Ctrl+Shift+T | 新建标签 |
| ⌘D / ⇧⌘D | Ctrl+Shift+D / Ctrl+Shift+E | 向右分屏 / 向下分屏 |
| ⌘W / ⇧⌘W | Ctrl+Shift+W | 关闭窗格 / 关闭标签 |
| ⇧⌘↩ | Ctrl+Shift+Enter | 放大/还原当前窗格 |
| ⌥⌘ 方向键 | Alt+方向键 | 向对应方向切换焦点窗格 |
| ⌃⌘ 方向键 | Alt+Shift+方向键 | 移动最近的分隔线 |
| ⌃⌘= | | 均分窗格 |
| ⌘1…⌘9, ⇧⌘[ ⇧⌘], ⌃Tab | Ctrl+Shift+1…9, Ctrl+PageUp/PageDown, Ctrl+Tab | 切换标签 |
| ⇧⌘R | Ctrl+Shift+R | 重命名标签 |
| ⇧⌘P, ⌘P | Ctrl+Shift+P | 打开命令面板 |
| ⌘K | Ctrl+Shift+K | 清屏并清除回滚 |
| ⌘+ ⌘− ⌘0 | Ctrl+= Ctrl+- Ctrl+0 | 放大 / 缩小 / 重置字号 |
| ⌘, | Ctrl+, | 打开设置 |
| ⌥⌘Q | | 退出并结束所有会话 |

## 本地开发与构建

参与 MyGo v1 测试版迁移前，请先查看[升级计划与接手位置](docs/mygo-v1-beta.md)。

构建 FairyTerminal 需要 [Go](https://go.dev/dl/) 1.27.3+ 与 MyGo 1.0.0-beta.15（已在 `go.mod` 中作为 tool 固定）：

```sh
go tool mygo dev     # 启动开发模式，代码变动自动热重载
go test ./...        # 运行单元测试
go tool mygo build   # 构建当前平台安装包（macOS 生成 .app 与 .dmg）
go run ./tools/mkicon  # 重新生成 resources/icon.png
```

## 致谢与共同创作

- 由 **liuye1296** 与 **Antigravity (AGY / Gemini)** 共同创作。
- 基于 [MyGo](https://mygo.egoist.dev) 构建，灵感源自 [Superlogical's Rex](https://www.superlogical.com/updates/public-testing-beginning)。
- 图标素材：[Lucide](https://lucide.dev) (ISC) 与 [Simple Icons](https://simpleicons.org) (CC0)。
- 内置字体：[JetBrains Mono](https://www.jetbrains.com/lp/mono/) (OFL)。
- 桌宠素材：[dsh-pet](https://github.com/PC2005-cloud/dsh-pet) (MIT)。

## 许可协议

本项目采用 [MIT + NO CLAUDE License (MITNC-1.0)](LICENSE)（`LicenseRef-MITNC-1.0`）许可协议。
