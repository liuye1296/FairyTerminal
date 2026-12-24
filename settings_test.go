package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
)

func TestSettingsConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path, err := settingsPath()
	if err != nil || path != filepath.Join(home, ".fairyterminal", "config.json") {
		t.Fatalf("配置路径为 %q，错误为 %v", path, err)
	}
	legacy := filepath.Join(home, "settings.json")
	old := settings{Appearance: "dark", FontSize: 14, Opacity: 0.8}
	if err := writeSettings(legacy, old); err != nil {
		t.Fatal(err)
	}
	if got, err := readSettings(path, legacy); err != nil || !reflect.DeepEqual(got, old) {
		t.Fatalf("旧配置为 %+v，错误为 %v", got, err)
	}
	next := old
	next.LightTheme, next.DarkTheme, next.FontFamily, next.FontSize = "Alpine Milk", "Dracula+", "Menlo", 15.5
	next.FontFallbacks = []string{"Noto Sans CJK SC", "Symbols Nerd Font"}
	next.Shell = "zsh"
	next.InterfaceSize = 15
	single := old
	single.Theme = "Dracula+"
	if err := writeSettings(path, single); err != nil {
		t.Fatal(err)
	}
	if got, err := readSettings(path, legacy); err != nil || got.LightTheme != single.Theme || got.DarkTheme != single.Theme {
		t.Fatalf("旧主题迁移后为 %+v，错误为 %v", got, err)
	}
	for _, s := range []settings{old, next} {
		if err := writeSettings(path, s); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := readSettings(path, legacy); err != nil || !reflect.DeepEqual(got, next) {
		t.Fatalf("新配置为 %+v，错误为 %v", got, err)
	}
}

func TestLocalGhosttyThemeImport(t *testing.T) {
	isolateThemeHome(t)
	resources := t.TempDir()
	t.Setenv("GHOSTTY_RESOURCES_DIR", resources)
	sourceDir := filepath.Join(resources, "themes")
	const name = "GoRex 测试主题"
	contents := testThemeContents("#112233", "#eeddcc", "#ff3322")
	source := writeTestTheme(t, sourceDir, name, contents)
	invalid := writeTestTheme(t, sourceDir, "不是配色", "theme = Dracula\n")
	view := newSettingsView(&App{settingsLocale: "zh-CN"})
	baseLight, baseDark := 1, 1
	for i := range builtinThemes {
		if builtinThemes[i].light != nil {
			baseLight++
		}
		if builtinThemes[i].dark != nil {
			baseDark++
		}
	}
	if len(view.themes[lightMode]) != baseLight || len(view.themes[darkMode]) != baseDark {
		t.Fatalf("未导入时每种外观应只有默认主题与内置主题，得到 light=%d dark=%d", len(view.themes[lightMode]), len(view.themes[darkMode]))
	}
	if _, err := readLocalTheme(name); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("导入前不应从 Ghostty 目录读取，错误为 %v", err)
	}
	if _, err := importGhosttyTheme(invalid); !errors.Is(err, errInvalidTheme) {
		t.Fatalf("缺少配色的文件应当拒绝，错误为 %v", err)
	}
	view.importThemeFile(source)
	if view.query != name || view.themeError || len(view.themes[darkMode]) != baseDark+1 || len(view.themes[lightMode]) != baseLight {
		t.Fatalf("导入之后未刷新主题列表，提示为 %q", view.themeStatus)
	}
	names, err := localThemeNames()
	if err != nil || !slices.Equal(names, []string{name}) {
		t.Fatal("主题列表缺少本地主题")
	}
	writeTestTheme(t, sourceDir, name, testThemeContents("#ffffff", "#000000", "#112233"))
	if _, err := importGhosttyTheme(source); !errors.Is(err, os.ErrExist) {
		t.Fatalf("导入同名主题时应当保留已有主题，错误为 %v", err)
	}
	theme, err := readLocalTheme(name)
	if err != nil {
		t.Fatal(err)
	}
	if theme.Background != mygostyle.Hex("#112233") || theme.Foreground != mygostyle.Hex("#eeddcc") || theme.Palette[1] != mygostyle.Hex("#ff3322") {
		t.Fatalf("主题颜色与自定义文件不一致：%+v", theme)
	}
	dir, err := localThemesDirectory()
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != contents {
		t.Fatalf("导入后的文件内容为 %q，错误为 %v", data, err)
	}
	broken := "background = #112233\nforeground = #eeddcc\n"
	writeTestTheme(t, dir, "Broken", broken)
	if _, err := readLocalTheme("Broken"); !errors.Is(err, errInvalidTheme) {
		t.Fatalf("不完整的主题文件应当拒绝，错误为 %v", err)
	}
	if view := newSettingsView(&App{settingsLocale: "zh-CN"}); len(view.themes[lightMode]) != baseLight || len(view.themes[darkMode]) != baseDark+1 {
		t.Fatalf("损坏的主题文件不应出现在主题列表中，得到 light=%d dark=%d", len(view.themes[lightMode]), len(view.themes[darkMode]))
	}
}

func isolateThemeHome(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

func writeTestTheme(t *testing.T, dir, name, contents string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// testThemeContents is a complete Ghostty theme, as the loader requires.
func testThemeContents(background, foreground, accent string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "background = %s\nforeground = %s\ncursor-color = %s\ncursor-text = %s\n", background, foreground, foreground, background)
	fmt.Fprintf(&b, "selection-background = %s\nselection-foreground = %s\n", foreground, background)
	for i := range 16 {
		color := fmt.Sprintf("#%02x%02x%02x", 0x20+i*4, 0x30+i*4, 0x40+i*4)
		if i == 1 {
			color = accent
		}
		fmt.Fprintf(&b, "palette = %d=%s\n", i, color)
	}
	return b.String()
}

func TestSettingsView(t *testing.T) {
	isolateThemeHome(t)
	oldPrefs, oldFont, oldThemes := prefs, termFont, selectedTermThemes
	t.Cleanup(func() { prefs, termFont, selectedTermThemes = oldPrefs, oldFont, oldThemes })
	prefs = settings{FontSize: defaultFontSize}
	termFont = prefs.terminalFont()
	selectedTermThemes[lightMode], selectedTermThemes[darkMode] = nil, nil
	a := &App{settingsLocale: "zh-Hans-CN"}
	items := a.menu().Items()
	if len(items) == 0 || !slices.ContainsFunc(items[0].Submenu, func(item *mygo.MenuItem) bool {
		return item.Label == "设置…" && item.Click != nil
	}) {
		t.Fatal("应用菜单缺少设置入口")
	}
	dir, err := localThemesDirectory()
	if err != nil {
		t.Fatal(err)
	}
	writeTestTheme(t, dir, "Catppuccin Latte", testThemeContents("#eff1f5", "#4c4f69", "#8839ef"))
	writeTestTheme(t, dir, "Catppuccin Mocha", testThemeContents("#1e1e2e", "#cdd6f4", "#f38ba8"))
	v := newSettingsView(a)
	tt := ui.NewTester(v.view, 900, 800)
	main := ui.NewTester(a.view, 700, 480)
	stockLight := main.Image().RGBAAt(10, 240)
	main.SetDark(true)
	stockDark := main.Image().RGBAAt(10, 240)
	main.SetDark(false)
	tt.Frame()
	stockSettings := tt.Image().RGBAAt(300, 470)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("外观")
	click("搜索主题")
	tt.Type("Catppuccin Mocha")
	click("Catppuccin Mocha")
	if prefs.DarkTheme != "Catppuccin Mocha" || prefs.LightTheme != "" {
		t.Fatalf("深色主题为 %q，浅色主题为 %q，提示为 %q", prefs.DarkTheme, prefs.LightTheme, v.themeStatus)
	}
	main.Frame()
	if main.Image().RGBAAt(10, 240) != stockLight {
		t.Fatal("深色选择改变了浅色主窗口")
	}
	main.SetDark(true)
	if themed := main.Image().RGBAAt(10, 240); themed == stockDark || themed.A != stockDark.A {
		t.Fatalf("深色主窗口未正确应用主题，背景像素从 %v 变为 %v", stockDark, themed)
	}
	main.SetDark(false)
	click("外观")
	click("搜索主题")
	tt.Command("selectAll")
	tt.Type("Catppuccin Latte")
	click("Catppuccin Latte")
	main.Frame()
	if themed := main.Image().RGBAAt(10, 240); themed == stockLight || themed.A != stockLight.A {
		t.Fatalf("浅色主窗口未正确应用主题，背景像素从 %v 变为 %v", stockLight, themed)
	}
	if themed := tt.Image().RGBAAt(300, 470); themed == stockSettings {
		t.Fatalf("设置窗口背景没有应用浅色主题，背景像素为 %v", themed)
	}
	click("终端")
	click(v.text.shellLabel)
	tt.Type("zsh")
	click("终端字体名称")
	tt.Type("Menlo")
	input, ok := tt.Find("终端字号")
	if !ok {
		t.Fatal("找不到字号数字输入框")
	}
	tt.ClickAt(ui.Point{X: input.X + 20, Y: input.Y + input.H/2})
	tt.Command("selectAll")
	tt.Type("15.4")
	click("Increase")
	path, _ := settingsPath()
	got, err := readSettings(path, "")
	if err != nil || got.DarkTheme != "Catppuccin Mocha" || got.LightTheme != "Catppuccin Latte" || got.FontFamily != "Menlo" || got.FontSize != 15.5 || got.Shell != "zsh" {
		t.Fatalf("通过设置窗口保存的配置为 %+v，错误为 %v，字号输入为 %v，字体输入为 %q，提示为 %q", got, err, v.size, v.family, v.fontStatus)
	}
	click("外观")
	click("搜索主题")
	tt.Command("selectAll")
	tt.Type("浅色默认")
	click("浅色默认")
	main.Frame()
	if main.Image().RGBAAt(10, 240) != stockLight {
		t.Fatal("恢复浅色默认主题后，主窗口配色应恢复")
	}
	if v.appearance != 0 || prefs.Appearance != "" {
		t.Fatal("新配置应默认跟随系统")
	}
	for _, choice := range []struct{ label, value string }{
		{v.text.dark, "dark"}, {v.text.light, "light"}, {v.text.system, ""},
	} {
		click(choice.label)
		got, err := readSettings(path, "")
		if err != nil || got.Appearance != choice.value {
			t.Fatalf("选择 %q 后保存的外观为 %q，错误为 %v", choice.label, got.Appearance, err)
		}
	}
}

func TestSettingsLocale(t *testing.T) {
	zh := settingsStringsFor("zh_CN")
	en := settingsStringsFor("en-US")
	if zh.title != "设置" || zh.layout != "主题&布局" || en.title != "Settings" || en.layout != "Themes & Layout" {
		t.Fatalf("设置词表不符合语言选择：%q、%q、%q、%q", zh.title, zh.layout, en.title, en.layout)
	}
}

func TestThemeGalleryScroll(t *testing.T) {
	isolateThemeHome(t)
	v := newSettingsView(&App{settingsLocale: "en-US"})
	v.themes[lightMode] = nil
	for i := range 14 {
		v.themes[lightMode] = append(v.themes[lightMode], themeOption{fmt.Sprintf("Theme %02d", i), lightTerm})
	}
	tt := ui.NewTester(v.view, 900, 800)
	if err := tt.Click(v.text.appearance); err != nil {
		t.Fatal(err)
	}
	if _, ok := tt.Find("Theme 09"); ok {
		t.Fatal("翻页前不应显示后续预览")
	}
	for range 3 {
		if err := tt.Click(v.text.nextThemes); err != nil {
			t.Fatal(err)
		}
	}
	tt.Frame()
	if rect, ok := tt.Find("Theme 09"); !ok || rect.W <= 0 || rect.H <= 0 || rect.X+rect.W/2 >= 900 {
		t.Fatalf("横向翻动后应显示后续预览，当前偏移为 %v，位置 %v，找到 %v", v.shelves[lightMode].X(), rect, ok)
	}
}

func TestBackgroundSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	before := prefs
	t.Cleanup(func() { prefs = before })
	prefs = settings{Opacity: 0.75}
	v := newSettingsView(&App{settingsLocale: "zh-Hans"})
	tt := ui.NewTester(func() { v.showBackgroundSettings(applyWindowTheme()) }, 430, 160)
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyLeft)
	if prefs.Opacity != 0.74 {
		t.Fatalf("调整后的背景不透明度为 %v", prefs.Opacity)
	}
	if runtime.GOOS == "darwin" {
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeyRight)
		if prefs.Blur != 1 {
			t.Fatalf("调整后的背景模糊半径为 %v", prefs.Blur)
		}
	}
	path, _ := settingsPath()
	if restored, err := readSettings(path, ""); err != nil || !reflect.DeepEqual(restored, prefs) {
		t.Fatalf("背景配置保存为 %+v，错误为 %v", restored, err)
	}
	for _, tc := range []struct {
		raw  string
		want blurRadius
	}{
		{`{"blur":true}`, legacyDefaultBlur},
		{`{"blur":false}`, 0},
		{`{"blur":35}`, 35},
		{`{"blur":150}`, maxBackgroundBlur},
	} {
		if err := os.WriteFile(path, []byte(tc.raw), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, err := readSettings(path, ""); err != nil || got.Blur != tc.want {
			t.Fatalf("解析配置 %s 得到模糊半径 %v（期望 %v），错误为 %v", tc.raw, got.Blur, tc.want, err)
		}
	}
}

func TestPaneHeaderFollowsTerminalFont(t *testing.T) {
	isolateThemeHome(t)
	oldPrefs, oldFont := prefs, termFont
	t.Cleanup(func() { prefs, termFont = oldPrefs, oldFont })
	registerFonts()
	prefs = settings{FontSize: defaultFontSize}
	termFont = prefs.terminalFont()
	a := &App{}
	pane := &Pane{info: rex.SessionInfo{Shell: "iiiiiiii"}, startDir: filepath.FromSlash("work/project")}
	tab := &Tab{Focus: pane}
	tt := ui.NewTester(func() {
		a.revision = ui.NewSignal(0)
		renderOnChange(a.revision, func() { a.paneHeader(applyWindowTheme(), tab, pane, true, ui.NewSignal(false)) })
	}, 900, 140)
	name, detail := pane.label()
	titleBefore, _ := tt.Find(name)
	pathBefore, _ := tt.Find(detail)
	if err := a.setTerminalFont("JetBrains Mono", maxFontSize, "", nil); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	titleAfter, _ := tt.Find(name)
	pathAfter, _ := tt.Find(detail)
	if titleAfter.H <= titleBefore.H || titleAfter.H <= headerMinH || pathAfter.H <= pathBefore.H {
		t.Fatalf("字号变化后标题和路径需要完整显示，标题 %v → %v，路径 %v → %v", titleBefore, titleAfter, pathBefore, pathAfter)
	}
	if err := a.setTerminalFont("serif", maxFontSize, "", nil); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if title, _ := tt.Find(name); title.W == titleAfter.W {
		t.Fatalf("切换字体后，标题的渲染宽度仍为 %v", title.W)
	}
}

func TestTerminalVisibilitySettings(t *testing.T) {
	isolateThemeHome(t)
	oldPrefs := prefs
	t.Cleanup(func() { prefs = oldPrefs })
	prefs = settings{FontSize: defaultFontSize}
	pane := &Pane{ID: 1, info: rex.SessionInfo{Shell: "zsh"}, startDir: filepath.FromSlash("work/project")}
	root := &Node{Pane: pane}
	tab := &Tab{ID: 1, Name: "工作区", Root: root, Focus: pane}
	pane.Node, pane.Tab = root, tab
	a := &App{tabs: []*Tab{tab}, settingsLocale: "zh-CN"}
	main := ui.NewTester(a.view, 900, 600)
	form := newSettingsView(a)
	tt := ui.NewTester(form.view, 640, 720)
	clickIn := func(section int, label string) {
		t.Helper()
		form.section = section
		form.refresh()
		tt.Frame()
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatalf("找不到开关 %q", label)
		}
		tt.ClickAt(ui.Point{X: 640 - settingsContentInset - 18, Y: rect.Y + rect.H/2})
	}
	name, dir := pane.label()
	if !main.HasText(name) || !main.HasText(dir) || !main.HasText("Command Palette") {
		t.Fatal("默认配置应显示窗口顶栏和窗格文字")
	}
	choose := func(label, option string) {
		t.Helper()
		clickIn(sectionGeneral, label)
		if err := tt.Click(option); err != nil {
			t.Fatal(err)
		}
	}
	choose(form.text.showPaneTitle, form.text.barHidden)
	main.Frame()
	if main.HasText(name) || main.HasText(dir) || main.HasText("Close Pane") || !main.HasText("Command Palette") {
		t.Fatal("关闭窗格标题栏后应隐藏整行并保留窗口顶栏")
	}
	choose(form.text.showTitleBar, form.text.barHidden)
	clickIn(sectionTerminal, form.text.copyOnSelect)
	path, _ := settingsPath()
	saved, err := readSettings(path, "")
	if err != nil || saved.PaneTitleMode != barHidden || saved.TitleBarMode != barHidden || !saved.CopyOnSelect {
		t.Fatalf("保存的显示设置为 %+v，错误为 %v", saved, err)
	}
	main.Frame()
	if main.HasText("Command Palette") || main.HasText("Close Pane") {
		t.Fatal("两项均设为始终隐藏时应隐藏窗口顶栏和窗格标题栏")
	}
	choose(form.text.showPaneTitle, form.text.barAlways)
	main.Frame()
	if !main.HasText(name) || !main.HasText(dir) || !main.HasText("Close Pane") || main.HasText("Command Palette") {
		t.Fatal("窗格标题栏应可独立恢复")
	}
	choose(form.text.showTitleBar, form.text.barHover)
	choose(form.text.showPaneTitle, form.text.barHover)
	saved, err = readSettings(path, "")
	if err != nil || saved.TitleBarMode != barHover || saved.PaneTitleMode != barHover {
		t.Fatalf("未保存两项悬停设置，错误 %v", err)
	}
}

func TestCopyOnSelectUpdatesOpenPane(t *testing.T) {
	isolateThemeHome(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs.CopyOnSelect = false
	a, tt := newTestApp(t)
	pane := a.tab().Focus
	const sample = "GoRex clipboard selection"
	pane.term.Feed([]byte("\r\n" + sample + "\r\n"))
	tt.Frame()
	if err := tt.Click("Terminal"); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboard("原剪贴板")
	tt.Command("selectAll")
	if tt.Clipboard() != "原剪贴板" {
		t.Fatal("自动复制默认关闭")
	}
	if err := a.setTerminalOptions(barAlways, barAlways, true, false); err != nil {
		t.Fatal(err)
	}
	tt.Command("selectAll")
	if !strings.Contains(tt.Clipboard(), sample) {
		t.Fatal("开启后，已打开的窗格应把选中文字复制到剪贴板")
	}
	if err := a.setTerminalOptions(barAlways, barAlways, false, false); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboard("保留")
	tt.Command("selectAll")
	if tt.Clipboard() != "保留" {
		t.Fatal("关闭后，选择文字应保留原剪贴板")
	}
}

func TestVerticalTabLayout(t *testing.T) {
	isolateThemeHome(t)
	oldPrefs := prefs
	t.Cleanup(func() { prefs = oldPrefs })
	prefs = settings{FontSize: defaultFontSize}
	makeTab := func(id int, name string) *Tab {
		pane := &Pane{ID: id, info: rex.SessionInfo{Shell: "zsh"}, startDir: filepath.FromSlash("work/" + name)}
		root := &Node{Pane: pane}
		tab := &Tab{ID: id, Name: name, Root: root, Focus: pane}
		pane.Node, pane.Tab = root, tab
		return tab
	}
	tab1 := makeTab(1, "第一页")
	tab2 := makeTab(2, "第二页")
	a := &App{tabs: []*Tab{tab1, tab2}, settingsLocale: "zh-CN"}
	main := ui.NewTester(a.view, 900, 600)
	form := newSettingsView(a)
	form.section = sectionGeneral
	tt := ui.NewTester(form.view, 640, 520)

	r1, ok1 := main.Find("第一页 ")
	r2, ok2 := main.Find("第二页 ")
	if !ok1 || !ok2 || r2.X <= r1.X || r1.Y != r2.Y {
		t.Fatalf("默认应为横向标签页布局，位置分别为 %v 和 %v", r1, r2)
	}

	rect, ok := tt.Find(form.text.verticalTabs)
	if !ok {
		t.Fatalf("找不到垂直标签页开关 %q", form.text.verticalTabs)
	}
	tt.ClickAt(ui.Point{X: 640 - settingsContentInset - 18, Y: rect.Y + rect.H/2})
	path, _ := settingsPath()
	saved, err := readSettings(path, "")
	if err != nil || !saved.VerticalTabs {
		t.Fatalf("垂直标签页配置未保存：%+v，错误：%v", saved, err)
	}

	main.Frame()
	main.Frame()
	v1, ok1 := main.Find("第一页 ")
	v2, ok2 := main.Find("第二页 ")
	if !ok1 || !ok2 || v2.Y <= v1.Y || v1.X != v2.X {
		t.Fatalf("开启垂直标签页后应竖向排列，位置分别为 %v 和 %v", v1, v2)
	}
	if tab1.Focus.bounds.X <= v1.X+v1.W {
		t.Fatalf("窗格应位于左侧垂直标签栏右侧：标签 %v，窗格 %v", v1, tab1.Focus.bounds)
	}
	main.ClickAt(ui.Point{X: v2.X + v2.W/2, Y: v2.Y + v2.H/2})
	if a.active != 1 {
		t.Fatalf("点击垂直标签页后应切换到对应标签，当前 active=%d", a.active)
	}

	// 验证垂直标签页重命名输入框正常渲染且高度完整。
	a.renaming = tab2
	a.renameText = "22"
	a.refresh()
	main.Frame()
	if inputRect, ok := main.Find("Rename Tab"); !ok || inputRect.H < 24 || inputRect.W <= 0 {
		t.Fatalf("垂直标签页重命名输入框渲染异常：%v", inputRect)
	}
	a.renaming = nil
	a.refresh()
	main.Frame()

	// 点击顶栏侧边栏图标，可隐藏和重新显示左侧垂直标签页。
	if err := main.Click("Hide Sidebar"); err != nil {
		t.Fatalf("找不到隐藏侧边栏按钮：%v", err)
	}
	main.Frame()
	if _, ok := main.Find("第一页 "); ok {
		t.Fatal("点击隐藏按钮后，左侧垂直标签页应隐藏")
	}
	if tab2.Focus.bounds.X > gap*2 {
		t.Fatalf("隐藏左侧栏后窗格应向左撑满，当前 bounds=%v", tab2.Focus.bounds)
	}
	if err := main.Click("Show Sidebar"); err != nil {
		t.Fatalf("找不到显示侧边栏按钮：%v", err)
	}
	main.Frame()
	if _, ok := main.Find("第一页 "); !ok {
		t.Fatal("再次点击显示按钮后，左侧垂直标签页应恢复显示")
	}
}

func TestCursorStyleSettings(t *testing.T) {
	isolateThemeHome(t)
	oldPrefs := prefs
	t.Cleanup(func() { prefs = oldPrefs })
	prefs = settings{FontSize: defaultFontSize}
	a := &App{settingsLocale: "zh-CN"}
	form := newSettingsView(a)
	form.section = sectionTerminal
	tt := ui.NewTester(form.view, 640, 520)
	path, _ := settingsPath()

	for _, tc := range []struct {
		label string
		want  string
		style terminal.CursorStyle
	}{
		{form.text.cursorUnderline, "underline", terminal.CursorUnderline},
		{form.text.cursorBar, "bar", terminal.CursorBar},
		{form.text.cursorBlock, "", terminal.CursorBlock},
	} {
		if err := tt.Click(tc.label); err != nil {
			t.Fatalf("点击光标样式 %q 失败：%v", tc.label, err)
		}
		saved, err := readSettings(path, "")
		if err != nil || saved.CursorStyle != tc.want {
			t.Fatalf("选择 %q 后保存的光标样式为 %q，期望 %q，错误：%v", tc.label, saved.CursorStyle, tc.want, err)
		}
		if got := terminalCursorStyle(saved.CursorStyle); got != tc.style {
			t.Fatalf("光标样式 %q 映射为 %v，期望 %v", saved.CursorStyle, got, tc.style)
		}
	}
}

func TestSeasonThemes(t *testing.T) {
	isolateThemeHome(t)
	oldPrefs, oldThemes := prefs, selectedTermThemes
	t.Cleanup(func() { prefs, selectedTermThemes = oldPrefs, oldThemes })
	prefs = settings{FontSize: defaultFontSize}
	selectedTermThemes[lightMode], selectedTermThemes[darkMode] = nil, nil

	a := &App{settingsLocale: "zh-CN"}
	v := newSettingsView(a)
	for _, mode := range []themeMode{lightMode, darkMode} {
		if len(v.themes[mode]) < 5 {
			t.Fatalf("模式 %d 应包含默认主题与春夏秋冬 4 套内置主题，当前共 %d 套", mode, len(v.themes[mode]))
		}
	}
	if v.themeLabel(lightMode, "spring") != "春" || v.themeLabel(darkMode, "winter") != "冬" ||
		v.themeLabel(lightMode, "prism") != "霓光粉紫" || v.themeLabel(darkMode, "prism") != "霓光粉紫" ||
		v.themeLabel(lightMode, "glass") != "琉璃" || v.themeLabel(darkMode, "glass") != "琉璃" ||
		v.themeLabel(lightMode, "adaptive") != "随影" || v.themeLabel(darkMode, "adaptive") != "随影" {
		t.Fatal("中文界面下应显示内置主题名称")
	}
	en := newSettingsView(&App{settingsLocale: "en-US"})
	if en.themeLabel(lightMode, "summer") != "Summer" || en.themeLabel(darkMode, "autumn") != "Autumn" ||
		en.themeLabel(lightMode, "prism") != "Laser Prism" || en.themeLabel(darkMode, "prism") != "Laser Prism" ||
		en.themeLabel(lightMode, "glass") != "Glass" || en.themeLabel(darkMode, "glass") != "Glass" ||
		en.themeLabel(lightMode, "adaptive") != "Adaptive" || en.themeLabel(darkMode, "adaptive") != "Adaptive" {
		t.Fatal("英文界面下应显示内置主题名称")
	}
	for _, id := range []string{"prism", "glass", "adaptive"} {
		for _, mode := range []themeMode{lightMode, darkMode} {
			if theme, err := loadTheme(id, mode); err != nil || theme == nil {
				t.Fatalf("加载内置主题 %q（模式 %d）失败：%v", id, mode, err)
			}
		}
	}

	// 验证在设置页点击「春」「冬」可保存并重新加载。
	for _, tc := range []struct {
		mode themeMode
		id   string
	}{
		{lightMode, "spring"},
		{darkMode, "winter"},
	} {
		theme, err := loadTheme(tc.id, tc.mode)
		if err != nil || theme == nil {
			t.Fatalf("加载内置主题 %q 失败：%v", tc.id, err)
		}
		if err := a.setTerminalTheme(tc.mode, tc.id, theme); err != nil {
			t.Fatalf("保存内置主题 %q 失败：%v", tc.id, err)
		}
	}
	path, _ := settingsPath()
	restored, err := readSettings(path, "")
	if err != nil || restored.LightTheme != "spring" || restored.DarkTheme != "winter" {
		t.Fatalf("重新读取后的四季主题为 light=%q dark=%q，错误：%v", restored.LightTheme, restored.DarkTheme, err)
	}
	if light, err := loadTheme(restored.LightTheme, lightMode); err != nil || light == nil {
		t.Fatalf("重启后恢复浅色四季主题失败：%v", err)
	}
	if dark, err := loadTheme(restored.DarkTheme, darkMode); err != nil || dark == nil {
		t.Fatalf("重启后恢复深色四季主题失败：%v", err)
	}
}

func TestGlassSurfacePlatformFallback(t *testing.T) {
	for _, mode := range []themeMode{lightMode, darkMode} {
		mac := glassSurfaceFor("darwin", mode)
		win := glassSurfaceFor("windows", mode)
		linux := glassSurfaceFor("linux", mode)
		if !(mac.bgAlpha < win.bgAlpha && win.bgAlpha < linux.bgAlpha) {
			t.Fatalf("模式 %d 的跨平台玻璃不透明度应逐级加重，得到 darwin=%v windows=%v linux=%v",
				mode, mac.bgAlpha, win.bgAlpha, linux.bgAlpha)
		}
		if linux.bgAlpha != 1 {
			t.Fatalf("Linux 无窗口级模糊时默认底膜应为不透明 1，得到 %v", linux.bgAlpha)
		}
		if !(mac.cardFocusedAlpha < win.cardFocusedAlpha && win.cardFocusedAlpha < linux.cardFocusedAlpha) {
			t.Fatalf("模式 %d 的分屏卡片透明度应逐级加重，得到 darwin=%v windows=%v linux=%v",
				mode, mac.cardFocusedAlpha, win.cardFocusedAlpha, linux.cardFocusedAlpha)
		}
	}
}

func TestFallbackFonts(t *testing.T) {
	if defaultFontSize != 14 {
		t.Fatalf("默认终端字号为 %v，期望 14", defaultFontSize)
	}
	if got, want := (settings{FontSize: defaultFontSize}).terminalFont().Family, defaultFontFamily; got != want {
		t.Fatalf("默认字体链为 %q，期望 %q", got, want)
	}
	s := settings{
		FontFamily:    "Fira Code",
		FontFallbacks: []string{" Noto Sans CJK SC ", "", "Symbols Nerd Font"},
		FontSize:      14,
	}
	want := "Fira Code, Noto Sans CJK SC, Symbols Nerd Font, " + defaultFontFamily
	if got := s.terminalFont().Family; got != want {
		t.Fatalf("字体链为 %q，期望 %q", got, want)
	}
	if got := cleanFallbacks([]string{"", "  "}); len(got) != 0 {
		t.Fatalf("空字体名应被忽略，得到 %q", got)
	}
}

func TestFallbackFontSettings(t *testing.T) {
	isolateThemeHome(t)
	oldPrefs, oldFont := prefs, termFont
	t.Cleanup(func() { prefs, termFont = oldPrefs, oldFont })
	prefs = settings{FontSize: defaultFontSize}
	termFont = prefs.terminalFont()
	a := &App{settingsLocale: "zh-CN"}
	form := newSettingsView(a)
	form.section = sectionTerminal
	tt := ui.NewTester(form.view, 640, 900)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click(form.text.addFallback)
	click("后备字体 1")
	tt.Type("Noto Sans CJK SC")
	click(form.text.addFallback)
	click("后备字体 2")
	tt.Type("Symbols Nerd Font")
	tt.Key(0, ui.KeyEnter)
	path, _ := settingsPath()
	saved, err := readSettings(path, "")
	want := []string{"Noto Sans CJK SC", "Symbols Nerd Font"}
	if err != nil || !slices.Equal(saved.FontFallbacks, want) {
		t.Fatalf("保存的后备字体为 %q，错误为 %v，提示为 %q", saved.FontFallbacks, err, form.fontStatus)
	}
	if !strings.Contains(termFont.Family, "Noto Sans CJK SC, Symbols Nerd Font") {
		t.Fatalf("终端字体链为 %q，缺少后备字体", termFont.Family)
	}
	// 添加空白后备字体时不会写入空项，移除后实时同步。
	click(form.text.addFallback)
	click("移除 3")
	saved, err = readSettings(path, "")
	if err != nil || !slices.Equal(saved.FontFallbacks, want) {
		t.Fatalf("移除空项后保存的后备字体为 %q，错误为 %v", saved.FontFallbacks, err)
	}
	// 删除第一项后备字体，立刻实时生效。
	click("移除 1")
	saved, err = readSettings(path, "")
	if err != nil || !slices.Equal(saved.FontFallbacks, []string{"Symbols Nerd Font"}) {
		t.Fatalf("移除后备字体后为 %q，错误为 %v", saved.FontFallbacks, err)
	}
}

func TestInterfaceSizeSettings(t *testing.T) {
	isolateThemeHome(t)
	oldPrefs := prefs
	t.Cleanup(func() { prefs = oldPrefs })
	prefs = settings{FontSize: defaultFontSize}
	a := &App{settingsLocale: "zh-CN"}
	v := newSettingsView(a)
	v.section = sectionGeneral
	tt := ui.NewTester(v.view, 640, 560)
	// 点击当前显示的默认字号展开下拉框，再选择 15 px。
	if err := tt.Click(fmt.Sprintf("%.0f px", defaultInterfaceSize())); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("15 px"); err != nil {
		t.Fatal(err)
	}
	path, _ := settingsPath()
	saved, err := readSettings(path, "")
	if err != nil || saved.InterfaceSize != 15 {
		t.Fatalf("保存的界面字号为 %v，错误为 %v，提示为 %q", saved.InterfaceSize, err, v.generalStatus)
	}
	if got := interfaceSizeValue(); got != 15 {
		t.Fatalf("界面字号为 %v，期望 15", got)
	}
	want := float32(13) * 15 / defaultInterfaceSize()
	if got := uiFontSize(13); got != want {
		t.Fatalf("缩放后的字号为 %v，期望 %v", got, want)
	}
	var themed float32
	themeTester := ui.NewTester(func() {
		c := ui.Current()
		applyWindowTheme()
		themed = c.Theme().FontSize
	}, 300, 100)
	themeTester.Frame()
	if themed != 15 {
		t.Fatalf("窗口主题的界面字号为 %v，期望 15", themed)
	}
	// 无效的配置值回退到系统默认字号。
	prefs.InterfaceSize = 40
	if got := interfaceSizeValue(); got != defaultInterfaceSize() {
		t.Fatalf("无效界面字号应回退到 %v，得到 %v", defaultInterfaceSize(), got)
	}
}

func TestLanguageDropdownSettings(t *testing.T) {
	isolateThemeHome(t)
	oldPrefs := prefs
	t.Cleanup(func() { prefs = oldPrefs })
	prefs = settings{FontSize: defaultFontSize}
	a := &App{settingsLocale: "zh-CN"}
	v := newSettingsView(a)
	v.section = sectionGeneral
	tt := ui.NewTester(v.view, 640, 560)
	// 默认为「跟随系统」，点击展开下拉框后切换为 English。
	if err := tt.Click(v.text.languageSystem); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(v.text.languageEn); err != nil {
		t.Fatal(err)
	}
	path, _ := settingsPath()
	saved, err := readSettings(path, "")
	if err != nil || saved.Language != "en" {
		t.Fatalf("保存的界面语言为 %q，期望 \"en\"，错误：%v", saved.Language, err)
	}
}

func TestDarkDefaultThemeIsDracula(t *testing.T) {
	want := map[string]mygostyle.Color{
		"background":   mygostyle.Hex("#282a36"),
		"foreground":   mygostyle.Hex("#f8f8f2"),
		"cursor":       mygostyle.Hex("#f8f8f2"),
		"cursor text":  mygostyle.Hex("#282a36"),
		"selection":    mygostyle.Hex("#44475a"),
		"sel text":     mygostyle.Hex("#ffffff"),
		"black":        mygostyle.Hex("#21222c"),
		"red":          mygostyle.Hex("#ff5555"),
		"green":        mygostyle.Hex("#50fa7b"),
		"yellow":       mygostyle.Hex("#f1fa8c"),
		"blue":         mygostyle.Hex("#bd93f9"),
		"magenta":      mygostyle.Hex("#ff79c6"),
		"cyan":         mygostyle.Hex("#8be9fd"),
		"white":        mygostyle.Hex("#f8f8f2"),
		"bright blue":  mygostyle.Hex("#d6acff"),
		"bright white": mygostyle.Hex("#ffffff"),
	}
	got := map[string]mygostyle.Color{
		"background":   darkTerm.Background,
		"foreground":   darkTerm.Foreground,
		"cursor":       darkTerm.Cursor,
		"cursor text":  darkTerm.CursorText,
		"selection":    darkTerm.Selection,
		"sel text":     darkTerm.SelectionText,
		"black":        darkTerm.Palette[0],
		"red":          darkTerm.Palette[1],
		"green":        darkTerm.Palette[2],
		"yellow":       darkTerm.Palette[3],
		"blue":         darkTerm.Palette[4],
		"magenta":      darkTerm.Palette[5],
		"cyan":         darkTerm.Palette[6],
		"white":        darkTerm.Palette[7],
		"bright blue":  darkTerm.Palette[12],
		"bright white": darkTerm.Palette[15],
	}
	for name, color := range want {
		if got[name] != color {
			t.Errorf("%s is %v, want %v", name, got[name], color)
		}
	}
	if darkColors.bgMid != darkTerm.Background {
		t.Errorf("dark window background is %v, want %v", darkColors.bgMid, darkTerm.Background)
	}
}

func TestLegacyBarSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	for _, tc := range []struct {
		data        string
		pane, title barMode
	}{
		{`{}`, barAlways, barAlways},
		{`{"hidePaneTitle":true,"hideTitleBar":true}`, barHidden, barHidden},
		{`{"hidePaneTitle":true,"paneTitleMode":"hover","titleBarMode":"unknown"}`, barHover, barAlways},
	} {
		if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := readSettings(path)
		if err != nil || got.PaneTitleMode != tc.pane || got.TitleBarMode != tc.title {
			t.Fatalf("读取 %s 得到 %q 和 %q，错误 %v", tc.data, got.PaneTitleMode, got.TitleBarMode, err)
		}
	}
}
