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
	"github.com/egoist/mygo/style"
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
	revision                    *ui.Signal[int]
	app                         *App
	text                        settingsStrings
	section                     int
	appearance                  int
	interfaceSize               int
	themes                      [2][]themeOption
	shelves                     [2]*ui.ScrollState
	pets                        []petOption
	petShelfScroll              *ui.ScrollState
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
	v := &settingsView{shelves: [2]*ui.ScrollState{ui.NewScrollState(), ui.NewScrollState()}, petShelfScroll: ui.NewScrollState(),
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

func (v *settingsView) refresh() {
	if v != nil && v.revision != nil {
		v.revision.Set(v.revision.Peek() + 1)
	}
}
func (v *settingsView) view() {
	v.revision = ui.NewSignal(0)
	ui.OnCleanup(func() { v.revision = nil })
	renderOnChange(v.revision, v.render)
}
func (v *settingsView) render() {
	c := ui.Current()
	k := applyWindowTheme()
	generalBadge := style.Hex("#2563eb")
	themesBadge, terminalBadge := style.Hex("#6d50bb"), style.Hex("#247760")
	shortcutsBadge, petBadge := style.Hex("#b45309"), style.Hex("#be185d")
	if selectedTermThemes[appearanceMode(c.Theme().Dark)] != nil {
		generalBadge, themesBadge, terminalBadge = c.Theme().Accent, c.Theme().Accent, k.busy
	}
	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch), style.Background(k.settingsBackground)).Children(func() {
		ui.Column().Style(style.Width(settingsSidebarWidth), style.NoShrink(true), style.Padding(22, 12), style.Gap(6), style.Background(k.settingsSidebar)).Children(func() {
			v.navItem(k, sectionGeneral, v.text.general, "settings-2", generalBadge)
			v.navItem(k, sectionAppearance, v.text.appearance, "layout-grid", themesBadge)
			v.navItem(k, sectionTerminal, v.text.terminal, "terminal", terminalBadge)
			v.navItem(k, sectionShortcuts, v.text.shortcuts, "keyboard", shortcutsBadge)
			v.navItem(k, sectionPet, v.text.pet, "sparkles", petBadge)
		})
		ui.Box().Style(style.Width(1), style.NoShrink(true), style.Background(k.panelBorder))
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.MinHeight(0), style.Padding(22, settingsContentInset), style.Gap(14)).Children(func() {
			switch v.section {
			case sectionGeneral:
				v.showGeneral(k)
			case sectionAppearance:
				v.showThemes(k)
			case sectionTerminal:
				v.showTerminal(k)
			case sectionShortcuts:
				v.shortcuts(k)
			default:
				v.petSettings(k)
			}
		})
	})
	if v.recording == "" {
		ui.Shortcut(0, ui.KeyEscape, func() {
			if settingsWindow != nil {
				settingsWindow.Close()
			}
		})
	}
}

func (v *settingsView) navItem(k *colors, section int, label, glyph string, accent style.Color) {
	button := ui.ButtonBase().Key(section).Role(ui.RoleButton).Label(label).Style(style.Height(41), style.Padding(0, 9), style.Radius(9))
	if v.section == section {
		button.Style(style.Background(k.panelSel))
	} else {
		button.Style(style.Hover(style.Background(k.hover)))
	}
	button.Children(func() {
		ui.Row().Style(style.Grow(1), style.Align(style.Center), style.Gap(9)).Children(func() {
			ui.Box().Style(style.Width(25), style.Height(25), style.Radius(7), style.Background(accent), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(icon(glyph)).Style(style.Width(15), style.Height(15), style.TextColor(contrastingInk(accent)))
			})
			ui.Text(label).Style(style.FontSize(uiFontSize(14)), style.FontWeight(600), style.TextColor(k.text))
		})
	})
	button.OnClick(func() {
		if v.section == sectionTerminal && section != sectionTerminal && v.fontDirty {
			v.saveFont()
		}
		v.section = section
		v.refresh()
	})
}

func (v *settingsView) showGeneral(k *colors) {
	ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Text(v.text.general).Style(style.FontSize(uiFontSize(24)), style.FontWeight(700), style.TextColor(k.text), style.Grow(1))
		ui.Button(v.text.editConfig).OnClick(func() {
			v.app.openConfigFile(v.text)
		})
	})
	ui.ScrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(10), style.Radius(13), style.Background(k.hover), style.BorderWidth(1), style.BorderColor(k.panelBorder), style.Padding(11, themeShelfInset, 13)).
				Children(func() {
					ui.Text(v.text.generalInterface).Style(style.FontSize(uiFontSize(15)), style.FontWeight(700), style.TextColor(k.text))
					ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
						ui.Text(v.text.language).Style(style.FontSize(uiFontSize(13)), style.TextColor(k.text), style.Grow(1))
						langOptions := []string{v.text.languageSystem, v.text.languageZh, v.text.languageEn}
						v.language = languageIndex(prefs.Language)
						selected := langOptions[v.language]
						value := ui.NewSignal(selected)
						ui.Select(value, langOptions).Label(v.text.language).Style(style.Width(160)).OnChange(func() {
							selected = value.Peek()
							if idx := slices.Index(langOptions, selected); idx >= 0 {
								v.generalStatus, v.generalError = "", false
								v.language = idx
								if err := v.app.setLanguage(languageChoices[idx]); err != nil {
									applog.Errorf("保存语言设置失败：%v", err)
									v.generalStatus, v.generalError = v.text.displayError, true
									v.language = languageIndex(prefs.Language)
								}
								v.refresh()
							}
						})
					})
					ui.Box().Style(style.Height(1), style.Background(k.panelBorder))
					ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
						ui.Text(v.text.interfaceSize).Style(style.FontSize(uiFontSize(13)), style.TextColor(k.text), style.Grow(1))
						sizeOptions := make([]string, len(interfaceSizeChoices))
						for i, size := range interfaceSizeChoices {
							sizeOptions[i] = fmt.Sprintf("%.0f px", size)
						}
						v.interfaceSize = interfaceSizeIndex(interfaceSizeValue())
						selected := sizeOptions[v.interfaceSize]
						value := ui.NewSignal(selected)
						ui.Select(value, sizeOptions).Label(v.text.interfaceSize).Style(style.Width(120)).OnChange(func() {
							selected = value.Peek()
							if idx := slices.Index(sizeOptions, selected); idx >= 0 {
								v.generalStatus, v.generalError = "", false
								v.interfaceSize = idx
								if err := v.app.setInterfaceSize(interfaceSizeChoices[idx]); err != nil {
									applog.Errorf("保存界面字号失败：%v", err)
									v.generalStatus, v.generalError = v.text.interfaceSizeError, true
									v.interfaceSize = interfaceSizeIndex(interfaceSizeValue())
								}
								v.refresh()
							}
						})
					})
					ui.Box().Style(style.Height(1), style.Background(k.panelBorder))
					ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
						ui.Text(v.text.confirmClose).Style(style.FontSize(uiFontSize(13)), style.TextColor(k.text), style.Grow(1))
						labels := []string{v.text.confirmAny, v.text.confirmLast, v.text.confirmNever}
						selected := labels[max(0, slices.Index(closeModes, prefs.ConfirmClose))]
						value := ui.NewSignal(selected)
						ui.Select(value, labels).Label(v.text.confirmClose).Style(style.Width(160)).OnChange(func() {
							selected = value.Peek()
							if i := slices.Index(labels, selected); i >= 0 {
								next := prefs
								next.ConfirmClose = closeModes[i]
								v.generalStatus, v.generalError = "", false
								if err := saveSettings(next); err != nil {
									applog.Errorf("保存关闭确认设置失败：%v", err)
									v.generalStatus, v.generalError = v.text.displayError, true
								}
								v.refresh()
							}
						})
					})
					if v.generalStatus != "" {
						color := k.textMuted
						if v.generalError {
							color = k.attention
						}
						ui.Text(v.generalStatus).Style(style.FontSize(uiFontSize(12)), style.TextColor(color))
					}
				})
			v.showLayoutSettings(k)
			v.showUpdateSettings(k)
		})
	})
}

func (v *settingsView) showUpdateSettings(k *colors) {
	checking, statusText, statusErr := currentUpdateStatus()
	ui.Column().Style(style.Width(style.Fill), style.Gap(10), style.Radius(13), style.Background(k.hover), style.BorderWidth(1), style.BorderColor(k.panelBorder), style.Padding(11, themeShelfInset, 13)).
		Children(func() {
			ui.Text(v.text.updates).Style(style.FontSize(uiFontSize(15)), style.FontWeight(700), style.TextColor(k.text))
			v.autoCheckUpdates = autoCheckUpdatesEnabled()
			v.displayToggle(k, v.text.autoCheckUpdates, &v.autoCheckUpdates, func() {
				v.updateSettingErr = false
				if err := v.app.setAutoCheckUpdates(v.autoCheckUpdates); err != nil {
					applog.Errorf("保存自动更新设置失败：%v", err)
					v.updateSettingErr = true
					v.autoCheckUpdates = autoCheckUpdatesEnabled()
				}
				v.refresh()
			})
			ui.Box().Style(style.Height(1), style.Background(k.panelBorder))
			ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
				verLabel := fmt.Sprintf(v.text.updateCurrentVersion, displayVersion(appVersion()))
				ui.Text(verLabel).Style(style.FontSize(uiFontSize(13)), style.TextColor(k.textMuted), style.Grow(1))
				btnLabel := v.text.checkForUpdates
				if checking {
					btnLabel = v.text.checkingUpdates
				}
				ui.Button(btnLabel).Disabled(checking).OnClick(func() {
					checkForUpdatesManual()
				})
			})
			if v.updateSettingErr {
				ui.Text(v.text.updateSettingError).Style(style.FontSize(uiFontSize(12)), style.TextColor(k.attention))
			} else if statusText != "" {
				color := k.textMuted
				if statusErr {
					color = k.attention
				}
				ui.Text(statusText).Style(style.FontSize(uiFontSize(12)), style.TextColor(color))
			}
		})
}

func (v *settingsView) showThemes(k *colors) {
	v.appearance = appearanceIndex(prefs.Appearance)
	c := ui.Current()
	active := appearanceMode(c.Theme().Dark)
	ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Text(v.text.appearance).Style(style.FontSize(uiFontSize(24)), style.FontWeight(700), style.TextColor(k.text), style.Grow(1))
		ui.Button(v.text.importTheme).Disabled(v.importing).OnClick(func() {
			v.chooseThemeFile()
		})
	})
	ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Text(v.text.appearance).Style(style.FontSize(uiFontSize(13)), style.TextColor(k.text), style.Grow(1))
		value := ui.NewSignal(v.appearance)
		ui.Segmented(value, v.text.system, v.text.light, v.text.dark).Label(v.text.appearance).OnChange(func() {
			v.appearance = value.Peek()
			if v.appearance >= 0 && v.appearance < len(appearanceChoices) {
				v.themeStatus, v.themeError = "", false
				if err := v.app.saveAppearance(appearanceChoices[v.appearance]); err != nil {
					applog.Errorf("保存外观设置失败：%v", err)
					v.themeStatus, v.themeError = v.text.appearanceError, true
					v.appearance = appearanceIndex(prefs.Appearance)
				}
			}
			v.refresh()
		})
	})
	query := ui.NewSignal(v.query)
	search := ui.SearchField(query).Placeholder(v.text.themeSearch).Label(v.text.themeSearch).Style(style.Height(34))
	search.OnChange(func() {
		v.query = query.Peek()
		for mode := range v.shelves {
			v.shelves[mode].ScrollTo(0, 0)
		}
	})
	ui.Dynamic(func() {
		v.query = query.Get()
		ui.ScrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(18)).Children(func() {
				v.themeShelf(k, lightMode, active == lightMode, v.text.light)
				v.themeShelf(k, darkMode, active == darkMode, v.text.dark)
				v.showBackgroundSettings(k)
			})
		})
	})
	if v.themeStatus != "" {
		color := k.textMuted
		if v.themeError {
			color = k.attention
		}
		ui.Text(v.themeStatus).Style(style.FontSize(uiFontSize(12)), style.TextColor(color))
	}
}

func (v *settingsView) showLayoutSettings(k *colors) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(9), style.Radius(13), style.Background(k.hover), style.BorderWidth(1), style.BorderColor(k.panelBorder), style.Padding(11, themeShelfInset, 13)).
		Children(func() {
			ui.Text(v.text.windowLayout).Style(style.FontSize(uiFontSize(15)), style.FontWeight(700), style.TextColor(k.text))
			v.barSelect(k, v.text.showTitleBar, &v.showTitleBar)
			v.displayToggle(k, v.text.verticalTabs, &v.verticalTabs, v.saveTerminalOptions)
			v.barSelect(k, v.text.showPaneTitle, &v.showPaneTitle)
			if v.displayError {
				ui.Text(v.text.displayError).Style(style.FontSize(uiFontSize(12)), style.TextColor(k.attention))
			}
		})
}

func (v *settingsView) barSelect(k *colors, label string, mode *barMode) {
	labels := []string{v.text.barAlways, v.text.barHover, v.text.barHidden}
	selected := labels[max(0, slices.Index(barModes, *mode))]

	ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
		ui.Text(label).Style(style.FontSize(uiFontSize(13)), style.TextColor(k.text), style.Grow(1))
		value := ui.NewSignal(selected)
		ui.Select(value, labels).Label(label).Style(style.Width(160)).OnChange(func() {
			selected = value.Peek()
			if i := slices.Index(labels, selected); i >= 0 {
				*mode = barModes[i]
				v.saveTerminalOptions()
			}
		})
	})
}
func (v *settingsView) displayToggle(k *colors, label string, on *bool, save func()) {
	ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
		ui.Text(label).Style(style.FontSize(uiFontSize(13)), style.TextColor(k.text), style.Grow(1))
		value := ui.NewSignal(*on)
		ui.Switch(value, "").Label(label).OnChange(func() { *on = value.Peek(); save() })
	})
}

// saveTerminalOptions saves the window/tab display switches, rolling them
// back to the saved settings when saving fails.
func (v *settingsView) saveTerminalOptions() {
	err := v.app.setTerminalOptions(v.showPaneTitle, v.showTitleBar, v.copyOnSelect, v.verticalTabs)
	v.displayError = err != nil
	if err != nil {
		applog.Errorf("保存终端显示设置失败：%v", err)
		v.showPaneTitle, v.showTitleBar = prefs.PaneTitleMode, prefs.TitleBarMode
		v.copyOnSelect, v.verticalTabs = prefs.CopyOnSelect, prefs.VerticalTabs
	}
	v.refresh()
}

// petSettings shows the pet selector, import action, switch and size.
func (v *settingsView) petSettings(k *colors) {
	ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Text(v.text.pet).Style(style.FontSize(uiFontSize(24)), style.FontWeight(700), style.TextColor(k.text), style.Grow(1))
		ui.Button(v.text.importPet).Disabled(v.importingPet || v.downloadingPetID != "").OnClick(func() {
			v.choosePetDirectory()
		})
	})
	ui.ScrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(12)).Children(func() {
			v.petShelf(k)
			if v.petStatus != "" {
				color := k.textMuted
				if v.petStatusError {
					color = k.attention
				}
				ui.Text(v.petStatus).Style(style.FontSize(uiFontSize(12)), style.TextColor(color))
			}
			ui.Column().Style(style.Width(style.Fill), style.Gap(9), style.Radius(13), style.Background(k.hover), style.BorderWidth(1), style.BorderColor(k.panelBorder), style.Padding(11, themeShelfInset, 13)).
				Children(func() {
					v.displayToggle(k, v.text.showPet, &v.showPet, func() {
						v.savePetVisible()
					})
					ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
						ui.Text(v.text.petSize).Style(style.FontSize(uiFontSize(13)), style.TextColor(k.text), style.Grow(1))
						labels := make([]string, len(petSizeChoices))
						for i, size := range petSizeChoices {
							labels[i] = fmt.Sprintf("%.0f px", size)
						}
						value := ui.NewSignal(v.petSize)
						ui.Segmented(value, labels...).Label(v.text.petSize).OnChange(func() {
							v.petSize = value.Peek()
							if v.petSize >= 0 && v.petSize < len(petSizeChoices) {
								v.savePetSize()
							}
						})
					})
					v.displayToggle(k, v.text.petIgnoreReduceMotion, &v.petIgnoreReduceMotion, func() {
						v.savePetIgnoreReduceMotion()
					})
					if v.displayError {
						ui.Text(v.text.displayError).Style(style.FontSize(uiFontSize(12)), style.TextColor(k.attention))
					}
				})
			ui.Text(v.text.petHint).Style(style.FontSize(uiFontSize(12)), style.TextColor(k.textMuted))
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

func (v *settingsView) petShelf(k *colors) {
	scroll := v.petShelfScroll
	ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(6), style.Radius(13), style.Background(k.hover), style.BorderWidth(1), style.BorderColor(k.panelBorder), style.Padding(11, themeShelfInset, 7)).
		Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Height(27), style.Gap(8)).Children(func() {
				ui.Text(v.text.petList).Style(style.FontSize(uiFontSize(15)), style.FontWeight(700), style.TextColor(k.text))
				ui.Spacer()
				shelfArrow(k, "‹", v.text.previousPets, func() bool { return scroll.X() <= 0 }).OnClick(func() {
					scroll.ScrollTo(max(0, scroll.X()-2*themeCardStride), 0)
				})
				shelfArrow(k, "›", v.text.nextPets, func() bool { return scroll.X() >= scroll.MaxX() }).OnClick(func() {
					scroll.ScrollTo(min(scroll.MaxX(), scroll.X()+2*themeCardStride), 0)
				})
			})
			strip := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.MinWidth(0), style.Height(115)).TrackScroll(scroll)
			strip.Children(func() {
				for _, opt := range v.pets {
					v.petCard(k, opt)
				}
			})
		})
}

func (v *settingsView) petCard(k *colors, opt petOption) {
	c := ui.Current()
	label := v.petLabel(opt)
	selectedID := ""
	if selectedPetPack != nil {
		selectedID = prefs.Pet
	}
	selected := selectedID == opt.id
	accent := style.Hex("#535cd5")
	checkInk := style.Hex("#ffffff")
	if c.Theme().Dark {
		accent = style.Hex("#a6aaff")
		checkInk = style.Hex("#101024")
	}
	if selectedTermThemes[appearanceMode(c.Theme().Dark)] != nil {
		accent, checkInk = style.Palette.Accent, style.Palette.AccentText
	}
	card := ui.ButtonBase().Role(ui.RoleRadio).Checked(selected).Label(label).Tooltip(label).
		Style(style.Width(themeCardStride), style.Height(104), style.Padding(0, 10, 0, 0))
	card.Children(func() {
		ui.Column().Style(style.Width(themeCardWidth), style.Gap(5)).Children(func() {
			preview := ui.Box().Style(style.Width(themeCardWidth), style.Height(75), style.Radius(10), style.Background(k.panel), style.BorderWidth(1), style.BorderColor(k.panelBorder)).Draw(func(p *ui.Painter, r ui.Rect) {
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
				preview.Style(style.BorderWidth(2), style.BorderColor(accent))
				preview.Children(func() {
					ui.Box().Style(style.Position(style.Absolute), style.Top(7), style.Right(7), style.Width(17), style.Height(17), style.Radius(9), style.Background(accent), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Icon(icon("check")).Style(style.Width(11), style.Height(11), style.TextColor(checkInk))
					})
				})
			} else if opt.remote != nil {
				{
					preview.Style(style.Hover(style.BorderWidth(1.5), style.BorderColor(accent)))
				}
				badge := "↓"
				if v.downloadingPetID == opt.id {
					badge = "…"
				}
				preview.Children(func() {
					ui.Box().Style(style.Position(style.Absolute), style.Top(7), style.Right(7), style.Width(17), style.Height(17), style.Radius(9), style.Background(k.hover), style.BorderWidth(1), style.BorderColor(k.panelBorder), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Text(badge).Style(style.FontSize(uiFontSize(10)), style.FontWeight(700), style.TextColor(k.textMuted))
					})
				})
			} else {
				preview.Style(style.Hover(style.BorderWidth(1.5), style.BorderColor(accent)))
			}
			color := k.textMuted
			if selected {
				color = k.text
			}
			ui.Text(label).Style(style.FontSize(uiFontSize(12)), style.FontWeight(600), style.TextColor(color), style.SingleLine(true), style.Ellipsis("…"))
		})
	})
	if !selected {
		card.OnClick(func() {
			if opt.remote != nil {
				if v.downloadingPetID == "" && !v.importingPet {
					v.startRemotePetDownload(*opt.remote)
				}
				v.refresh()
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
			v.refresh()
		})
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
			defer v.refresh()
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
	v.petShelfScroll.ScrollTo(0, 0)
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
			defer v.refresh()
			finish(err)
		})
	}()
}

// savePetIgnoreReduceMotion saves the switch, rolling it back on failure.
func (v *settingsView) savePetIgnoreReduceMotion() {
	err := v.app.setPetIgnoreReduceMotion(v.petIgnoreReduceMotion)
	v.displayError = err != nil
	if err != nil {
		applog.Errorf("保存宠物动画设置失败：%v", err)
		v.petIgnoreReduceMotion = prefs.PetIgnoreReduceMotion
	}
	v.refresh()
}

// savePetSize saves the chosen size, rolling it back when saving fails.
func (v *settingsView) savePetSize() {
	err := v.app.setPetSize(petSizeChoices[v.petSize])
	v.displayError = err != nil
	if err != nil {
		applog.Errorf("保存宠物大小设置失败：%v", err)
		v.petSize = petSizeIndex(petSizeValue())
	}
	v.refresh()
}

// savePetVisible saves the pet switch, rolling it back when saving fails.
func (v *settingsView) savePetVisible() {
	err := v.app.setPetVisible(v.showPet)
	v.displayError = err != nil
	if err != nil {
		applog.Errorf("保存宠物显示设置失败：%v", err)
		v.showPet = !prefs.HidePet
	}
	v.refresh()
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
			defer v.refresh()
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
		v.shelves[mode].ScrollTo(0, 0)
	}
	v.themeStatus, v.themeError = fmt.Sprintf(v.text.themeImported, name), false
	v.reloadThemes()
}

func (v *settingsView) showBackgroundSettings(k *colors) {
	ui.Column().Style(style.Width(style.Fill), style.Gap(9), style.Radius(13), style.Background(k.hover), style.BorderWidth(1), style.BorderColor(k.panelBorder), style.Padding(11, themeShelfInset, 13)).
		Children(func() {
			ui.Text(v.text.background).Style(style.FontSize(uiFontSize(15)), style.FontWeight(700), style.TextColor(k.text))
			ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
				ui.Text(v.text.opacity).Style(style.FontSize(uiFontSize(13)), style.TextColor(k.text), style.Grow(1))
				value := ui.NewSignal(v.backgroundOpacity)
				ui.StepSlider(value, minBackgroundOpacity*100, 100, 1).
					Label(v.text.opacity).Style(style.Width(142)).OnChange(func() {
					v.backgroundOpacity = math.Round(value.Peek())
					v.saveBackgroundChange(v.app.setBackgroundOpacity(float32(v.backgroundOpacity / 100)))
				})
				ui.Textf("%.0f%%", value).Style(style.Width(38), style.FontSize(uiFontSize(12)), style.TextColor(k.textMuted))
			})
			ui.Box().Style(style.Height(1), style.Background(k.panelBorder))
			ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
				ui.Text(v.text.blur).Style(style.FontSize(uiFontSize(13)), style.TextColor(k.text), style.Grow(1))
				value := ui.NewSignal(v.backgroundBlur)
				ui.StepSlider(value, minBackgroundBlur, maxBackgroundBlur, 1).
					Label(v.text.blurLabel).Style(style.Width(142)).Disabled(runtime.GOOS != "darwin").OnChange(func() {
					v.backgroundBlur = math.Round(value.Peek())
					v.saveBackgroundChange(v.app.setBackgroundBlur(int(math.Round(v.backgroundBlur))))
				})
				ui.Textf("%.0f", value).Style(style.Width(38), style.FontSize(uiFontSize(12)), style.TextColor(k.textMuted))
			})
			if runtime.GOOS != "darwin" {
				ui.Text(v.text.blurUnavailable).Style(style.FontSize(uiFontSize(12)), style.TextColor(k.textMuted))
			}
			if v.backgroundStatus != "" {
				ui.Text(v.backgroundStatus).Style(style.FontSize(uiFontSize(12)), style.TextColor(k.attention))
			}
		})
}

func (v *settingsView) saveBackgroundChange(err error) {
	v.backgroundStatus = ""
	if err != nil {
		applog.Errorf("保存背景设置失败：%v", err)
		v.backgroundStatus = v.text.backgroundError
		v.backgroundOpacity = math.Round(float64(opacity()) * 100)
		v.backgroundBlur = float64(blur())
		v.refresh()
	}
}

const (
	themeCardWidth       = 145
	themeCardStride      = themeCardWidth + 10
	settingsSidebarWidth = 158
	settingsContentInset = 24
	themeShelfInset      = 12
)

func (v *settingsView) themeShelf(k *colors, mode themeMode, active bool, label string) {
	c := ui.Current()
	query := strings.ToLower(strings.TrimSpace(v.query))
	matches := make([]themeOption, 0, len(v.themes[mode]))
	for _, option := range v.themes[mode] {
		if strings.Contains(strings.ToLower(v.themeLabel(mode, option.name)), query) {
			matches = append(matches, option)
		}
	}
	scroll := v.shelves[mode]
	ui.Column().Style(style.Width(style.Fill), style.MinWidth(0), style.Gap(6), style.Radius(13), style.Background(k.hover), style.BorderWidth(1), style.BorderColor(k.panelBorder), style.Padding(11, themeShelfInset, 7)).
		Children(func() {
			ui.Row().Style(style.Align(style.Center), style.Height(27), style.Gap(8)).Children(func() {
				ui.Text(label).Style(style.FontSize(uiFontSize(15)), style.FontWeight(700), style.TextColor(k.text))
				if active {
					ui.Text(v.text.active).Style(style.FontSize(uiFontSize(11)), style.TextColor(k.textMuted))
				}
				ui.Spacer()
				shelfArrow(k, "‹", v.text.previousThemes, func() bool { return scroll.X() <= 0 }).OnClick(func() {
					scroll.ScrollTo(max(0, scroll.X()-2*themeCardStride), 0)
				})
				shelfArrow(k, "›", v.text.nextThemes, func() bool { return scroll.X() >= scroll.MaxX() }).OnClick(func() {
					scroll.ScrollTo(min(scroll.MaxX(), scroll.X()+2*themeCardStride), 0)
				})
			})
			if len(matches) == 0 {
				ui.Text(v.text.noThemes).Style(style.Height(115), style.Padding(10), style.FontSize(uiFontSize(13)), style.TextColor(k.textMuted))
				return
			}
			strip := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.MinWidth(0), style.Height(115)).TrackScroll(scroll)
			// 保留整条滚动轨道，只构建窗口附近的预览卡片。
			strip.Children(func() {
				type viewport struct {
					first int
					width float32
				}
				ui.DynamicOn(func() viewport { return viewport{int(scroll.X() / themeCardStride), c.Size().Get().Width} }, func(area viewport) {
					start := min(len(matches), max(0, area.first-1))
					width := area.width
					available := width - settingsSidebarWidth - 2*(settingsContentInset+themeShelfInset)
					visible := max(5, int(available/themeCardStride)+4)
					end := min(len(matches), start+visible)
					if start > 0 {
						ui.Box().Style(style.Width(float32(start*themeCardStride)), style.NoShrink(true))
					}
					for _, option := range matches[start:end] {
						v.themeCard(k, mode, option)
					}
					if end < len(matches) {
						ui.Box().Style(style.Width(float32((len(matches)-end)*themeCardStride)), style.NoShrink(true))
					}
				})
			})
		})
}

func shelfArrow(k *colors, glyph, label string, disabled func() bool) ui.Element {
	b := ui.ButtonBase().Key(label).Role(ui.RoleButton).Label(label).Tooltip(label).Disabled(disabled).
		Style(style.Width(25), style.Height(24), style.Radius(6))
	color := func() style.Color {
		if disabled() {
			return k.textFaint
		}
		return k.text
	}
	b.Style(style.Hover(style.Background(k.hover)))
	b.Children(func() {
		ui.Text(glyph).Style(style.FontSize(uiFontSize(20)), style.TextColor(color))
	})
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

func (v *settingsView) themeCard(k *colors, mode themeMode, option themeOption) {
	c := ui.Current()
	theme, label := option.theme, v.themeLabel(mode, option.name)
	selectedName := ""
	if selectedTermThemes[mode] != nil {
		selectedName = prefs.themeName(mode)
	}
	selected := selectedName == option.name
	accent := style.Hex("#535cd5")
	checkInk := style.Hex("#ffffff")
	if c.Theme().Dark {
		accent = style.Hex("#a6aaff")
		checkInk = style.Hex("#101024")
	}
	if selectedTermThemes[appearanceMode(c.Theme().Dark)] != nil {
		accent, checkInk = style.Palette.Accent, style.Palette.AccentText
	}
	card := ui.ButtonBase().Role(ui.RoleRadio).Checked(selected).Label(label).Tooltip(label).
		Style(style.Width(themeCardStride), style.Height(104), style.Padding(0, 10, 0, 0))
	card.Children(func() {
		ui.Column().Style(style.Width(themeCardWidth), style.Gap(5)).Children(func() {
			preview := ui.Box().Style(style.Width(themeCardWidth), style.Height(75), style.Radius(10), style.Background(theme.Background), style.BorderWidth(1), style.BorderColor(theme.Foreground.Alpha(0.18))).Draw(func(p *ui.Painter, r ui.Rect) {
				paintThemeSample(p, r, theme)
			})
			if builtin := findBuiltinTheme(option.name); builtin != nil {
				g := builtin.gradient(mode)
				from, to := g.top, g.bottom
				if builtin.glass {
					// 高透主题预览使用柔和玻璃高光，并在随影模式下融入系统强调色。
					if mode == darkMode {
						from, to = style.Hex("#252a34"), style.Hex("#12161f")
					} else {
						from, to = style.Hex("#ffffff"), style.Hex("#e4ebf4")
					}
					if builtin.systemAccent {
						if sysAccent, ok := systemAccentColor(); ok {
							to = to.Mix(sysAccent, 0.24)
						}
					}
				}
				preview.Style(ui.GradientFill(ui.LinearGradient{From: from, To: to, Angle: 135, Oklab: true}))
			} else if option.name == "" && mode == lightMode {
				preview.Style(ui.GradientFill(ui.LinearGradient{From: lightColors.bgTop, To: lightColors.bgBottom, Angle: 135, Oklab: true}))
			}
			if selected {
				preview.Style(style.BorderWidth(2), style.BorderColor(accent))
				preview.Children(func() {
					ui.Box().Style(style.Position(style.Absolute), style.Top(7), style.Right(7), style.Width(17), style.Height(17), style.Radius(9), style.Background(accent), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Icon(icon("check")).Style(style.Width(11), style.Height(11), style.TextColor(checkInk))
					})
				})
			} else {
				preview.Style(style.Hover(style.BorderWidth(1.5), style.BorderColor(accent)))
			}
			color := k.textMuted
			if selected {
				color = k.text
			}
			ui.Text(label).Style(style.FontSize(uiFontSize(12)), style.FontWeight(600), style.TextColor(color), style.SingleLine(true), style.Ellipsis("…"))
		})
	})
	if !selected {
		card.OnClick(func() {
			var theme *terminal.Theme
			if option.name != "" {
				theme = option.theme
			}
			v.themeStatus, v.themeError = "", false
			if err := v.app.setTerminalTheme(mode, option.name, theme); err != nil {
				applog.Errorf("应用主题失败：%v", err)
				v.themeStatus, v.themeError = v.text.themeError, true
			}
			v.refresh()
		})
	}
}

func paintThemeSample(p *ui.Painter, r ui.Rect, theme *terminal.Theme) {
	p.Text(p.ShapeText("Aa", style.FontSize(22), 0), r.X+12, r.Y+11, theme.Foreground)
	p.Text(p.ShapeText("~/", style.FontSize(15), 0), r.X+48, r.Y+16, theme.Palette[4])
	cursor := theme.Cursor
	if cursor.A == 0 {
		cursor = theme.Foreground
	}
	p.Fill(ui.Rect{X: r.X + 72, Y: r.Y + 17, W: 7, H: 16}, cursor, 2)
	for i, color := range theme.Palette[:8] {
		p.Fill(ui.Rect{X: r.X + 12 + float32(i)*15, Y: r.Y + 49, W: 12, H: 12}, color, 6)
	}
}

func (v *settingsView) showTerminal(k *colors) {
	ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Text(v.text.terminal).Style(style.FontSize(uiFontSize(24)), style.FontWeight(700), style.TextColor(k.text), style.Grow(1))
	})
	status := ui.NewSignal(v.fontStatus)
	commit := func() { v.saveFont(); status.Set(v.fontStatus) }
	ui.ScrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(16)).Children(func() {
			// 字体与 Shell：字号即时生效，文本框在回车或失焦时自动保存生效。
			ui.Column().Style(style.Width(style.Fill), style.Gap(10), style.Radius(13), style.Background(k.hover), style.BorderWidth(1), style.BorderColor(k.panelBorder), style.Padding(11, themeShelfInset, 13)).
				Children(func() {
					ui.Text(v.text.terminalFont).Style(style.FontSize(uiFontSize(15)), style.FontWeight(700), style.TextColor(k.text))
					ui.Row().Style(style.Align(style.End), style.Gap(12)).Children(func() {
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(func() {
							ui.Text(v.text.family).Style(style.FontSize(uiFontSize(13)), style.FontWeight(600), style.TextColor(k.text))
							draft := ui.NewSignal(v.family)
							familyInput := ui.TextInput(draft)
							familyInput.Placeholder("JetBrains Mono").Label(v.text.familyLabel).Style(style.Height(34))
							familyInput.OnChange(func() { v.family = draft.Peek(); v.fontStatus, v.fontError, v.fontDirty = "", false, true })
							familyInput.OnSubmit(commit)
							familyInput.OnFocusLeave(func() {
								if v.fontDirty {
									commit()
								}
							})
						})
						ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(6)).Children(func() {
							ui.Text(v.text.shell).Style(style.FontSize(uiFontSize(13)), style.FontWeight(600), style.TextColor(k.text))
							draft := ui.NewSignal(v.shell)
							shellInput := ui.TextInput(draft)
							shellInput.Placeholder(v.text.shellPlaceholder).Label(v.text.shellLabel).Style(style.Height(34))
							shellInput.OnChange(func() { v.shell = draft.Peek(); v.fontStatus, v.fontError, v.fontDirty = "", false, true })
							shellInput.OnSubmit(commit)
							shellInput.OnFocusLeave(func() {
								if v.fontDirty {
									commit()
								}
							})
						})
					})
					ui.Text(v.text.size).Style(style.FontSize(uiFontSize(13)), style.FontWeight(600), style.TextColor(k.text))
					number := ui.NewSignal(v.size)
					size := ui.NumberInput(number, minFontSize, maxFontSize, 0.1).Label(v.text.sizeLabel).Style(style.Width(152), style.Height(34))
					ui.Textf(v.text.fontRange, minFontSize, maxFontSize).Style(style.FontSize(uiFontSize(12)), style.TextColor(k.textMuted))
					size.OnChange(func() {
						v.size = number.Peek()
						v.fontStatus, v.fontError = "", false
						commit()
					})
					ui.Box().Style(style.Height(1), style.Background(k.panelBorder))

					ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
						ui.Text(v.text.fallbackFonts).Style(style.FontSize(uiFontSize(13)), style.FontWeight(600), style.TextColor(k.text), style.Grow(1))
						ui.Button(v.text.addFallback).OnClick(func() {
							v.fallbacks = append(v.fallbacks, "")
							v.refresh()
						})
					})
					ui.Text(v.text.fallbackHint).Style(style.FontSize(uiFontSize(12)), style.TextColor(k.textMuted))
					for i := range v.fallbacks {
						i := i
						ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
							draft := ui.NewSignal(v.fallbacks[i])
							input := ui.TextInput(draft)
							input.Placeholder(v.text.fallbackPlaceholder).Label(fmt.Sprintf(v.text.fallbackLabel, i+1)).Style(style.Grow(1), style.MinWidth(0), style.Height(34))
							input.OnChange(func() { v.fallbacks[i] = draft.Peek(); v.fontStatus, v.fontError, v.fontDirty = "", false, true })
							input.OnSubmit(commit)
							input.OnFocusLeave(func() {
								if v.fontDirty {
									commit()
								}
							})
							ui.Button(v.text.removeFallback).Label(fmt.Sprintf("%s %d", v.text.removeFallback, i+1)).OnClick(func() {
								v.fallbacks = slices.Delete(v.fallbacks, i, i+1)
								defer v.refresh()
								commit()
							})
						})
					}
					ui.Dynamic(func() {
						if status.Get() != "" {
							color := k.textMuted
							if v.fontError {
								color = k.attention
							}
							ui.Text(v.fontStatus).Style(style.FontSize(uiFontSize(12)), style.TextColor(color))
						}
					})
				})
			// 光标与交互：即时生效。
			ui.Column().Style(style.Width(style.Fill), style.Gap(10), style.Radius(13), style.Background(k.hover), style.BorderWidth(1), style.BorderColor(k.panelBorder), style.Padding(11, themeShelfInset, 13)).
				Children(func() {
					ui.Text(v.text.terminalBehavior).Style(style.FontSize(uiFontSize(15)), style.FontWeight(700), style.TextColor(k.text))
					ui.Row().Style(style.Align(style.Center), style.Gap(12)).Children(func() {
						ui.Text(v.text.cursorStyle).Style(style.FontSize(uiFontSize(13)), style.TextColor(k.text), style.Grow(1))
						value := ui.NewSignal(v.cursorStyle)
						ui.Segmented(value, v.text.cursorBlock, v.text.cursorUnderline, v.text.cursorBar).Label(v.text.cursorStyle).OnChange(func() {
							v.cursorStyle = value.Peek()
							if v.cursorStyle >= 0 && v.cursorStyle < len(cursorStyleChoices) {
								err := v.app.setCursorStyle(cursorStyleChoices[v.cursorStyle])
								v.displayError = err != nil
								if err != nil {
									applog.Errorf("保存光标样式失败：%v", err)
									v.cursorStyle = cursorStyleIndex(prefs.CursorStyle)
								}
							}
							v.refresh()
						})
					})
					ui.Box().Style(style.Height(1), style.Background(k.panelBorder))
					v.displayToggle(k, v.text.copyOnSelect, &v.copyOnSelect, func() {
						v.saveTerminalOptions()
					})
					if v.displayError {
						ui.Text(v.text.displayError).Style(style.FontSize(uiFontSize(12)), style.TextColor(k.attention))
					}
				})
		})
	})
}

// shortcuts lists every command with its keys, a Change button that takes
// the next key pressed, and a Reset button while the command has custom
// keys.
func (v *settingsView) shortcuts(k *colors) {
	ui.Row().Style(style.Align(style.Center), style.Gap(8)).Children(func() {
		ui.Text(v.text.shortcuts).Style(style.FontSize(uiFontSize(24)), style.FontWeight(700), style.TextColor(k.text), style.Grow(1))
		resetAll := ui.Button(v.text.shortcutResetAll).Disabled(len(prefs.Shortcuts) == 0)
		resetAll.OnClick(func() {
			v.confirmResetShortcuts()
		})
	})
	search := ui.NewSignal(v.shortcutQuery)
	ui.SearchField(search).Placeholder(v.text.shortcutSearch).Label(v.text.shortcutSearch).Style(style.Height(34))
	ui.Text(v.text.shortcutHint).Style(style.FontSize(uiFontSize(12)), style.TextColor(k.textMuted))
	keymap := keymapNow()
	ui.Dynamic(func() {
		v.shortcutQuery = search.Get()
		query := strings.ToLower(strings.TrimSpace(v.shortcutQuery))
		ui.ScrollView().Style(style.Grow(1), style.MinHeight(0)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(6)).Children(func() {
				for _, cmd := range commands {
					title := cmd.Title
					if v.app != nil {
						title = v.app.menuTitle(cmd)
					}
					binds := keymap[cmd.Name]
					if query != "" && !shortcutMatches(title, cmd.Name, binds, query) {
						continue
					}
					v.shortcutRow(k, cmd, title, binds)
				}
			})
		})
	})
	if v.shortcutStatus != "" {
		color := k.textMuted
		if v.shortcutErr {
			color = k.attention
		}
		ui.Text(v.shortcutStatus).Style(style.FontSize(uiFontSize(12)), style.TextColor(color))
	}
}

// resetAllShortcuts clears every custom shortcut and gives the commands
// their default keys back.
func (v *settingsView) resetAllShortcuts() {
	defer v.refresh()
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
			defer v.refresh()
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

func (v *settingsView) shortcutRow(k *colors, cmd *command, title string, binds []keyBinding) {
	recording := v.recording == cmd.Name
	row := ui.Row().Key(cmd.Name).Style(style.Width(style.Fill), style.MinHeight(44), style.Padding(7, 10), style.Radius(10), style.Background(k.hover), style.BorderWidth(1), style.BorderColor(k.panelBorder), style.Align(style.Center), style.Gap(10))
	row.Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(1)).Children(func() {
			ui.Text(title).Style(style.FontSize(uiFontSize(13)), style.FontWeight(600), style.TextColor(k.text), style.SingleLine(true), style.Ellipsis("…"))
			ui.Text(cmd.Name).Style(style.FontSize(uiFontSize(11)), style.TextColor(k.textFaint), style.SingleLine(true), style.Ellipsis("…"))
		})
		ui.Row().Style(style.NoShrink(true), style.Align(style.Center), style.Gap(6)).Children(func() {
			switch {
			case recording:
				field := ui.Box().Key("recording").Style(style.Padding(4, 9), style.Radius(6), style.Background(k.settingsBackground), style.BorderWidth(1), style.BorderColor(k.panelBorder)).
					Focusable().AutoFocus().
					OnKey(func(ev ui.KeyEvent) bool {
						defer v.refresh()
						return v.recordShortcut(ui.InputEvent{Kind: ui.InputKeyDown, Key: ev.Key, Mods: ev.Mods, Repeat: ev.Repeat}, cmd.Name)
					})
				field.Children(func() {
					ui.Text(v.text.shortcutRecording).Style(style.FontSize(uiFontSize(12)), style.TextColor(k.textMuted))
				})
			case len(binds) == 0:
				ui.Text(v.text.shortcutNone).Style(style.FontSize(uiFontSize(12)), style.TextColor(k.textFaint))
			default:
				for _, b := range binds {
					ui.Text(b.display).Style(style.FontSize(uiFontSize(12)), style.TextColor(k.text), style.Padding(3, 8), style.Radius(6), style.Background(k.settingsBackground), style.BorderWidth(1), style.BorderColor(k.panelBorder))
				}
			}
			changeLabel := v.text.shortcutChange + " " + title
			change := ui.ButtonBase().Key("change-"+cmd.Name).Role(ui.RoleButton).Label(changeLabel).Tooltip(changeLabel).
				Style(style.Height(28), style.Padding(0, 10), style.Radius(7))
			{
				change.Style(style.Hover(style.Background(k.panelSel)))
			}
			change.Children(func() {
				ui.Text(v.text.shortcutChange).Style(style.FontSize(uiFontSize(12)), style.FontWeight(500), style.TextColor(k.text))
			})
			change.OnClick(func() {
				if recording {
					v.recording = ""
				} else {
					v.recording = cmd.Name
				}
				v.shortcutStatus, v.shortcutErr = "", false
				v.refresh()
			})
			if _, custom := prefs.Shortcuts[cmd.Name]; custom {
				resetLabel := v.text.shortcutReset + " " + title
				reset := ui.ButtonBase().Key("reset-"+cmd.Name).Role(ui.RoleButton).Label(resetLabel).Tooltip(resetLabel).
					Style(style.Height(28), style.Padding(0, 10), style.Radius(7))
				{
					reset.Style(style.Hover(style.Background(k.hover)))
				}
				reset.Children(func() {
					ui.Text(v.text.shortcutReset).Style(style.FontSize(uiFontSize(12)), style.FontWeight(500), style.TextColor(k.textMuted))
				})
				reset.OnClick(func() {
					if err := v.app.resetShortcut(cmd.Name); err != nil {
						applog.Errorf("重置快捷键失败：%v", err)
						v.shortcutStatus = fmt.Sprintf(v.text.shortcutError, err)
						v.shortcutErr = true
					} else {
						v.recording = ""
						v.shortcutStatus, v.shortcutErr = v.text.shortcutSaved, false
					}
					v.refresh()
				})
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
