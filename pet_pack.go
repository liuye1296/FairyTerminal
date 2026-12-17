package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
	"weak"
)

const (
	petManifestFile = "pet.json"
	// petDefaultPlayDuration 用于静态图或无总时长信息时点播动作的默认时长。
	petDefaultPlayDuration = 5 * time.Second
)

var errInvalidPet = errors.New("无法识别宠物配置包")

// petManifest 是宠物目录中 pet.json 的标准格式。
type petManifest struct {
	Name   string              `json:"name,omitempty"`
	Author string              `json:"author,omitempty"`
	Clips  map[string]string   `json:"clips"`
	Lines  map[string][]string `json:"lines,omitempty"`
	Timing *petManifestTiming  `json:"timing,omitempty"`
}

// petManifestTiming 允许宠物包自定义状态切换时长（单位：秒）；未填写或 <= 0 时使用默认值。
type petManifestTiming struct {
	CheerSeconds  float64 `json:"cheerSeconds,omitempty"`
	DozeSeconds   float64 `json:"dozeSeconds,omitempty"`
	PressSeconds  float64 `json:"pressSeconds,omitempty"`
	BubbleSeconds float64 `json:"bubbleSeconds,omitempty"`
}

// petTiming 保存宠物运行时的各阶段时长。
type petTiming struct {
	cheer  time.Duration
	doze   time.Duration
	press  time.Duration
	bubble time.Duration
}

func defaultPetTiming() petTiming {
	return petTiming{
		cheer:  petCheer,
		doze:   petDoze,
		press:  petPress,
		bubble: petBubbleFor,
	}
}

func (m *petManifestTiming) resolve() petTiming {
	t := defaultPetTiming()
	if m == nil {
		return t
	}
	if m.CheerSeconds > 0 {
		t.cheer = time.Duration(m.CheerSeconds * float64(time.Second))
	}
	if m.DozeSeconds > 0 {
		t.doze = time.Duration(m.DozeSeconds * float64(time.Second))
	}
	if m.PressSeconds > 0 {
		t.press = time.Duration(m.PressSeconds * float64(time.Second))
	}
	if m.BubbleSeconds > 0 {
		t.bubble = time.Duration(m.BubbleSeconds * float64(time.Second))
	}
	return t
}

// petPack 表示一个可被加载与切换的完整宠物包（内置默认或本地自定义）。
type petPack struct {
	// id 为空表示内置默认宠物；非空表示 ~/.fairyterminal/pets/<id> 目录名。
	id        string
	name      string
	author    string
	fsys      fs.FS
	clipFiles [clipSleep + 1]string
	lines     [clipSleep + 1][]string
	wakeLines []string
	timing    petTiming
	cellW     int
	cellH     int

	// 仅在界面线程访问：按 clip 缓存共享动画帧，所有窗口切换后自动由 GC 回收。
	films [clipSleep + 1]weak.Pointer[petFilm]
}

var petClipNames = [clipSleep + 1]string{
	clipIdle:    "idle",
	clipWorking: "working",
	clipWaiting: "waiting",
	clipDone:    "done",
	clipError:   "error",
	clipPress:   "press",
	clipSleep:   "sleep",
}

func parsePetClipName(name string) (petClip, bool) {
	for i, key := range petClipNames {
		if key == name {
			return petClip(i), true
		}
	}
	return 0, false
}

// resolvedClip 返回该宠物包实际用于播放 clip 的槽位；未配置时自动回退到 idle。
func (p *petPack) resolvedClip(clip petClip) petClip {
	if p == nil || int(clip) >= len(p.clipFiles) || p.clipFiles[clip] == "" {
		return clipIdle
	}
	return clip
}

func (p *petPack) clipPath(clip petClip) string {
	return p.clipFiles[p.resolvedClip(clip)]
}

func (p *petPack) readClip(clip petClip) ([]byte, string, error) {
	resolved := p.resolvedClip(clip)
	rel := p.clipFiles[resolved]
	if rel == "" {
		return nil, "", fmt.Errorf("%w：缺少 idle 动画素材", errInvalidPet)
	}
	data, err := fs.ReadFile(p.fsys, rel)
	return data, rel, err
}

func (p *petPack) previewImage() (*image.RGBA, error) {
	data, _, err := p.readClip(clipIdle)
	if err != nil {
		return nil, err
	}
	media, err := decodePetMedia(data)
	if err != nil {
		return nil, err
	}
	frame, err := media.decoder.Next()
	if err != nil {
		return nil, err
	}
	b := frame.Image.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), frame.Image, b.Min, draw.Src)
	return dst, nil
}

func (p *petPack) aspectRatio() float32 {
	if p == nil || p.cellW <= 0 || p.cellH <= 0 {
		return float32(petCellH) / float32(petCellW)
	}
	return float32(p.cellH) / float32(p.cellW)
}

var (
	builtinPetOnce sync.Once
	builtinPet     *petPack
)

// builtinPetPack 返回随程序嵌入的默认鲸鱼女仆宠物包。
func builtinPetPack() *petPack {
	builtinPetOnce.Do(func() {
		builtinPet = &petPack{
			id:        "",
			name:      "",
			author:    "dsh-pet",
			fsys:      petFiles,
			clipFiles: petClipFiles,
			lines:     petLines,
			wakeLines: petWakeLines,
			timing:    defaultPetTiming(),
			cellW:     petCellW,
			cellH:     petCellH,
		}
	})
	return builtinPet
}

// selectedPetPack 是当前加载的本地自定义宠物；nil 表示使用内置默认宠物。
var selectedPetPack *petPack

// activePetPack 返回当前生效的宠物包（自定义宠物或内置默认宠物）。
func activePetPack() *petPack {
	if selectedPetPack != nil {
		return selectedPetPack
	}
	return builtinPetPack()
}

func localPetsDirectory() (string, error) {
	path, err := settingsPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), "pets"), nil
}

func validPetName(name string) bool {
	return name != "" && !strings.HasPrefix(name, ".") && !strings.ContainsAny(name, `/\:`)
}

// cleanPetRelPath 校验并规范化 pet.json 中的相对素材路径，防止路径穿越。
func cleanPetRelPath(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("素材路径为空")
	}
	if strings.Contains(s, `\`) || strings.HasPrefix(s, "/") {
		return "", fmt.Errorf("素材路径必须为相对路径：%q", raw)
	}
	cleaned := path.Clean(s)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", fmt.Errorf("素材路径不能越出宠物目录：%q", raw)
	}
	if !fs.ValidPath(cleaned) {
		return "", fmt.Errorf("素材路径无效：%q", raw)
	}
	return cleaned, nil
}

func localPetNames() ([]string, error) {
	dir, err := localPetsDirectory()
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
		if !entry.IsDir() || !validPetName(entry.Name()) {
			continue
		}
		manifestPath := filepath.Join(dir, entry.Name(), petManifestFile)
		if info, err := os.Stat(manifestPath); err == nil && info.Mode().IsRegular() {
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

func readLocalPet(name string) (*petPack, error) {
	if name == "" {
		return nil, nil
	}
	if !validPetName(name) {
		return nil, fmt.Errorf("宠物目录名无效：%q", name)
	}
	dir, err := localPetsDirectory()
	if err != nil {
		return nil, err
	}
	return loadPetPackFromDir(name, filepath.Join(dir, name))
}

func loadPetPackFromDir(id, dir string) (*petPack, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%w：需要选择包含 %s 的文件夹", errInvalidPet, petManifestFile)
	}
	fsys := os.DirFS(dir)
	return parsePetPack(id, fsys)
}

func parsePetPack(id string, fsys fs.FS) (*petPack, error) {
	data, err := fs.ReadFile(fsys, petManifestFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("%w：缺少 %s", errInvalidPet, petManifestFile)
		}
		return nil, err
	}
	if len(data) == 0 || !utf8.Valid(data) {
		return nil, fmt.Errorf("%w：%s 为空或不是 UTF-8 文本", errInvalidPet, petManifestFile)
	}
	var manifest petManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("%w：解析 %s 失败：%v", errInvalidPet, petManifestFile, err)
	}
	if len(manifest.Clips) == 0 {
		return nil, fmt.Errorf("%w：%s 缺少 clips 字段", errInvalidPet, petManifestFile)
	}

	pack := &petPack{
		id:     id,
		name:   strings.TrimSpace(manifest.Name),
		author: strings.TrimSpace(manifest.Author),
		fsys:   fsys,
		timing: manifest.Timing.resolve(),
	}
	if pack.name == "" {
		pack.name = id
	}

	for key, rel := range manifest.Clips {
		clip, ok := parsePetClipName(key)
		if !ok {
			return nil, fmt.Errorf("%w：未知的动画状态 %q", errInvalidPet, key)
		}
		if strings.TrimSpace(rel) == "" {
			continue
		}
		cleaned, err := cleanPetRelPath(rel)
		if err != nil {
			return nil, fmt.Errorf("%w：%s 动画：%v", errInvalidPet, key, err)
		}
		pack.clipFiles[clip] = cleaned
	}
	if pack.clipFiles[clipIdle] == "" {
		return nil, fmt.Errorf("%w：clips 中必须包含 idle 动画", errInvalidPet)
	}

	// 校验每个声明的动画文件都存在且能解码至少一帧，并从 idle 提取标准画布尺寸。
	validated := map[string]petMedia{}
	for i, rel := range pack.clipFiles {
		if rel == "" {
			continue
		}
		media, seen := validated[rel]
		if !seen {
			media, err = validatePetClipFile(fsys, rel)
			if err != nil {
				return nil, fmt.Errorf("%w：%s (%s) 无效：%v", errInvalidPet, petClipNames[i], rel, err)
			}
			validated[rel] = media
		}
		if petClip(i) == clipIdle {
			pack.cellW, pack.cellH = media.width, media.height
		}
	}

	for key, rawLines := range manifest.Lines {
		cleaned := cleanPetLines(rawLines)
		if key == "wake" {
			pack.wakeLines = cleaned
			continue
		}
		clip, ok := parsePetClipName(key)
		if !ok {
			return nil, fmt.Errorf("%w：未知的文案状态 %q", errInvalidPet, key)
		}
		pack.lines[clip] = cleaned
	}

	return pack, nil
}

func validatePetClipFile(fsys fs.FS, rel string) (petMedia, error) {
	info, err := fs.Stat(fsys, rel)
	if err != nil {
		return petMedia{}, err
	}
	if !info.Mode().IsRegular() {
		return petMedia{}, errors.New("素材需要是普通文件")
	}
	data, err := fs.ReadFile(fsys, rel)
	if err != nil {
		return petMedia{}, err
	}
	media, err := decodePetMedia(data)
	if err != nil {
		return petMedia{}, err
	}
	if _, err := media.decoder.Next(); err != nil {
		return petMedia{}, err
	}
	return media, nil
}

func cleanPetLines(lines []string) []string {
	var out []string
	for _, line := range lines {
		if s := strings.TrimSpace(line); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// importPetDirectory 校验外部宠物文件夹，并将其复制到 ~/.fairyterminal/pets/<目录名>/。
func importPetDirectory(source string) (string, error) {
	source = filepath.Clean(source)
	name := filepath.Base(source)
	if !validPetName(name) {
		return "", fmt.Errorf("%w：文件夹名无效：%q", errInvalidPet, name)
	}
	pack, err := loadPetPackFromDir(name, source)
	if err != nil {
		return "", err
	}
	petsDir, err := localPetsDirectory()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(petsDir, 0o700); err != nil {
		return "", err
	}
	destDir := filepath.Join(petsDir, name)
	if _, err := os.Stat(destDir); err == nil {
		return "", fmt.Errorf("%w：%s", os.ErrExist, name)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := os.Mkdir(destDir, 0o700); err != nil {
		return "", err
	}
	// 只复制 pet.json 和所有引用的素材文件（去重），避免带入无关或危险文件。
	filesToCopy := []string{petManifestFile}
	seen := map[string]bool{petManifestFile: true}
	for _, rel := range pack.clipFiles {
		if rel != "" && !seen[rel] {
			seen[rel] = true
			filesToCopy = append(filesToCopy, rel)
		}
	}
	for _, rel := range filesToCopy {
		srcPath := filepath.Join(source, filepath.FromSlash(rel))
		dstPath := filepath.Join(destDir, filepath.FromSlash(rel))
		if err := copyRegularFile(srcPath, dstPath); err != nil {
			return "", errors.Join(err, os.RemoveAll(destDir))
		}
	}
	return name, nil
}

func copyRegularFile(src, dst string) error {
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w：不支持非普通文件 %s", errInvalidPet, filepath.Base(src))
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o600)
}
