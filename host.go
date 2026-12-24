package main

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// hostChip shows the machine the sessions run on; a click shows more of
// it, and of the session server.
func (a *App) hostChip(k *colors) {
	h := a.hello.Host
	name, model := h.Name, h.Model
	if name == "" {
		name, _ = os.Hostname()
		name = strings.TrimSuffix(name, ".local")
	}
	glyph := "mac-studio"
	switch {
	case strings.Contains(model, "MacBook"), h.Portable:
		glyph = "laptop"
	case strings.Contains(model, "iMac"), runtime.GOOS == "windows":
		glyph = "monitor"
	case model == "Linux":
		glyph = "server"
	}
	chip := ui.Row().Style(s.Gap(9), s.Padding(3, 8, 3, 6), s.Radius(9), s.Align(s.Center), s.Cursor(s.CursorPointer), s.MaxWidth(190), s.NoShrink(true)).Role(ui.RoleButton).Label("Host " + name)
	open := ui.NewSignal(a.hostOpen)
	ui.Effect(func() { a.hostOpen = open.Get() })
	chip.Style(s.Hover(s.Background(k.hover)), s.Dynamic(func() s.Attr {
		if open.Get() {
			return s.Background(k.hover)
		}
		return s.Of()
	}))
	chip.OnClick(func() { open.Set(!open.Peek()) })
	chip.Children(func() {
		ui.Icon(icon(glyph)).Style(s.Width(19), s.Height(19), s.TextColor(k.textMuted))
		ui.Column().Style(s.MinWidth(0)).Children(func() {
			ui.Text(name).Style(s.FontSize(uiFontSize(13.5)), s.FontWeight(700), s.TextColor(k.text.Alpha(0.85)), s.SingleLine(true), s.Ellipsis("…"))
			ui.Text(model).Style(s.FontSize(uiFontSize(11.5)), s.TextColor(k.textFaint), s.SingleLine(true), s.Ellipsis("…"))
		})
	})
	ui.PopoverBase(chip, open, func(panel ui.Element) {
		panel.Style(s.Margin(8, 0, 0, 0), s.Width(300), s.Padding(14), s.Radius(14), s.Background(k.panel), s.BorderWidth(1), s.BorderColor(k.panelBorder), s.Shadow(s.BoxShadow{Y: 12, Blur: 32, Color: k.shadowFocused}), s.Gap(12))
		a.hostPanel(k, name, glyph)
	})
}

func (a *App) hostPanel(k *colors, name, glyph string) {
	h := a.hello.Host
	ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Width(38), s.Height(38), s.Radius(10), s.Background(k.hover), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(icon(glyph)).Style(s.Width(24), s.Height(24), s.TextColor(k.text))
		})
		ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(name).Style(s.FontSize(uiFontSize(14)), s.FontWeight(700), s.TextColor(k.text), s.SingleLine(true), s.Ellipsis("…"))
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(k.busy))
				ui.Text(thisMachine()+" · connected").Style(s.FontSize(uiFontSize(12)), s.TextColor(k.textFaint))
			})
		})
	})
	ui.Divider()
	row := func(label, value string) {
		if value == "" {
			return
		}
		ui.Row().Style(s.Gap(12)).Children(func() {
			ui.Text(label).Style(s.FontSize(uiFontSize(12.5)), s.TextColor(k.textFaint), s.Width(78))
			ui.Text(value).Style(s.FontSize(uiFontSize(12.5)), s.TextColor(k.text), s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("…"))
		})
	}
	ui.Column().Style(s.Gap(7)).Children(func() {
		row("Model", h.Model)
		row("Chip", h.Chip)
		if h.Memory > 0 {
			row("Memory", fmt.Sprintf("%d GB", h.Memory>>30))
		}
		row("System", h.OS)
		row("User", h.User)
	})
	ui.Divider()
	sessions, running := 0, 0
	for _, t := range a.tabs {
		for _, p := range t.panes() {
			sessions++
			if !p.info.Idle && p.info.Program != "" {
				running++
			}
		}
	}
	ui.Column().Style(s.Gap(7)).Children(func() {
		row("Server", fmt.Sprintf("pid %d · up %s", a.hello.PID, roundDur(time.Since(a.hello.Started))))
		row("Sessions", fmt.Sprintf("%d open, %d running a program", sessions, running))
	})
	ui.Text("Sessions live in the server: quit FairyTerminal and they keep running, and come back as they were when it opens again.").
		Style(s.FontSize(11.5), s.TextColor(k.textFaint), s.LineHeight(1.35))
}

func roundDur(d time.Duration) string {
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// thisMachine names the machine the app runs on, as its system does.
func thisMachine() string {
	switch runtime.GOOS {
	case "darwin":
		return "This Mac"
	case "windows":
		return "This PC"
	}
	return "This computer"
}
