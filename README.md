# FairyTerminal

[![License: MITNC-1.0](https://img.shields.io/badge/License-MITNC--1.0-red.svg)](LICENSE)

[English](README.md) | [简体中文](README_ZH.md)

A replica of [Superlogical's Rex](https://www.superlogical.com/updates/public-testing-beginning)
terminal, written in Go with [MyGo](https://mygo.egoist.dev)'s native UI and its
terminal plugin (Ghostty's libghostty-vt). No webview, no cgo: one ~15 MB native app.

> Co-authored by **liuye1296** & **Antigravity (AGY / Gemini)**.

| Dark · Frosted Blur | Dark · Vertical Tabs & Hidden Top Bar |
| :---: | :---: |
| ![Dark frosted blur](docs/1.png) | ![Vertical tabs and hidden top bar](docs/2.png) |
| **Dark · Translucent** | **Light · Gradient Theme** |
| ![Dark translucent](docs/3.png) | ![Light gradient theme](docs/4.png) |

## Download & Install

Prebuilt packages for **macOS**, **Windows**, **Debian/Ubuntu (`.deb`)**, and **Fedora/RHEL (`.rpm`)** are automatically built and published on [GitHub Releases](https://github.com/liuye1296/FairyTerminal/releases).

### macOS (Unsigned App Notice)

> [!IMPORTANT]
> FairyTerminal is an open-source build without an Apple Developer ID signature or notarization. On first launch, macOS Gatekeeper may report that the app cannot be verified or is damaged.

After dragging `FairyTerminal.app` into `/Applications`, run the following command in Terminal:

```sh
xattr -cr /Applications/FairyTerminal.app
```

You can also click **Open Anyway** at the bottom of **System Settings -> Privacy & Security**.

### Windows

Download and run `fairyterminal-setup-<version>-<arch>.exe` from [Releases](https://github.com/liuye1296/FairyTerminal/releases).
Because the installer is unsigned, Windows SmartScreen may show a warning: click **More info** -> **Run anyway**.

### Debian / Ubuntu

```sh
sudo apt install ./fairyterminal_*.deb
```

### Fedora / RHEL

```sh
sudo dnf install ./fairyterminal-*.rpm
```

### Linux (User-space tarball with in-app self-updates)

Extract `fairyterminal-<version>-linux-<arch>.tar.gz` and run `./install.sh` to install into `~/.local`, which supports one-click in-app updates.

## Auto Updates

- In **Settings -> General -> Software Updates**, you can toggle **Automatically check for updates once a day on startup** (enabled by default: checks once on the first launch each day).
- You can also click **Check for Updates** in Settings, the app menu, or the Command Palette at any time.
- macOS, Windows, and Linux `~/.local` installs support signed in-app delta updates and automatic relaunch; `.deb` / `.rpm` installs notify you of new releases and open the GitHub Releases page.

## What it does

- **Tabs and split panes.** Every pane is a card over the window's gradient,
  with its program's icon, name and directory in its header, and buttons to
  split right, split down, zoom and close. Drag the gaps between panes to
  resize them (double-click resets a split to half).
- **Persistent sessions.** Shells run in a session server, a background
  process of the same binary (`FairyTerminal -server`). Quit FairyTerminal and everything
  keeps running; open it again and every tab, split and pane comes back as
  it was, programs still running. The server keeps each session's screen in
  a headless libghostty-vt emulator and sends a snapshot on attach, so
  full-screen programs (lazygit, vim, htop…) come back exactly.
- **Program activity.** The server watches each terminal's foreground
  process (`tcgetpgrp`, `sysctl`, `proc_pidinfo`; on Windows, the shell's
  newest child, its command line and directory): headers and tabs name the
  program (`Node`, `Git Changes` for lazygit, `Antigravity`, `Codex`, `SSH host`…) and its
  working directory, a green dot shows a program printing, and an orange dot
  marks a pane whose program finished or rang the bell out of sight. When
  the window is in the background, a long command finishing posts a
  notification.
- **A pet for program status.** The whale maid from [dsh-pet](https://github.com/PC2005-cloud/dsh-pet) sits in the window's bottom-right corner and follows the focused pane. Programs that report through OSC 7501 (program status, revision 0.4) switch her animations: blocked, error, working, done and idle. Right-click her to play any action, send her back to the bottom-right corner or hide her. Supports custom animated WebP / folder pet packs (`Settings -> Pet`).
- **Tab icons** stack the tiles of a tab's programs, the focused pane's in
  front. Tabs reorder by dragging, rename by double-click, and have a context menu.
- **Host chip** with the machine's name and model; its popover shows the
  chip, memory, OS and the session server.
- **Command palette** (⇧⌘P, Ctrl+Shift+P, or the ⌘ button): every command, and every pane
  to jump to, fuzzy-matched.
- **Settings and themes** (⌘, or Ctrl+,): dedicated settings window (localized
  in English and Chinese) with system/light/dark appearance, built-in themes
  (**Spring, Summer, Autumn, Winter, Prism, Glass, Adaptive**), Ghostty theme import (`~/.gorex/themes/`), custom terminal
  font family and size (⌘+ ⌘− ⌘0, JetBrains Mono embedded), adjustable window
  background opacity and blur radius (macOS only), cursor style (block, underline,
  or bar), toggles to hide the window top bar or pane headers, vertical tab
  layout, and copy-on-select.
- **Terminal context menu** adds **Open Directory** to reveal the pane's current
  working directory in the system file manager.
- **Per-app Starship config**: if `~/.gorex/starship.toml` exists, sessions
  started by FairyTerminal automatically receive it via `STARSHIP_CONFIG` without
  affecting other terminals.

## Shortcuts

| macOS | Windows, Linux | Action |
|---|---|---|
| ⌘T | Ctrl+Shift+T | New tab |
| ⌘D / ⇧⌘D | Ctrl+Shift+D / Ctrl+Shift+E | Split right / down |
| ⌘W / ⇧⌘W | Ctrl+Shift+W | Close pane / tab |
| ⇧⌘↩ | Ctrl+Shift+Enter | Zoom the pane |
| ⌥⌘ arrows | Alt+arrows | Focus the pane in that direction |
| ⌃⌘ arrows | Alt+Shift+arrows | Move the nearest divider |
| ⌃⌘= | | Equalize panes |
| ⌘1…⌘9, ⇧⌘[ ⇧⌘], ⌃Tab | Ctrl+Shift+1…9, Ctrl+PageUp/PageDown, Ctrl+Tab | Switch tabs |
| ⇧⌘R | Ctrl+Shift+R | Rename tab |
| ⇧⌘P, ⌘P | Ctrl+Shift+P | Command palette |
| ⌘K | Ctrl+Shift+K | Clear |
| ⌘+ ⌘− ⌘0 | Ctrl+= Ctrl+- Ctrl+0 | Text size |
| ⌘, | Ctrl+, | Settings |
| ⌥⌘Q | | Quit and end all sessions |

## Develop and build

FairyTerminal needs [Go](https://go.dev/dl/) 1.27.3+ and MyGo 0.11.1, whose CLI
`go.mod` pins as a tool:

```sh
go tool mygo dev     # FairyTerminal Dev, rebuilt and restarted as the code changes
go test ./...        # the server, updater, and the view without a window
go test github.com/egoist/mygo/gorexmenu  # terminal context menu bridge
go tool mygo build   # build/darwin-arm64/FairyTerminal.app and a .dmg
go run ./tools/mkicon  # redraw resources/icon.png
```

## Credits & Co-Authors

- Co-authored by **liuye1296** and **Antigravity (AGY / Gemini)**.
- Built with [MyGo](https://mygo.egoist.dev) and inspired by [Superlogical's Rex](https://www.superlogical.com/updates/public-testing-beginning).
- Icons: [Lucide](https://lucide.dev) (ISC) and [Simple Icons](https://simpleicons.org) (CC0).
- Font: [JetBrains Mono](https://www.jetbrains.com/lp/mono/) (OFL).
- Pet animations: [dsh-pet](https://github.com/PC2005-cloud/dsh-pet) (MIT).

## License

Licensed under the [MIT + NO CLAUDE License (MITNC-1.0)](LICENSE) (`LicenseRef-MITNC-1.0`).
