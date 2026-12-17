package main

import (
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

type seasonGradient struct {
	top, mid, low, bottom, tint ui.Color
}

type builtinTheme struct {
	id              string
	light, dark     *terminal.Theme
	lightBg, darkBg seasonGradient
	glass           bool
	systemAccent    bool
}

// builtinThemes 定义内置主题，每套可提供浅色和/或深色配色及渐变背景。
var builtinThemes = []builtinTheme{
	{
		id:    "glass",
		glass: true,
		light: &terminal.Theme{
			Foreground: ui.Hex("#0f1419"),
			Background: ui.Hex("#f7f9fb"),
			Cursor:     ui.Hex("#1f2937"),
			Selection:  ui.RGBA(31, 41, 55, 0.20),
			Palette: [16]ui.Color{
				ui.Hex("#1e252d"), ui.Hex("#c81e45"), ui.Hex("#0f8054"), ui.Hex("#a65f00"),
				ui.Hex("#1d5bd6"), ui.Hex("#8234c8"), ui.Hex("#007b94"), ui.Hex("#5f6b78"),
				ui.Hex("#475361"), ui.Hex("#e02854"), ui.Hex("#149965"), ui.Hex("#c47200"),
				ui.Hex("#2f6feb"), ui.Hex("#9946e6"), ui.Hex("#0094b3"), ui.Hex("#0f1419"),
			},
		},
		dark: &terminal.Theme{
			Foreground: ui.Hex("#f8fafc"),
			Background: ui.Hex("#14171d"),
			Cursor:     ui.Hex("#f8fafc"),
			Selection:  ui.RGBA(255, 255, 255, 0.24),
			Palette: [16]ui.Color{
				ui.Hex("#252a34"), ui.Hex("#ff6680"), ui.Hex("#4ce8a0"), ui.Hex("#ffd166"),
				ui.Hex("#6ba6ff"), ui.Hex("#cf8eff"), ui.Hex("#4de3f5"), ui.Hex("#dce3ec"),
				ui.Hex("#7c8798"), ui.Hex("#ff8599"), ui.Hex("#78f2ba"), ui.Hex("#ffe08c"),
				ui.Hex("#94bfff"), ui.Hex("#e0b0ff"), ui.Hex("#80efff"), ui.Hex("#ffffff"),
			},
		},
		lightBg: seasonGradient{
			top: ui.Hex("#ffffff"), mid: ui.Hex("#fafbfd"),
			low: ui.Hex("#f3f6fa"), bottom: ui.Hex("#ebf0f6"),
			tint: ui.RGBA(255, 255, 255, 0.24),
		},
		darkBg: seasonGradient{
			top: ui.Hex("#1c1f26"), mid: ui.Hex("#171a21"),
			low: ui.Hex("#13161c"), bottom: ui.Hex("#0f1218"),
			tint: ui.RGBA(255, 255, 255, 0.08),
		},
	},
	{
		id:           "adaptive",
		glass:        true,
		systemAccent: true,
		light: &terminal.Theme{
			Foreground: ui.Hex("#0f1419"),
			Background: ui.Hex("#f5f7fa"),
			Cursor:     ui.Hex("#2563eb"),
			Selection:  ui.RGBA(37, 99, 235, 0.22),
			Palette: [16]ui.Color{
				ui.Hex("#1e252d"), ui.Hex("#c81e45"), ui.Hex("#0f8054"), ui.Hex("#a65f00"),
				ui.Hex("#2563eb"), ui.Hex("#8234c8"), ui.Hex("#007b94"), ui.Hex("#5f6b78"),
				ui.Hex("#475361"), ui.Hex("#e02854"), ui.Hex("#149965"), ui.Hex("#c47200"),
				ui.Hex("#3b82f6"), ui.Hex("#9946e6"), ui.Hex("#0094b3"), ui.Hex("#0f1419"),
			},
		},
		dark: &terminal.Theme{
			Foreground: ui.Hex("#f8fafc"),
			Background: ui.Hex("#13161c"),
			Cursor:     ui.Hex("#60a5fa"),
			Selection:  ui.RGBA(96, 165, 250, 0.28),
			Palette: [16]ui.Color{
				ui.Hex("#252a34"), ui.Hex("#ff6680"), ui.Hex("#4ce8a0"), ui.Hex("#ffd166"),
				ui.Hex("#60a5fa"), ui.Hex("#cf8eff"), ui.Hex("#4de3f5"), ui.Hex("#dce3ec"),
				ui.Hex("#7c8798"), ui.Hex("#ff8599"), ui.Hex("#78f2ba"), ui.Hex("#ffe08c"),
				ui.Hex("#93c5fd"), ui.Hex("#e0b0ff"), ui.Hex("#80efff"), ui.Hex("#ffffff"),
			},
		},
		lightBg: seasonGradient{
			top: ui.Hex("#ffffff"), mid: ui.Hex("#f9fbfe"),
			low: ui.Hex("#f1f5fb"), bottom: ui.Hex("#e8eef7"),
			tint: ui.RGBA(37, 99, 235, 0.14),
		},
		darkBg: seasonGradient{
			top: ui.Hex("#1a1d26"), mid: ui.Hex("#151821"),
			low: ui.Hex("#12151d"), bottom: ui.Hex("#0e1118"),
			tint: ui.RGBA(96, 165, 250, 0.16),
		},
	},
	{
		id: "spring",
		light: &terminal.Theme{
			Foreground: ui.Hex("#33252c"),
			Background: ui.Hex("#fff8fa"),
			Cursor:     ui.Hex("#d45d87"),
			Selection:  ui.RGBA(212, 93, 135, 0.22),
			Palette: [16]ui.Color{
				ui.Hex("#47363f"), ui.Hex("#c94a6a"), ui.Hex("#3b8c66"), ui.Hex("#b97a26"),
				ui.Hex("#4a7ab5"), ui.Hex("#9c5aa0"), ui.Hex("#2f8e8c"), ui.Hex("#8a7480"),
				ui.Hex("#735d68"), ui.Hex("#de5f7f"), ui.Hex("#48a478"), ui.Hex("#d18e34"),
				ui.Hex("#5c8ec9"), ui.Hex("#b36db8"), ui.Hex("#3ea6a4"), ui.Hex("#33252c"),
			},
		},
		dark: &terminal.Theme{
			Foreground: ui.Hex("#f4e6ec"),
			Background: ui.Hex("#1e161d"),
			Cursor:     ui.Hex("#f48fb1"),
			Selection:  ui.RGBA(244, 143, 177, 0.28),
			Palette: [16]ui.Color{
				ui.Hex("#362833"), ui.Hex("#f27b9b"), ui.Hex("#7bd4a8"), ui.Hex("#f0c27b"),
				ui.Hex("#8cb4f5"), ui.Hex("#d79ce8"), ui.Hex("#72d2cc"), ui.Hex("#d4c0c9"),
				ui.Hex("#6d5766"), ui.Hex("#ff96b2"), ui.Hex("#95e3bc"), ui.Hex("#fad496"),
				ui.Hex("#a6c7ff"), ui.Hex("#e5b5f2"), ui.Hex("#8fe3dd"), ui.Hex("#fff5f9"),
			},
		},
		lightBg: seasonGradient{
			top: ui.Hex("#fff5f8"), mid: ui.Hex("#fce7ef"),
			low: ui.Hex("#f3f5ee"), bottom: ui.Hex("#e6f5ec"),
			tint: ui.RGBA(236, 152, 184, 0.22),
		},
		darkBg: seasonGradient{
			top: ui.Hex("#271b25"), mid: ui.Hex("#231822"),
			low: ui.Hex("#1e1d23"), bottom: ui.Hex("#182422"),
			tint: ui.RGBA(219, 112, 147, 0.16),
		},
	},
	{
		id: "summer",
		light: &terminal.Theme{
			Foreground: ui.Hex("#1b2e3a"),
			Background: ui.Hex("#f4fbff"),
			Cursor:     ui.Hex("#0284c7"),
			Selection:  ui.RGBA(2, 132, 199, 0.22),
			Palette: [16]ui.Color{
				ui.Hex("#2c4454"), ui.Hex("#d65353"), ui.Hex("#1f9468"), ui.Hex("#b87d14"),
				ui.Hex("#1877b8"), ui.Hex("#7b5cc4"), ui.Hex("#0e8f9c"), ui.Hex("#6a8291"),
				ui.Hex("#506b7c"), ui.Hex("#eb6767"), ui.Hex("#29ad7c"), ui.Hex("#cf9221"),
				ui.Hex("#2b8fd1"), ui.Hex("#9274db"), ui.Hex("#18a6b5"), ui.Hex("#1b2e3a"),
			},
		},
		dark: &terminal.Theme{
			Foreground: ui.Hex("#e2f2fa"),
			Background: ui.Hex("#101d28"),
			Cursor:     ui.Hex("#38bdf8"),
			Selection:  ui.RGBA(56, 189, 248, 0.28),
			Palette: [16]ui.Color{
				ui.Hex("#203344"), ui.Hex("#fb7185"), ui.Hex("#4ade80"), ui.Hex("#fbbf24"),
				ui.Hex("#38bdf8"), ui.Hex("#a78bfa"), ui.Hex("#2dd4bf"), ui.Hex("#b8d2e0"),
				ui.Hex("#4f6a7d"), ui.Hex("#fda4af"), ui.Hex("#86efac"), ui.Hex("#fcd34d"),
				ui.Hex("#7dd3fc"), ui.Hex("#c4b5fd"), ui.Hex("#5eead4"), ui.Hex("#f0faff"),
			},
		},
		lightBg: seasonGradient{
			top: ui.Hex("#eff9ff"), mid: ui.Hex("#def2fd"),
			low: ui.Hex("#dff6f6"), bottom: ui.Hex("#e3faef"),
			tint: ui.RGBA(56, 189, 248, 0.18),
		},
		darkBg: seasonGradient{
			top: ui.Hex("#132536"), mid: ui.Hex("#112130"),
			low: ui.Hex("#10262e"), bottom: ui.Hex("#0f2a2a"),
			tint: ui.RGBA(45, 212, 191, 0.15),
		},
	},
	{
		id: "autumn",
		light: &terminal.Theme{
			Foreground: ui.Hex("#36261b"),
			Background: ui.Hex("#fffaf2"),
			Cursor:     ui.Hex("#c85a17"),
			Selection:  ui.RGBA(200, 90, 23, 0.22),
			Palette: [16]ui.Color{
				ui.Hex("#4d382a"), ui.Hex("#c2412d"), ui.Hex("#4f7d3a"), ui.Hex("#b46e18"),
				ui.Hex("#3d6d8f"), ui.Hex("#8d4f7a"), ui.Hex("#397f73"), ui.Hex("#8a7566"),
				ui.Hex("#735e4f"), ui.Hex("#d95641"), ui.Hex("#63944c"), ui.Hex("#cc8227"),
				ui.Hex("#5083a8"), ui.Hex("#a66391"), ui.Hex("#4a9689"), ui.Hex("#36261b"),
			},
		},
		dark: &terminal.Theme{
			Foreground: ui.Hex("#f6e8d8"),
			Background: ui.Hex("#211813"),
			Cursor:     ui.Hex("#f59e0b"),
			Selection:  ui.RGBA(245, 158, 11, 0.28),
			Palette: [16]ui.Color{
				ui.Hex("#382921"), ui.Hex("#f0715b"), ui.Hex("#9ec270"), ui.Hex("#f5b856"),
				ui.Hex("#78a8cc"), ui.Hex("#cf8cb8"), ui.Hex("#74bdb0"), ui.Hex("#d4c0ae"),
				ui.Hex("#6e5749"), ui.Hex("#ff8b78"), ui.Hex("#b5d689"), ui.Hex("#ffd07a"),
				ui.Hex("#94c0e0"), ui.Hex("#e0a6cc"), ui.Hex("#8fd4c7"), ui.Hex("#fff7ed"),
			},
		},
		lightBg: seasonGradient{
			top: ui.Hex("#fff8ee"), mid: ui.Hex("#fcecd6"),
			low: ui.Hex("#fae4cc"), bottom: ui.Hex("#f7d9c4"),
			tint: ui.RGBA(234, 138, 66, 0.18),
		},
		darkBg: seasonGradient{
			top: ui.Hex("#2b1e17"), mid: ui.Hex("#261a14"),
			low: ui.Hex("#291e15"), bottom: ui.Hex("#231c14"),
			tint: ui.RGBA(217, 119, 6, 0.16),
		},
	},
	{
		id: "winter",
		light: &terminal.Theme{
			Foreground: ui.Hex("#1f2937"),
			Background: ui.Hex("#f8fafe"),
			Cursor:     ui.Hex("#4f6bed"),
			Selection:  ui.RGBA(79, 107, 237, 0.2),
			Palette: [16]ui.Color{
				ui.Hex("#334155"), ui.Hex("#c44558"), ui.Hex("#2f856d"), ui.Hex("#a67526"),
				ui.Hex("#3f62c9"), ui.Hex("#7658b8"), ui.Hex("#2b7f9e"), ui.Hex("#748296"),
				ui.Hex("#5b697d"), ui.Hex("#db5a6d"), ui.Hex("#3c9c81"), ui.Hex("#bf8b37"),
				ui.Hex("#5478de"), ui.Hex("#8d6fd1"), ui.Hex("#3c96b8"), ui.Hex("#1f2937"),
			},
		},
		dark: &terminal.Theme{
			Foreground: ui.Hex("#e5ecf6"),
			Background: ui.Hex("#121722"),
			Cursor:     ui.Hex("#818cf8"),
			Selection:  ui.RGBA(129, 140, 248, 0.28),
			Palette: [16]ui.Color{
				ui.Hex("#232c3d"), ui.Hex("#f2798f"), ui.Hex("#6ed4b4"), ui.Hex("#ebc178"),
				ui.Hex("#7ea4f8"), ui.Hex("#b399f7"), ui.Hex("#6fd0e8"), ui.Hex("#c2cee0"),
				ui.Hex("#586780"), ui.Hex("#ff96a9"), ui.Hex("#8ce6ca"), ui.Hex("#fad594"),
				ui.Hex("#9bbafa"), ui.Hex("#c8b3ff"), ui.Hex("#8ee0f5"), ui.Hex("#f5f9ff"),
			},
		},
		lightBg: seasonGradient{
			top: ui.Hex("#f5f8fd"), mid: ui.Hex("#eaf1fa"),
			low: ui.Hex("#e8eef8"), bottom: ui.Hex("#ececf9"),
			tint: ui.RGBA(129, 140, 248, 0.16),
		},
		darkBg: seasonGradient{
			top: ui.Hex("#161d2e"), mid: ui.Hex("#141a29"),
			low: ui.Hex("#152030"), bottom: ui.Hex("#13242e"),
			tint: ui.RGBA(129, 140, 248, 0.16),
		},
	},
	{
		id: "prism",
		light: &terminal.Theme{
			Foreground: ui.Hex("#241436"),
			Background: ui.Hex("#f7e8ff"),
			Cursor:     ui.Hex("#ff0080"),
			Selection:  ui.RGBA(217, 70, 239, 0.28),
			Palette: [16]ui.Color{
				ui.Hex("#3a2254"), ui.Hex("#e6196b"), ui.Hex("#009e73"), ui.Hex("#b86200"),
				ui.Hex("#6344ff"), ui.Hex("#c81ee6"), ui.Hex("#0094bf"), ui.Hex("#786094"),
				ui.Hex("#684e85"), ui.Hex("#ff2e82"), ui.Hex("#00b88a"), ui.Hex("#d67800"),
				ui.Hex("#7c62ff"), ui.Hex("#df3dff"), ui.Hex("#00b4d8"), ui.Hex("#241436"),
			},
		},
		dark: &terminal.Theme{
			Foreground: ui.Hex("#f5ecff"),
			Background: ui.Hex("#1e142d"),
			Cursor:     ui.Hex("#ff4da6"),
			Selection:  ui.RGBA(217, 70, 239, 0.32),
			Palette: [16]ui.Color{
				ui.Hex("#35234d"), ui.Hex("#ff4d94"), ui.Hex("#38f2b0"), ui.Hex("#ffd166"),
				ui.Hex("#6b8cff"), ui.Hex("#e066ff"), ui.Hex("#33e6ff"), ui.Hex("#d4c2eb"),
				ui.Hex("#755c99"), ui.Hex("#ff75ad"), ui.Hex("#6effca"), ui.Hex("#ffe08f"),
				ui.Hex("#94adff"), ui.Hex("#eb94ff"), ui.Hex("#75f0ff"), ui.Hex("#ffffff"),
			},
		},
		lightBg: seasonGradient{
			top: ui.Hex("#ffc2e2"), mid: ui.Hex("#f0b8ff"),
			low: ui.Hex("#cfc4ff"), bottom: ui.Hex("#a8f0ff"),
			tint: ui.RGBA(0, 229, 255, 0.34),
		},
		darkBg: seasonGradient{
			top: ui.Hex("#3b1636"), mid: ui.Hex("#2c1742"),
			low: ui.Hex("#1e1c4a"), bottom: ui.Hex("#103048"),
			tint: ui.RGBA(0, 229, 255, 0.28),
		},
	},
}

func findBuiltinTheme(name string) *builtinTheme {
	for i := range builtinThemes {
		if builtinThemes[i].id == name {
			return &builtinThemes[i]
		}
	}
	return nil
}

func (b *builtinTheme) terminalTheme(mode themeMode) *terminal.Theme {
	base := b.light
	if mode == darkMode {
		base = b.dark
	}
	if base == nil || !b.systemAccent {
		return base
	}
	accent, ok := systemAccentColor()
	if !ok {
		return base
	}
	cloned := *base
	cloned.Cursor = accent
	if mode == darkMode {
		cloned.Selection = accent.Alpha(0.30)
	} else {
		cloned.Selection = accent.Alpha(0.22)
	}
	return &cloned
}

func (b *builtinTheme) gradient(mode themeMode) seasonGradient {
	if mode == darkMode {
		return b.darkBg
	}
	return b.lightBg
}
