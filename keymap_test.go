package main

import (
	"os"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestShortcutParsing(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		mods ui.Modifiers
		key  ui.Key
	}{
		{"ctrl-shift-t", ui.Ctrl | ui.Shift, ui.KeyT},
		{"Ctrl+Alt+Left", ui.Ctrl | ui.Alt, ui.KeyLeft},
		{"cmd-shift-=", ui.Super | ui.Shift, ui.KeyEqual},
		{"cmd-alt--", ui.Super | ui.Alt, ui.KeyMinus},
		{"ctrl-enter", ui.Ctrl, ui.KeyEnter},
		{"F11", 0, ui.KeyF11},
	} {
		got, err := parseShortcut(tc.raw)
		if err != nil || got.Mods != tc.mods || got.Key != tc.key {
			t.Errorf("parseShortcut(%q) = %+v, %v; want %v %v", tc.raw, got, err, tc.mods, tc.key)
		}
	}
	cmdOrCtrl := ui.Ctrl
	if runtime.GOOS == "darwin" {
		cmdOrCtrl = ui.Super
	}
	got, err := parseShortcut("CmdOrCtrl+Shift+P")
	if err != nil || got.Mods != cmdOrCtrl|ui.Shift || got.Key != ui.KeyP {
		t.Fatalf("CmdOrCtrl resolved to %+v, %v", got, err)
	}
	if got := (shortcut{ui.Ctrl | ui.Shift, ui.KeyT}).String(); got != "Ctrl+Shift+T" {
		t.Fatalf("shortcut string is %q", got)
	}
	for _, raw := range []string{"", "ctrl-", "ctrl-alt-unknown", "ctrl-t-u", "shift-a"} {
		s, err := parseShortcut(raw)
		if err == nil {
			err = bindable(s)
		}
		if err == nil {
			t.Errorf("%q should be refused", raw)
		}
	}
}

func TestShortcutKeymapResolution(t *testing.T) {
	base, err := resolveKeymap(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(base[cmdNewTab.Name]) == 0 || len(base[cmdSettings.Name]) == 0 {
		t.Fatal("default shortcuts should include New Tab and Settings")
	}
	// A custom key on one command takes it from another command's default.
	other := base[cmdSplitRight.Name][0].String()
	keymap, err := resolveKeymap(map[string][]string{cmdNewTab.Name: {other}})
	if err != nil {
		t.Fatal(err)
	}
	if got := keymap[cmdNewTab.Name][0].String(); got != other {
		t.Fatalf("custom key is %q, want %q", got, other)
	}
	if bindings := keymap[cmdSplitRight.Name]; len(bindings) != 0 {
		t.Fatalf("Split Right should yield its default key, got %+v", bindings)
	}
	// Two commands given the same custom key conflict.
	same := map[string][]string{
		cmdNewTab.Name:     {"Ctrl+Alt+N"},
		cmdSplitRight.Name: {"ctrl-alt-n"},
	}
	if _, err := resolveKeymap(same); err == nil {
		t.Fatal("duplicate custom keys should conflict")
	}
	// An empty list unbinds a command.
	unbound, err := resolveKeymap(map[string][]string{cmdNewTab.Name: {}})
	if err != nil {
		t.Fatal(err)
	}
	if bindings := unbound[cmdNewTab.Name]; len(bindings) != 0 {
		t.Fatalf("New Tab should have no keys, got %+v", bindings)
	}
	if _, err := resolveKeymap(map[string][]string{"no_such_command": {"Ctrl+Alt+N"}}); err == nil {
		t.Fatal("unknown command should be refused")
	}
	if _, err := resolveKeymap(map[string][]string{cmdNewTab.Name: {"t"}}); err == nil {
		t.Fatal("plain typing key should be refused")
	}
	if _, err := resolveKeymap(map[string][]string{cmdNewTab.Name: {"Ctrl+Alt+N", "ctrl-alt-n"}}); err == nil {
		t.Fatal("duplicate key of one command should be refused")
	}
}

func TestShortcutSettingsSaveAndMenu(t *testing.T) {
	isolateThemeHome(t)
	oldPrefs := prefs
	t.Cleanup(func() { prefs = oldPrefs })
	prefs = settings{FontSize: defaultFontSize}
	path, _ := settingsPath()
	a := &App{settingsLocale: "zh-CN"}

	if err := a.setShortcut(cmdNewTab.Name, []string{"ctrl-alt-n"}); err != nil {
		t.Fatal(err)
	}
	if got := prefs.Shortcuts[cmdNewTab.Name]; len(got) != 1 || got[0] != "ctrl-alt-n" {
		t.Fatalf("saved shortcuts are %+v", prefs.Shortcuts)
	}
	saved, err := readSettings(path, "")
	if err != nil || len(saved.Shortcuts[cmdNewTab.Name]) != 1 || saved.Shortcuts[cmdNewTab.Name][0] != "ctrl-alt-n" {
		t.Fatalf("config shortcuts are %+v, error %v", saved.Shortcuts, err)
	}
	wantAccel := (shortcut{ui.Ctrl | ui.Alt, ui.KeyN}).String()
	if got := findMenuAccelerator(a.menu(), "新建标签"); got != wantAccel {
		t.Fatalf("menu accelerator is %q, want %q", got, wantAccel)
	}
	if got := commandKeys(&cmdNewTab); !strings.Contains(strings.ToLower(got), "n") || strings.HasPrefix(got, "⌘") {
		t.Fatalf("command keys are %q", got)
	}
	if err := a.setShortcut(cmdSplitRight.Name, []string{"Ctrl+Alt+N"}); err == nil {
		t.Fatal("conflicting shortcut should be refused")
	}
	if _, ok := prefs.Shortcuts[cmdSplitRight.Name]; ok {
		t.Fatal("refused shortcut should not be saved")
	}
	if err := a.resetShortcut(cmdNewTab.Name); err != nil {
		t.Fatal(err)
	}
	if len(prefs.Shortcuts) != 0 {
		t.Fatalf("reset should clear overrides, got %+v", prefs.Shortcuts)
	}
	if got := findMenuAccelerator(a.menu(), "新建标签"); got == "" || got == wantAccel {
		t.Fatalf("menu accelerator after reset is %q", got)
	}

	// Unbinding is saved as an empty list, and stays distinct from no override.
	if err := a.setShortcut(cmdNewTab.Name, []string{}); err != nil {
		t.Fatal(err)
	}
	saved, err = readSettings(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if keys, ok := saved.Shortcuts[cmdNewTab.Name]; !ok || len(keys) != 0 {
		t.Fatalf("unbound shortcut is %+v", saved.Shortcuts)
	}
	if got := findMenuAccelerator(a.menu(), "新建标签"); got != "" {
		t.Fatalf("unbound command should have no menu accelerator, got %q", got)
	}

	// Invalid shortcuts in the config are refused by the cleaner.
	bad := `{"shortcuts":{"no_such_command":["Ctrl+Alt+N"]}}`
	if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := cleanShortcuts(map[string][]string{"no_such_command": {"Ctrl+Alt+N"}}); err == nil {
		t.Fatal("unknown command should be invalid")
	}
	// A config that is not JSON falls back to the defaults without an error.
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := readSettingsOrDefault(path); !reflect.DeepEqual(got, settings{}) {
		t.Fatalf("invalid config should fall back to defaults, got %+v", got)
	}
}

func TestResetAllShortcuts(t *testing.T) {
	isolateThemeHome(t)
	oldPrefs := prefs
	t.Cleanup(func() { prefs = oldPrefs })
	prefs = settings{FontSize: defaultFontSize}
	a := &App{settingsLocale: "zh-CN"}
	if err := a.setShortcut(cmdNewTab.Name, []string{"ctrl-alt-n"}); err != nil {
		t.Fatal(err)
	}
	if err := a.setShortcut(cmdSplitRight.Name, []string{"ctrl-alt-d"}); err != nil {
		t.Fatal(err)
	}
	v := newSettingsView(a)
	v.resetAllShortcuts()
	if len(prefs.Shortcuts) != 0 {
		t.Fatalf("reset all should clear every custom shortcut, got %+v", prefs.Shortcuts)
	}
	path, _ := settingsPath()
	saved, err := readSettings(path, "")
	if err != nil || len(saved.Shortcuts) != 0 {
		t.Fatalf("saved shortcuts after reset are %+v, error %v", saved.Shortcuts, err)
	}
	if v.shortcutStatus != v.text.shortcutSaved || v.shortcutErr {
		t.Fatalf("reset status is %q, err %v", v.shortcutStatus, v.shortcutErr)
	}
}

func findMenuAccelerator(m *mygo.Menu, label string) string {
	var walk func([]*mygo.MenuItem) string
	walk = func(items []*mygo.MenuItem) string {
		for _, item := range items {
			if item.Label == label {
				return item.Accelerator
			}
			if found := walk(item.Submenu); found != "" {
				return found
			}
		}
		return ""
	}
	return walk(m.Items())
}

func TestShortcutsSettingsViewRecordsKey(t *testing.T) {
	isolateThemeHome(t)
	oldPrefs := prefs
	t.Cleanup(func() { prefs = oldPrefs })
	prefs = settings{FontSize: defaultFontSize}
	a := &App{settingsLocale: "zh-CN"}
	v := newSettingsView(a)
	v.section = sectionShortcuts
	tt := ui.NewTester(v.view, 760, 620)
	tt.Frame()

	change := v.text.shortcutChange + " " + a.menuTitle(&cmdNewTab)
	if err := tt.Click(change); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if v.recording != cmdNewTab.Name || !tt.HasText(v.text.shortcutRecording) {
		t.Fatalf("recording is %q, texts %q", v.recording, tt.Texts())
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyN)
	tt.Frame()
	want := (shortcut{ui.Ctrl | ui.Alt, ui.KeyN}).String()
	path, _ := settingsPath()
	saved, err := readSettings(path, "")
	if err != nil || len(saved.Shortcuts[cmdNewTab.Name]) != 1 || saved.Shortcuts[cmdNewTab.Name][0] != want {
		t.Fatalf("recorded shortcut saved as %+v, error %v, status %q", saved.Shortcuts, err, v.shortcutStatus)
	}
	if v.recording != "" || v.shortcutStatus != v.text.shortcutSaved || v.shortcutErr {
		t.Fatalf("recording did not finish cleanly: %q %q %v", v.recording, v.shortcutStatus, v.shortcutErr)
	}

	// Reset gives the default keys back.
	if err := tt.Click(v.text.shortcutReset + " " + a.menuTitle(&cmdNewTab)); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := prefs.Shortcuts[cmdNewTab.Name]; ok {
		t.Fatal("reset should remove the shortcut override")
	}

	// Backspace unbinds a command, and Esc cancels recording.
	if err := tt.Click(change); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if keys, ok := prefs.Shortcuts[cmdNewTab.Name]; !ok || len(keys) != 0 {
		t.Fatalf("Backspace should unbind the command, got %+v", prefs.Shortcuts)
	}
	if err := tt.Click(change); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if v.recording != cmdNewTab.Name {
		t.Fatal("should be recording again")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if v.recording != "" {
		t.Fatal("Escape should cancel recording")
	}
}

func TestCustomShortcutRunsCommand(t *testing.T) {
	isolateThemeHome(t)
	oldPrefs := prefs
	t.Cleanup(func() { prefs = oldPrefs })
	prefs = settings{FontSize: defaultFontSize}
	a := &App{settingsLocale: "zh-CN"}
	tt := ui.NewTester(func(c *ui.Context) {
		a.runPosted()
		a.shortcuts(c)
		ui.Box(c).Fill()
	}, 240, 120)
	tt.Frame()
	if err := a.setShortcut(cmdPalette.Name, []string{"Ctrl+Alt+P"}); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyP)
	tt.Frame()
	tt.Frame()
	if !a.paletteOpen {
		t.Fatalf("custom shortcut did not open the palette; texts %q", tt.Texts())
	}
}
