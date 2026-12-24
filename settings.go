package main

import (
	"encoding/json"
	"errors"
	"maps"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"

	"gorex/internal/applog"
	"gorex/internal/rex"
)

// settingsWindow is the shared settings window, open or nil, and
// settingsViewCurrent its view, whose texts follow a language change.
var (
	settingsWindow      *mygo.Window
	settingsViewCurrent *settingsView
)

type barMode string

const (
	barAlways barMode = ""
	barHover  barMode = "hover"
	barHidden barMode = "hidden"
)

var barModes = []barMode{barAlways, barHover, barHidden}

func normalizeBarMode(mode barMode, wasHidden bool) barMode {
	if mode == barHover || mode == barHidden {
		return mode
	}
	if mode == "" && wasHidden {
		return barHidden
	}
	return barAlways
}

// settings 保存用户的界面和终端设置。
type settings struct {
	ConfirmClose string `json:"confirmClose,omitempty"`
	Appearance   string `json:"appearance,omitempty"`
	// InterfaceSize 是界面字号（像素），空表示根据系统选择默认值。
	InterfaceSize float32 `json:"interfaceSize,omitempty"`
	Theme         string  `json:"theme,omitempty"` // 读取旧版浅色和深色共用的主题。
	LightTheme    string  `json:"lightTheme,omitempty"`
	DarkTheme     string  `json:"darkTheme,omitempty"`
	FontFamily    string  `json:"fontFamily,omitempty"`
	FontSize      float32 `json:"fontSize,omitempty"`
	// FontFallbacks 是主字体缺少字符时依次尝试的字体，按顺序排列。
	FontFallbacks []string `json:"fontFallbacks,omitempty"`
	// Shell 是要启动的 Shell：程序名或完整路径，空表示用户登录 Shell。
	Shell         string  `json:"shell,omitempty"`
	PaneTitleMode barMode `json:"paneTitleMode,omitempty"`
	TitleBarMode  barMode `json:"titleBarMode,omitempty"`
	// HidePet 是宠物是否隐藏；默认显示。
	HidePet bool `json:"hidePet,omitempty"`
	// Pet 是选中的自定义宠物目录名；空表示内置默认宠物。
	Pet string `json:"pet,omitempty"`
	// PetSize 是宠物的宽度（DIP）；0 表示默认大小。
	PetSize float32 `json:"petSize,omitempty"`
	// PetPos 是宠物左上角在窗口里的位置（DIP）；nil 表示默认的右下角。
	PetPos *[2]float32 `json:"petPos,omitempty"`
	// PetIgnoreReduceMotion 为 true 时宠物不跟随系统的「减弱动态效果」
	// （macOS 的 Reduce Motion），照常播放动画；默认跟随系统。
	PetIgnoreReduceMotion bool   `json:"petIgnoreReduceMotion,omitempty"`
	CopyOnSelect          bool   `json:"copyOnSelect,omitempty"`
	VerticalTabs          bool   `json:"verticalTabs,omitempty"`
	CursorStyle           string `json:"cursorStyle,omitempty"`
	// Language 是界面语言："zh"、"en"，空表示跟随系统语言。
	Language string `json:"language,omitempty"`
	// Shortcuts 是自定义的快捷键：键是命令名，值是该命令的按键列表；
	// 空列表表示解绑，没有列出的命令使用默认快捷键。
	Shortcuts map[string][]string `json:"shortcuts,omitempty"`
	// Opacity 是窗口背景的不透明度（0.2～1）：越低越能透出桌面，类似
	// Ghostty 的 background-opacity。
	Opacity float32    `json:"opacity,omitempty"`
	Blur    blurRadius `json:"blur,omitempty"`
	// LogLevel 是开发者菜单选择的日志级别："error"（默认）、"warn"、
	// "info"、"debug"；空表示默认的 error。
	LogLevel string `json:"logLevel,omitempty"`
	// AutoCheckUpdates 控制是否在每天首次打开软件时自动检查更新；nil 表示默认开启。
	AutoCheckUpdates *bool `json:"autoCheckUpdates,omitempty"`
	// LastUpdateCheckDate 记录上次自动检查更新的本地日期（YYYY-MM-DD），确保每天仅自动检查一次。
	LastUpdateCheckDate string `json:"lastUpdateCheckDate,omitempty"`
}

// blurRadius 是窗口背景模糊半径（0～100），0 表示关闭；
// 反序列化时兼容旧版布尔值（true 视为默认模糊强度）。
type blurRadius int

func (b *blurRadius) UnmarshalJSON(data []byte) error {
	var enabled bool
	if err := json.Unmarshal(data, &enabled); err == nil {
		if enabled {
			*b = legacyDefaultBlur
		} else {
			*b = 0
		}
		return nil
	}
	var radius float64
	if err := json.Unmarshal(data, &radius); err != nil {
		return err
	}
	*b = blurRadius(clampBlur(int(radius + 0.5)))
	return nil
}

const (
	defaultFontSize   = 14
	minFontSize       = 6
	maxFontSize       = 40
	defaultFontFamily = "JetBrains Mono, SF Mono, Menlo, monospace"
)

// 界面字号的范围与默认值，与 mygo 的默认 UI 字号一致。
const (
	minInterfaceSize = 12
	maxInterfaceSize = 16
)

// 宠物宽度的可选档位、默认值与允许范围（DIP），保持素材 128×123 的宽高比。
var petSizeChoices = [...]float32{96, 128, 160, 192}

const (
	defaultPetSize = 128
	minPetSize     = 64
	maxPetSize     = 256
)

func validPetSize(size float32) bool { return size >= minPetSize && size <= maxPetSize }

// petSizeValue 返回宠物的宽度：设置的值，未设置或非法时用默认值。
func petSizeValue() float32 {
	if validPetSize(prefs.PetSize) {
		return prefs.PetSize
	}
	return defaultPetSize
}

// petSizeIndex 返回离 size 最近的档位。
func petSizeIndex(size float32) int {
	best := 0
	for i, choice := range petSizeChoices {
		if abs(choice-size) < abs(petSizeChoices[best]-size) {
			best = i
		}
	}
	return best
}

var interfaceSizeChoices = [...]float32{12, 13, 14, 15, 16}

func defaultInterfaceSize() float32 {
	if runtime.GOOS == "darwin" {
		return 13
	}
	return 14
}

func validInterfaceSize(size float32) bool {
	return size >= minInterfaceSize && size <= maxInterfaceSize
}

// interfaceSizeValue returns the size of the app's own text: the setting,
// or the system's default while it is unset or invalid.
func interfaceSizeValue() float32 {
	if validInterfaceSize(prefs.InterfaceSize) {
		return prefs.InterfaceSize
	}
	return defaultInterfaceSize()
}

func interfaceSizeIndex(size float32) int {
	i := int(size+0.5) - minInterfaceSize
	return min(max(i, 0), len(interfaceSizeChoices)-1)
}

// defaultOpacity 是默认的背景不透明度：既有玻璃质感，又不影响可读性。
const (
	minBackgroundOpacity = 0.2
	defaultOpacity       = 0.75
	minBackgroundBlur    = 0
	maxBackgroundBlur    = 100
	legacyDefaultBlur    = 20
)

func clampBlur(radius int) int {
	return min(max(radius, minBackgroundBlur), maxBackgroundBlur)
}

func blur() int {
	return clampBlur(int(prefs.Blur))
}

// opacity 返回当前窗口背景的不透明度；设置尚未加载时（如测试里）用默认值。
func opacity() float32 {
	if prefs.Opacity < minBackgroundOpacity || prefs.Opacity > 1 {
		return defaultOpacity
	}
	return prefs.Opacity
}

var prefs settings

// languageChoices 是界面语言的取值，"" 表示跟随系统。
var languageChoices = [...]string{"", "zh", "en"}

func languageIndex(value string) int {
	return max(0, slices.Index(languageChoices[:], value))
}

// systemChinese reports whether the computer's preferred language is
// Chinese, as the first launch reads it.
func systemChinese() bool {
	for _, tag := range mygo.App.PreferredLanguages() {
		return strings.HasPrefix(strings.ToLower(tag), "zh")
	}
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANGUAGE", "LANG"} {
		if v := os.Getenv(name); v != "" {
			return strings.HasPrefix(strings.ToLower(v), "zh")
		}
	}
	return false
}

// uiLanguage returns "zh" or "en" for the texts of the app: the setting,
// else the computer's language, so that a Chinese computer starts in
// Chinese and any other in English.
func uiLanguage() string {
	switch prefs.Language {
	case "zh", "en":
		return prefs.Language
	}
	if systemChinese() {
		return "zh"
	}
	return "en"
}

// uiLocale returns the locale tag of the app's texts.
func uiLocale() string {
	if uiLanguage() == "zh" {
		return "zh-CN"
	}
	return "en-US"
}

// applyLanguage gives MyGo's own texts, menus and dialogs the language of
// the setting, and the windows' texts with it.
func applyLanguage() {
	if mygo.App.IsReady() {
		mygo.App.SetLanguages("en", "zh-Hans")
		switch {
		case prefs.Language == "zh":
			mygo.App.SetLocale("zh-Hans")
		case prefs.Language == "en":
			mygo.App.SetLocale("en")
		default:
			mygo.App.SetLocale("")
		}
	}
	locale := uiLocale()
	eachWindowApp(func(x *App) { x.settingsLocale = locale })
	mygo.App.SetMenu((&App{settingsLocale: locale}).menu())
	if settingsViewCurrent != nil {
		settingsViewCurrent.text = settingsStringsFor(locale)
		if settingsWindow != nil {
			settingsWindow.Update(func() { settingsViewCurrent.refresh() })
		}
	}
	for _, x := range allApps() {
		if x.win != nil {
			x.win.Update(func() { x.refresh() })
		}
	}
}

// eachWindowApp runs fn for every open window's App.
func eachWindowApp(fn func(*App)) {
	for _, x := range allApps() {
		fn(x)
	}
}

// setLanguage 保存界面语言设置，并在这一帧之外应用，免得在绘制时重建菜单栏。
func (a *App) setLanguage(value string) error {
	next := prefs
	next.Language = languageChoices[languageIndex(value)]
	if err := saveSettings(next); err != nil {
		return err
	}
	switch {
	case a.win != nil:
		a.win.Update(applyLanguage)
	case settingsWindow != nil:
		settingsWindow.Update(applyLanguage)
	default:
		applyLanguage()
	}
	return nil
}

type themeMode int

const (
	lightMode themeMode = iota
	darkMode
)

var selectedTermThemes [2]*terminal.Theme

func (s settings) themeName(mode themeMode) string {
	if mode == darkMode {
		return s.DarkTheme
	}
	return s.LightTheme
}

func settingsPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".fairyterminal", "config.json"), nil
}

func legacySettingsPaths() []string {
	var paths []string
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths, filepath.Join(home, ".gorex", "config.json"))
	}
	paths = append(paths, filepath.Join(rex.Dir(), "settings.json"))
	return paths
}

func readSettings(path string, legacyPaths ...string) (settings, error) {
	b, err := os.ReadFile(path)
	for _, legacy := range legacyPaths {
		if !errors.Is(err, os.ErrNotExist) {
			break
		}
		if legacy == "" {
			continue
		}
		b, err = os.ReadFile(legacy)
	}
	if errors.Is(err, os.ErrNotExist) {
		return settings{}, nil
	}
	if err != nil {
		return settings{}, err
	}
	var s settings
	// 兼容开发版保存的旧键，配置同时包含两个键时优先读取正式键。
	decoded := struct {
		*settings
		HidePaneTitle         bool  `json:"hidePaneTitle,omitempty"`
		HideTitleBar          bool  `json:"hideTitleBar,omitempty"`
		PetIgnoreReduceMotion *bool `json:"petIgnoreReduceMotion"`
		PetAlwaysAnimate      bool  `json:"petAlwaysAnimate"`
	}{settings: &s}
	if err := json.Unmarshal(b, &decoded); err != nil {
		return settings{}, err
	}
	s.PaneTitleMode = normalizeBarMode(s.PaneTitleMode, decoded.HidePaneTitle)
	s.TitleBarMode = normalizeBarMode(s.TitleBarMode, decoded.HideTitleBar)
	if decoded.PetIgnoreReduceMotion != nil {
		s.PetIgnoreReduceMotion = *decoded.PetIgnoreReduceMotion
	} else {
		s.PetIgnoreReduceMotion = decoded.PetAlwaysAnimate
	}
	if s.Theme != "" && s.LightTheme == "" && s.DarkTheme == "" {
		s.LightTheme, s.DarkTheme = s.Theme, s.Theme
	}
	s.Theme = ""
	return s, nil
}

// readSettingsOrDefault reads the config file, falling back to the
// defaults when it cannot be read or is not valid JSON.
func readSettingsOrDefault(path string, legacyPaths ...string) settings {
	s, err := readSettings(path, legacyPaths...)
	if err != nil {
		applog.Warnf("读取配置失败，已使用默认设置：%v", err)
		return settings{}
	}
	return s
}

func loadSettings() {
	prefs = settings{}
	path, err := settingsPath()
	if err == nil {
		prefs = readSettingsOrDefault(path, legacySettingsPaths()...)
	} else {
		applog.Warnf("定位配置失败，已使用默认设置：%v", err)
	}
	if !validFontSize(prefs.FontSize) {
		prefs.FontSize = defaultFontSize
	}
	if prefs.InterfaceSize != 0 && !validInterfaceSize(prefs.InterfaceSize) {
		applog.Warnf("配置中的 interfaceSize %v 超出 %d 到 %d，已使用默认界面字号", prefs.InterfaceSize, minInterfaceSize, maxInterfaceSize)
		prefs.InterfaceSize = 0
	}
	if prefs.PetSize != 0 && !validPetSize(prefs.PetSize) {
		applog.Warnf("配置中的 petSize %v 超出 %d 到 %d，已使用默认宠物大小", prefs.PetSize, minPetSize, maxPetSize)
		prefs.PetSize = 0
	}
	if !validShell(prefs.Shell) {
		applog.Warnf("配置中的 shell %q 既不是程序名也不是完整路径，已改用登录 Shell", prefs.Shell)
		prefs.Shell = ""
	}
	if cleaned := cleanFallbacks(prefs.FontFallbacks); !slices.Equal(cleaned, prefs.FontFallbacks) {
		applog.Warnf("配置中的 fontFallbacks 含有空字体名，已忽略")
		prefs.FontFallbacks = cleaned
	}
	if cleaned, err := cleanShortcuts(prefs.Shortcuts); err != nil {
		applog.Warnf("配置中的快捷键无效，已使用默认快捷键：%v", err)
		prefs.Shortcuts = nil
	} else {
		prefs.Shortcuts = cleaned
	}
	prefs.LogLevel = strings.ToLower(strings.TrimSpace(prefs.LogLevel))
	if prefs.LogLevel != "" && !slices.Contains(logLevelChoices[:], prefs.LogLevel) {
		applog.Warnf("配置中的 logLevel %q 无效，已使用默认的 error", prefs.LogLevel)
		prefs.LogLevel = ""
	}
	prefs.Opacity = opacity()
	prefs.Blur = blurRadius(blur())
	termFont = prefs.terminalFont()
	for _, mode := range []themeMode{lightMode, darkMode} {
		selectedTermThemes[mode], err = loadTheme(prefs.themeName(mode), mode)
		if err != nil {
			applog.Warnf("读取本地主题失败：%v", err)
		}
	}
	selectedPetPack, err = loadPetPack(prefs.Pet)
	if err != nil {
		applog.Warnf("读取本地宠物失败，已使用默认宠物：%v", err)
	}
	applyAppearance()
}

func loadPetPack(name string) (*petPack, error) {
	if name == "" {
		return nil, nil
	}
	return readLocalPet(name)
}

func loadTheme(name string, mode themeMode) (*terminal.Theme, error) {
	if builtin := findBuiltinTheme(name); builtin != nil {
		return builtin.terminalTheme(mode), nil
	}
	return readLocalTheme(name)
}

func validFontSize(size float32) bool {
	return size >= minFontSize && size <= maxFontSize
}

// cleanFallbacks trims each family and leaves out blanks.
func cleanFallbacks(fallbacks []string) []string {
	var out []string
	for _, family := range fallbacks {
		if family = strings.TrimSpace(family); family != "" {
			out = append(out, family)
		}
	}
	return out
}

func (s settings) terminalFont() terminal.Font {
	family := strings.TrimSpace(s.FontFamily)
	// Pango 不会在逗号分隔的字体列表里解析 generic 字体名（serif、
	// sans-serif 等），会直接跳到后面的具体字体；用户选了 generic
	// 字体时单独使用它，让系统映射到实际字体。
	if isGenericFontFamily(family) {
		return terminal.Font{Family: family, Size: s.FontSize, LineHeight: 1}
	}
	families := make([]string, 0, len(s.FontFallbacks)+2)
	if family != "" {
		families = append(families, family)
	}
	families = append(families, cleanFallbacks(s.FontFallbacks)...)
	families = append(families, defaultFontFamily)
	return terminal.Font{Family: strings.Join(families, ", "), Size: s.FontSize, LineHeight: 1}
}

func isGenericFontFamily(family string) bool {
	switch strings.ToLower(strings.TrimSpace(family)) {
	case "serif", "sans-serif", "monospace", "system-ui", "ui-serif", "ui-sans-serif", "ui-monospace":
		return true
	}
	return false
}

func writeSettings(path string, s settings) error {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".config-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, writeErr := f.Write(append(b, '\n'))
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func saveSettings(next settings) error {
	path, err := settingsPath()
	if err != nil {
		return err
	}
	if err := writeSettings(path, next); err != nil {
		return err
	}
	prefs = next
	return nil
}

// setShortcut saves the keys of a command; a nil list removes the
// override so the command takes its default keys again, and an empty list
// unbinds it. Invalid or conflicting keys are refused before saving.
func (a *App) setShortcut(name string, keys []string) error {
	next := prefs
	next.Shortcuts = maps.Clone(prefs.Shortcuts)
	if keys == nil {
		delete(next.Shortcuts, name)
		if len(next.Shortcuts) == 0 {
			next.Shortcuts = nil
		}
	} else {
		if next.Shortcuts == nil {
			next.Shortcuts = map[string][]string{}
		}
		next.Shortcuts[name] = append([]string{}, keys...)
	}
	if err := validateShortcuts(next.Shortcuts); err != nil {
		return err
	}
	if err := saveSettings(next); err != nil {
		return err
	}
	a.shortcutsChanged()
	return nil
}

// resetShortcut gives a command its own keys back.
func (a *App) resetShortcut(name string) error {
	return a.setShortcut(name, nil)
}

// resetShortcuts removes every custom shortcut so all commands take
// their default keys again.
func (a *App) resetShortcuts() error {
	if len(prefs.Shortcuts) == 0 {
		return nil
	}
	next := prefs
	next.Shortcuts = nil
	if err := saveSettings(next); err != nil {
		return err
	}
	a.shortcutsChanged()
	return nil
}

// shortcutsChanged rebuilds the menus with the new accelerators and
// redraws every window.
func (a *App) shortcutsChanged() {
	apply := func() {
		if mygo.App.IsReady() {
			mygo.App.SetMenu((&App{settingsLocale: uiLocale()}).menu())
		}
		a.invalidateAll()
		if settingsWindow != nil {
			settingsViewCurrent.refresh()
		}
	}
	switch {
	case settingsWindow != nil:
		settingsWindow.Update(apply)
	case a.win != nil:
		a.win.Update(apply)
	default:
		apply()
	}
}

func applyAppearance() {
	switch prefs.Appearance {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

var appearanceChoices = [...]string{"", "light", "dark"}

func appearanceIndex(value string) int {
	return max(0, slices.Index(appearanceChoices[:], value))
}

// logLevelChoices 是开发者菜单里可选的日志级别，第一项是默认的错误级别。
var logLevelChoices = [...]string{"error", "warn", "info", "debug"}

func logLevelIndex(value string) int {
	return max(0, slices.Index(logLevelChoices[:], strings.ToLower(strings.TrimSpace(value))))
}

// applyLogLevel sets the app's log level and tells a running session server
// to do the same.
func applyLogLevel(value string) {
	level := applog.Parse(value)
	applog.Set(level)
	if rexClient != nil {
		if err := rexClient.SetLogLevel(level.String()); err != nil {
			applog.Debugf("通知会话服务端日志级别失败：%v", err)
		}
	}
}

// setLogLevel saves the level chosen in the Developer menu and applies it now.
func (a *App) setLogLevel(value string) {
	next := prefs
	next.LogLevel = logLevelChoices[logLevelIndex(value)]
	if err := saveSettings(next); err != nil {
		applog.Errorf("保存日志级别失败：%v", err)
		// 保存失败时仍在本次运行中生效，便于复现问题。
		prefs.LogLevel = next.LogLevel
	}
	applyLogLevel(next.LogLevel)
	if mygo.App.IsReady() {
		if item := logLevelItems[logLevelIndex(next.LogLevel)]; item != nil {
			item.SetChecked(true)
		}
	}
	applog.Infof("日志级别已切换为 %s", applog.Parse(next.LogLevel))
}

func (a *App) setAppearance(v string) {
	if err := a.saveAppearance(v); err != nil {
		applog.Errorf("保存外观设置失败：%v", err)
	}
}

// setInterfaceSize saves the app's own text size, in pixels, and redraws
// every open window with it.
func (a *App) setInterfaceSize(size float32) error {
	size = min(max(size, minInterfaceSize), maxInterfaceSize)
	next := prefs
	next.InterfaceSize = size
	if err := saveSettings(next); err != nil {
		return err
	}
	a.invalidateAll()
	if settingsWindow != nil {
		settingsViewCurrent.refresh()
	}
	return nil
}

func (a *App) saveAppearance(value string) error {
	next := prefs
	next.Appearance = appearanceChoices[appearanceIndex(value)]
	defer func() {
		if mygo.App.IsReady() {
			if item := appearanceItems[appearanceIndex(prefs.Appearance)]; item != nil {
				item.SetChecked(true)
			}
		}
		if settingsWindow != nil {
			settingsViewCurrent.refresh()
		}
	}()
	if err := saveSettings(next); err != nil {
		return err
	}
	if mygo.App.IsReady() {
		applyAppearance()
	}
	return nil
}

// 来自菜单的设置变更需要同步，滑块自身的事件应保留拖动中的控件。
func refreshBackgroundSettings() {
	if v := settingsViewCurrent; v != nil {
		percent := math.Round(float64(opacity()) * 100)
		if v.backgroundOpacity != percent || v.backgroundBlur != float64(blur()) {
			v.backgroundOpacity = percent
			v.backgroundBlur = float64(blur())
			v.refresh()
		}
	}
}
func (a *App) setOpacity(o float32) {
	if err := a.setBackgroundOpacity(o); err != nil {
		applog.Errorf("保存背景不透明度失败：%v", err)
	}
}

func (a *App) setBackgroundOpacity(o float32) error {
	// 保留两位小数，免得步进累积出 0.7999999 这样的值。
	o = float32(int(min(max(o, minBackgroundOpacity), 1)*100+0.5)) / 100
	if o == opacity() {
		return nil
	}
	next := prefs
	next.Opacity = o
	if err := saveSettings(next); err != nil {
		return err
	}
	a.invalidateAll()
	refreshBackgroundSettings()
	return nil
}

func (a *App) setBackgroundBlur(radius int) error {
	radius = clampBlur(radius)
	if radius == blur() {
		return nil
	}
	next := prefs
	next.Blur = blurRadius(radius)
	if err := saveSettings(next); err != nil {
		return err
	}
	a.eachApp(func(x *App) { applyWindowBlur(x.win, radius) })
	refreshBackgroundSettings()
	return nil
}

func (a *App) setFontSize(size float32) {
	size = min(max(size, minFontSize), maxFontSize)
	if err := a.setTerminalFont(prefs.FontFamily, size, prefs.Shell, prefs.FontFallbacks); err != nil {
		applog.Errorf("保存终端字号失败：%v", err)
	}
}

func (a *App) setTerminalFont(family string, size float32, shell string, fallbacks []string) error {
	next := prefs
	next.FontFamily, next.FontSize, next.Shell = strings.TrimSpace(family), size, strings.TrimSpace(shell)
	next.FontFallbacks = cleanFallbacks(fallbacks)
	if err := saveSettings(next); err != nil {
		return err
	}
	termFont = prefs.terminalFont()
	a.forEachTerminal(func(t *terminal.Terminal) { t.SetFont(termFont) })
	a.invalidateAll()
	return nil
}

func terminalCopyOnSelect(enabled bool) terminal.CopyOnSelect {
	if enabled {
		return terminal.CopyOnSelectClipboard
	}
	return terminal.CopyOnSelectNone
}

var cursorStyleChoices = [...]string{"", "underline", "bar"}

func cursorStyleIndex(value string) int {
	switch value {
	case "underline":
		return 1
	case "bar":
		return 2
	default:
		return 0
	}
}

func terminalCursorStyle(value string) terminal.CursorStyle {
	switch cursorStyleIndex(value) {
	case 1:
		return terminal.CursorUnderline
	case 2:
		return terminal.CursorBar
	default:
		return terminal.CursorBlock
	}
}

func cursorStyleSequence(value string) []byte {
	switch cursorStyleIndex(value) {
	case 1:
		return []byte("\x1b[3 q")
	case 2:
		return []byte("\x1b[5 q")
	default:
		return []byte("\x1b[1 q")
	}
}

func (a *App) setCursorStyle(value string) error {
	next := prefs
	next.CursorStyle = cursorStyleChoices[cursorStyleIndex(value)]
	if err := saveSettings(next); err != nil {
		return err
	}
	seq := cursorStyleSequence(next.CursorStyle)
	a.forEachTerminal(func(t *terminal.Terminal) { t.Feed(seq) })
	a.invalidateAll()
	return nil
}

func (a *App) setTerminalOptions(paneMode, titleMode barMode, copyOnSelect, verticalTabs bool) error {
	layoutChanged := prefs.PaneTitleMode != paneMode || prefs.TitleBarMode != titleMode || prefs.VerticalTabs != verticalTabs
	copyChanged := prefs.CopyOnSelect != copyOnSelect
	next := prefs
	next.PaneTitleMode, next.TitleBarMode = paneMode, titleMode
	next.CopyOnSelect = copyOnSelect
	next.VerticalTabs = verticalTabs
	if err := saveSettings(next); err != nil {
		return err
	}
	if copyChanged {
		mode := terminalCopyOnSelect(copyOnSelect)
		a.forEachTerminal(func(t *terminal.Terminal) { t.SetCopyOnSelect(mode) })
	}
	if layoutChanged {
		a.invalidateAll()
	}
	return nil
}

// setPetVisible saves whether the pet shows, redrawing every window.
func (a *App) setPetVisible(show bool) error {
	next := prefs
	next.HidePet = !show
	if err := saveSettings(next); err != nil {
		return err
	}
	a.invalidateAll()
	return nil
}

// setPetPos saves where the pet was left in a window, her top-left in DIPs.
func (a *App) setPetPos(pos [2]float32) error {
	next := prefs
	next.PetPos = &pos
	return saveSettings(next)
}

// resetPetPos forgets where the pet was dragged to, so she returns to the
// bottom-right corner.
func (a *App) resetPetPos() error {
	next := prefs
	next.PetPos = nil
	return saveSettings(next)
}

// setPetIgnoreReduceMotion saves whether the pet ignores the system's
// reduce-motion preference, redrawing every window.
func (a *App) setPetIgnoreReduceMotion(ignore bool) error {
	next := prefs
	next.PetIgnoreReduceMotion = ignore
	if err := saveSettings(next); err != nil {
		return err
	}
	a.invalidateAll()
	return nil
}

// autoCheckUpdatesEnabled 返回是否开启每日首次打开自动检查更新（默认开启）。
func autoCheckUpdatesEnabled() bool {
	return prefs.AutoCheckUpdates == nil || *prefs.AutoCheckUpdates
}

// setAutoCheckUpdates 保存是否开启自动检查更新设置。
func (a *App) setAutoCheckUpdates(enabled bool) error {
	next := prefs
	v := enabled
	next.AutoCheckUpdates = &v
	return saveSettings(next)
}

// recordAutoUpdateCheckDate 记录今天已执行过自动更新检查。
func recordAutoUpdateCheckDate(date string) error {
	next := prefs
	next.LastUpdateCheckDate = date
	return saveSettings(next)
}

// setPetSize saves the pet's width in DIPs, redrawing every window.
func (a *App) setPetSize(size float32) error {
	next := prefs
	next.PetSize = size
	if err := saveSettings(next); err != nil {
		return err
	}
	a.invalidateAll()
	return nil
}

// setPetPack 保存选中的宠物包并即时刷新所有窗口的宠物。
func (a *App) setPetPack(id string, pack *petPack) error {
	next := prefs
	next.Pet = id
	if err := saveSettings(next); err != nil {
		return err
	}
	if id == "" {
		selectedPetPack = nil
	} else {
		selectedPetPack = pack
	}
	a.eachApp(func(x *App) { x.pet.resetPack() })
	a.invalidateAll()
	return nil
}

func (a *App) setTerminalTheme(mode themeMode, name string, theme *terminal.Theme) error {
	next := prefs
	if mode == darkMode {
		next.DarkTheme = name
	} else {
		next.LightTheme = name
	}
	if err := saveSettings(next); err != nil {
		return err
	}
	selectedTermThemes[mode] = theme
	light, dark := terminalThemes()
	a.forEachTerminal(func(t *terminal.Terminal) { t.SetTheme(light, dark) })
	a.invalidateAll()
	return nil
}

func terminalThemes() (light, dark *terminal.Theme) {
	light, dark = lightTerm, darkTerm
	if theme := selectedTermThemes[lightMode]; theme != nil {
		light = theme
	}
	if theme := selectedTermThemes[darkMode]; theme != nil {
		dark = theme
	}
	return light, dark
}

// forEachTerminal runs fn for the terminals of every window.
func (a *App) forEachTerminal(fn func(*terminal.Terminal)) {
	a.eachApp(func(x *App) {
		for _, t := range x.tabs {
			for _, p := range t.panes() {
				if p.term != nil {
					fn(p.term)
				}
			}
		}
	})
}
