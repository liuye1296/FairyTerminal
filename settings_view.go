package main

import (
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"

	"gorex/internal/applog"
)

const (
	sectionGeneral = iota
	sectionAppearance
	sectionTerminal
	sectionShortcuts
	sectionPet
)

type themeOption struct {
	name  string
	theme *terminal.Theme
}

type petOption struct {
	id       string
	pack     *petPack
	remote   *remotePetSpec
	preview  *ui.Bitmap
	previewW float32
	previewH float32
}

type settingsView struct {
	app                         *App
	text                        settingsStrings
	section                     int
	appearance                  int
	interfaceSize               int
	themes                      [2][]themeOption
	shelves                     [2]ui.ScrollState
	pets                        []petOption
	petShelfScroll              ui.ScrollState
	petStatus                   string
	petStatusError              bool
	importingPet                bool
	downloadingPetID            string
	query                       string
	shell                       string
	family                      string
	fallbacks                   []string
	size                        float64
	generalStatus               string
	generalError                bool
	themeStatus, fontStatus     string
	themeError, importing       bool
	fontError, fontDirty        bool
	backgroundOpacity           float64
	backgroundBlur              float64
	backgroundStatus            string
	showPaneTitle, showTitleBar barMode
	copyOnSelect, verticalTabs  bool
	autoCheckUpdates            bool
	updateSettingErr            bool
	showPet                     bool
	petSize                     int
	petIgnoreReduceMotion       bool
	cursorStyle                 int
	language                    int
	displayError                bool
	shortcutQuery               string
	recording                   string
	shortcutStatus              string
	shortcutErr                 bool
}

func newSettingsView(a *App) *settingsView {
	v := &settingsView{
		app: a, text: settingsStringsFor(a.settingsLocale),
		appearance:            appearanceIndex(prefs.Appearance),
		interfaceSize:         interfaceSizeIndex(interfaceSizeValue()),
		shell:                 prefs.Shell,
		family:                prefs.FontFamily,
		fallbacks:             slices.Clone(prefs.FontFallbacks),
		size:                  float64(termFont.Size),
		backgroundOpacity:     math.Round(float64(opacity()) * 100),
		backgroundBlur:        float64(blur()),
		showPaneTitle:         prefs.PaneTitleMode,
		showTitleBar:          prefs.TitleBarMode,
		copyOnSelect:          prefs.CopyOnSelect,
		verticalTabs:          prefs.VerticalTabs,
		autoCheckUpdates:      autoCheckUpdatesEnabled(),
		showPet:               !prefs.HidePet,
		petSize:               petSizeIndex(petSizeValue()),
		petIgnoreReduceMotion: prefs.PetIgnoreReduceMotion,
		cursorStyle:           cursorStyleIndex(prefs.CursorStyle),
		language:              languageIndex(prefs.Language),
	}
	v.reloadThemes()
	v.reloadPets()
	return v
}

func newPetOption(pack *petPack) petOption {
	opt := petOption{id: pack.id, pack: pack}
	if img, err := pack.previewImage(); err == nil {
		b := img.Bounds()
		opt.preview = ui.NewBitmap(img)
		opt.previewW, opt.previewH = float32(b.Dx()), float32(b.Dy())
	}
	return opt
}

func newRemotePetOption(spec remotePetSpec) petOption {
	s := spec
	opt := petOption{id: spec.id, remote: &s}
	if img, err := spec.previewImage(); err == nil {
		b := img.Bounds()
		opt.preview = ui.NewBitmap(img)
		opt.previewW, opt.previewH = float32(b.Dx()), float32(b.Dy())
	}
	return opt
}

func (v *settingsView) reloadPets() {
	v.pets = []petOption{newPetOption(builtinPetPack())}
	names, err := localPetNames()
	if err != nil {
		applog.Errorf("读取宠物目录失败：%v", err)
		v.petStatus, v.petStatusError = v.text.petReadError, true
		return
	}
	localPacks := make(map[string]*petPack, len(names))
	for _, name := range names {
		pack, err := readLocalPet(name)
		if err != nil {
			applog.Warnf("跳过无效的本地宠物 %q：%v", name, err)
			continue
		}
		localPacks[name] = pack
	}
	// 默认展示官方支持的在线宠物（已下载则直接走本地缓存，未下载则点击卡片按需下载）。
	listed := make(map[string]bool, len(officialRemotePets))
	for _, spec := range officialRemotePets {
		listed[spec.id] = true
		if pack, ok := localPacks[spec.id]; ok {
			v.pets = append(v.pets, newPetOption(pack))
		} else {
			v.pets = append(v.pets, newRemotePetOption(spec))
		}
	}
	for _, name := range names {
		if listed[name] {
			continue
		}
		if pack, ok := localPacks[name]; ok {
			v.pets = append(v.pets, newPetOption(pack))
		}
	}
}

func (v *settingsView) reloadThemes() {
	v.themes[lightMode] = []themeOption{{theme: lightTerm}}
	v.themes[darkMode] = []themeOption{{theme: darkTerm}}
	for i := range builtinThemes {
		b := &builtinThemes[i]
		if light := b.terminalTheme(lightMode); light != nil {
			v.themes[lightMode] = append(v.themes[lightMode], themeOption{b.id, light})
		}
		if dark := b.terminalTheme(darkMode); dark != nil {
			v.themes[darkMode] = append(v.themes[darkMode], themeOption{b.id, dark})
		}
	}
	names, err := localThemeNames()
	if err != nil {
		applog.Errorf("读取 GoRex 主题目录失败：%v", err)
		v.themeStatus, v.themeError = v.text.themeReadError, true
		return
	}
	for _, name := range names {
		theme, err := readLocalTheme(name)
		if err != nil {
			continue
		}
		bg := theme.Background
		mode := appearanceMode(299*int(bg.R)+587*int(bg.G)+114*int(bg.B) < 128*1000)
		for _, shelf := range []themeMode{lightMode, darkMode} {
			if shelf == mode || prefs.themeName(shelf) == name && selectedTermThemes[shelf] != nil {
				v.themes[shelf] = append(v.themes[shelf], themeOption{name, theme})
			}
		}
	}
}

func (a *App) openSettings() {
	if settingsWindow != nil {
		settingsWindow.Focus()
		return
	}
	v := newSettingsView(a)
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: v.text.title, Width: 900, Height: 800, MinWidth: 560, MinHeight: 500,
		Content: ui.View(v.view),
	})
	settingsWindow = win
	settingsViewCurrent = v
	win.OnClosed(func() {
		if v.fontDirty {
			v.saveFont()
		}
		settingsWindow, settingsViewCurrent = nil, nil
	})
}

func (v *settingsView) view(c *ui.Context) {
	k := applyWindowTheme(c)
	generalBadge := ui.Hex("#2563eb")
	themesBadge, terminalBadge := ui.Hex("#6d50bb"), ui.Hex("#247760")
	shortcutsBadge, petBadge := ui.Hex("#b45309"), ui.Hex("#be185d")
	if selectedTermThemes[appearanceMode(c.Theme().Dark)] != nil {
		generalBadge, themesBadge, terminalBadge = c.Theme().Accent, c.Theme().Accent, k.busy
	}
	ui.Row(c).Fill().AlignItems(ui.Stretch).Background(k.settingsBackground).Children(func() {
		ui.Column(c).Width(settingsSidebarWidth).Shrink(0).Padding(22, 12).Gap(6).Background(k.settingsSidebar).Children(func() {
			v.navItem(c, k, sectionGeneral, v.text.general, "settings-2", generalBadge)
			v.navItem(c, k, sectionAppearance, v.text.appearance, "layout-grid", themesBadge)
			v.navItem(c, k, sectionTerminal, v.text.terminal, "terminal", terminalBadge)
			v.navItem(c, k, sectionShortcuts, v.text.shortcuts, "keyboard", shortcutsBadge)
			v.navItem(c, k, sectionPet, v.text.pet, "sparkles", petBadge)
		})
		ui.Box(c).Width(1).Shrink(0).Background(k.panelBorder)
		ui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Padding(22, settingsContentInset).Gap(14).Children(func() {
			switch v.section {
			case sectionGeneral:
				v.showGeneral(c, k)
			case sectionAppearance:
				v.showThemes(c, k)
			case sectionTerminal:
				v.showTerminal(c, k)
			case sectionShortcuts:
				v.shortcuts(c, k)
			default:
				v.petSettings(c, k)
			}
		})
	})
	if v.recording == "" && c.Shortcut(0, ui.KeyEscape) && settingsWindow != nil {
		settingsWindow.Close()
	}
}

func (v *settingsView) navItem(c *ui.Context, k *colors, section int, label, glyph string, accent ui.Color) {
	button := ui.ButtonBase(c.Key(section)).Role(ui.RoleButton).Label(label).Height(41).Padding(0, 9).Radius(9)
	if v.section == section {
		button.Background(k.panelSel)
	} else if button.Hovered() {
		button.Background(k.hover)
	}
	button.Children(func() {
		ui.Row(c).Grow(1).AlignItems(ui.Center).Gap(9).Children(func() {
			ui.Box(c).Size(25, 25).Radius(7).Background(accent).Center().Children(func() {
				ui.Icon(c, icon(glyph)).Size(15, 15).TextColor(contrastingInk(accent))
			})
			ui.Text(c, label).FontSize(uiFontSize(14)).FontWeight(600).TextColor(k.text)
		})
	})
	if button.Clicked() {
		if v.section == sectionTerminal && section != sectionTerminal && v.fontDirty {
			v.saveFont()
		}
		v.section = section
		c.Invalidate()
	}
}

func (v *settingsView) showGeneral(c *ui.Context, k *colors) {
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, v.text.general).FontSize(uiFontSize(24)).FontWeight(700).TextColor(k.text).Grow(1)
		if ui.Button(c, v.text.editConfig).Clicked() {
			v.app.openConfigFile(v.text)
		}
	})
	ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Gap(16).Children(func() {
			ui.Column(c).FillWidth().Padding(11, themeShelfInset, 13).Gap(10).Radius(13).
				Background(k.hover).Border(1, k.panelBorder).Children(func() {
				ui.Text(c, v.text.generalInterface).FontSize(uiFontSize(15)).FontWeight(700).TextColor(k.text)
				ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
					ui.Text(c, v.text.language).FontSize(uiFontSize(13)).TextColor(k.text).Grow(1)
					langOptions := []string{v.text.languageSystem, v.text.languageZh, v.text.languageEn}
					v.language = languageIndex(prefs.Language)
					selected := langOptions[v.language]
					if ui.Select(c, &selected, langOptions).Label(v.text.language).Width(160).Changed() {
						if idx := slices.Index(langOptions, selected); idx >= 0 {
							v.generalStatus, v.generalError = "", false
							v.language = idx
							if err := v.app.setLanguage(languageChoices[idx]); err != nil {
								applog.Errorf("保存语言设置失败：%v", err)
								v.generalStatus, v.generalError = v.text.displayError, true
								v.language = languageIndex(prefs.Language)
							}
							c.Invalidate()
						}
					}
				})
				ui.Box(c).Height(1).Background(k.panelBorder)
				ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
					ui.Text(c, v.text.interfaceSize).FontSize(uiFontSize(13)).TextColor(k.text).Grow(1)
					sizeOptions := make([]string, len(interfaceSizeChoices))
					for i, size := range interfaceSizeChoices {
						sizeOptions[i] = fmt.Sprintf("%.0f px", size)
					}
					v.interfaceSize = interfaceSizeIndex(interfaceSizeValue())
					selected := sizeOptions[v.interfaceSize]
					if ui.Select(c, &selected, sizeOptions).Label(v.text.interfaceSize).Width(120).Changed() {
						if idx := slices.Index(sizeOptions, selected); idx >= 0 {
							v.generalStatus, v.generalError = "", false
							v.interfaceSize = idx
							if err := v.app.setInterfaceSize(interfaceSizeChoices[idx]); err != nil {
								applog.Errorf("保存界面字号失败：%v", err)
								v.generalStatus, v.generalError = v.text.interfaceSizeError, true
								v.interfaceSize = interfaceSizeIndex(interfaceSizeValue())
							}
							c.Invalidate()
						}
					}
				})
				ui.Box(c).Height(1).Background(k.panelBorder)
				ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
					ui.Text(c, v.text.confirmClose).FontSize(uiFontSize(13)).TextColor(k.text).Grow(1)
					labels := []string{v.text.confirmAny, v.text.confirmLast, v.text.confirmNever}
					selected := labels[max(0, slices.Index(closeModes, prefs.ConfirmClose))]
					if ui.Select(c, &selected, labels).Label(v.text.confirmClose).Width(160).Changed() {
						if i := slices.Index(labels, selected); i >= 0 {
							next := prefs
							next.ConfirmClose = closeModes[i]
							v.generalStatus, v.generalError = "", false
							if err := saveSettings(next); err != nil {
								applog.Errorf("保存关闭确认设置失败：%v", err)
								v.generalStatus, v.generalError = v.text.displayError, true
							}
							c.Invalidate()
						}
					}
				})
				if v.generalStatus != "" {
					color := k.textMuted
					if v.generalError {
						color = k.attention
					}
					ui.Text(c, v.generalStatus).FontSize(uiFontSize(12)).TextColor(color)
				}
			})
			v.showLayoutSettings(c, k)
			v.showUpdateSettings(c, k)
		})
	})
}

func (v *settingsView) showUpdateSettings(c *ui.Context, k *colors) {
	checking, statusText, statusErr := currentUpdateStatus()
	ui.Column(c).FillWidth().Padding(11, themeShelfInset, 13).Gap(10).Radius(13).
		Background(k.hover).Border(1, k.panelBorder).Children(func() {
		ui.Text(c, v.text.updates).FontSize(uiFontSize(15)).FontWeight(700).TextColor(k.text)
		v.autoCheckUpdates = autoCheckUpdatesEnabled()
		if v.displayToggle(c, k, v.text.autoCheckUpdates, &v.autoCheckUpdates) {
			v.updateSettingErr = false
			if err := v.app.setAutoCheckUpdates(v.autoCheckUpdates); err != nil {
				applog.Errorf("保存自动更新设置失败：%v", err)
				v.updateSettingErr = true
				v.autoCheckUpdates = autoCheckUpdatesEnabled()
			}
			c.Invalidate()
		}
		ui.Box(c).Height(1).Background(k.panelBorder)
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			verLabel := fmt.Sprintf(v.text.updateCurrentVersion, displayVersion(appVersion()))
			ui.Text(c, verLabel).FontSize(uiFontSize(13)).TextColor(k.textMuted).Grow(1)
			btnLabel := v.text.checkForUpdates
			if checking {
				btnLabel = v.text.checkingUpdates
			}
			if ui.Button(c, btnLabel).Disabled(checking).Clicked() {
				checkForUpdatesManual()
			}
		})
		if v.updateSettingErr {
			ui.Text(c, v.text.updateSettingError).FontSize(uiFontSize(12)).TextColor(k.attention)
		} else if statusText != "" {
			color := k.textMuted
			if statusErr {
				color = k.attention
			}
			ui.Text(c, statusText).FontSize(uiFontSize(12)).TextColor(color)
		}
	})
}

func (v *settingsView) showThemes(c *ui.Context, k *colors) {
	active := appearanceMode(c.Theme().Dark)
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, v.text.appearance).FontSize(uiFontSize(24)).FontWeight(700).TextColor(k.text).Grow(1)
		if ui.Button(c, v.text.importTheme).Disabled(v.importing).Clicked() {
			v.chooseThemeFile()
		}
	})
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, v.text.appearance).FontSize(uiFontSize(13)).TextColor(k.text).Grow(1)
		control := ui.Segmented(c, &v.appearance, v.text.system, v.text.light, v.text.dark).Label(v.text.appearance)
		if control.Changed() && v.appearance >= 0 && v.appearance < len(appearanceChoices) {
			v.themeStatus, v.themeError = "", false
			if err := v.app.saveAppearance(appearanceChoices[v.appearance]); err != nil {
				applog.Errorf("保存外观设置失败：%v", err)
				v.themeStatus, v.themeError = v.text.appearanceError, true
			}
		}
		if saved := appearanceIndex(prefs.Appearance); saved != v.appearance {
			v.appearance = saved
			c.Invalidate()
		}
	})
	search := ui.SearchField(c, &v.query).Label(v.text.themeSearch).Placeholder(v.text.themeSearch).Height(34)
	if search.Changed() {
		for mode := range v.shelves {
			v.shelves[mode].X = 0
		}
	}
	ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Gap(18).Children(func() {
			v.themeShelf(c.Key(lightMode), k, lightMode, active == lightMode, v.text.light)
			v.themeShelf(c.Key(darkMode), k, darkMode, active == darkMode, v.text.dark)
			v.showBackgroundSettings(c, k)
		})
	})
	if v.themeStatus != "" {
		color := k.textMuted
		if v.themeError {
			color = k.attention
		}
		ui.Text(c, v.themeStatus).FontSize(uiFontSize(12)).TextColor(color)
	}
}

func (v *settingsView) showLayoutSettings(c *ui.Context, k *colors) {
	ui.Column(c).FillWidth().Padding(11, themeShelfInset, 13).Gap(9).Radius(13).
		Background(k.hover).Border(1, k.panelBorder).Children(func() {
		ui.Text(c, v.text.windowLayout).FontSize(uiFontSize(15)).FontWeight(700).TextColor(k.text)
		titleBarChanged := v.barSelect(c, k, v.text.showTitleBar, &v.showTitleBar)
		verticalTabsChanged := v.displayToggle(c, k, v.text.verticalTabs, &v.verticalTabs)
		paneTitleChanged := v.barSelect(c, k, v.text.showPaneTitle, &v.showPaneTitle)
		if titleBarChanged || verticalTabsChanged || paneTitleChanged {
			v.saveTerminalOptions(c)
		}
		if v.displayError {
			ui.Text(c, v.text.displayError).FontSize(uiFontSize(12)).TextColor(k.attention)
		}
	})
}

func (v *settingsView) barSelect(c *ui.Context, k *colors, label string, mode *barMode) bool {
	labels := []string{v.text.barAlways, v.text.barHover, v.text.barHidden}
	selected := labels[max(0, slices.Index(barModes, *mode))]
	changed := false
	ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Text(c, label).FontSize(uiFontSize(13)).TextColor(k.text).Grow(1)
		if ui.Select(c, &selected, labels).Label(label).Width(160).Changed() {
			if i := slices.Index(labels, selected); i >= 0 {
				*mode = barModes[i]
				changed = true
			}
		}
	})
	return changed
}

// displayToggle draws a labeled switch, returning whether it changed.
func (v *settingsView) displayToggle(c *ui.Context, k *colors, label string, on *bool) bool {
	var changed bool
	ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Text(c, label).FontSize(uiFontSize(13)).TextColor(k.text).Grow(1)
		changed = ui.Switch(c, on).Label(label).Changed()
	})
	return changed
}

// saveTerminalOptions saves the window/tab display switches, rolling them
// back to the saved settings when saving fails.
func (v *settingsView) saveTerminalOptions(c *ui.Context) {
	err := v.app.setTerminalOptions(v.showPaneTitle, v.showTitleBar, v.copyOnSelect, v.verticalTabs)
	v.displayError = err != nil
	if err != nil {
		applog.Errorf("保存终端显示设置失败：%v", err)
		v.showPaneTitle, v.showTitleBar = prefs.PaneTitleMode, prefs.TitleBarMode
		v.copyOnSelect, v.verticalTabs = prefs.CopyOnSelect, prefs.VerticalTabs
	}
	c.Invalidate()
}

// petSettings shows the pet selector, import action, switch and size.
func (v *settingsView) petSettings(c *ui.Context, k *colors) {
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, v.text.pet).FontSize(uiFontSize(24)).FontWeight(700).TextColor(k.text).Grow(1)
		if ui.Button(c, v.text.importPet).Disabled(v.importingPet || v.downloadingPetID != "").Clicked() {
			v.choosePetDirectory()
		}
	})
	ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Gap(12).Children(func() {
			v.petShelf(c, k)
			if v.petStatus != "" {
				color := k.textMuted
				if v.petStatusError {
					color = k.attention
				}
				ui.Text(c, v.petStatus).FontSize(uiFontSize(12)).TextColor(color)
			}
			ui.Column(c).FillWidth().Padding(11, themeShelfInset, 13).Gap(9).Radius(13).
				Background(k.hover).Border(1, k.panelBorder).Children(func() {
				if v.displayToggle(c, k, v.text.showPet, &v.showPet) {
					v.savePetVisible(c)
				}
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, v.text.petSize).FontSize(uiFontSize(13)).TextColor(k.text).Grow(1)
					labels := make([]string, len(petSizeChoices))
					for i, size := range petSizeChoices {
						labels[i] = fmt.Sprintf("%.0f px", size)
					}
					control := ui.Segmented(c, &v.petSize, labels...).Label(v.text.petSize)
					if control.Changed() && v.petSize >= 0 && v.petSize < len(petSizeChoices) {
						v.savePetSize(c)
					}
					if saved := petSizeIndex(petSizeValue()); saved != v.petSize {
						v.petSize = saved
						c.Invalidate()
					}
				})
				if v.displayToggle(c, k, v.text.petIgnoreReduceMotion, &v.petIgnoreReduceMotion) {
					v.savePetIgnoreReduceMotion(c)
				}
				if v.displayError {
					ui.Text(c, v.text.displayError).FontSize(uiFontSize(12)).TextColor(k.attention)
				}
			})
			ui.Text(c, v.text.petHint).FontSize(uiFontSize(12)).TextColor(k.textMuted)
		})
	})
}

func (v *settingsView) petLabel(opt petOption) string {
	if opt.id == "" {
		return v.text.petDefault
	}
	if opt.pack != nil && opt.pack.name != "" {
		return opt.pack.name
	}
	if opt.remote != nil && opt.remote.name != "" {
		return opt.remote.name
	}
	return opt.id
}

func (v *settingsView) petShelf(c *ui.Context, k *colors) {
	scroll := &v.petShelfScroll
	ui.Column(c).FillWidth().MinWidth(0).Padding(11, themeShelfInset, 7).Gap(6).Radius(13).
		Background(k.hover).Border(1, k.panelBorder).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Height(27).Gap(8).Children(func() {
			ui.Text(c, v.text.petList).FontSize(uiFontSize(15)).FontWeight(700).TextColor(k.text)
			ui.Spacer(c)
			if shelfArrow(c, k, "‹", v.text.previousPets, scroll.X <= 0).Clicked() {
				scroll.X = max(0, scroll.X-2*themeCardStride)
			}
			if shelfArrow(c, k, "›", v.text.nextPets, scroll.X >= scroll.MaxX).Clicked() {
				scroll.X = min(scroll.MaxX, scroll.X+2*themeCardStride)
			}
		})
		strip := ui.ScrollHorizontal(c).FillWidth().MinWidth(0).Height(115).TrackScroll(scroll)
		strip.Children(func() {
			for _, opt := range v.pets {
				v.petCard(c.Key(opt.id), k, opt)
			}
		})
	})
}

func (v *settingsView) petCard(c *ui.Context, k *colors, opt petOption) {
	label := v.petLabel(opt)
	selectedID := ""
	if selectedPetPack != nil {
		selectedID = prefs.Pet
	}
	selected := selectedID == opt.id
	accent := ui.Hex("#535cd5")
	checkInk := ui.Hex("#ffffff")
	if c.Theme().Dark {
		accent = ui.Hex("#a6aaff")
		checkInk = ui.Hex("#101024")
	}
	if selectedTermThemes[appearanceMode(c.Theme().Dark)] != nil {
		accent, checkInk = c.Theme().Accent, c.Theme().AccentText
	}
	card := ui.ButtonBase(c).Role(ui.RoleRadio).Checked(selected).Label(label).Tooltip(label).
		Width(themeCardStride).Height(104).Padding(0, 10, 0, 0)
	card.Children(func() {
		ui.Column(c).Width(themeCardWidth).Gap(5).Children(func() {
			preview := ui.Box(c).Size(themeCardWidth, 75).Radius(10).Background(k.panel).
				Border(1, k.panelBorder).Draw(func(p *ui.Painter, r ui.Rect) {
				if opt.preview == nil || opt.previewW <= 0 || opt.previewH <= 0 {
					return
				}
				const pad = float32(6)
				availW, availH := max(r.W-2*pad, 1), max(r.H-2*pad, 1)
				scale := min(availW/opt.previewW, availH/opt.previewH)
				dw, dh := opt.previewW*scale, opt.previewH*scale
				dst := ui.Rect{
					X: r.X + (r.W-dw)/2,
					Y: r.Y + (r.H-dh)/2,
					W: dw,
					H: dh,
				}
				p.ImageRegion(opt.preview, ui.Rect{}, dst, ui.ImageOptions{})
			})
			if selected {
				preview.Border(2, accent)
				preview.Children(func() {
					ui.Box(c).Absolute().Top(7).Right(7).Size(17, 17).Radius(9).Background(accent).Center().Children(func() {
						ui.Icon(c, icon("check")).Size(11, 11).TextColor(checkInk)
					})
				})
			} else if opt.remote != nil {
				if card.Hovered() {
					preview.Border(1.5, accent)
				}
				badge := "↓"
				if v.downloadingPetID == opt.id {
					badge = "…"
				}
				preview.Children(func() {
					ui.Box(c).Absolute().Top(7).Right(7).Size(17, 17).Radius(9).Background(k.hover).Border(1, k.panelBorder).Center().Children(func() {
						ui.Text(c, badge).FontSize(uiFontSize(10)).FontWeight(700).TextColor(k.textMuted)
					})
				})
			} else if card.Hovered() {
				preview.Border(1.5, accent)
			}
			color := k.textMuted
			if selected {
				color = k.text
			}
			ui.Text(c, label).FontSize(uiFontSize(12)).FontWeight(600).TextColor(color).SingleLine().Ellipsis("…")
		})
	})
	if card.Clicked() && !selected {
		if opt.remote != nil {
			if v.downloadingPetID == "" && !v.importingPet {
				v.startRemotePetDownload(*opt.remote)
			}
			c.Invalidate()
			return
		}
		v.petStatus, v.petStatusError = "", false
		var pack *petPack
		if opt.id != "" {
			pack = opt.pack
		}
		if err := v.app.setPetPack(opt.id, pack); err != nil {
			applog.Errorf("切换宠物失败：%v", err)
			v.petStatus, v.petStatusError = v.text.petError, true
		}
		c.Invalidate()
	}
}

func (v *settingsView) choosePetDirectory() {
	win := settingsWindow
	if win == nil {
		return
	}
	v.importingPet = true
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win, Title: v.text.importPet, ButtonLabel: v.text.importButton,
			Directory: true,
		})
		win.Update(func() {
			v.importingPet = false
			if err != nil {
				applog.Errorf("打开宠物文件夹选择器失败：%v", err)
				v.petStatus, v.petStatusError = v.text.petImportError, true
			} else if len(paths) > 0 {
				v.importPetFolder(paths[0])
			}
		})
	}()
}

func (v *settingsView) importPetFolder(path string) {
	name, err := importPetDirectory(path)
	if err != nil {
		applog.Errorf("导入宠物失败：%v", err)
		v.petStatus, v.petStatusError = v.text.petImportError, true
		switch {
		case errors.Is(err, os.ErrExist):
			v.petStatus = v.text.petExists
		case errors.Is(err, errInvalidPet):
			v.petStatus = v.text.petInvalid
		}
		return
	}
	v.petShelfScroll.X = 0
	v.petStatus, v.petStatusError = fmt.Sprintf(v.text.petImported, name), false
	v.reloadPets()
}

func (v *settingsView) startRemotePetDownload(spec remotePetSpec) {
	v.downloadingPetID = spec.id
	v.petStatus, v.petStatusError = fmt.Sprintf(v.text.downloadingPet, spec.name), false
	finish := func(err error) {
		v.downloadingPetID = ""
		if err != nil && !errors.Is(err, os.ErrExist) {
			applog.Errorf("下载宠物 %s 失败：%v", spec.id, err)
			v.petStatus, v.petStatusError = v.text.petDownloadError, true
			return
		}
		v.reloadPets()
		pack, readErr := readLocalPet(spec.id)
		if readErr != nil {
			applog.Errorf("加载已下载宠物 %s 失败：%v", spec.id, readErr)
			v.petStatus, v.petStatusError = v.text.petError, true
			return
		}
		if setErr := v.app.setPetPack(spec.id, pack); setErr != nil {
			applog.Errorf("启用已下载宠物 %s 失败：%v", spec.id, setErr)
			v.petStatus, v.petStatusError = v.text.petError, true
			return
		}
		v.petStatus, v.petStatusError = fmt.Sprintf(v.text.petDownloaded, spec.name), false
	}
	win := settingsWindow
	if win == nil {
		// 测试或无窗口环境下同步执行，便于单元测试直接验证完整流程。
		finish(downloadRemotePetFn(spec))
		return
	}
	go func() {
		err := downloadRemotePetFn(spec)
		win.Update(func() {
			finish(err)
		})
	}()
}

// savePetIgnoreReduceMotion saves the switch, rolling it back on failure.
func (v *settingsView) savePetIgnoreReduceMotion(c *ui.Context) {
	err := v.app.setPetIgnoreReduceMotion(v.petIgnoreReduceMotion)
	v.displayError = err != nil
	if err != nil {
		applog.Errorf("保存宠物动画设置失败：%v", err)
		v.petIgnoreReduceMotion = prefs.PetIgnoreReduceMotion
	}
	c.Invalidate()
}

// savePetSize saves the chosen size, rolling it back when saving fails.
func (v *settingsView) savePetSize(c *ui.Context) {
	err := v.app.setPetSize(petSizeChoices[v.petSize])
	v.displayError = err != nil
	if err != nil {
		applog.Errorf("保存宠物大小设置失败：%v", err)
		v.petSize = petSizeIndex(petSizeValue())
	}
	c.Invalidate()
}

// savePetVisible saves the pet switch, rolling it back when saving fails.
func (v *settingsView) savePetVisible(c *ui.Context) {
	err := v.app.setPetVisible(v.showPet)
	v.displayError = err != nil
	if err != nil {
		applog.Errorf("保存宠物显示设置失败：%v", err)
		v.showPet = !prefs.HidePet
	}
	c.Invalidate()
}

func (v *settingsView) chooseThemeFile() {
	win := settingsWindow
	if win == nil {
		return
	}
	v.importing = true
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win, Title: v.text.importTheme, ButtonLabel: v.text.importButton,
			DefaultPath: ghosttyImportDirectory(),
		})
		win.Update(func() {
			v.importing = false
			if err != nil {
				applog.Errorf("打开主题文件选择器失败：%v", err)
				v.themeStatus, v.themeError = v.text.themeImportError, true
			} else if len(paths) > 0 {
				v.importThemeFile(paths[0])
			}
		})
	}()
}

func (v *settingsView) importThemeFile(path string) {
	name, err := importGhosttyTheme(path)
	if err != nil {
		applog.Errorf("导入 Ghostty 主题失败：%v", err)
		v.themeStatus, v.themeError = v.text.themeImportError, true
		switch {
		case errors.Is(err, os.ErrExist):
			v.themeStatus = v.text.themeExists
		case errors.Is(err, errInvalidTheme):
			v.themeStatus = v.text.themeInvalid
		}
		return
	}
	v.query = name
	for mode := range v.shelves {
		v.shelves[mode].X = 0
	}
	v.themeStatus, v.themeError = fmt.Sprintf(v.text.themeImported, name), false
	v.reloadThemes()
}

func (v *settingsView) showBackgroundSettings(c *ui.Context, k *colors) {
	ui.Column(c).FillWidth().Padding(11, themeShelfInset, 13).Gap(9).Radius(13).
		Background(k.hover).Border(1, k.panelBorder).Children(func() {
		ui.Text(c, v.text.background).FontSize(uiFontSize(15)).FontWeight(700).TextColor(k.text)
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, v.text.opacity).FontSize(uiFontSize(13)).TextColor(k.text).Grow(1)
			slider := ui.Slider(c, &v.backgroundOpacity, minBackgroundOpacity*100, 100).
				Label(v.text.opacity).Width(142).Step(1)
			if slider.Changed() {
				v.saveBackgroundChange(v.app.setBackgroundOpacity(float32(v.backgroundOpacity / 100)))
			}
			if saved := math.Round(float64(opacity()) * 100); saved != v.backgroundOpacity {
				v.backgroundOpacity = saved
				c.Invalidate()
			}
			ui.Textf(c, "%.0f%%", v.backgroundOpacity).Width(38).FontSize(uiFontSize(12)).TextColor(k.textMuted)
		})
		ui.Box(c).Height(1).Background(k.panelBorder)
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			ui.Text(c, v.text.blur).FontSize(uiFontSize(13)).TextColor(k.text).Grow(1)
			slider := ui.Slider(c, &v.backgroundBlur, minBackgroundBlur, maxBackgroundBlur).
				Label(v.text.blurLabel).Width(142).Step(1).Disabled(runtime.GOOS != "darwin")
			if slider.Changed() {
				v.saveBackgroundChange(v.app.setBackgroundBlur(int(math.Round(v.backgroundBlur))))
			}
			if saved := float64(blur()); saved != v.backgroundBlur {
				v.backgroundBlur = saved
				c.Invalidate()
			}
			ui.Textf(c, "%.0f", v.backgroundBlur).Width(38).FontSize(uiFontSize(12)).TextColor(k.textMuted)
		})
		if runtime.GOOS != "darwin" {
			ui.Text(c, v.text.blurUnavailable).FontSize(uiFontSize(12)).TextColor(k.textMuted)
		}
		if v.backgroundStatus != "" {
			ui.Text(c, v.backgroundStatus).FontSize(uiFontSize(12)).TextColor(k.attention)
		}
	})
}

func (v *settingsView) saveBackgroundChange(err error) {
	v.backgroundStatus = ""
	if err != nil {
		applog.Errorf("保存背景设置失败：%v", err)
		v.backgroundStatus = v.text.backgroundError
	}
}

const (
	themeCardWidth       = 145
	themeCardStride      = themeCardWidth + 10
	settingsSidebarWidth = 158
	settingsContentInset = 24
	themeShelfInset      = 12
)

func (v *settingsView) themeShelf(c *ui.Context, k *colors, mode themeMode, active bool, label string) {
	query := strings.ToLower(strings.TrimSpace(v.query))
	matches := make([]themeOption, 0, len(v.themes[mode]))
	for _, option := range v.themes[mode] {
		if strings.Contains(strings.ToLower(v.themeLabel(mode, option.name)), query) {
			matches = append(matches, option)
		}
	}
	scroll := &v.shelves[mode]
	ui.Column(c).FillWidth().MinWidth(0).Padding(11, themeShelfInset, 7).Gap(6).Radius(13).
		Background(k.hover).Border(1, k.panelBorder).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Height(27).Gap(8).Children(func() {
			ui.Text(c, label).FontSize(uiFontSize(15)).FontWeight(700).TextColor(k.text)
			if active {
				ui.Text(c, v.text.active).FontSize(uiFontSize(11)).TextColor(k.textMuted)
			}
			ui.Spacer(c)
			if shelfArrow(c, k, "‹", v.text.previousThemes, scroll.X <= 0).Clicked() {
				scroll.X = max(0, scroll.X-2*themeCardStride)
			}
			if shelfArrow(c, k, "›", v.text.nextThemes, scroll.X >= scroll.MaxX).Clicked() {
				scroll.X = min(scroll.MaxX, scroll.X+2*themeCardStride)
			}
		})
		if len(matches) == 0 {
			ui.Text(c, v.text.noThemes).Height(115).Padding(10).FontSize(uiFontSize(13)).TextColor(k.textMuted)
			return
		}
		strip := ui.ScrollHorizontal(c).FillWidth().MinWidth(0).Height(115).TrackScroll(scroll)
		// 保留整条滚动轨道，只构建窗口附近的预览卡片。
		start := min(len(matches), max(0, int(scroll.X/themeCardStride)-1))
		width, _ := c.Size()
		available := width - settingsSidebarWidth - 2*(settingsContentInset+themeShelfInset)
		visible := max(5, int(available/themeCardStride)+4)
		end := min(len(matches), start+visible)
		strip.Children(func() {
			if start > 0 {
				ui.Box(c).Width(float32(start * themeCardStride)).Shrink(0)
			}
			for _, option := range matches[start:end] {
				v.themeCard(c.Key(option.name), k, mode, option)
			}
			if end < len(matches) {
				ui.Box(c).Width(float32((len(matches) - end) * themeCardStride)).Shrink(0)
			}
		})
	})
}

func shelfArrow(c *ui.Context, k *colors, glyph, label string, disabled bool) ui.Element {
	b := ui.ButtonBase(c.Key(label)).Role(ui.RoleButton).Label(label).Tooltip(label).Disabled(disabled).
		Size(25, 24).Radius(6)
	color := k.text
	if disabled {
		color = k.textFaint
	} else if b.Hovered() {
		b.Background(k.hover)
	}
	b.Children(func() { ui.Text(c, glyph).FontSize(uiFontSize(20)).TextColor(color) })
	return b
}

func (v *settingsView) themeLabel(mode themeMode, name string) string {
	switch name {
	case "spring":
		return v.text.spring
	case "summer":
		return v.text.summer
	case "autumn":
		return v.text.autumn
	case "winter":
		return v.text.winter
	case "prism":
		return v.text.prism
	case "glass":
		return v.text.glass
	case "adaptive":
		return v.text.adaptive
	}
	if name != "" {
		return name
	}
	if mode == darkMode {
		return v.text.darkDefault
	}
	return v.text.lightDefault
}

func (v *settingsView) themeCard(c *ui.Context, k *colors, mode themeMode, option themeOption) {
	theme, label := option.theme, v.themeLabel(mode, option.name)
	selectedName := ""
	if selectedTermThemes[mode] != nil {
		selectedName = prefs.themeName(mode)
	}
	selected := selectedName == option.name
	accent := ui.Hex("#535cd5")
	checkInk := ui.Hex("#ffffff")
	if c.Theme().Dark {
		accent = ui.Hex("#a6aaff")
		checkInk = ui.Hex("#101024")
	}
	if selectedTermThemes[appearanceMode(c.Theme().Dark)] != nil {
		accent, checkInk = c.Theme().Accent, c.Theme().AccentText
	}
	card := ui.ButtonBase(c).Role(ui.RoleRadio).Checked(selected).Label(label).Tooltip(label).
		Width(themeCardStride).Height(104).Padding(0, 10, 0, 0)
	card.Children(func() {
		ui.Column(c).Width(themeCardWidth).Gap(5).Children(func() {
			preview := ui.Box(c).Size(themeCardWidth, 75).Radius(10).Background(theme.Background).
				Border(1, theme.Foreground.Alpha(0.18)).Draw(func(p *ui.Painter, r ui.Rect) {
				paintThemeSample(p, r, theme)
			})
			if builtin := findBuiltinTheme(option.name); builtin != nil {
				g := builtin.gradient(mode)
				from, to := g.top, g.bottom
				if builtin.glass {
					// 高透主题预览使用柔和玻璃高光，并在随影模式下融入系统强调色。
					if mode == darkMode {
						from, to = ui.Hex("#252a34"), ui.Hex("#12161f")
					} else {
						from, to = ui.Hex("#ffffff"), ui.Hex("#e4ebf4")
					}
					if builtin.systemAccent {
						if sysAccent, ok := systemAccentColor(); ok {
							to = to.Mix(sysAccent, 0.24)
						}
					}
				}
				preview.LinearGradient(ui.LinearGradient{From: from, To: to, Angle: 135, Oklab: true})
			} else if option.name == "" && mode == lightMode {
				preview.LinearGradient(ui.LinearGradient{From: lightColors.bgTop, To: lightColors.bgBottom, Angle: 135, Oklab: true})
			}
			if selected {
				preview.Border(2, accent)
				preview.Children(func() {
					ui.Box(c).Absolute().Top(7).Right(7).Size(17, 17).Radius(9).Background(accent).Center().Children(func() {
						ui.Icon(c, icon("check")).Size(11, 11).TextColor(checkInk)
					})
				})
			} else if card.Hovered() {
				preview.Border(1.5, accent)
			}
			color := k.textMuted
			if selected {
				color = k.text
			}
			ui.Text(c, label).FontSize(uiFontSize(12)).FontWeight(600).TextColor(color).SingleLine().Ellipsis("…")
		})
	})
	if card.Clicked() && !selected {
		var theme *terminal.Theme
		if option.name != "" {
			theme = option.theme
		}
		v.themeStatus, v.themeError = "", false
		if err := v.app.setTerminalTheme(mode, option.name, theme); err != nil {
			applog.Errorf("应用主题失败：%v", err)
			v.themeStatus, v.themeError = v.text.themeError, true
		}
		c.Invalidate()
	}
}

func paintThemeSample(p *ui.Painter, r ui.Rect, theme *terminal.Theme) {
	p.Text(r.X+12, r.Y+11, "Aa", 22, theme.Foreground)
	p.Text(r.X+48, r.Y+16, "~/", 15, theme.Palette[4])
	cursor := theme.Cursor
	if cursor.A == 0 {
		cursor = theme.Foreground
	}
	p.Fill(ui.Rect{X: r.X + 72, Y: r.Y + 17, W: 7, H: 16}, cursor, 2)
	for i, color := range theme.Palette[:8] {
		p.Fill(ui.Rect{X: r.X + 12 + float32(i)*15, Y: r.Y + 49, W: 12, H: 12}, color, 6)
	}
}

func (v *settingsView) showTerminal(c *ui.Context, k *colors) {
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, v.text.terminal).FontSize(uiFontSize(24)).FontWeight(700).TextColor(k.text).Grow(1)
	})
	var commitNow bool
	ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Gap(16).Children(func() {
			// 字体与 Shell：字号即时生效，文本框在回车或失焦时自动保存生效。
			ui.Column(c).FillWidth().Padding(11, themeShelfInset, 13).Gap(10).Radius(13).
				Background(k.hover).Border(1, k.panelBorder).Children(func() {
				ui.Text(c, v.text.terminalFont).FontSize(uiFontSize(15)).FontWeight(700).TextColor(k.text)
				ui.Row(c).AlignItems(ui.End).Gap(12).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
						ui.Text(c, v.text.family).FontSize(uiFontSize(13)).FontWeight(600).TextColor(k.text)
						familyInput := ui.TextInput(c, &v.family).Label(v.text.familyLabel).Placeholder("JetBrains Mono").Height(34)
						if familyInput.Changed() {
							v.fontStatus, v.fontError, v.fontDirty = "", false, true
						}
						if familyInput.Submitted() || (familyInput.FocusLeft() && v.fontDirty) {
							commitNow = true
						}
					})
					ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
						ui.Text(c, v.text.shell).FontSize(uiFontSize(13)).FontWeight(600).TextColor(k.text)
						shellInput := ui.TextInput(c, &v.shell).Label(v.text.shellLabel).Placeholder(v.text.shellPlaceholder).Height(34)
						if shellInput.Changed() {
							v.fontStatus, v.fontError, v.fontDirty = "", false, true
						}
						if shellInput.Submitted() || (shellInput.FocusLeft() && v.fontDirty) {
							commitNow = true
						}
					})
				})
				ui.Text(c, v.text.size).FontSize(uiFontSize(13)).FontWeight(600).TextColor(k.text)
				size := ui.NumberInput(c, &v.size, minFontSize, maxFontSize, 0.1).Label(v.text.sizeLabel).Width(152).Height(34)
				ui.Text(c, fmt.Sprintf(v.text.fontRange, minFontSize, maxFontSize)).FontSize(uiFontSize(12)).TextColor(k.textMuted)
				if size.Changed() {
					v.fontStatus, v.fontError = "", false
					commitNow = true
				}
				ui.Box(c).Height(1).Background(k.panelBorder)
				addFallback, removeFallback := false, -1
				ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
					ui.Text(c, v.text.fallbackFonts).FontSize(uiFontSize(13)).FontWeight(600).TextColor(k.text).Grow(1)
					if ui.Button(c, v.text.addFallback).Clicked() {
						addFallback = true
					}
				})
				ui.Text(c, v.text.fallbackHint).FontSize(uiFontSize(12)).TextColor(k.textMuted)
				for i := range v.fallbacks {
					i := i
					ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
						input := ui.TextInput(c, &v.fallbacks[i]).Label(fmt.Sprintf(v.text.fallbackLabel, i+1)).Placeholder(v.text.fallbackPlaceholder).Grow(1).MinWidth(0).Height(34)
						if input.Changed() {
							v.fontStatus, v.fontError, v.fontDirty = "", false, true
						}
						if input.Submitted() || (input.FocusLeft() && v.fontDirty) {
							commitNow = true
						}
						if ui.Button(c, v.text.removeFallback).Label(fmt.Sprintf("%s %d", v.text.removeFallback, i+1)).Clicked() {
							removeFallback = i
						}
					})
				}
				if addFallback {
					v.fallbacks = append(v.fallbacks, "")
					c.Invalidate()
				}
				if removeFallback >= 0 && removeFallback < len(v.fallbacks) {
					v.fallbacks = slices.Delete(v.fallbacks, removeFallback, removeFallback+1)
					commitNow = true
				}
				if commitNow {
					v.saveFont()
					c.Invalidate()
				}
				if v.fontStatus != "" {
					color := k.textMuted
					if v.fontError {
						color = k.attention
					}
					ui.Text(c, v.fontStatus).FontSize(uiFontSize(12)).TextColor(color)
				}
			})
			// 光标与交互：即时生效。
			ui.Column(c).FillWidth().Padding(11, themeShelfInset, 13).Gap(10).Radius(13).
				Background(k.hover).Border(1, k.panelBorder).Children(func() {
				ui.Text(c, v.text.terminalBehavior).FontSize(uiFontSize(15)).FontWeight(700).TextColor(k.text)
				ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
					ui.Text(c, v.text.cursorStyle).FontSize(uiFontSize(13)).TextColor(k.text).Grow(1)
					control := ui.Segmented(c, &v.cursorStyle, v.text.cursorBlock, v.text.cursorUnderline, v.text.cursorBar).Label(v.text.cursorStyle)
					if control.Changed() && v.cursorStyle >= 0 && v.cursorStyle < len(cursorStyleChoices) {
						err := v.app.setCursorStyle(cursorStyleChoices[v.cursorStyle])
						v.displayError = err != nil
						if err != nil {
							applog.Errorf("保存光标样式失败：%v", err)
							v.cursorStyle = cursorStyleIndex(prefs.CursorStyle)
						}
						c.Invalidate()
					}
				})
				ui.Box(c).Height(1).Background(k.panelBorder)
				if v.displayToggle(c, k, v.text.copyOnSelect, &v.copyOnSelect) {
					v.saveTerminalOptions(c)
				}
				if v.displayError {
					ui.Text(c, v.text.displayError).FontSize(uiFontSize(12)).TextColor(k.attention)
				}
			})
		})
	})
}

// shortcuts lists every command with its keys, a Change button that takes
// the next key pressed, and a Reset button while the command has custom
// keys.
func (v *settingsView) shortcuts(c *ui.Context, k *colors) {
	ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, v.text.shortcuts).FontSize(uiFontSize(24)).FontWeight(700).TextColor(k.text).Grow(1)
		resetAll := ui.Button(c, v.text.shortcutResetAll).Disabled(len(prefs.Shortcuts) == 0)
		if resetAll.Clicked() {
			v.confirmResetShortcuts()
		}
	})
	ui.SearchField(c, &v.shortcutQuery).Label(v.text.shortcutSearch).Placeholder(v.text.shortcutSearch).Height(34)
	ui.Text(c, v.text.shortcutHint).FontSize(uiFontSize(12)).TextColor(k.textMuted)
	keymap := keymapNow()
	query := strings.ToLower(strings.TrimSpace(v.shortcutQuery))
	ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			for _, cmd := range commands {
				title := cmd.Title
				if v.app != nil {
					title = v.app.menuTitle(cmd)
				}
				binds := keymap[cmd.Name]
				if query != "" && !shortcutMatches(title, cmd.Name, binds, query) {
					continue
				}
				v.shortcutRow(c, k, cmd, title, binds)
			}
		})
	})
	if v.shortcutStatus != "" {
		color := k.textMuted
		if v.shortcutErr {
			color = k.attention
		}
		ui.Text(c, v.shortcutStatus).FontSize(uiFontSize(12)).TextColor(color)
	}
}

// resetAllShortcuts clears every custom shortcut and gives the commands
// their default keys back.
func (v *settingsView) resetAllShortcuts() {
	if err := v.app.resetShortcuts(); err != nil {
		applog.Errorf("重置快捷键失败：%v", err)
		v.shortcutStatus = fmt.Sprintf(v.text.shortcutError, err)
		v.shortcutErr = true
		return
	}
	v.recording = ""
	v.shortcutStatus, v.shortcutErr = v.text.shortcutSaved, false
}

// confirmResetShortcuts asks before clearing every custom shortcut; only
// the confirm button restores the defaults.
func (v *settingsView) confirmResetShortcuts() {
	win := settingsWindow
	if win == nil || !mygo.App.IsReady() {
		v.resetAllShortcuts()
		return
	}
	go func() {
		res, err := mygo.Dialog.Message(mygo.MessageOptions{
			Parent: win, Type: mygo.MessageWarning,
			Title: v.text.shortcutResetAll, Message: v.text.shortcutResetAllMessage,
			Buttons:       []string{v.text.shortcutConfirm, v.text.shortcutCancel},
			DefaultButton: 1, CancelButton: 1, DestructiveButtons: []int{0},
		})
		if err != nil {
			applog.Errorf("显示恢复默认确认框失败：%v", err)
			return
		}
		if res.Button != 0 {
			return
		}
		win.Update(func() {
			if settingsViewCurrent == v {
				v.resetAllShortcuts()
			}
		})
	}()
}

func shortcutMatches(title, name string, binds []keyBinding, query string) bool {
	var keys []string
	for _, b := range binds {
		keys = append(keys, b.display, b.String())
	}
	haystack := strings.ToLower(title + " " + name + " " + strings.Join(keys, " "))
	for _, word := range strings.Fields(query) {
		if !strings.Contains(haystack, word) {
			return false
		}
	}
	return true
}

func (v *settingsView) shortcutRow(c *ui.Context, k *colors, cmd *command, title string, binds []keyBinding) {
	recording := v.recording == cmd.Name
	row := ui.Row(c.Key(cmd.Name)).FillWidth().MinHeight(44).Padding(7, 10).Radius(10).
		Background(k.hover).Border(1, k.panelBorder).AlignItems(ui.Center).Gap(10)
	row.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			ui.Text(c, title).FontSize(uiFontSize(13)).FontWeight(600).TextColor(k.text).SingleLine().Ellipsis("…")
			ui.Text(c, cmd.Name).FontSize(uiFontSize(11)).TextColor(k.textFaint).SingleLine().Ellipsis("…")
		})
		ui.Row(c).Shrink(0).AlignItems(ui.Center).Gap(6).Children(func() {
			switch {
			case recording:
				field := ui.Box(c.Key("recording")).Padding(4, 9).Radius(6).
					Background(k.settingsBackground).Border(1, k.panelBorder).
					Focusable().AutoFocus().
					HandleInput(func(ev ui.InputEvent) bool { return v.recordShortcut(ev, cmd.Name) })
				field.Children(func() {
					ui.Text(c, v.text.shortcutRecording).FontSize(uiFontSize(12)).TextColor(k.textMuted)
				})
			case len(binds) == 0:
				ui.Text(c, v.text.shortcutNone).FontSize(uiFontSize(12)).TextColor(k.textFaint)
			default:
				for _, b := range binds {
					ui.Text(c, b.display).FontSize(uiFontSize(12)).TextColor(k.text).
						Padding(3, 8).Radius(6).Background(k.settingsBackground).Border(1, k.panelBorder)
				}
			}
			changeLabel := v.text.shortcutChange + " " + title
			change := ui.ButtonBase(c.Key("change-"+cmd.Name)).Role(ui.RoleButton).Label(changeLabel).Tooltip(changeLabel).
				Height(28).Padding(0, 10).Radius(7)
			if change.Hovered() {
				change.Background(k.panelSel)
			}
			change.Children(func() {
				ui.Text(c, v.text.shortcutChange).FontSize(uiFontSize(12)).FontWeight(500).TextColor(k.text)
			})
			if change.Clicked() {
				if recording {
					v.recording = ""
				} else {
					v.recording = cmd.Name
				}
				v.shortcutStatus, v.shortcutErr = "", false
				c.Invalidate()
			}
			if _, custom := prefs.Shortcuts[cmd.Name]; custom {
				resetLabel := v.text.shortcutReset + " " + title
				reset := ui.ButtonBase(c.Key("reset-"+cmd.Name)).Role(ui.RoleButton).Label(resetLabel).Tooltip(resetLabel).
					Height(28).Padding(0, 10).Radius(7)
				if reset.Hovered() {
					reset.Background(k.hover)
				}
				reset.Children(func() {
					ui.Text(c, v.text.shortcutReset).FontSize(uiFontSize(12)).FontWeight(500).TextColor(k.textMuted)
				})
				if reset.Clicked() {
					if err := v.app.resetShortcut(cmd.Name); err != nil {
						applog.Errorf("重置快捷键失败：%v", err)
						v.shortcutStatus = fmt.Sprintf(v.text.shortcutError, err)
						v.shortcutErr = true
					} else {
						v.recording = ""
						v.shortcutStatus, v.shortcutErr = v.text.shortcutSaved, false
					}
					c.Invalidate()
				}
			}
		})
	})
}

// recordShortcut takes the key pressed while recording: Esc cancels,
// Backspace or Delete unbinds, and any other key becomes the command's
// shortcut.
func (v *settingsView) recordShortcut(ev ui.InputEvent, name string) bool {
	switch ev.Kind {
	case ui.InputKeyDown:
	default:
		return true
	}
	if ev.Repeat || ev.Key == ui.KeyUnknown {
		return true
	}
	if ev.Key == ui.KeyEscape && ev.Mods == 0 {
		v.recording = ""
		return true
	}
	var keys []string
	if (ev.Key == ui.KeyBackspace || ev.Key == ui.KeyDelete) && ev.Mods == 0 {
		keys = []string{}
	} else {
		s := shortcut{Mods: ev.Mods, Key: ev.Key}
		if err := bindable(s); err != nil {
			v.recording = ""
			v.shortcutStatus = fmt.Sprintf(v.text.shortcutError, err)
			v.shortcutErr = true
			return true
		}
		keys = []string{s.String()}
	}
	v.recording = ""
	if err := v.app.setShortcut(name, keys); err != nil {
		applog.Errorf("保存快捷键失败：%v", err)
		v.shortcutStatus = fmt.Sprintf(v.text.shortcutError, err)
		v.shortcutErr = true
	} else {
		v.shortcutStatus, v.shortcutErr = v.text.shortcutSaved, false
	}
	return true
}

func (v *settingsView) saveFont() {
	size := float32(v.size)
	if !validFontSize(size) {
		v.fontStatus, v.fontError = fmt.Sprintf(v.text.invalidSize, minFontSize, maxFontSize), true
		return
	}
	shell := strings.TrimSpace(v.shell)
	if !validShell(shell) {
		v.fontStatus, v.fontError = v.text.shellInvalid, true
		return
	}
	fallbacks := cleanFallbacks(v.fallbacks)
	if err := v.app.setTerminalFont(v.family, size, shell, fallbacks); err != nil {
		applog.Errorf("保存终端字体失败：%v", err)
		v.fontStatus, v.fontError = v.text.saveError, true
		return
	}
	v.family = prefs.FontFamily
	v.shell = prefs.Shell
	v.fontDirty = false
	v.fontStatus, v.fontError = "", false
}
