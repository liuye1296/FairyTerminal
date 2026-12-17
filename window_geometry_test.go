package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

func geometryTestDisplays() []mygo.Display {
	return []mygo.Display{
		{
			ID: 1, Label: "Built-in", Primary: true,
			Bounds:   mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080},
			WorkArea: mygo.Rectangle{X: 0, Y: 25, Width: 1920, Height: 1055},
		},
		{
			ID: 2, Label: "Dell U2720Q",
			Bounds:   mygo.Rectangle{X: 1920, Y: 0, Width: 2560, Height: 1440},
			WorkArea: mygo.Rectangle{X: 1920, Y: 0, Width: 2560, Height: 1400},
		},
	}
}

func TestGeometryFollowsTheSameDisplayWhenItMoves(t *testing.T) {
	st := windowGeometry{
		X: 2100, Y: 100, Width: 800, Height: 600,
		HasDisplay: true, DisplayID: 2, DisplayLabel: "Dell U2720Q",
		DisplayWorkX: 1920, DisplayWorkY: 0,
	}
	displays := geometryTestDisplays()
	// The same monitor is now left of the primary one.
	displays[1].Bounds.X = -2560
	displays[1].WorkArea.X = -2560

	p := placeGeometry(st, displays, 0)
	if p.Fallback {
		t.Fatalf("显示器还在，不应回退到主屏：%+v", p)
	}
	if p.X != -2560+(2100-1920) || p.Y != 100 || p.Width != 800 || p.Height != 600 {
		t.Fatalf("窗口应跟到搬走后的同一块显示器上：%+v", p)
	}
}

func TestGeometryPrefersLabelOverReorderedIndex(t *testing.T) {
	st := windowGeometry{
		X: 2020, Y: 50, Width: 800, Height: 600,
		HasDisplay: true, DisplayID: 0, DisplayLabel: "Dell U2720Q",
		DisplayWorkX: 1920, DisplayWorkY: 0,
	}
	displays := []mygo.Display{
		{ID: 0, Label: "Built-in", Primary: true, Bounds: mygo.Rectangle{Width: 1920, Height: 1080}, WorkArea: mygo.Rectangle{Width: 1920, Height: 1080}},
		{ID: 1, Label: "Dell U2720Q", Bounds: mygo.Rectangle{X: 1920, Width: 2560, Height: 1440}, WorkArea: mygo.Rectangle{X: 1920, Width: 2560, Height: 1400}},
	}
	p := placeGeometry(st, displays, 0)
	if p.X != 2020 || p.Y != 50 || p.Fallback {
		t.Fatalf("应按标签回到 Dell 显示器，而不是同序号的内置屏：%+v", p)
	}
}

func TestGeometryClampsSizeAndPositionToWorkArea(t *testing.T) {
	st := windowGeometry{
		X: 100, Y: 100, Width: 1600, Height: 900,
		HasDisplay: true, DisplayID: 1, DisplayLabel: "Built-in",
		DisplayWorkX: 0, DisplayWorkY: 0,
	}
	displays := []mygo.Display{
		{ID: 1, Label: "Built-in", Primary: true, Bounds: mygo.Rectangle{Width: 1280, Height: 720}, WorkArea: mygo.Rectangle{Width: 1280, Height: 680}},
	}
	p := placeGeometry(st, displays, 0)
	if p.Width != 1280 || p.Height != 680 || p.X != 0 || p.Y != 0 {
		t.Fatalf("分辨率变小后窗口应夹进工作区：%+v", p)
	}
	if p.Fallback {
		t.Fatalf("同一显示器还在，不应算回退：%+v", p)
	}
}

func TestGeometryFallsBackToPrimaryWithCascade(t *testing.T) {
	st := windowGeometry{
		X: 100, Y: 100, Width: 800, Height: 600,
		HasDisplay: true, DisplayID: 99, DisplayLabel: "Unplugged",
		DisplayWorkX: 0, DisplayWorkY: 0,
	}
	displays := geometryTestDisplays()
	first := placeGeometry(st, displays, 0)
	second := placeGeometry(st, displays, 1)
	if !first.Fallback || !second.Fallback {
		t.Fatalf("原显示器不在时应回退到主屏：%+v %+v", first, second)
	}
	if first.X != 560 || first.Y != (1055-600)/2+25 {
		t.Fatalf("第一个回退窗口应在主屏居中：%+v", first)
	}
	if second.X != first.X+geometryCascadeStep || second.Y != first.Y+geometryCascadeStep {
		t.Fatalf("第二个回退窗口应层叠偏移，不能完全重叠：%+v %+v", first, second)
	}
	if x, y, w, h := fitInWorkArea(second.X, second.Y, second.Width, second.Height, displays[0].WorkArea); x != second.X || y != second.Y || w != second.Width || h != second.Height {
		t.Fatalf("层叠后的窗口仍应在工作区内：%+v", second)
	}
}

func TestGeometryLegacyStateMatchesVisibleDisplay(t *testing.T) {
	displays := geometryTestDisplays()
	st := windowGeometry{X: 2000, Y: 100, Width: 800, Height: 600}
	p := placeGeometry(st, displays, 0)
	if p.Fallback || p.X != 2000 || p.Y != 100 {
		t.Fatalf("旧版状态没有显示器标识时，应按可见位置落在副屏：%+v", p)
	}
	st.X = 9000
	p = placeGeometry(st, displays, 0)
	if !p.Fallback {
		t.Fatalf("旧版状态完全在屏幕外时应回退主屏：%+v", p)
	}
}

func TestGeometryLegacyStateClampedOnExistentDisplay(t *testing.T) {
	displays := geometryTestDisplays()
	st := windowGeometry{X: 900, Y: 900, Width: 1200, Height: 900}
	p := placeGeometry(st, displays, 0)
	if p.Fallback {
		t.Fatalf("旧版状态仍在主屏范围内，不应回退：%+v", p)
	}
	if p.Width != 1200 || p.Height != 900 || p.X < 0 || p.Y < 0 || p.X+p.Width > 1920 || p.Y+p.Height > 1080 {
		t.Fatalf("分辨率变小后旧版状态也应夹进工作区：%+v", p)
	}
}

func TestGeometryStoreMigratesAndSharesDefault(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	legacy := map[string]legacyWindowState{
		"main":  {X: 10, Y: 20, Width: 900, Height: 600},
		"win-1": {X: 30, Y: 40, Width: 800, Height: 500, Maximized: true},
	}
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, legacyWindowStateFile), data, 0o644); err != nil {
		t.Fatal(err)
	}

	var s geometryStore
	mainState, ok := s.state("main")
	if !ok || mainState.X != 10 || mainState.Width != 900 || mainState.HasDisplay {
		t.Fatalf("旧版 window-state.json 没有迁移过来：%+v ok=%v", mainState, ok)
	}
	if !s.dirty {
		t.Fatal("迁移后的状态应标记为需要保存")
	}

	displays := geometryTestDisplays()
	s.capture("win-new", windowGeometry{
		X: 100, Y: 120, Width: 700, Height: 480,
		Maximized: true, HasDisplay: true, DisplayID: 1, DisplayLabel: "Built-in",
		DisplayWorkX: 0, DisplayWorkY: 25,
	})
	// 另一个新窗口没有自己的状态，应继承默认几何，但不继承最大化。
	p, ok := s.resolve("win-other", true, displays, 0)
	if !ok || p.Maximized || p.FullScreen || p.Width != 700 || p.Height != 480 || p.X != 100 || p.Y != 120 {
		t.Fatalf("新窗口应继承上次窗口大小位置，但不继承最大化：%+v ok=%v", p, ok)
	}
	if _, ok := s.resolve("win-other", false, displays, 0); ok {
		t.Fatal("非新窗口没有自己的状态时不应套用默认几何")
	}

	// 关掉一个有其他窗口在的次级窗口：忘掉它的专属状态，但保留默认几何。
	s.forget("win-new")
	if _, ok := s.state("win-new"); ok {
		t.Fatal("forget 应删掉窗口自己的状态")
	}
	if p, ok := s.resolve("win-later", true, displays, 0); !ok || p.Width != 700 {
		t.Fatalf("忘掉窗口状态后，新窗口仍应继承默认几何：%+v ok=%v", p, ok)
	}

	s.save()
	if _, err := os.Stat(filepath.Join(dir, windowGeometryFile)); err != nil {
		t.Fatalf("保存后应有 %s：%v", windowGeometryFile, err)
	}
	var s2 geometryStore
	if g, ok := s2.state("main"); !ok || g.Width != 900 {
		t.Fatalf("重新加载后应保留主窗口几何：%+v ok=%v", g, ok)
	}
	if _, ok := s2.state("win-new"); ok {
		t.Fatal("重新加载后不应有已忘掉的窗口状态")
	}
	if p, ok := s2.resolve("win-later", true, displays, 0); !ok || p.Width != 700 {
		t.Fatalf("重新加载后新窗口仍应继承默认几何：%+v ok=%v", p, ok)
	}
}

func TestGeometryWithBoundsRecordsDisplay(t *testing.T) {
	displays := geometryTestDisplays()
	g := geometryWithBounds(windowGeometry{}, mygo.Rectangle{X: 2100, Y: 100, Width: 800, Height: 600}, displays)
	if !g.HasDisplay || g.DisplayID != 2 || g.DisplayLabel != "Dell U2720Q" || g.DisplayWorkX != 1920 || g.DisplayWorkY != 0 {
		t.Fatalf("应记录窗口所在的物理显示器及工作区原点：%+v", g)
	}
}

func TestGeometryJSONKeepsPosition(t *testing.T) {
	want := windowGeometry{X: 206, Y: 119, Width: 2087, Height: 1127}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got windowGeometry
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("位置在 JSON 往返后丢失：%s -> %+v", data, got)
	}
}

func TestGeometryRestoresPositionDroppedByOldVersion(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GOREX_DIR", dir)
	// 旧版本把 X、Y 写成同一个 JSON 名，两个都被 encoding/json 丢掉了。
	broken := `{"windows":{"main":{"width":2087,"height":1127}},"default":{"width":2087,"height":1127}}`
	if err := os.WriteFile(filepath.Join(dir, windowGeometryFile), []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	legacy, err := json.Marshal(map[string]legacyWindowState{
		"main": {X: 146, Y: 108, Width: 2087, Height: 1127},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, legacyWindowStateFile), legacy, 0o644); err != nil {
		t.Fatal(err)
	}

	var s geometryStore
	g, ok := s.state("main")
	if !ok || g.X != 146 || g.Y != 108 || g.Width != 2087 || g.Height != 1127 {
		t.Fatalf("没有 x/y 的旧几何应从 window-state.json 补回位置：%+v ok=%v", g, ok)
	}
	if s.doc.Default == nil || s.doc.Default.X != 146 || s.doc.Default.Y != 108 {
		t.Fatalf("默认几何也应补回位置：%+v", s.doc.Default)
	}
	if !s.dirty {
		t.Fatal("补回位置后应标记为需要保存")
	}
}
