package main

import (
	_ "embed"
	"math"
	"runtime"

	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// colors are the app's own, in light and dark windows.
type colors struct {
	// The window's background: a gradient from top through mid to bottom,
	// and a tint toward the right.
	bgTop, bgMid, bgLow, bgBottom, bgTint s.Color

	card, cardFocused, cardBorder, cardBorderFocused s.Color
	shadow, shadowFocused                            s.Color

	text, textMuted, textFaint, iconMuted s.Color
	hover, pressed                        s.Color

	track, trackBorder, tabActive, tabSep s.Color
	tileRim                               s.Color

	busy, attention, exited s.Color

	panel, panelBorder, panelSel, backdrop s.Color
	settingsBackground, settingsSidebar    s.Color
}

// 浅色默认主题：冷雾冰灰素颜配色。
var lightColors = colors{
	bgTop:    s.Hex("#f5f8fb"),
	bgMid:    s.Hex("#e9eff5"),
	bgLow:    s.Hex("#dee6ef"),
	bgBottom: s.Hex("#d4dfe9"),
	bgTint:   s.RGBA(148, 174, 202, 0.22),

	card:              s.RGBA(239, 243, 247, 0.50),
	cardFocused:       s.RGBA(239, 243, 247, 0.74),
	cardBorder:        s.RGBA(31, 38, 46, 0.16),
	cardBorderFocused: s.RGBA(69, 107, 150, 0.68),
	shadow:            s.RGBA(31, 38, 46, 0.07),
	shadowFocused:     s.RGBA(31, 38, 46, 0.12),

	text:      s.Hex("#1f262e"),
	textMuted: s.Hex("#55606d"),
	textFaint: s.Hex("#7a8592"),
	iconMuted: s.Hex("#647180"),
	hover:     s.RGBA(31, 38, 46, 0.06),
	pressed:   s.RGBA(31, 38, 46, 0.12),

	track:       s.RGBA(239, 243, 247, 0.68),
	trackBorder: s.RGBA(31, 38, 46, 0.14),
	tabActive:   s.RGBA(245, 248, 251, 0.96),
	tabSep:      s.RGBA(31, 38, 46, 0.14),
	tileRim:     s.RGBA(245, 248, 251, 0.92),

	busy:      s.Hex("#387d6b"),
	attention: s.Hex("#967438"),
	exited:    s.Hex("#7c8896"),

	panel:       s.RGBA(242, 246, 250, 0.97),
	panelBorder: s.RGBA(31, 38, 46, 0.10),
	panelSel:    s.RGBA(69, 107, 150, 0.14),
	backdrop:    s.RGBA(31, 38, 46, 0.06),

	settingsBackground: s.Hex("#eff3f7"),
	settingsSidebar:    s.Hex("#e5ebf2"),
}

// 深色默认主题取自 ELY 的 Dracula 配色。
var darkColors = colors{
	bgTop:    s.Hex("#2d2f3e"),
	bgMid:    s.Hex("#282a36"),
	bgLow:    s.Hex("#242631"),
	bgBottom: s.Hex("#21222c"),

	card:              s.RGBA(33, 34, 44, 0.4),
	cardFocused:       s.RGBA(68, 71, 90, 0.5),
	cardBorder:        s.RGBA(248, 248, 242, 0.06),
	cardBorderFocused: s.RGBA(189, 147, 249, 0.5),
	shadow:            s.RGBA(0, 0, 0, 0.25),
	shadowFocused:     s.RGBA(0, 0, 0, 0.4),

	text:      s.Hex("#f8f8f2"),
	textMuted: s.Hex("#b9bac6"),
	textFaint: s.Hex("#8a8c9e"),
	iconMuted: s.Hex("#9a9cae"),
	hover:     s.RGBA(248, 248, 242, 0.08),
	pressed:   s.RGBA(248, 248, 242, 0.14),

	track:       s.RGBA(33, 34, 44, 0.45),
	trackBorder: s.RGBA(248, 248, 242, 0.07),
	tabActive:   s.RGBA(68, 71, 90, 0.75),
	tabSep:      s.RGBA(248, 248, 242, 0.14),
	tileRim:     s.RGBA(248, 248, 242, 0.18),

	busy:      s.Hex("#50fa7b"),
	attention: s.Hex("#f1fa8c"),
	exited:    s.Hex("#6272a4"),

	panel:       s.RGBA(33, 34, 44, 0.97),
	panelBorder: s.RGBA(248, 248, 242, 0.1),
	panelSel:    s.RGBA(189, 147, 249, 0.2),
	backdrop:    s.RGBA(0, 0, 0, 0.22),

	settingsBackground: s.Hex("#21222c"),
	settingsSidebar:    s.Hex("#2d2f3e"),
}

func appearanceMode(dark bool) themeMode {
	if dark {
		return darkMode
	}
	return lightMode
}

// uiFontSize scales a text size, authored at the default interface size,
// by the configured interface size.
func uiFontSize(size float32) float32 {
	return size * interfaceSizeValue() / defaultInterfaceSize()
}

// applyWindowTheme 用同一套终端配色绘制窗口和原生控件。
func applyWindowTheme() *colors {
	c := ui.Current()
	light, l := windowTheme(lightMode, ui.LightTheme())
	dark, d := windowTheme(darkMode, ui.DarkTheme())
	c.SetThemes(l, d)
	isDark := c.Theme().Dark
	syncNativeTheme(isDark)
	if isDark {
		return dark
	}
	return light
}

func windowTheme(mode themeMode, current *ui.Theme) (*colors, *ui.Theme) {
	stock := &lightColors
	if mode == darkMode {
		stock = &darkColors
	}
	theme := selectedTermThemes[mode]
	if theme == nil {
		// 默认主题也确保控件文字与背景明暗一致，避免与终端/系统主题脱节。
		widgets := *current
		widgets.Dark = mode == darkMode
		widgets.FontSize = interfaceSizeValue()
		if mode == darkMode {
			widgets.Text = darkColors.text
			widgets.TextMuted = darkColors.textMuted
		} else {
			widgets.Text = lightColors.text
			widgets.TextMuted = lightColors.textMuted
		}
		return stock, &widgets
	}

	bg, fg := theme.Background, theme.Foreground
	if bg.A == 0 {
		bg = stock.bgMid
	}
	if fg.A == 0 {
		fg = contrastingInk(bg)
	}
	builtin := findBuiltinTheme(prefs.themeName(mode))
	accent := theme.Palette[4]
	if builtin != nil && builtin.systemAccent {
		if sysAccent, ok := systemAccentColor(); ok {
			accent = sysAccent
		}
	}
	if accent.A == 0 || colorContrast(accent, bg) < 3 {
		accent = accent.Mix(fg, 0.6)
	}
	if accent.A == 0 || colorContrast(accent, bg) < 3 {
		accent = fg
	}
	selection := theme.Selection
	if builtin != nil && builtin.systemAccent {
		if mode == darkMode {
			selection = accent.Alpha(0.30)
		} else {
			selection = accent.Alpha(0.22)
		}
	}
	if selection.A == 0 {
		selection = accent
	}
	muted := fg.Mix(bg, 0.23)
	faint := fg.Mix(bg, 0.37)
	border := fg.Alpha(0.22)
	surface := bg.Mix(fg, 0.07)
	if colorContrast(fg, surface) < 3 {
		fg = contrastingInk(surface)
		muted = fg.Mix(bg, 0.23)
		faint = fg.Mix(bg, 0.37)
	}
	highlight := bg.Mix(accent, 0.18)
	pressed := bg.Mix(accent, 0.26)

	widgets := *current
	widgets.Dark = mode == darkMode
	widgets.FontSize = interfaceSizeValue()
	widgets.Background = bg
	widgets.Surface, widgets.SurfaceHover, widgets.SurfacePressed = surface, highlight, pressed
	widgets.Text, widgets.TextMuted, widgets.Border = fg, muted, border
	widgets.Accent, widgets.AccentHover, widgets.AccentPressed = accent, accent.Mix(bg, 0.08), accent.Mix(bg, 0.15)
	widgets.AccentText = contrastingInk(accent)
	widgets.Selection, widgets.Focus = selection.Alpha(0.38), accent
	widgets.Inverse, widgets.InverseText, widgets.Scrollbar = fg, bg, faint.Alpha(0.65)
	widgets.Danger, widgets.Warning, widgets.Success = theme.Palette[1], theme.Palette[3], theme.Palette[2]

	bgTop, bgMid, bgLow, bgBottom, bgTint := bg.Mix(fg, 0.08), bg, bg.Mix(accent, 0.08), bg.Mix(accent, 0.16), accent.Alpha(0.09)
	if builtin != nil && builtin.terminalTheme(mode) != nil {
		g := builtin.gradient(mode)
		bgTop, bgMid, bgLow, bgBottom, bgTint = g.top, g.mid, g.low, g.bottom, g.tint
		if builtin.systemAccent {
			if mode == darkMode {
				bgTint = accent.Alpha(0.18)
			} else {
				bgTint = accent.Alpha(0.14)
			}
		}
	}

	card, cardFocused := bg.Alpha(0.5), bg.Alpha(0.74)
	cardBorder, cardBorderFocused := border, accent.Alpha(0.68)
	track, trackBorder, tabActive := surface.Alpha(0.85), border, highlight
	if builtin != nil && builtin.glass {
		spec := glassSurfaceFor(runtime.GOOS, mode)
		bgTop, bgMid = bgTop.Alpha(spec.bgAlpha), bgMid.Alpha(spec.bgAlpha)
		bgLow, bgBottom = bgLow.Alpha(spec.bgAlpha), bgBottom.Alpha(spec.bgAlpha)
		card, cardFocused = spec.cardBase.Alpha(spec.cardAlpha), spec.cardFocusedBase.Alpha(spec.cardFocusedAlpha)
		cardBorder, cardBorderFocused = spec.borderBase.Alpha(spec.borderAlpha), spec.borderBase.Alpha(spec.borderFocusedAlpha)
		tabActive = spec.tabActive
		if builtin.systemAccent {
			if mode == darkMode {
				cardBorderFocused = accent.Alpha(0.75)
				tabActive = accent.Alpha(0.24)
			} else {
				cardBorderFocused = accent.Alpha(0.78)
				tabActive = accent.Alpha(0.18)
			}
		}
		track, trackBorder = card, cardBorder
	}

	return &colors{
		bgTop: bgTop, bgMid: bgMid, bgLow: bgLow,
		bgBottom: bgBottom, bgTint: bgTint,

		card: card, cardFocused: cardFocused,
		cardBorder: cardBorder, cardBorderFocused: cardBorderFocused,
		shadow: stock.shadow, shadowFocused: stock.shadowFocused,

		text: fg, textMuted: muted, textFaint: faint, iconMuted: muted,
		hover: fg.Alpha(0.08), pressed: fg.Alpha(0.16),

		track: track, trackBorder: trackBorder, tabActive: tabActive,
		tabSep: border, tileRim: bg.Mix(fg, 0.14),

		busy: widgets.Success, attention: widgets.Warning, exited: faint,
		panel: surface, panelBorder: border, panelSel: highlight, backdrop: stock.backdrop,
		settingsBackground: bg, settingsSidebar: surface,
	}, &widgets
}

type glassSurfaceSpec struct {
	bgAlpha                         float32
	cardBase, cardFocusedBase       s.Color
	cardAlpha, cardFocusedAlpha     float32
	borderBase                      s.Color
	borderAlpha, borderFocusedAlpha float32
	tabActive                       s.Color
}

// glassSurfaceFor 按平台返回高透主题的材质降级参数：
// macOS 使用原生高斯模糊配合液态玻璃高透；
// Windows 降级为加厚亚克力磨砂，防止模糊偏淡或关闭模糊时漏底看不清文字；
// Linux 缺少窗口级毛玻璃模糊，默认采用干净的雾面实底，完全由用户手动调节不透明度。
func glassSurfaceFor(goos string, mode themeMode) glassSurfaceSpec {
	white := s.RGBA(255, 255, 255, 1)
	ink := s.RGBA(15, 20, 25, 1)
	darkCard := s.RGBA(18, 20, 26, 1)
	darkCardFocused := s.RGBA(24, 27, 34, 1)

	switch goos {
	case "darwin":
		if mode == darkMode {
			return glassSurfaceSpec{
				bgAlpha: 0.36, cardBase: darkCard, cardFocusedBase: darkCardFocused,
				cardAlpha: 0.22, cardFocusedAlpha: 0.42,
				borderBase: white, borderAlpha: 0.16, borderFocusedAlpha: 0.44,
				tabActive: s.RGBA(255, 255, 255, 0.16),
			}
		}
		return glassSurfaceSpec{
			bgAlpha: 0.28, cardBase: white, cardFocusedBase: white,
			cardAlpha: 0.16, cardFocusedAlpha: 0.34,
			borderBase: white, borderAlpha: 0.52, borderFocusedAlpha: 0.92,
			tabActive: s.RGBA(255, 255, 255, 0.62),
		}
	case "windows":
		if mode == darkMode {
			return glassSurfaceSpec{
				bgAlpha: 0.74, cardBase: darkCard, cardFocusedBase: darkCardFocused,
				cardAlpha: 0.60, cardFocusedAlpha: 0.78,
				borderBase: white, borderAlpha: 0.16, borderFocusedAlpha: 0.40,
				tabActive: s.RGBA(255, 255, 255, 0.14),
			}
		}
		return glassSurfaceSpec{
			bgAlpha: 0.70, cardBase: white, cardFocusedBase: white,
			cardAlpha: 0.56, cardFocusedAlpha: 0.74,
			borderBase: ink, borderAlpha: 0.14, borderFocusedAlpha: 0.34,
			tabActive: s.RGBA(255, 255, 255, 0.85),
		}
	default:
		if mode == darkMode {
			return glassSurfaceSpec{
				bgAlpha: 1, cardBase: darkCard, cardFocusedBase: darkCardFocused,
				cardAlpha: 0.78, cardFocusedAlpha: 0.92,
				borderBase: white, borderAlpha: 0.14, borderFocusedAlpha: 0.34,
				tabActive: s.RGBA(255, 255, 255, 0.14),
			}
		}
		return glassSurfaceSpec{
			bgAlpha: 1, cardBase: white, cardFocusedBase: white,
			cardAlpha: 0.78, cardFocusedAlpha: 0.92,
			borderBase: ink, borderAlpha: 0.14, borderFocusedAlpha: 0.32,
			tabActive: s.RGBA(255, 255, 255, 0.92),
		}
	}
}

func luminance(c s.Color) float64 {
	linear := func(channel uint8) float64 {
		value := float64(channel) / 255
		if value <= 0.04045 {
			return value / 12.92
		}
		return math.Pow((value+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(c.R) + 0.7152*linear(c.G) + 0.0722*linear(c.B)
}

func colorContrast(a, b s.Color) float64 {
	light, dark := luminance(a), luminance(b)
	return (max(light, dark) + 0.05) / (min(light, dark) + 0.05)
}

func contrastingInk(bg s.Color) s.Color {
	if luminance(bg) > 0.179 {
		return s.Hex("#000000")
	}
	return s.Hex("#ffffff")
}

// paintBackground 画窗口背景；按设置的不透明度绘制，低于 1 时桌面的内容会透出来。
func paintBackground(p *ui.Painter, r ui.Rect, k *colors) {
	o := opacity()
	top, mid, low, bottom, tint := k.bgTop.Alpha(o), k.bgMid.Alpha(o), k.bgLow.Alpha(o), k.bgBottom.Alpha(o), k.bgTint.Alpha(o)
	// 渐变段共用边界，避免半透明颜色在接缝处叠加；使用 Oklab 让四季渐变过渡更自然。
	y1, y2 := r.H*0.38, r.H*0.70
	p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: y1}, ui.LinearGradient{From: top, To: mid, Angle: 180, Oklab: true}, 0)
	p.FillGradient(ui.Rect{X: r.X, Y: r.Y + y1, W: r.W, H: y2 - y1}, ui.LinearGradient{From: mid, To: low, Angle: 180, Oklab: true}, 0)
	p.FillGradient(ui.Rect{X: r.X, Y: r.Y + y2, W: r.W, H: r.H - y2}, ui.LinearGradient{From: low, To: bottom, Angle: 180, Oklab: true}, 0)
	clear := tint
	clear.A = 0
	p.FillGradient(r, ui.LinearGradient{From: clear, To: tint, Angle: 90, Start: 0.35, End: 1, Oklab: true}, 0)
}

//go:embed assets/fonts/JetBrainsMono-Regular.ttf
var fontRegular []byte

//go:embed assets/fonts/JetBrainsMono-Bold.ttf
var fontBold []byte

//go:embed assets/fonts/JetBrainsMono-Italic.ttf
var fontItalic []byte

//go:embed assets/fonts/JetBrainsMono-BoldItalic.ttf
var fontBoldItalic []byte

func registerFonts() {
	for _, f := range [][]byte{fontRegular, fontBold, fontItalic, fontBoldItalic} {
		ui.RegisterFont(f, "JetBrains Mono")
	}
}

var termFont = terminal.Font{Family: defaultFontFamily, Size: defaultFontSize, LineHeight: 1}

// 浅色默认终端主题：冷雾冰灰素颜配色。
var lightTerm = &terminal.Theme{
	Foreground: s.Hex("#1f262e"),
	Background: s.Hex("#eff3f7"),
	Cursor:     s.Hex("#4f5f70"),
	Selection:  s.RGBA(92, 116, 145, 0.22),
	Palette: [16]s.Color{
		s.Hex("#2f3945"), s.Hex("#b04c5c"), s.Hex("#387d6b"), s.Hex("#967438"),
		s.Hex("#456b96"), s.Hex("#765c8c"), s.Hex("#337d8c"), s.Hex("#7c8896"),
		s.Hex("#647180"), s.Hex("#c45e6f"), s.Hex("#48917e"), s.Hex("#ad8847"),
		s.Hex("#5880ad"), s.Hex("#8a6fa1"), s.Hex("#4391a1"), s.Hex("#1f262e"),
	},
}

// 深色默认终端主题：ELY 的 Dracula 配色。
var darkTerm = &terminal.Theme{
	Foreground:    s.Hex("#f8f8f2"),
	Background:    s.Hex("#282a36"),
	Cursor:        s.Hex("#f8f8f2"),
	CursorText:    s.Hex("#282a36"),
	Selection:     s.Hex("#44475a"),
	SelectionText: s.Hex("#ffffff"),
	Palette: [16]s.Color{
		s.Hex("#21222c"), s.Hex("#ff5555"), s.Hex("#50fa7b"), s.Hex("#f1fa8c"),
		s.Hex("#bd93f9"), s.Hex("#ff79c6"), s.Hex("#8be9fd"), s.Hex("#f8f8f2"),
		s.Hex("#6272a4"), s.Hex("#ff6e6e"), s.Hex("#69ff94"), s.Hex("#ffffa5"),
		s.Hex("#d6acff"), s.Hex("#ff92df"), s.Hex("#a4ffff"), s.Hex("#ffffff"),
	},
}
