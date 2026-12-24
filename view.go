package main

import (
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	gap        = 8  // between panes, and around them
	titleH     = 44 // the title bar
	cardR      = 12 // the panes' corners
	headerMinH = 33 // 窗格标题的最小高度
	activeFor  = 1500 * time.Millisecond
)

func titleHoverHeight(platform string) float32 {
	// Windows 的顶部缩放边框会截获鼠标事件，触发区需要延伸到边框下方。
	if platform == "windows" {
		return 16
	}
	return 5
}

func (a *App) view() {
	c := ui.Current()
	a.revision = ui.NewSignal(0)
	a.sessionRevision = ui.NewSignal(0)
	a.postMu.Lock()
	a.context = c
	pending := a.posted
	a.posted = nil
	a.postMu.Unlock()
	ui.OnCleanup(func() {
		a.postMu.Lock()
		a.context = nil
		a.postMu.Unlock()
		a.pet.decoder = nil
		a.pet.bitmap = nil
		a.pet.film = nil
		a.revision = nil
		a.sessionRevision = nil
	})
	for _, fn := range pending {
		guard("界面操作", fn)
	}
	renderOnChange(a.revision, a.renderWindow)
}

func renderOnChange(revision *ui.Signal[int], render func()) {
	c := ui.Current()
	type state struct {
		revision int
		dark     bool
	}
	ui.DynamicOn(func() state { return state{revision.Get(), c.Theme().Dark} }, func(state) { render() })
}

// 重命名时保留输入框和输入法组合状态，结束编辑后刷新标签。
func (a *App) tabBarView(draw func()) {
	if a.renaming != nil {
		draw()
		return
	}
	a.sessionView(draw)
}

func (a *App) renderWindow() {
	c := ui.Current()

	k := applyWindowTheme()
	a.focusedWin = a.win == nil || a.win.IsFocused()
	// 根节点不画不透明底色，否则会把透明窗口挡住。
	c.Root().Style(s.Background(s.Transparent))
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) { paintBackground(p, r, k) }).Children(func() {
		if prefs.TitleBarMode != barAlways {
			// 顶栏隐藏后，在窗格上方留出可拖动窗口的区域。
			ui.Box().Style(s.Width(s.Fill), s.Height(gap), s.NoShrink(true)).DragWindow()
		} else {
			a.titleBar(k)
		}
		var content ui.Element
		if prefs.VerticalTabs && !a.verticalTabsHidden {
			content = ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Padding(0, gap, gap, gap), s.Gap(gap), s.Align(s.Stretch)).Children(func() {
				a.tabBarView(func() { a.verticalTabBar(k) })
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
					if t := a.tab(); t != nil {
						a.tabContent(k, t)
					}
				})
			})
		} else {
			content = ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Padding(0, gap, gap, gap)).Children(func() {
				if t := a.tab(); t != nil {
					a.tabContent(k, t)
				}
			})
		}
		a.titleHover.draw(content, prefs.TitleBarMode, titleHoverHeight(runtime.GOOS), titleH, gap, func() { a.titleBar(k) }, func(shown bool) { a.syncWindowButtons(!shown) })
	})
	if a.err != "" {
		a.errorBanner(k)
	}
	a.petOverlay(k)
	a.shortcuts()
	a.palette(k)
	if a.saveDue {
		if wait := time.Second - time.Since(a.lastSave); wait > 0 {
			ui.OnCleanup(c.After(wait, func() {
				if a.saveDue {
					a.save()
				}
			}))
		} else {
			a.save()
		}
	}
	a.sessionView(a.syncTitle)
}

func (a *App) syncTitle() {
	// The window's title, which the Window menu and Mission Control show,
	// is the active tab's.
	if t := a.tab(); t != nil && a.win != nil {
		name, detail := t.label()
		if title := strings.TrimSpace(name + " " + detail); title != a.title {
			a.title = title
			a.win.SetTitle(title)
		}
	}
}

// 每个窗格独立计时。浮层不参与布局，展开时终端行数保持不变。
type hoverBar struct {
	open bool
}

func (b *hoverBar) draw(content ui.Element, mode barMode, triggerHeight, minHeight, topGap float32, draw func(), onVisible ...func(bool)) {
	c := ui.Current()
	if mode != barHover {
		*b = hoverBar{}
		for _, fn := range onVisible {
			fn(mode == barAlways)
		}
		return
	}
	edge := ui.Column().Key("hover-bar").Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.MinHeight(triggerHeight), s.Overflow(s.Clip))
	progress := ui.NewAnimated(0, ui.Animation{Duration: 150 * time.Millisecond})
	var cancel func()
	edge.OnHover(func(in bool) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if in {
			b.open = true
			progress.Set(1)
			return
		}
		cancel = c.After(300*time.Millisecond, func() { b.open = false; progress.Set(0) })
	})
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
		*b = hoverBar{}
	})
	content.Style(s.ClipInset(func() s.Inset { return s.Inset{Top: max(0, progress.Get()*minHeight-topGap)} }))
	edge.Children(func() {
		ui.Show(func() bool { return progress.Get() > 0 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.MarginTop(func() float32 { return (progress.Get() - 1) * minHeight })).Children(draw)

		})
	})
	for _, fn := range onVisible {
		ui.Effect(func() { fn(progress.Get() == 1) })
	}
}

// 苹果系统保留原生按钮，其他桌面平台由顶栏绘制按钮以同步显隐。
const ownControls = runtime.GOOS == "windows" || runtime.GOOS == "linux"

// titleBar draws the title bar under the window's controls: the host,
// the tabs, and the buttons of the command palette and a new tab.
func (a *App) titleBar(k *colors) {
	c := ui.Current()
	bar := c.TitleBar().Get()
	left := bar.Left
	if left == 0 {
		left = 12 // in full screen, or beside no controls
	} else {
		left += 14
	}
	ui.Row().Style(s.Height(titleH), s.Padding(0, max(bar.Right, 10), 0, left), s.Gap(14), s.Align(s.Center)).DragWindow().Children(func() {
		if prefs.VerticalTabs {
			ui.Row().Style(s.Gap(6), s.Align(s.Center), s.NoShrink(true)).Children(func() {
				label := "Hide Sidebar"
				if a.verticalTabsHidden {
					label = "Show Sidebar"
				}
				iconButton(k, "panel-left", label, 28, 16).Tooltip(label).OnClick(func() {
					a.verticalTabsHidden = !a.verticalTabsHidden
					a.refresh()
				})
				a.hostChip(k)
			})
		} else {
			a.hostChip(k)
			a.tabBarView(func() { a.tabStrip(k) })
		}
		// The title bar between the tabs and the buttons, which drags the
		// window, and a double click on which zooms it.
		ui.Spacer().Style(s.MinWidth(titleFree - 14))
		ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
			iconButton(k, "command", "Command Palette", 30, 17).Tooltip(tip("Command Palette", &cmdPalette)).OnClick(func() {
				a.openPalette()
			})
			iconButton(k, "plus", "New Tab", 30, 19).Tooltip(tip("New Tab", &cmdNewTab)).OnClick(func() {
				a.newTab(a.currentDir())
			})
		})
		a.windowControls(k)
	})
}

// windowControls draws the buttons that minimize, maximize and close the
// window, when it has none of its own: they are the title bar's other
// buttons, and close's face turns red, as Windows has it.
func (a *App) windowControls(k *colors) {
	win := a.win
	if !ownControls || win == nil || win.IsFullScreen() {
		return
	}
	maximized := win.IsMaximized()
	ui.Row().Style(s.Gap(2), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		ui.Box().Style(s.Width(1), s.Height(16), s.Margin(0, 6), s.Background(k.tabSep))
		iconButton(k, "minus", "Minimize", 30, 16).Tooltip("Minimize").OnClick(func() {
			win.Minimize()
		})
		glyph, label := "square", "Maximize"
		if maximized {
			glyph, label = "copy", "Restore"
		}
		iconButton(k, glyph, label, 30, 13).Tooltip(label).OnClick(func() {
			if maximized {
				win.Unmaximize()
			} else {
				win.Maximize()
			}
		})
		b := ui.Box().Style(s.Width(30), s.Height(30), s.Align(s.Center), s.Justify(s.Center), s.Radius(30/2.6), s.Cursor(s.CursorPointer)).Role(ui.RoleButton).Label("Close").Tooltip("Close")
		col := k.iconMuted
		b.Style(s.Hover(s.Background(closeRed)), s.Pressed(s.Background(closeRed.Alpha(0.8))))
		b.Children(func() {
			ui.Icon(icon("x")).Style(s.Width(17), s.Height(17), s.TextColor(col))
		})
		b.OnClick(func() {
			win.Close()
		})
	})
}

// closeRed is the face of the close button under the pointer: Windows 11's.
var closeRed = s.Hex("#c42b1c")

// tip is the tooltip of a button that runs a command: its label and its
// keys.
func tip(label string, cmd *command) string {
	keys := commandKeys(cmd)
	if keys == "" {
		return label
	}
	return label + "  " + keys
}

// iconButton is a borderless button of an icon, with a face on hover;
// label names it for screen readers and its tooltip.
func iconButton(k *colors, name, label string, size, iconSize float32) ui.Element {
	b := ui.Box().Style(s.Width(size), s.Height(size), s.Align(s.Center), s.Justify(s.Center), s.Radius(size/2.6), s.Cursor(s.CursorPointer)).Role(ui.RoleButton).Label(label)
	b.Style(s.Hover(s.Background(k.hover)), s.Pressed(s.Background(k.pressed)))
	col := k.iconMuted
	b.Children(func() {
		ui.Icon(icon(name)).Style(s.Width(iconSize), s.Height(iconSize), s.TextColor(col))
	})
	return b
}

// tabContent lays out the panes of a tab, or the one zoomed.
func (a *App) tabContent(k *colors, t *Tab) {
	if t.Zoom != nil {
		a.paneCard(k, t, t.Zoom).Style(s.Grow(1))
		return
	}
	a.node(k, t, t.Root).Style(s.Grow(1))
}

// node lays out a node of the tree of splits.
func (a *App) node(k *colors, t *Tab, n *Node) ui.Element {
	if n.Pane != nil {
		return a.paneCard(k, t, n.Pane)
	}
	var box ui.Element
	if n.Vertical {
		box = ui.Column().Key(n.ID)
	} else {
		box = ui.Row().Key(n.ID)
	}
	box.Style(s.MinWidth(0), s.MinHeight(0), s.Align(s.Stretch))
	// The tree may change as its panes build, as a split: build the
	// children it has now.
	first, second := n.A, n.B
	ratio := ui.NewSignal(n.Ratio)
	box.Children(func() {
		a.node(k, t, first).Style(s.Grow(ratio), s.Basis(0), s.MinWidth(0), s.MinHeight(0))
		div := ui.Box().Key("divider").Role(ui.RoleSplitter).Label("Divider")
		if n.Vertical {
			div.Style(s.Height(gap), s.Cursor(s.CursorResizeRow))
		} else {
			div.Style(s.Width(gap), s.Cursor(s.CursorResizeColumn))
		}
		var last ui.Point
		div.OnPointer(func(ev ui.PointerEvent) {
			if ev.Button != 0 {
				return
			}
			switch ev.Kind {
			case ui.PointerPress:
				last = ev.Window
				if ev.Clicks == 2 {
					n.Ratio = 0.5
					ratio.Set(n.Ratio)
					a.saveDue = true
				}
			case ui.PointerMove:
				bounds := box.Bounds()
				total, d := bounds.W-gap, ev.Window.X-last.X
				if n.Vertical {
					total, d = bounds.H-gap, ev.Window.Y-last.Y
				}
				last = ev.Window
				if total > 0 {
					n.Ratio = min(max(n.Ratio+d/total, 0.08), 0.92)
					ratio.Set(n.Ratio)
					a.saveDue = true
				}
			case ui.PointerRelease:
				a.changed()
			}
		})
		div.Style(s.Opacity(0), s.Hover(s.Opacity(1)), s.Pressed(s.Opacity(1)))
		{
			div.Draw(func(p *ui.Painter, r ui.Rect) {
				if n.Vertical {
					p.Fill(ui.Rect{X: r.X + r.W/2 - 18, Y: r.Y + r.H/2 - 1.5, W: 36, H: 3}, k.iconMuted.Alpha(0.6), 1.5)
				} else {
					p.Fill(ui.Rect{X: r.X + r.W/2 - 1.5, Y: r.Y + r.H/2 - 18, W: 3, H: 36}, k.iconMuted.Alpha(0.6), 1.5)
				}
			})
		}
		a.node(k, t, second).Style(s.Grow(func() float32 { return 1 - ratio.Get() }), s.Basis(0), s.MinWidth(0), s.MinHeight(0))
	})
	return box
}

// paneCard draws a pane: a card with a header over its terminal.
func (a *App) paneCard(k *colors, t *Tab, p *Pane) ui.Element {
	focused := t.Focus == p
	card := ui.Column().Key(p.ID).Style(s.Radius(cardR), s.Overflow(s.Clip), s.MinWidth(0), s.MinHeight(0))
	card.Style(s.Dynamic(func() s.Attr {
		a.sessionRevision.Get()
		bg, border, shadow := k.card, k.cardBorder, k.shadow
		if t.Focus == p {
			bg, border, shadow = k.cardFocused, k.cardBorderFocused, k.shadowFocused
		}
		return s.Of(s.Background(bg.Alpha(opacity())), s.BorderWidth(1), s.BorderColor(border), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: shadow}, s.BoxShadow{Y: 6, Blur: 22, Spread: -2, Color: shadow}))
	}))
	hovered := ui.NewSignal(false)
	card.OnHover(hovered.Set)
	card.OnClick(func() {
		if !card.FocusWithin() {
			a.focusPane(t, p)
		}
	})
	card.Draw(func(_ *ui.Painter, r ui.Rect) { p.bounds = r })
	p.terminalBounds = ui.Rect{}
	card.Children(func() {
		if prefs.PaneTitleMode == barAlways {
			a.sessionView(func() { a.paneHeader(k, t, p, t.Focus == p, hovered) })
		}
		body := ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Padding(0, 5, 6, 5))
		body.Children(func() {
			if p.term == nil {
				return
			}
			tv := terminal.View(p.term).Style(s.Width(s.Fill), s.Height(s.Fill))
			p.terminalView = tv
			ui.OnCleanup(func() {
				if p.terminalView == tv {
					p.terminalView = ui.Element{}
				}
			})
			tv.DrawOver(func(_ *ui.Painter, r ui.Rect) { p.terminalBounds = r })
			ui.Effect(func() {
				on := tv.Focused()
				if on {
					p.attention = false
					if t.Focus != p {
						t.setFocus(p)
						a.saveDue = true
						a.sessionsChanged()
					}
				}
			})
			if a.tab() == t && (a.focusReq == p || a.focusReq == nil && focused) && !a.paletteOpen && a.renaming == nil {
				tv.AutoFocus()
				a.focusReq = nil
			}
		})
		p.headerHover.draw(body, prefs.PaneTitleMode, 32, headerMinH, 0, func() { a.sessionView(func() { a.paneHeader(k, t, p, t.Focus == p, hovered) }) })
	})

	return card
}

// paneHeader draws a pane's program, title and directory, its activity,
// and its buttons.
func (a *App) paneHeader(k *colors, t *Tab, p *Pane, focused bool, hovered *ui.Signal[bool]) {
	name, detail := p.label()
	prog := programOf(p.info.Program)
	if p.info.Idle || p.info.Program == "" {
		prog = programOf(p.info.Shell)
	}
	h := ui.Row().Style(s.MinHeight(headerMinH), s.NoShrink(true), s.Padding(3, 8, 3, 12), s.Gap(7), s.Align(s.Center), s.MinWidth(0))
	h.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Clicks == 2 {
			t.setFocus(p)
			a.toggleZoom()
		}
	})
	h.OnClick(func() {
		a.focusPane(t, p)
	})
	h.Children(func() {
		ui.Icon(icon(prog.Glyph)).Style(s.Width(14.5), s.Height(14.5), s.TextColor(k.text))
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(5), s.Align(s.Center), s.Overflow(s.ClipX), s.Font(termFont.Family), s.FontSize(termFont.Size)).Children(func() {
			ui.Text(name).Style(s.FontWeight(600), s.TextColor(k.text), s.SingleLine(true), s.Ellipsis("…"), s.NoShrink(true), s.MaxWidth(s.Percent(80)))
			if detail != "" {
				ui.Text(detail).Style(s.FontWeight(500), s.TextColor(k.text.Alpha(0.86)), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.MinWidth(0))
			}
			a.activityBadge(k, p)
		})
		ui.Row().Style(s.Gap(1), s.Align(s.Center)).Children(func() {
			ui.Show(func() bool { return focused || hovered.Get() }, func() {
				iconButton(k, "columns-2", "Split Right", 26, 16).Tooltip(tip("Split Right", &cmdSplitRight)).OnClick(func() {
					t.setFocus(p)
					a.split(false)
				})
				iconButton(k, "rows-2", "Split Down", 26, 16).Tooltip(tip("Split Down", &cmdSplitDown)).OnClick(func() {
					t.setFocus(p)
					a.split(true)
				})
				zoom, label := "maximize-2", "Zoom"
				if t.Zoom == p {
					zoom, label = "minimize-2", "Unzoom"
				}
				iconButton(k, zoom, "Zoom", 26, 16).Tooltip(tip(label, &cmdZoom)).OnClick(func() {
					t.setFocus(p)
					a.toggleZoom()
				})
				iconButton(k, "x", "Close Pane", 26, 17).Tooltip(tip("Close Pane", &cmdClosePane)).OnClick(func() {
					a.later(func() { a.closePane(p) })
				})
			})
		})
	})
}

// status is what a pane is doing.
type status int

const (
	statusIdle      status = iota // a shell at its prompt
	statusRunning                 // a program printing
	statusQuiet                   // a program running quietly
	statusAttention               // done or ringing out of sight
)

func (a *App) statusOf(p *Pane) status {
	c := ui.Current()
	if p.attention {
		return statusAttention
	}
	if p.info.Idle || p.info.Program == "" || programOf(p.info.Program).Shell {
		return statusIdle
	}
	// 会上报 OSC 7501 的程序以它的上报为准：pi 空闲时也在不断重绘界面，
	// 不能凭输出判断它在忙。
	if st := p.info.Status; st != nil {
		switch st.State {
		case "working":
			return statusRunning
		case "blocked", "error":
			return statusAttention
		}
		return statusQuiet
	}
	if p.info.StatusAware {
		return statusQuiet
	}
	last := time.Unix(0, p.lastData.Load())
	if since := c.Now().Sub(last); since < activeFor {
		ui.OnCleanup(c.After(activeFor-since, a.sessionsChanged))
		return statusRunning
	}
	return statusQuiet
}

// activityBadge shows what a pane does: a pulse while its program
// prints, a dot when it asks for attention.
func (a *App) activityBadge(k *colors, p *Pane) {
	switch a.statusOf(p) {
	case statusRunning:
		activityDot(k.busy, 6)
	case statusAttention:
		ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(k.attention), s.Margin(0, 0, 0, 2)).Tooltip("Needs attention")
	}
}

// activityDot is the dot of a program printing: a solid dot in a soft
// halo. It does not animate, as drawing frames all along would cost more
// than it tells.
func activityDot(col s.Color, size float32) ui.Element {
	e := ui.Box().Style(s.Width(size+6), s.Height(size+6), s.Margin(0, 0, 0, 1)).Tooltip("Printing")
	e.Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		halo := size/2 + 2.5
		p.Fill(ui.Rect{X: cx - halo, Y: cy - halo, W: 2 * halo, H: 2 * halo}, col.Alpha(0.22), halo)
		p.Fill(ui.Rect{X: cx - size/2, Y: cy - size/2, W: size, H: size}, col, size/2)
	})
	return e
}

// errorBanner shows what went wrong with the server.
func (a *App) errorBanner(k *colors) {
	ui.Overlay(func() {
		ui.Row().Style(s.Position(s.Absolute), s.Bottom(18), s.Left(0), s.Right(0), s.Justify(s.Center)).PassThrough(true).Children(func() {
			ui.Row().Style(s.Gap(10), s.Padding(8, 10, 8, 14), s.Radius(12), s.Background(k.panel), s.BorderWidth(1), s.BorderColor(k.panelBorder), s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 24, Spread: 0, Color: k.shadowFocused}), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(s.Hex("#ef4444")))
				ui.Text(a.err).Style(s.FontSize(uiFontSize(12.5)), s.TextColor(k.text), s.MaxWidth(520))
				iconButton(k, "x", "Dismiss", 22, 14).OnClick(func() {
					a.err = ""
					a.refresh()
				})
			})
		})
	})
}
