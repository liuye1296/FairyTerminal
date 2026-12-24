package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func makeTestPNG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeTestGIF(t *testing.T, w, h int, frames int) []byte {
	t.Helper()
	pal := color.Palette{
		color.RGBA{0, 0, 0, 0},
		color.RGBA{255, 80, 80, 255},
		color.RGBA{80, 180, 255, 255},
	}
	g := &gif.GIF{}
	for i := 0; i < frames; i++ {
		img := image.NewPaletted(image.Rect(0, 0, w, h), pal)
		idx := uint8(1 + i%2)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				img.SetColorIndex(x, y, idx)
			}
		}
		g.Image = append(g.Image, img)
		g.Delay = append(g.Delay, 8) // 80ms
		g.Disposal = append(g.Disposal, gif.DisposalBackground)
	}
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func writeCustomPetDir(t *testing.T, parent, dirName, manifest string, files map[string][]byte) string {
	t.Helper()
	dir := filepath.Join(parent, dirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if manifest != "" {
		if err := os.WriteFile(filepath.Join(dir, petManifestFile), []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for rel, data := range files {
		dst := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func isolatePetState(t *testing.T) {
	t.Helper()
	isolateThemeHome(t)
	oldPrefs := prefs
	oldPack := selectedPetPack
	t.Cleanup(func() {
		prefs = oldPrefs
		selectedPetPack = oldPack
	})
	prefs = settings{FontSize: defaultFontSize}
	selectedPetPack = nil
}

func TestDecodePetMediaFormats(t *testing.T) {
	// 1. 静态 PNG
	pngData := makeTestPNG(t, 64, 48, color.RGBA{10, 20, 30, 255})
	media, err := decodePetMedia(pngData)
	if err != nil {
		t.Fatalf("解码 PNG 失败：%v", err)
	}
	if media.animated || media.width != 64 || media.height != 48 {
		t.Fatalf("PNG 元信息异常：%+v", media)
	}
	frame, err := media.decoder.Next()
	if err != nil || frame.Image.Bounds().Dx() != 64 || frame.Image.Bounds().Dy() != 48 {
		t.Fatalf("PNG 首帧异常：%v, err=%v", frame, err)
	}

	// 2. 动态 GIF
	gifData := makeTestGIF(t, 40, 30, 3)
	media, err = decodePetMedia(gifData)
	if err != nil {
		t.Fatalf("解码 GIF 失败：%v", err)
	}
	if !media.animated || media.width != 40 || media.height != 30 || media.duration != 240*time.Millisecond {
		t.Fatalf("GIF 元信息异常：%+v", media)
	}
	for i := 0; i < 3; i++ {
		if _, err := media.decoder.Next(); err != nil {
			t.Fatalf("GIF 第 %d 帧失败：%v", i, err)
		}
	}

	// 3. 非法格式
	if _, err := decodePetMedia([]byte("not an image file")); err == nil {
		t.Fatal("非法图片格式应当报错")
	}
}

func TestCustomPetPackMinimalAndFallback(t *testing.T) {
	isolatePetState(t)
	root := t.TempDir()
	dir := writeCustomPetDir(t, root, "mini-cat", `{
		"name": "迷你猫",
		"author": "tester",
		"clips": {
			"idle": "idle.png",
			"working": "work.gif"
		},
		"lines": {
			"working": ["干活喵"],
			"wake": ["醒了喵"]
		},
		"timing": {
			"cheerSeconds": 2,
			"dozeSeconds": 10,
			"pressSeconds": 1,
			"bubbleSeconds": 3
		}
	}`, map[string][]byte{
		"idle.png": makeTestPNG(t, 200, 100, color.RGBA{255, 200, 0, 255}),
		"work.gif": makeTestGIF(t, 200, 100, 2),
	})

	pack, err := loadPetPackFromDir("mini-cat", dir)
	if err != nil {
		t.Fatalf("加载最小自定义宠物失败：%v", err)
	}
	if pack.name != "迷你猫" || pack.cellW != 200 || pack.cellH != 100 {
		t.Fatalf("宠物包信息异常：%+v", pack)
	}
	// 未配置的 clipSleep 应回退到 clipIdle。
	if got := pack.resolvedClip(clipSleep); got != clipIdle {
		t.Fatalf("缺失状态未回退到 idle：got %v", got)
	}
	if got := pack.resolvedClip(clipWorking); got != clipWorking {
		t.Fatalf("已配置状态不应回退：got %v", got)
	}

	// 切换为当前宠物后，宽高比、台词与阶段时长均应生效。
	selectedPetPack = pack
	w, h := petDims()
	if math.Abs(float64(w-defaultPetSize)) > 0.01 || math.Abs(float64(h-defaultPetSize/2)) > 0.01 {
		t.Fatalf("自定义宠物尺寸未按 2:1 比例缩放：%v x %v", w, h)
	}

	var s petState
	now := time.Now()
	s.feel(now, petCalm)
	if got := s.feel(now.Add(11*time.Second), petCalm); got != clipSleep {
		t.Fatalf("自定义 dozeSeconds=10 未生效：got %v", got)
	}
	s.announce(clipWorking, clipIdle, false, now)
	if s.bubble != "干活喵" || s.bubbleUntil.Sub(now) != 3*time.Second {
		t.Fatalf("自定义文案或气泡时长异常：%q, %v", s.bubble, s.bubbleUntil.Sub(now))
	}
	s.announce(clipPress, clipSleep, false, now)
	if s.bubble != "醒了喵" {
		t.Fatalf("自定义唤醒文案异常：%q", s.bubble)
	}
	// 缺省的 clipSleep 也能正常 open + next（自动回退到 idle.png）。
	if err := s.open(clipSleep); err != nil {
		t.Fatalf("回退打开 clipSleep 失败：%v", err)
	}
	if err := s.next(now); err != nil {
		t.Fatalf("回退解码 clipSleep 失败：%v", err)
	}
	if s.bitmap == nil || s.bitmapSize != image.Pt(200, 100) {
		t.Fatalf("回退位图尺寸异常：%v", s.bitmapSize)
	}
}

func TestCustomPetPackValidationErrors(t *testing.T) {
	root := t.TempDir()
	pngData := makeTestPNG(t, 32, 32, color.RGBA{1, 2, 3, 255})

	cases := []struct {
		name     string
		manifest string
		files    map[string][]byte
	}{
		{
			name:     "no-manifest",
			manifest: "",
			files:    map[string][]byte{"idle.png": pngData},
		},
		{
			name:     "missing-idle",
			manifest: `{"clips": {"working": "w.png"}}`,
			files:    map[string][]byte{"w.png": pngData},
		},
		{
			name:     "path-traversal",
			manifest: `{"clips": {"idle": "../evil.png"}}`,
			files:    map[string][]byte{"idle.png": pngData},
		},
		{
			name:     "abs-path",
			manifest: `{"clips": {"idle": "/tmp/evil.png"}}`,
			files:    map[string][]byte{"idle.png": pngData},
		},
		{
			name:     "unknown-clip",
			manifest: `{"clips": {"idle": "idle.png", "dance": "idle.png"}}`,
			files:    map[string][]byte{"idle.png": pngData},
		},
		{
			name:     "broken-image",
			manifest: `{"clips": {"idle": "idle.png"}}`,
			files:    map[string][]byte{"idle.png": []byte("broken")},
		},
	}

	for _, tc := range cases {
		dir := writeCustomPetDir(t, root, tc.name, tc.manifest, tc.files)
		if _, err := loadPetPackFromDir(tc.name, dir); !errors.Is(err, errInvalidPet) {
			t.Errorf("%s: 期望 errInvalidPet，实际得到 %v", tc.name, err)
		}
	}
}

func TestLocalPetImportSettingsAndSwitchUI(t *testing.T) {
	isolatePetState(t)
	srcRoot := t.TempDir()
	petDir := writeCustomPetDir(t, srcRoot, "orange-cat", `{
		"name": "橘猫",
		"clips": {
			"idle": "assets/idle.png"
		}
	}`, map[string][]byte{
		"assets/idle.png": makeTestPNG(t, 100, 100, color.RGBA{255, 140, 0, 255}),
		"unused.txt":      []byte("should not be copied"),
	})
	badDir := writeCustomPetDir(t, srcRoot, "bad-pet", `{"clips":{}}`, nil)

	app := &App{settingsLocale: "zh-CN"}
	view := newSettingsView(app)
	wantDefault := 1 + len(officialRemotePets)
	if len(view.pets) != wantDefault || view.pets[0].id != "" {
		t.Fatalf("未导入时应有默认宠物与官方在线宠物共 %d 个，得到 %d 个", wantDefault, len(view.pets))
	}

	// 导入无效目录应报错。
	view.importPetFolder(badDir)
	if !view.petStatusError || view.petStatus != view.text.petInvalid {
		t.Fatalf("无效目录导入状态异常：err=%v status=%q", view.petStatusError, view.petStatus)
	}

	// 导入合法目录应成功并刷新列表，且不复制未引用的无关文件。
	view.importPetFolder(petDir)
	if view.petStatusError || len(view.pets) != wantDefault+1 {
		t.Fatalf("合法目录导入失败：err=%v status=%q count=%d", view.petStatusError, view.petStatus, len(view.pets))
	}
	names, err := localPetNames()
	if err != nil || !slices.Equal(names, []string{"orange-cat"}) {
		t.Fatalf("本地宠物列表异常：%v, err=%v", names, err)
	}
	petsDir, _ := localPetsDirectory()
	if _, err := os.Stat(filepath.Join(petsDir, "orange-cat", "unused.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("不应复制未引用的文件，err=%v", err)
	}

	// 重名导入应返回 os.ErrExist。
	if _, err := importPetDirectory(petDir); !errors.Is(err, os.ErrExist) {
		t.Fatalf("重名导入应返回 os.ErrExist，实际 %v", err)
	}

	// 在设置页点击「橘猫」卡片，应切换生效并写入配置。
	view.section = sectionPet
	st := ui.NewTester(view.view, 700, 800)
	view.petShelfScroll.ScrollTo(view.petShelfScroll.MaxX(), 0)
	st.Frame()
	if err := st.Click("橘猫"); err != nil {
		t.Fatalf("点击自定义宠物卡片失败：%v", err)
	}
	if prefs.Pet != "orange-cat" || selectedPetPack == nil || selectedPetPack.id != "orange-cat" {
		t.Fatalf("切换宠物未生效：prefs.Pet=%q pack=%v", prefs.Pet, selectedPetPack)
	}

	// 模拟重启：从配置文件读出并重新加载宠物包。
	cfgPath, _ := settingsPath()
	saved, err := readSettings(cfgPath, "")
	if err != nil || saved.Pet != "orange-cat" {
		t.Fatalf("配置文件未保存 pet 字段：saved=%+v err=%v", saved, err)
	}
	reloaded, err := loadPetPack(saved.Pet)
	if err != nil || reloaded == nil || reloaded.id != "orange-cat" {
		t.Fatalf("重启加载未能恢复自定义宠物：pack=%v err=%v", reloaded, err)
	}

	// 如果配置指向不存在的宠物，loadPetPack 返回错误，主程序回退到内置默认宠物。
	if err := app.setPetPack("missing-pet", nil); err != nil {
		t.Fatal(err)
	}
	missingPack, err := loadPetPack("missing-pet")
	if err == nil || missingPack != nil {
		t.Fatalf("缺失宠物应返回错误：pack=%v err=%v", missingPack, err)
	}
	selectedPetPack = missingPack
	if activePetPack() != builtinPetPack() {
		t.Fatalf("缺失宠物未回退到默认宠物：%v", activePetPack())
	}
}

func makeTestPetZip(t *testing.T, name string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	manifest := fmt.Sprintf(`{
		"name": %q,
		"clips": {
			"idle": "idle.webp",
			"working": "working.webp",
			"waiting": "waiting.webp",
			"done": "done.webp",
			"error": "error.webp",
			"press": "press.webp",
			"sleep": "sleep.webp"
		}
	}`, name)
	w, err := zw.Create(petManifestFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(manifest)); err != nil {
		t.Fatal(err)
	}
	sampleWebp, err := petPreviewFiles.ReadFile("assets/pet/previews/claude.webp")
	if err != nil {
		t.Fatal(err)
	}
	for _, clip := range petClipNames {
		fw, err := zw.Create(clip + ".webp")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(sampleWebp); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	return raw, fmt.Sprintf("%x", sha256.Sum256(raw))
}

func TestRemotePetClickDownloadsAndActivates(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	prevPrefs := prefs
	prevSelected := selectedPetPack
	prevDownloadFn := downloadRemotePetFn
	prefs = settings{}
	selectedPetPack = nil
	t.Cleanup(func() {
		prefs = prevPrefs
		selectedPetPack = prevSelected
		downloadRemotePetFn = prevDownloadFn
	})

	// 所有官方在线宠物预览图都应能正常解码。
	for _, spec := range officialRemotePets {
		img, err := spec.previewImage()
		if err != nil || img.Bounds().Empty() {
			t.Fatalf("官方宠物 %s 预览图加载失败：img=%v err=%v", spec.id, img, err)
		}
	}

	zipBytes, sum := makeTestPetZip(t, "Claude 大小姐")
	var downloadedID string
	downloadRemotePetFn = func(spec remotePetSpec) error {
		downloadedID = spec.id
		spec.sha256 = sum
		return installRemotePetArchive(spec, zipBytes)
	}

	app := &App{settingsLocale: "zh-CN"}
	view := newSettingsView(app)
	view.section = sectionPet
	st := ui.NewTester(view.view, 700, 800)
	if err := st.Click("Claude 大小姐"); err != nil {
		t.Fatalf("点击在线宠物卡片失败：%v", err)
	}

	if downloadedID != "claude" {
		t.Fatalf("应触发 claude 下载，实际=%q", downloadedID)
	}
	if view.petStatusError || prefs.Pet != "claude" || selectedPetPack == nil || selectedPetPack.id != "claude" {
		t.Fatalf("下载后应自动启用 claude：err=%v status=%q prefs.Pet=%q pack=%v",
			view.petStatusError, view.petStatus, prefs.Pet, selectedPetPack)
	}
	idx := slices.IndexFunc(view.pets, func(opt petOption) bool { return opt.id == "claude" })
	if idx < 0 || view.pets[idx].remote != nil || view.pets[idx].pack == nil {
		t.Fatalf("下载后 claude 卡片应切换为本地已安装状态：idx=%d", idx)
	}
}
