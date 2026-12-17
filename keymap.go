package main

import (
	"fmt"
	"runtime"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"
)

// keyBinding is one shortcut of a command, with the text the interface shows for it.
type keyBinding struct {
	shortcut
	display string
}

// parseShortcut reads a shortcut written either as an Electron/MyGo
// accelerator ("Ctrl+Shift+T") or in ELY's style ("ctrl-shift-t",
// "cmd-alt-left"). CmdOrCtrl resolves to Command on macOS and Control
// elsewhere.
func parseShortcut(raw string) (shortcut, error) {
	var zero shortcut
	s := strings.TrimSpace(raw)
	if s == "" {
		return zero, fmt.Errorf("shortcut is empty")
	}
	tokens := shortcutTokens(s)
	var mods ui.Modifiers
	var key ui.Key
	haveKey := false
	for _, tok := range tokens {
		t := strings.TrimSpace(tok)
		if t == "" {
			return zero, fmt.Errorf("invalid shortcut %q", raw)
		}
		if m, ok := shortcutModifier(t); ok {
			mods |= m
			continue
		}
		k, err := shortcutKey(t)
		if err != nil {
			return zero, fmt.Errorf("%w in %q", err, raw)
		}
		if haveKey {
			return zero, fmt.Errorf("shortcut %q names more than one key", raw)
		}
		key, haveKey = k, true
	}
	if !haveKey {
		return zero, fmt.Errorf("shortcut %q names no key", raw)
	}
	return shortcut{Mods: mods, Key: key}, nil
}

// shortcutTokens splits a shortcut on "+" or, when it has none, on "-".
// Trailing "++" and "--" are the key "+"/"-" itself.
func shortcutTokens(s string) []string {
	if s == "+" {
		return []string{"+"}
	}
	if strings.Contains(s, "+") {
		if strings.HasSuffix(s, "++") {
			return append(strings.Split(strings.TrimSuffix(s, "++"), "+"), "+")
		}
		return strings.Split(s, "+")
	}
	if s == "-" {
		return []string{"-"}
	}
	if strings.Contains(s, "-") {
		if strings.HasSuffix(s, "--") {
			return append(strings.Split(strings.TrimSuffix(s, "--"), "-"), "-")
		}
		return strings.Split(s, "-")
	}
	return []string{s}
}

func shortcutModifier(token string) (ui.Modifiers, bool) {
	switch strings.ToLower(token) {
	case "cmd", "command", "super", "meta", "win":
		return ui.Super, true
	case "cmdorctrl", "commandorcontrol":
		if runtime.GOOS == "darwin" {
			return ui.Super, true
		}
		return ui.Ctrl, true
	case "ctrl", "control":
		return ui.Ctrl, true
	case "alt", "option", "opt":
		return ui.Alt, true
	case "shift":
		return ui.Shift, true
	}
	return 0, false
}

var shortcutNamedKeys = map[string]ui.Key{
	"enter":        ui.KeyEnter,
	"return":       ui.KeyEnter,
	"escape":       ui.KeyEscape,
	"esc":          ui.KeyEscape,
	"tab":          ui.KeyTab,
	"space":        ui.KeySpace,
	"backspace":    ui.KeyBackspace,
	"delete":       ui.KeyDelete,
	"del":          ui.KeyDelete,
	"insert":       ui.KeyInsert,
	"ins":          ui.KeyInsert,
	"home":         ui.KeyHome,
	"end":          ui.KeyEnd,
	"pageup":       ui.KeyPageUp,
	"pgup":         ui.KeyPageUp,
	"pagedown":     ui.KeyPageDown,
	"pgdn":         ui.KeyPageDown,
	"left":         ui.KeyLeft,
	"arrowleft":    ui.KeyLeft,
	"right":        ui.KeyRight,
	"arrowright":   ui.KeyRight,
	"up":           ui.KeyUp,
	"arrowup":      ui.KeyUp,
	"down":         ui.KeyDown,
	"arrowdown":    ui.KeyDown,
	"minus":        ui.KeyMinus,
	"-":            ui.KeyMinus,
	"equal":        ui.KeyEqual,
	"=":            ui.KeyEqual,
	"plus":         ui.KeyEqual,
	"+":            ui.KeyEqual,
	"comma":        ui.KeyComma,
	",":            ui.KeyComma,
	"period":       ui.KeyPeriod,
	".":            ui.KeyPeriod,
	"slash":        ui.KeySlash,
	"/":            ui.KeySlash,
	"semicolon":    ui.KeySemicolon,
	";":            ui.KeySemicolon,
	"quote":        ui.KeyQuote,
	"'":            ui.KeyQuote,
	"bracketleft":  ui.KeyBracketLeft,
	"[":            ui.KeyBracketLeft,
	"bracketright": ui.KeyBracketRight,
	"]":            ui.KeyBracketRight,
	"backslash":    ui.KeyBackslash,
	"\\":           ui.KeyBackslash,
	"backquote":    ui.KeyBackquote,
	"grave":        ui.KeyBackquote,
	"`":            ui.KeyBackquote,
	"f1":           ui.KeyF1,
	"f2":           ui.KeyF2,
	"f3":           ui.KeyF3,
	"f4":           ui.KeyF4,
	"f5":           ui.KeyF5,
	"f6":           ui.KeyF6,
	"f7":           ui.KeyF7,
	"f8":           ui.KeyF8,
	"f9":           ui.KeyF9,
	"f10":          ui.KeyF10,
	"f11":          ui.KeyF11,
	"f12":          ui.KeyF12,
}

func shortcutKey(token string) (ui.Key, error) {
	if k, ok := shortcutNamedKeys[strings.ToLower(token)]; ok {
		return k, nil
	}
	runes := []rune(token)
	if len(runes) == 1 {
		r := unicode.ToLower(runes[0])
		switch {
		case r >= 'a' && r <= 'z':
			return ui.KeyA + ui.Key(r-'a'), nil
		case r >= '0' && r <= '9':
			return ui.Key0 + ui.Key(r-'0'), nil
		}
	}
	return ui.KeyUnknown, fmt.Errorf("unknown key %q", token)
}

// String writes the shortcut as an accelerator that menus take, as
// "Ctrl+Shift+T" or "Super+Shift+T".
func (s shortcut) String() string {
	key := shortcutKeyName(s.Key)
	if key == "" {
		return ""
	}
	var parts []string
	for _, m := range []struct {
		mod  ui.Modifiers
		name string
	}{{ui.Super, "Super"}, {ui.Ctrl, "Ctrl"}, {ui.Alt, "Alt"}, {ui.Shift, "Shift"}} {
		if s.Mods&m.mod != 0 {
			parts = append(parts, m.name)
		}
	}
	return strings.Join(append(parts, key), "+")
}

// display writes the shortcut as the interface shows it: symbols on macOS
// and names elsewhere.
func (s shortcut) display() string {
	if s.Key == ui.KeyUnknown {
		return ""
	}
	return ui.ShortcutText(s.Mods, s.Key)
}

func shortcutKeyName(k ui.Key) string {
	switch {
	case k >= ui.KeyA && k <= ui.KeyZ:
		return string(rune('A' + k - ui.KeyA))
	case k >= ui.Key0 && k <= ui.Key9:
		return string(rune('0' + k - ui.Key0))
	case k >= ui.KeyF1 && k <= ui.KeyF12:
		return fmt.Sprintf("F%d", int(k-ui.KeyF1)+1)
	}
	switch k {
	case ui.KeyEnter:
		return "Enter"
	case ui.KeyEscape:
		return "Escape"
	case ui.KeyBackspace:
		return "Backspace"
	case ui.KeyTab:
		return "Tab"
	case ui.KeySpace:
		return "Space"
	case ui.KeyDelete:
		return "Delete"
	case ui.KeyInsert:
		return "Insert"
	case ui.KeyHome:
		return "Home"
	case ui.KeyEnd:
		return "End"
	case ui.KeyPageUp:
		return "PageUp"
	case ui.KeyPageDown:
		return "PageDown"
	case ui.KeyLeft:
		return "Left"
	case ui.KeyRight:
		return "Right"
	case ui.KeyUp:
		return "Up"
	case ui.KeyDown:
		return "Down"
	case ui.KeyMinus:
		return "-"
	case ui.KeyEqual:
		return "="
	case ui.KeyComma:
		return ","
	case ui.KeyPeriod:
		return "."
	case ui.KeySlash:
		return "/"
	case ui.KeySemicolon:
		return ";"
	case ui.KeyQuote:
		return "'"
	case ui.KeyBracketLeft:
		return "["
	case ui.KeyBracketRight:
		return "]"
	case ui.KeyBackslash:
		return "\\"
	case ui.KeyBackquote:
		return "`"
	}
	return ""
}

// bindable refuses a shortcut that would take plain typing from the
// terminal: it needs Control, Alt or Super, unless it is a function key.
func bindable(s shortcut) error {
	if s.Key == ui.KeyUnknown {
		return fmt.Errorf("shortcut names no key")
	}
	if s.Mods&(ui.Ctrl|ui.Alt|ui.Super) == 0 && !(s.Key >= ui.KeyF1 && s.Key <= ui.KeyF12) {
		return fmt.Errorf("%q needs Ctrl, Alt or Super", s.display())
	}
	return nil
}

// defaultShortcutStrings are a command's own keys on this system, after
// init has chosen the platform's defaults.
func defaultShortcutStrings(cmd *command) []string {
	if cmd.Accel == "" {
		return nil
	}
	return []string{cmd.Accel}
}

// resolveKeymap computes every command's keys from the user's overrides:
// a command in shortcuts keeps the keys there (none when the list is
// empty), and its own keys yield to another command the user gave them to.
func resolveKeymap(overrides map[string][]string) (map[string][]keyBinding, error) {
	byName := make(map[string]*command, len(commands))
	for _, cmd := range commands {
		byName[cmd.Name] = cmd
	}
	for name := range overrides {
		if _, ok := byName[name]; !ok {
			return nil, fmt.Errorf("shortcuts names %q, which is no command", name)
		}
	}
	explicit := make(map[string][]keyBinding, len(overrides))
	claimed := map[shortcut]string{}
	for _, cmd := range commands {
		raws, overridden := overrides[cmd.Name]
		if !overridden {
			continue
		}
		seen := map[shortcut]bool{}
		for _, raw := range raws {
			s, err := parseShortcut(raw)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", cmd.Name, err)
			}
			if err := bindable(s); err != nil {
				return nil, fmt.Errorf("%s: %w", cmd.Name, err)
			}
			if seen[s] {
				return nil, fmt.Errorf("%s: shortcut %q is listed twice", cmd.Name, raw)
			}
			if other, ok := claimed[s]; ok {
				return nil, fmt.Errorf("%s and %s both use %s", other, cmd.Name, s.display())
			}
			seen[s] = true
			claimed[s] = cmd.Name
			explicit[cmd.Name] = append(explicit[cmd.Name], keyBinding{
				shortcut: s,
				display:  s.display(),
			})
		}
	}
	out := make(map[string][]keyBinding, len(commands))
	for _, cmd := range commands {
		if _, overridden := overrides[cmd.Name]; overridden {
			out[cmd.Name] = explicit[cmd.Name]
			continue
		}
		for _, raw := range defaultShortcutStrings(cmd) {
			s, err := parseShortcut(raw)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", cmd.Name, err)
			}
			if err := bindable(s); err != nil {
				return nil, fmt.Errorf("%s: %w", cmd.Name, err)
			}
			if _, taken := claimed[s]; taken {
				continue
			}
			display := cmd.Keys
			if display == "" {
				display = s.display()
			}
			out[cmd.Name] = append(out[cmd.Name], keyBinding{shortcut: s, display: display})
		}
	}
	return out, nil
}

// validateShortcuts checks a settings' shortcuts before they are saved or
// used.
func validateShortcuts(overrides map[string][]string) error {
	_, err := resolveKeymap(overrides)
	return err
}

// keymapNow is the effective keymap of the current settings. Invalid
// settings loaded from disk fall back to the defaults.
func keymapNow() map[string][]keyBinding {
	keymap, err := resolveKeymap(prefs.Shortcuts)
	if err != nil {
		keymap, _ = resolveKeymap(nil)
	}
	return keymap
}

// commandBindings returns the effective bindings of a command.
func commandBindings(name string) []keyBinding {
	return keymapNow()[name]
}

// commandAccel is the accelerator the menus show for a command: its first
// binding, or "" when it has none.
func commandAccel(cmd *command) string {
	if binds := commandBindings(cmd.Name); len(binds) > 0 {
		return binds[0].String()
	}
	return ""
}

// commandKeys is how the palette and tooltips show a command's keys.
func commandKeys(cmd *command) string {
	binds := commandBindings(cmd.Name)
	parts := make([]string, 0, len(binds))
	for _, b := range binds {
		parts = append(parts, b.display)
	}
	return strings.Join(parts, " ")
}

// cleanShortcuts trims the shortcuts read from the config file, dropping
// blank keys; an invalid file is reported so loadSettings can fall back.
func cleanShortcuts(in map[string][]string) (map[string][]string, error) {
	if len(in) == 0 {
		return nil, nil
	}
	out := make(map[string][]string, len(in))
	for name, keys := range in {
		cleaned := make([]string, 0, len(keys))
		for _, key := range keys {
			key = strings.TrimSpace(key)
			if key == "" {
				continue
			}
			cleaned = append(cleaned, key)
		}
		out[name] = cleaned
	}
	if err := validateShortcuts(out); err != nil {
		return nil, err
	}
	return out, nil
}
