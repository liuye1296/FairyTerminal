package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/plugins/terminal"
)

func ghosttyThemeDirs() []string {
	home, _ := os.UserHomeDir()
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		if runtime.GOOS == "windows" {
			config = os.Getenv("LOCALAPPDATA")
		}
		if config == "" && home != "" {
			config = filepath.Join(home, ".config")
		}
	}
	var dirs []string
	if config != "" {
		dirs = append(dirs, filepath.Join(config, "ghostty", "themes"))
	}
	if runtime.GOOS == "darwin" && home != "" {
		dirs = append(dirs, filepath.Join(home, "Library", "Application Support", "com.mitchellh.ghostty", "themes"))
	}
	if resources := os.Getenv("GHOSTTY_RESOURCES_DIR"); resources != "" {
		dirs = append(dirs, filepath.Join(resources, "themes"))
	}
	switch runtime.GOOS {
	case "darwin":
		const bundleThemes = "Ghostty.app/Contents/Resources/ghostty/themes"
		if home != "" {
			dirs = append(dirs, filepath.Join(home, "Applications", bundleThemes))
		}
		dirs = append(dirs, filepath.Join("/Applications", bundleThemes))
	case "linux":
		dataDirs := os.Getenv("XDG_DATA_DIRS")
		if dataDirs == "" {
			dataDirs = "/usr/local/share:/usr/share"
		}
		for _, dir := range filepath.SplitList(dataDirs) {
			if filepath.IsAbs(dir) {
				dirs = append(dirs, filepath.Join(dir, "ghostty", "themes"))
			}
		}
	}
	return dirs
}

func ghosttyImportDirectory() string {
	for _, dir := range ghosttyThemeDirs() {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
	}
	return ""
}

func localThemesDirectory() (string, error) {
	path, err := settingsPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), "themes"), nil
}

func localThemeNames() ([]string, error) {
	dir, err := localThemesDirectory()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() && validThemeName(entry.Name()) {
			names = append(names, entry.Name())
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		if order := strings.Compare(strings.ToLower(a), strings.ToLower(b)); order != 0 {
			return order
		}
		return strings.Compare(a, b)
	})
	return names, nil
}

func validThemeName(name string) bool {
	return name != "" && !strings.HasPrefix(name, ".") && !strings.ContainsAny(name, `/\:`)
}

func readLocalTheme(name string) (*terminal.Theme, error) {
	if name == "" {
		return nil, nil
	}
	if !validThemeName(name) {
		return nil, fmt.Errorf("主题文件名无效：%q", name)
	}
	dir, err := localThemesDirectory()
	if err != nil {
		return nil, err
	}
	data, err := readThemeFile(filepath.Join(dir, name))
	if err != nil {
		return nil, err
	}
	return parseTheme(data)
}

func readThemeFile(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("主题需要是普通文件：%s", path)
	}
	return os.ReadFile(path)
}

var errInvalidTheme = errors.New("无法识别 Ghostty 主题配色")

func parseTheme(data []byte) (*terminal.Theme, error) {
	if len(data) == 0 || !utf8.Valid(data) {
		return nil, fmt.Errorf("%w：文件为空或不是 UTF-8 文本", errInvalidTheme)
	}
	seen := map[string]bool{}
	palette := map[int]bool{}
	lines := strings.Split(string(data), "\n")
	for i, raw := range lines {
		line := strings.TrimSpace(strings.TrimPrefix(raw, "\ufeff"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%w：第 %d 行缺少 =：%s", errInvalidTheme, i+1, line)
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
			value = value[1 : len(value)-1]
		}
		if key == "" || value == "" {
			return nil, fmt.Errorf("%w：第 %d 行的键或值为空", errInvalidTheme, i+1)
		}
		if key == "palette" {
			indexText, color, ok := strings.Cut(value, "=")
			if !ok {
				return nil, fmt.Errorf("%w：第 %d 行不是 palette = 索引=颜色", errInvalidTheme, i+1)
			}
			index, err := strconv.Atoi(strings.TrimSpace(indexText))
			if err != nil || index < 0 || index >= len((&terminal.Theme{}).Palette) {
				return nil, fmt.Errorf("%w：第 %d 行的调色板索引无效", errInvalidTheme, i+1)
			}
			if !validThemeColor(strings.TrimSpace(color)) {
				return nil, fmt.Errorf("%w：第 %d 行的颜色不是有效的十六进制颜色", errInvalidTheme, i+1)
			}
			palette[index] = true
			continue
		}
		switch key {
		case "background", "foreground", "cursor-color", "cursor-text", "selection-background", "selection-foreground",
			"search-background", "search-foreground", "search-selected-background", "search-selected-foreground":
			if !validThemeColor(value) {
				return nil, fmt.Errorf("%w：第 %d 行的颜色不是有效的十六进制颜色", errInvalidTheme, i+1)
			}
			seen[key] = true
		default:
			return nil, fmt.Errorf("%w：第 %d 行不是 Ghostty 主题颜色键：%s", errInvalidTheme, i+1, key)
		}
	}
	for _, key := range []string{"background", "foreground", "cursor-color", "cursor-text", "selection-background", "selection-foreground"} {
		if !seen[key] {
			return nil, fmt.Errorf("%w：缺少 %s", errInvalidTheme, key)
		}
	}
	for i := range len((&terminal.Theme{}).Palette) {
		if !palette[i] {
			return nil, fmt.Errorf("%w：缺少 palette %d", errInvalidTheme, i)
		}
	}
	theme, err := terminal.ParseGhosttyTheme(data)
	if err != nil {
		return nil, fmt.Errorf("%w：%v", errInvalidTheme, err)
	}
	return theme, nil
}

func validThemeColor(s string) bool {
	s = strings.TrimSpace(s)
	hex, hasHash := strings.CutPrefix(s, "#")
	if !hasHash && len(hex) != 3 && len(hex) != 6 {
		return false
	}
	switch len(hex) {
	case 3, 6, 9, 12:
	default:
		return false
	}
	for _, r := range hex {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return false
		}
	}
	return true
}

func importGhosttyTheme(source string) (string, error) {
	name := filepath.Base(source)
	if !validThemeName(name) {
		return "", fmt.Errorf("%w：%q", errInvalidTheme, name)
	}
	data, err := readThemeFile(source)
	if err != nil {
		return "", err
	}
	if _, err := parseTheme(data); err != nil {
		return "", err
	}
	dir, err := localThemesDirectory()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, name)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return "", errors.Join(err, os.Remove(path))
	}
	return name, nil
}
