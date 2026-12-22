package main

import (
	"embed"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"unsafe"
)

type settingsStrings struct {
	confirmClose, confirmAny, confirmLast, confirmNever                                         string
	closeWarning, closeAction, closeUnknown                                                     string
	title, menu, general, generalInterface, windowLayout, themes, layout, terminal, themeSearch string
	terminalBehavior                                                                            string
	light, dark, active, lightDefault, darkDefault, noThemes                                    string
	spring, summer, autumn, winter, prism, glass, adaptive                                      string
	previousThemes, nextThemes, themeError                                                      string
	importTheme, importButton, themeImported                                                    string
	themeExists, themeInvalid, themeImportError, themeReadError                                 string
	terminalFont, shell, shellLabel, shellPlaceholder, shellInvalid                             string
	fallbackFonts, fallbackHint, addFallback, removeFallback                                    string
	fallbackLabel, fallbackPlaceholder, fallbackEmpty                                           string
	family, familyLabel, size, sizeLabel                                                        string
	barAlways, barHover, barHidden                                                              string
	showPaneTitle, showTitleBar, showPet, copyOnSelect, verticalTabs, displayError              string
	pet, petSize, petHint, petIgnoreReduceMotion                                                string
	petDefault, petList, importPet, petImported, petExists, petInvalid                          string
	petImportError, petReadError, petError, previousPets, nextPets                              string
	downloadingPet, petDownloaded, petDownloadError                                             string
	petActionIdle, petActionWorking, petActionWaiting, petActionDone                            string
	petActionError, petActionPress, petActionSleep, petBack, petHide                            string
	cursorStyle, cursorBlock, cursorUnderline, cursorBar                                        string
	shortcuts, shortcutHint, shortcutSearch, shortcutChange, shortcutRecording                  string
	shortcutReset, shortcutNone, shortcutSaved, shortcutError                                   string
	shortcutResetAll, shortcutResetAllMessage, shortcutConfirm, shortcutCancel                  string
	fontRange, save, invalidSize, saveError, saved                                              string
	appearance, interfaceSize, interfaceSizeError, system, opacity                              string
	appearanceError                                                                             string
	background, blur, blurLabel, blurUnavailable, backgroundError                               string
	openDirectory, openDirectoryError                                                           string
	openConfig, openConfigError, editConfig                                                     string
	split, renameTitle, splitUp, splitDown, splitLeft, splitRight, closePane                    string
	tab, renameTabTitle, closeTab, newTab                                                       string
	language, languageSystem, languageZh, languageEn                                            string
	menuShell, menuEdit, menuView, menuTabs, menuWindow, menuMinimize, menuClose, menuCloseAll  string
	menuNewTab, menuNewWindow, menuSplitRight, menuSplitDown, menuClosePane                     string
	menuCloseTab, menuRestart, menuEndAll, menuZoom, menuEqualize                               string
	menuNextTab, menuPrevTab, menuRenameTab, menuPalette, menuGoToPane                          string
	menuFocusLeft, menuFocusRight, menuFocusUp, menuFocusDown                                   string
	menuGrowLeft, menuGrowRight, menuGrowUp, menuGrowDown                                       string
	menuBigger, menuSmaller, menuActualSize, menuClear, menuClearScroll                         string
	menuLight, menuDark, menuSystem, menuMoreOpaque, menuMoreClear                              string
	menuShowTab, menuInspector, menuResetName, menuMoveLeft, menuMoveRight                      string
	menuMoveUp, menuMoveDown, menuCloseOtherTabs                                                string
	menuFocus, menuResize                                                                       string
	menuReportLogs                                                                              string
	reportTitle, reportSaved, reportDetail, reportFailed                                        string
	menuDeveloper, logLevel                                                                     string
	logLevelError, logLevelWarn, logLevelInfo, logLevelDebug                                    string
	menuCheckUpdates, updates, updateCurrentVersion, autoCheckUpdates                           string
	checkForUpdates, checkingUpdates, updateAvailableTitle, updateAvailableDetail               string
	updateInstallNow, updateDownloadPage, updateLater                                           string
	updateUpToDate, updateUpToDateTitle, updateDownloading, updateInstalling                    string
	updateFailed, updateInstallFailed, updateErrorTitle, updateSettingError                     string
}

// 界面文案放在 locales 目录的 JSON 文件里，键名与 settingsStrings 的
// 字段名相同（首字母小写）：中文 zh.json，英文 en.json。新增文案时在
// 结构体和 JSON 里各加一项；新增语种只要在 locales 里放 <语言>.json。
//
//go:embed locales/*.json
var localeFS embed.FS

var (
	localeOnce  sync.Once
	localeTexts map[string]map[string]string
)

func loadLocaleTexts() {
	localeOnce.Do(func() {
		localeTexts = map[string]map[string]string{}
		entries, err := localeFS.ReadDir("locales")
		if err != nil {
			return
		}
		for _, e := range entries {
			name, ok := strings.CutSuffix(e.Name(), ".json")
			if !ok {
				continue
			}
			b, err := localeFS.ReadFile("locales/" + e.Name())
			if err != nil {
				continue
			}
			var m map[string]string
			if json.Unmarshal(b, &m) == nil {
				localeTexts[name] = m
			}
		}
	})
}

// settingsStringsFor returns the texts of locale, falling back to English
// for any key a language does not have.
func settingsStringsFor(locale string) settingsStrings {
	loadLocaleTexts()
	language, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(locale, "_", "-")), "-")
	var s settingsStrings
	fillLocaleTexts(&s, localeTexts["en"])
	fillLocaleTexts(&s, localeTexts[language])
	return s
}

// fillLocaleTexts sets the fields of s named by the keys of texts.
func fillLocaleTexts(s *settingsStrings, texts map[string]string) {
	v := reflect.ValueOf(s).Elem()
	for key, text := range texts {
		if key == "" {
			continue
		}
		field := v.FieldByName(key)
		if !field.IsValid() || field.Kind() != reflect.String || !field.CanAddr() {
			continue
		}
		reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().SetString(text)
	}
}
