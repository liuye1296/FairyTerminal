package main

import (
	"github.com/egoist/mygo/plugins/terminal"
	s "github.com/egoist/mygo/style"
)

type seasonGradient struct {
	top, mid, low, bottom, tint s.Color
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
			Foreground: s.Hex("#0f1419"),
			Background: s.Hex("#f7f9fb"),
			Cursor:     s.Hex("#1f2937"),
			Selection:  s.RGBA(31, 41, 55, 0.20),
			Palette: [16]s.Color{
				s.Hex("#1e252d"), s.Hex("#c81e45"), s.Hex("#0f8054"), s.Hex("#a65f00"),
				s.Hex("#1d5bd6"), s.Hex("#8234c8"), s.Hex("#007b94"), s.Hex("#5f6b78"),
				s.Hex("#475361"), s.Hex("#e02854"), s.Hex("#149965"), s.Hex("#c47200"),
				s.Hex("#2f6feb"), s.Hex("#9946e6"), s.Hex("#0094b3"), s.Hex("#0f1419"),
			},
		},
		dark: &terminal.Theme{
			Foreground: s.Hex("#f8fafc"),
			Background: s.Hex("#14171d"),
			Cursor:     s.Hex("#f8fafc"),
			Selection:  s.RGBA(255, 255, 255, 0.24),
			Palette: [16]s.Color{
				s.Hex("#252a34"), s.Hex("#ff6680"), s.Hex("#4ce8a0"), s.Hex("#ffd166"),
				s.Hex("#6ba6ff"), s.Hex("#cf8eff"), s.Hex("#4de3f5"), s.Hex("#dce3ec"),
				s.Hex("#7c8798"), s.Hex("#ff8599"), s.Hex("#78f2ba"), s.Hex("#ffe08c"),
				s.Hex("#94bfff"), s.Hex("#e0b0ff"), s.Hex("#80efff"), s.Hex("#ffffff"),
			},
		},
		lightBg: seasonGradient{
			top: s.Hex("#ffffff"), mid: s.Hex("#fafbfd"),
			low: s.Hex("#f3f6fa"), bottom: s.Hex("#ebf0f6"),
			tint: s.RGBA(255, 255, 255, 0.24),
		},
		darkBg: seasonGradient{
			top: s.Hex("#1c1f26"), mid: s.Hex("#171a21"),
			low: s.Hex("#13161c"), bottom: s.Hex("#0f1218"),
			tint: s.RGBA(255, 255, 255, 0.08),
		},
	},
	{
		id:           "adaptive",
		glass:        true,
		systemAccent: true,
		light: &terminal.Theme{
			Foreground: s.Hex("#0f1419"),
			Background: s.Hex("#f5f7fa"),
			Cursor:     s.Hex("#2563eb"),
			Selection:  s.RGBA(37, 99, 235, 0.22),
			Palette: [16]s.Color{
				s.Hex("#1e252d"), s.Hex("#c81e45"), s.Hex("#0f8054"), s.Hex("#a65f00"),
				s.Hex("#2563eb"), s.Hex("#8234c8"), s.Hex("#007b94"), s.Hex("#5f6b78"),
				s.Hex("#475361"), s.Hex("#e02854"), s.Hex("#149965"), s.Hex("#c47200"),
				s.Hex("#3b82f6"), s.Hex("#9946e6"), s.Hex("#0094b3"), s.Hex("#0f1419"),
			},
		},
		dark: &terminal.Theme{
			Foreground: s.Hex("#f8fafc"),
			Background: s.Hex("#13161c"),
			Cursor:     s.Hex("#60a5fa"),
			Selection:  s.RGBA(96, 165, 250, 0.28),
			Palette: [16]s.Color{
				s.Hex("#252a34"), s.Hex("#ff6680"), s.Hex("#4ce8a0"), s.Hex("#ffd166"),
				s.Hex("#60a5fa"), s.Hex("#cf8eff"), s.Hex("#4de3f5"), s.Hex("#dce3ec"),
				s.Hex("#7c8798"), s.Hex("#ff8599"), s.Hex("#78f2ba"), s.Hex("#ffe08c"),
				s.Hex("#93c5fd"), s.Hex("#e0b0ff"), s.Hex("#80efff"), s.Hex("#ffffff"),
			},
		},
		lightBg: seasonGradient{
			top: s.Hex("#ffffff"), mid: s.Hex("#f9fbfe"),
			low: s.Hex("#f1f5fb"), bottom: s.Hex("#e8eef7"),
			tint: s.RGBA(37, 99, 235, 0.14),
		},
		darkBg: seasonGradient{
			top: s.Hex("#1a1d26"), mid: s.Hex("#151821"),
			low: s.Hex("#12151d"), bottom: s.Hex("#0e1118"),
			tint: s.RGBA(96, 165, 250, 0.16),
		},
	},
	{
		id: "spring",
		light: &terminal.Theme{
			Foreground: s.Hex("#33252c"),
			Background: s.Hex("#fff8fa"),
			Cursor:     s.Hex("#d45d87"),
			Selection:  s.RGBA(212, 93, 135, 0.22),
			Palette: [16]s.Color{
				s.Hex("#47363f"), s.Hex("#c94a6a"), s.Hex("#3b8c66"), s.Hex("#b97a26"),
				s.Hex("#4a7ab5"), s.Hex("#9c5aa0"), s.Hex("#2f8e8c"), s.Hex("#8a7480"),
				s.Hex("#735d68"), s.Hex("#de5f7f"), s.Hex("#48a478"), s.Hex("#d18e34"),
				s.Hex("#5c8ec9"), s.Hex("#b36db8"), s.Hex("#3ea6a4"), s.Hex("#33252c"),
			},
		},
		dark: &terminal.Theme{
			Foreground: s.Hex("#f4e6ec"),
			Background: s.Hex("#1e161d"),
			Cursor:     s.Hex("#f48fb1"),
			Selection:  s.RGBA(244, 143, 177, 0.28),
			Palette: [16]s.Color{
				s.Hex("#362833"), s.Hex("#f27b9b"), s.Hex("#7bd4a8"), s.Hex("#f0c27b"),
				s.Hex("#8cb4f5"), s.Hex("#d79ce8"), s.Hex("#72d2cc"), s.Hex("#d4c0c9"),
				s.Hex("#6d5766"), s.Hex("#ff96b2"), s.Hex("#95e3bc"), s.Hex("#fad496"),
				s.Hex("#a6c7ff"), s.Hex("#e5b5f2"), s.Hex("#8fe3dd"), s.Hex("#fff5f9"),
			},
		},
		lightBg: seasonGradient{
			top: s.Hex("#fff5f8"), mid: s.Hex("#fce7ef"),
			low: s.Hex("#f3f5ee"), bottom: s.Hex("#e6f5ec"),
			tint: s.RGBA(236, 152, 184, 0.22),
		},
		darkBg: seasonGradient{
			top: s.Hex("#271b25"), mid: s.Hex("#231822"),
			low: s.Hex("#1e1d23"), bottom: s.Hex("#182422"),
			tint: s.RGBA(219, 112, 147, 0.16),
		},
	},
	{
		id: "summer",
		light: &terminal.Theme{
			Foreground: s.Hex("#1b2e3a"),
			Background: s.Hex("#f4fbff"),
			Cursor:     s.Hex("#0284c7"),
			Selection:  s.RGBA(2, 132, 199, 0.22),
			Palette: [16]s.Color{
				s.Hex("#2c4454"), s.Hex("#d65353"), s.Hex("#1f9468"), s.Hex("#b87d14"),
				s.Hex("#1877b8"), s.Hex("#7b5cc4"), s.Hex("#0e8f9c"), s.Hex("#6a8291"),
				s.Hex("#506b7c"), s.Hex("#eb6767"), s.Hex("#29ad7c"), s.Hex("#cf9221"),
				s.Hex("#2b8fd1"), s.Hex("#9274db"), s.Hex("#18a6b5"), s.Hex("#1b2e3a"),
			},
		},
		dark: &terminal.Theme{
			Foreground: s.Hex("#e2f2fa"),
			Background: s.Hex("#101d28"),
			Cursor:     s.Hex("#38bdf8"),
			Selection:  s.RGBA(56, 189, 248, 0.28),
			Palette: [16]s.Color{
				s.Hex("#203344"), s.Hex("#fb7185"), s.Hex("#4ade80"), s.Hex("#fbbf24"),
				s.Hex("#38bdf8"), s.Hex("#a78bfa"), s.Hex("#2dd4bf"), s.Hex("#b8d2e0"),
				s.Hex("#4f6a7d"), s.Hex("#fda4af"), s.Hex("#86efac"), s.Hex("#fcd34d"),
				s.Hex("#7dd3fc"), s.Hex("#c4b5fd"), s.Hex("#5eead4"), s.Hex("#f0faff"),
			},
		},
		lightBg: seasonGradient{
			top: s.Hex("#eff9ff"), mid: s.Hex("#def2fd"),
			low: s.Hex("#dff6f6"), bottom: s.Hex("#e3faef"),
			tint: s.RGBA(56, 189, 248, 0.18),
		},
		darkBg: seasonGradient{
			top: s.Hex("#132536"), mid: s.Hex("#112130"),
			low: s.Hex("#10262e"), bottom: s.Hex("#0f2a2a"),
			tint: s.RGBA(45, 212, 191, 0.15),
		},
	},
	{
		id: "autumn",
		light: &terminal.Theme{
			Foreground: s.Hex("#36261b"),
			Background: s.Hex("#fffaf2"),
			Cursor:     s.Hex("#c85a17"),
			Selection:  s.RGBA(200, 90, 23, 0.22),
			Palette: [16]s.Color{
				s.Hex("#4d382a"), s.Hex("#c2412d"), s.Hex("#4f7d3a"), s.Hex("#b46e18"),
				s.Hex("#3d6d8f"), s.Hex("#8d4f7a"), s.Hex("#397f73"), s.Hex("#8a7566"),
				s.Hex("#735e4f"), s.Hex("#d95641"), s.Hex("#63944c"), s.Hex("#cc8227"),
				s.Hex("#5083a8"), s.Hex("#a66391"), s.Hex("#4a9689"), s.Hex("#36261b"),
			},
		},
		dark: &terminal.Theme{
			Foreground: s.Hex("#f6e8d8"),
			Background: s.Hex("#211813"),
			Cursor:     s.Hex("#f59e0b"),
			Selection:  s.RGBA(245, 158, 11, 0.28),
			Palette: [16]s.Color{
				s.Hex("#382921"), s.Hex("#f0715b"), s.Hex("#9ec270"), s.Hex("#f5b856"),
				s.Hex("#78a8cc"), s.Hex("#cf8cb8"), s.Hex("#74bdb0"), s.Hex("#d4c0ae"),
				s.Hex("#6e5749"), s.Hex("#ff8b78"), s.Hex("#b5d689"), s.Hex("#ffd07a"),
				s.Hex("#94c0e0"), s.Hex("#e0a6cc"), s.Hex("#8fd4c7"), s.Hex("#fff7ed"),
			},
		},
		lightBg: seasonGradient{
			top: s.Hex("#fff8ee"), mid: s.Hex("#fcecd6"),
			low: s.Hex("#fae4cc"), bottom: s.Hex("#f7d9c4"),
			tint: s.RGBA(234, 138, 66, 0.18),
		},
		darkBg: seasonGradient{
			top: s.Hex("#2b1e17"), mid: s.Hex("#261a14"),
			low: s.Hex("#291e15"), bottom: s.Hex("#231c14"),
			tint: s.RGBA(217, 119, 6, 0.16),
		},
	},
	{
		id: "winter",
		light: &terminal.Theme{
			Foreground: s.Hex("#1f2937"),
			Background: s.Hex("#f8fafe"),
			Cursor:     s.Hex("#4f6bed"),
			Selection:  s.RGBA(79, 107, 237, 0.2),
			Palette: [16]s.Color{
				s.Hex("#334155"), s.Hex("#c44558"), s.Hex("#2f856d"), s.Hex("#a67526"),
				s.Hex("#3f62c9"), s.Hex("#7658b8"), s.Hex("#2b7f9e"), s.Hex("#748296"),
				s.Hex("#5b697d"), s.Hex("#db5a6d"), s.Hex("#3c9c81"), s.Hex("#bf8b37"),
				s.Hex("#5478de"), s.Hex("#8d6fd1"), s.Hex("#3c96b8"), s.Hex("#1f2937"),
			},
		},
		dark: &terminal.Theme{
			Foreground: s.Hex("#e5ecf6"),
			Background: s.Hex("#121722"),
			Cursor:     s.Hex("#818cf8"),
			Selection:  s.RGBA(129, 140, 248, 0.28),
			Palette: [16]s.Color{
				s.Hex("#232c3d"), s.Hex("#f2798f"), s.Hex("#6ed4b4"), s.Hex("#ebc178"),
				s.Hex("#7ea4f8"), s.Hex("#b399f7"), s.Hex("#6fd0e8"), s.Hex("#c2cee0"),
				s.Hex("#586780"), s.Hex("#ff96a9"), s.Hex("#8ce6ca"), s.Hex("#fad594"),
				s.Hex("#9bbafa"), s.Hex("#c8b3ff"), s.Hex("#8ee0f5"), s.Hex("#f5f9ff"),
			},
		},
		lightBg: seasonGradient{
			top: s.Hex("#f5f8fd"), mid: s.Hex("#eaf1fa"),
			low: s.Hex("#e8eef8"), bottom: s.Hex("#ececf9"),
			tint: s.RGBA(129, 140, 248, 0.16),
		},
		darkBg: seasonGradient{
			top: s.Hex("#161d2e"), mid: s.Hex("#141a29"),
			low: s.Hex("#152030"), bottom: s.Hex("#13242e"),
			tint: s.RGBA(129, 140, 248, 0.16),
		},
	},
	{
		id: "prism",
		light: &terminal.Theme{
			Foreground: s.Hex("#241436"),
			Background: s.Hex("#f7e8ff"),
			Cursor:     s.Hex("#ff0080"),
			Selection:  s.RGBA(217, 70, 239, 0.28),
			Palette: [16]s.Color{
				s.Hex("#3a2254"), s.Hex("#e6196b"), s.Hex("#009e73"), s.Hex("#b86200"),
				s.Hex("#6344ff"), s.Hex("#c81ee6"), s.Hex("#0094bf"), s.Hex("#786094"),
				s.Hex("#684e85"), s.Hex("#ff2e82"), s.Hex("#00b88a"), s.Hex("#d67800"),
				s.Hex("#7c62ff"), s.Hex("#df3dff"), s.Hex("#00b4d8"), s.Hex("#241436"),
			},
		},
		dark: &terminal.Theme{
			Foreground: s.Hex("#f5ecff"),
			Background: s.Hex("#1e142d"),
			Cursor:     s.Hex("#ff4da6"),
			Selection:  s.RGBA(217, 70, 239, 0.32),
			Palette: [16]s.Color{
				s.Hex("#35234d"), s.Hex("#ff4d94"), s.Hex("#38f2b0"), s.Hex("#ffd166"),
				s.Hex("#6b8cff"), s.Hex("#e066ff"), s.Hex("#33e6ff"), s.Hex("#d4c2eb"),
				s.Hex("#755c99"), s.Hex("#ff75ad"), s.Hex("#6effca"), s.Hex("#ffe08f"),
				s.Hex("#94adff"), s.Hex("#eb94ff"), s.Hex("#75f0ff"), s.Hex("#ffffff"),
			},
		},
		lightBg: seasonGradient{
			top: s.Hex("#ffc2e2"), mid: s.Hex("#f0b8ff"),
			low: s.Hex("#cfc4ff"), bottom: s.Hex("#a8f0ff"),
			tint: s.RGBA(0, 229, 255, 0.34),
		},
		darkBg: seasonGradient{
			top: s.Hex("#3b1636"), mid: s.Hex("#2c1742"),
			low: s.Hex("#1e1c4a"), bottom: s.Hex("#103048"),
			tint: s.RGBA(0, 229, 255, 0.28),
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
