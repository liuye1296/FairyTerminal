package main

import (
	"fmt"
	"slices"
	"strings"

	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	tabH            = 28
	tabMaxW         = 214
	tabMinW         = 120
	verticalTabBarW = 216
	verticalTabH    = 32
	tileW           = 21
	tileH           = 16
	tileStep        = 5 // how far each tile behind peeks out
)

// tabStrip draws the tabs, in a track as wide as they are, which shrinks
// with them when the title bar has no room for them all. The track is part
// of the title bar: its edges and the gaps between tabs drag the window.
func (a *App) tabStrip(k *colors) {
	widths := make([]float32, len(a.tabs))
	total := float32(4 + max(len(a.tabs)-1, 0)) // the padding and separators
	for i, t := range a.tabs {
		widths[i] = tabWidth(t)
		total += widths[i]
	}
	track := ui.Row().Style(style.Basis(total), style.Shrink(1), style.MinWidth(0), style.Height(tabH+4), style.Padding(2), style.Radius((tabH+4)/2), style.Background(k.track), style.BorderWidth(0.5), style.BorderColor(k.trackBorder), style.Align(style.Center), style.Overflow(style.ClipX)).
		DragWindow().Role(ui.RoleTabList).Label("Tabs")
	tabs := slices.Clone(a.tabs)
	track.Children(func() {
		for i, t := range tabs {
			if i > 0 {
				sep := ui.Box().Style(style.Width(1), style.Height(16), style.NoShrink(true))
				if i != a.active && i-1 != a.active {
					sep.Style(style.Background(k.tabSep))
				}
			}
			a.tabItem(k, i, t, widths[i])
		}
	})
}

// tabWidth returns the width a tab takes when the title bar has room: its
// tiles and its label, the label faded out past tabMaxW, and room for its
// close button or its dot.
func tabWidth(t *Tab) float32 {
	c := ui.Current()
	name, detail := t.label()
	w := c.ShapeRichText(tabLabel(name, detail, style.Color{}, style.Color{}), style.Of(), 0).Width
	_, count := t.backTiles()
	tiles := float32(tileW + tileStep*count + 2)
	return min(max(6+tiles+9+w+9+18+10, tabMinW), tabMaxW)
}

// tabLabel is the label of a tab: the name and, fainter, the detail.
func tabLabel(name, detail string, nameColor, detailColor style.Color) []ui.Span {
	return []ui.Span{
		{Text: name, Style: style.Of(style.FontSize(uiFontSize(13.5)), style.FontWeight(500), style.TextColor(nameColor))},
		{Text: " " + detail, Style: style.Of(style.FontSize(uiFontSize(13.5)), style.FontWeight(400), style.TextColor(detailColor))},
	}
}

// titleFree is how much of the title bar the tabs leave free, after
// them, to drag the window by.
const titleFree = 56

// verticalTabBar 在窗口左侧以竖排方式展示所有标签页和新建按钮。
func (a *App) verticalTabBar(k *colors) {
	tabs := slices.Clone(a.tabs)
	bar := ui.Column().Style(style.Width(verticalTabBarW), style.NoShrink(true), style.Padding(6), style.Gap(6), style.Radius(cardR), style.Background(k.track.Alpha(opacity())), style.BorderWidth(1), style.BorderColor(k.trackBorder)).
		Role(ui.RoleTabList).Label("Tabs")
	bar.Children(func() {
		ui.ScrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(3)).Children(func() {
				for i, t := range tabs {
					a.tabItem(k, i, t, 0)
				}
			})
		})
		ui.Box().Style(style.Width(style.Fill), style.Height(1), style.NoShrink(true), style.Background(k.tabSep))
		add := ui.Row().Style(style.Width(style.Fill), style.Height(30), style.Padding(0, 8), style.Gap(7), style.Align(style.Center), style.Radius(8), style.Cursor(style.CursorPointer)).Role(ui.RoleButton).Label("New Tab").Tooltip(tip("New Tab", &cmdNewTab))
		add.Style(style.Hover(style.Background(k.hover)), style.Pressed(style.Background(k.pressed)))
		col := k.textMuted
		add.Children(func() {
			ui.Icon(icon("plus")).Style(style.Width(15), style.Height(15), style.TextColor(col))
			ui.Text("New Tab").Style(style.FontSize(uiFontSize(13)), style.FontWeight(500), style.TextColor(col))
		})
		add.OnClick(func() {
			a.newTab(a.currentDir())
		})
	})
}

// tabItem draws a tab: the tiles of its panes' programs and its label.
// width <= 0 时按垂直标签栏的全宽样式布局。
func (a *App) tabItem(k *colors, i int, t *Tab, width float32) {
	active := i == a.active
	var e ui.Element
	if width > 0 {
		e = ui.Row().Key(t.ID).Style(style.Height(tabH), style.Basis(width), style.Shrink(1), style.MinWidth(64), style.Padding(0, 10, 0, 6), style.Gap(9), style.Align(style.Center), style.Radius(tabH/2)).Role(ui.RoleTab).Selected(active)
	} else {
		e = ui.Row().Key(t.ID).Style(style.Width(style.Fill), style.Height(verticalTabH), style.Padding(0, 8, 0, 8), style.Gap(9), style.Align(style.Center), style.Radius(8)).Role(ui.RoleTab).Selected(active)
	}
	name, detail := t.label()
	e.Label(name + " " + detail)
	if active {
		e.Style(style.Background(k.tabActive), style.Shadow(style.BoxShadow{Y: 1, Blur: 2, Color: k.shadow}, style.BoxShadow{Y: 2, Blur: 8, Color: k.shadow}))
	} else {
		e.Style(style.Hover(style.Background(k.hover)))
	}
	over := ui.NewSignal(false)
	e.Drag(t).DragLook(style.Opacity(0.4))
	e.OnDrop(func(dragged *Tab, _ ui.Point) {
		if dragged != t {
			a.moveTab(dragged, i)
		}
	})
	e.OnDragOver(func(_ *Tab, in bool) { over.Set(in) })
	e.Style(style.Dynamic(func() style.Attr {
		if over.Get() {
			return style.Of(style.BorderWidth(1.5), style.BorderColor(k.busy.Alpha(0.6)))
		}
		return style.Of()
	}))
	e.OnClick(func() {
		if !active {
			a.selectTab(i)
		}
	})
	e.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Clicks == 2 {
			a.selectTab(i)
			a.startRename()
		}
	})
	e.ContextMenu(func(m *ui.Menu) { a.tabMenu(m, t) })
	// The tab stays hovered while its close button is pressed, which it
	// shows then.
	hovered := ui.NewSignal(false)
	e.OnHover(hovered.Set)
	e.Children(func() {
		a.tiles(k, t)
		if a.renaming == t {
			a.renameField(k, t, name, width <= 0)
			return
		}
		nameColor, detailColor := k.text, k.textFaint
		if !active {
			nameColor = k.textMuted
		}
		label := ui.Box().Style(style.Grow(1), style.MinWidth(0), style.Height(18))
		label.Draw(func(p *ui.Painter, r ui.Rect) {
			fadeText(p, r, tabLabel(name, detail, nameColor, detailColor))
		})
		ui.Dynamic(func() {
			if hovered.Get() && len(a.tabs) > 1 {
				x := iconButton(k, "x", "Close Tab", 18, 12).Tooltip("Close Tab")
				x.OnClick(func() {
					a.later(func() { a.closeTab(t) })
				})
			} else if t.attention() {
				ui.Box().Style(style.Width(7), style.Height(7), style.Radius(4), style.Background(k.attention), style.Margin(0, 5, 0, 0))
			} else if a.tabBusy(t) {
				activityDot(k.busy, 5.5)
			}
		})
	})
}

// renameField edits the name of a tab in place: Enter or moving the focus
// away keeps it, Escape goes back, and an empty name follows the panes
// again.
func (a *App) renameField(k *colors, t *Tab, name string, vertical bool) {
	h := float32(22)
	if vertical {
		h = 24
	}
	// 显式收紧内边距并绑定当前主题文字色，避免默认 padding 裁切文字或文字与底色撞色。
	draft := ui.NewSignal(a.renameText)
	in := ui.TextInput(draft)
	in.Placeholder(name).Label("Rename Tab").Style(style.Grow(1), style.MinWidth(0), style.Height(h), style.Padding(2, 6), style.FontSize(uiFontSize(13)), style.TextColor(k.text)).AutoFocus()
	done := func(keep bool) {
		if a.renaming != t {
			return
		}
		if keep {
			a.renameText = draft.Peek()
			t.Name = strings.TrimSpace(a.renameText)
			a.changed()
		}
		a.renaming = nil
		a.focusReq = t.Focus
	}
	in.OnChange(func() { a.renameText = draft.Peek() })
	in.OnShortcut(0, ui.KeyEscape, func() { done(false); a.refresh() })
	in.OnSubmit(func() { done(true) })
	in.OnFocusLeave(func() { done(true) })
}

func (t *Tab) attention() bool {
	for p := range t.Root.eachPane {
		if p.attention {
			return true
		}
	}
	return false
}

func (a *App) tabBusy(t *Tab) bool {
	for p := range t.Root.eachPane {
		if a.statusOf(p) == statusRunning {
			return true
		}
	}
	return false
}

func (a *App) moveTab(t *Tab, to int) {
	from := slices.Index(a.tabs, t)
	if from < 0 || to == from {
		return
	}
	activeTab := a.tab()
	a.tabs = slices.Delete(a.tabs, from, from+1)
	a.tabs = slices.Insert(a.tabs, min(to, len(a.tabs)), t)
	a.active = slices.Index(a.tabs, activeTab)
	a.changed()
}

func (a *App) tabMenu(m *ui.Menu, t *Tab) {
	text := settingsStringsFor(a.settingsLocale)
	m.Item(text.menuRenameTab).OnClick(func() {
		a.selectTab(slices.Index(a.tabs, t))
		a.startRename()
	})
	if t.Name != "" {
		m.Item(text.menuResetName).OnClick(func() {
			t.Name = ""
			a.changed()
		})
	}
	m.Separator()
	i := slices.Index(a.tabs, t)
	movePrev, moveNext := text.menuMoveLeft, text.menuMoveRight
	if prefs.VerticalTabs {
		movePrev, moveNext = text.menuMoveUp, text.menuMoveDown
	}
	m.Item(movePrev).Disabled(i <= 0).OnClick(func() {
		a.moveTab(t, i-1)
	})
	m.Item(moveNext).Disabled(i >= len(a.tabs)-1).OnClick(func() {
		a.moveTab(t, i+1)
	})
	m.Separator()
	item := m.Item(text.menuNewTab)
	if binds := commandBindings(cmdNewTab.Name); len(binds) > 0 {
		item.Shortcut(binds[0].Mods, binds[0].Key)
	}
	item.OnClick(func() { a.newTab(a.currentDir()) })
	m.Item(text.menuCloseTab).OnClick(func() {
		a.later(func() { a.closeTab(t) })
	})
	m.Item(text.menuCloseOtherTabs).Disabled(len(a.tabs) < 2).OnClick(func() {
		a.later(func() {
			others := slices.DeleteFunc(slices.Clone(a.tabs), func(o *Tab) bool { return o == t })
			a.closeTabs(others...)
		})
	})
}

// 最多显示两个背景图标，找到后即可停止遍历分屏。
func (t *Tab) backTiles() (back [2]*Pane, count int) {
	for p := range t.Root.eachPane {
		if p != t.Focus {
			back[count] = p
			count++
			if count == len(back) {
				break
			}
		}
	}
	return
}

// tiles draws the tiles of a tab's programs: the focused pane's in front,
// the others peeking out behind it.
func (a *App) tiles(k *colors, t *Tab) {
	front := t.Focus
	back, count := t.backTiles()
	w := float32(tileW + tileStep*count + 2)
	ui.Box().Style(style.Width(w), style.Height(tileH+4), style.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		y := r.Y + 2
		for i := count - 1; i >= 0; i-- {
			x := r.X + 1 + float32(tileStep*(i+1))
			inset := float32(i+1) * 0.8
			drawTile(p, k, ui.Rect{X: x, Y: y + inset, W: tileW, H: tileH - 2*inset}, paneProgram(back[i]), false)
		}
		if front != nil {
			drawTile(p, k, ui.Rect{X: r.X + 1, Y: y, W: tileW, H: tileH}, paneProgram(front), true)
		}
	})
}

func paneProgram(p *Pane) program {
	if p.info.Idle || p.info.Program == "" {
		return programOf(p.info.Shell)
	}
	return programOf(p.info.Program)
}

// drawTile draws a program's tile: a rounded card of its color with a
// light rim, and its glyph when it is in front.
func drawTile(p *ui.Painter, k *colors, r ui.Rect, prog program, glyph bool) {
	const rad = 4.5
	p.Shadow(r, rad, 0, 0.5, 1.5, 0, style.RGBA(0, 0, 0, 0.18))
	rim := ui.Rect{X: r.X - 1, Y: r.Y - 1, W: r.W + 2, H: r.H + 2}
	p.Fill(rim, k.tileRim, rad+1)
	p.Fill(r, prog.TileBg, rad)
	if prog.TileBorder {
		p.Border(r, style.RGBA(0, 0, 0, 0.12), 0.5, rad)
	}
	// A sheen along the top, as on the app icons of macOS.
	p.FillGradient(r, ui.LinearGradient{From: style.RGBA(255, 255, 255, 0.18), To: style.RGBA(255, 255, 255, 0), Angle: 180, End: 0.6}, rad)
	if !glyph {
		return
	}
	g := prog.TileGlyph
	if g == "" {
		g = prog.Glyph
	}
	s := float32(11)
	p.Icon(icon(g), ui.Rect{X: r.X + (r.W-s)/2, Y: r.Y + (r.H-s)/2, W: s, H: s}, prog.TileFg)
}

// fadeText draws spans on a line, fading the end out when they do not
// fit, rather than cutting them with an ellipsis.
func fadeText(p *ui.Painter, r ui.Rect, spans []ui.Span) {
	key := fmt.Sprintf("%.0f|%v", r.W, spans)
	f, ok := fades[key]
	if !ok {
		f = layoutFade(p, r.W, spans)
		if len(fades) > 512 {
			clear(fades)
		}
		fades[key] = f
	}
	p.RichText(r.X, r.Y+(r.H-f.h)/2, 0, f.spans...)
}

// fades caches the spans of faded texts, by their width and spans.
var fades = map[string]fadeLayout{}

type fadeLayout struct {
	spans []ui.Span
	h     float32
}

func layoutFade(p *ui.Painter, width float32, spans []ui.Span) fadeLayout {
	layout := p.ShapeRichText(spans, style.Of(), 0)
	w, h := layout.Width, layout.Height
	if w <= width {
		return fadeLayout{spans, h}
	}
	r := ui.Rect{W: width}
	const fade = 30
	// Characters are measured one by one; those past the start of the
	// fade lose their opacity as they near the edge.
	var out []ui.Span
	x := float32(0)
	for _, s := range spans {
		start := 0
		for i := 0; i < len(s.Text); {
			_, n := utf8.DecodeRuneInString(s.Text[i:])
			ch := s
			ch.Text = s.Text[i : i+n]
			cw := p.ShapeText(ch.Text, ch.Style, 0).Width
			if x+cw > r.W-fade {
				if start < i {
					head := s
					head.Text = s.Text[start:i]
					out = append(out, head)
				}
				f := 1 - (x+cw/2-(r.W-fade))/fade
				// A color of no alpha is the text's own color: stop
				// before.
				col := style.Resolve(ch.Style).TextColor().Alpha(max(f, 0) * max(f, 0))
				ch.Style = style.Of(ch.Style, style.TextColor(col))
				if col.A < 4 {
					return fadeLayout{out, h}
				}
				out = append(out, ch)
				start = i + n
			}
			x += cw
			i += n
		}
		if start < len(s.Text) {
			tail := s
			tail.Text = s.Text[start:]
			out = append(out, tail)
		}
	}
	return fadeLayout{out, h}
}
