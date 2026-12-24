package main

import (
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"gorex/internal/rex"
)

func BenchmarkPetFourWindows(b *testing.B) {
	var windows [4]petState
	now := time.Now()
	for i := range windows {
		s := &windows[i]
		if err := s.open(clipIdle); err != nil {
			b.Fatal(err)
		}
		for range petClipFrames[clipIdle] {
			if err := s.next(now); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.ReportAllocs()
	for b.Loop() {
		for i := range windows {
			if err := windows[i].next(now); err != nil {
				b.Fatal(err)
			}
		}
	}
}

func BenchmarkApplyUnchanged(b *testing.B) {
	info := rex.SessionInfo{ID: "a", Program: "sh"}
	p := &Pane{SID: "a", info: info}
	a := App{tabs: []*Tab{{Root: &Node{Pane: p}}}}
	infos := map[string]rex.SessionInfo{"a": info}
	b.ReportAllocs()
	for b.Loop() {
		a.apply(infos)
	}
}

func TestPetSharedFramesIndependentPlayback(t *testing.T) {
	var a, b petState
	now := time.Now()
	for _, s := range []*petState{&a, &b} {
		if err := s.open(clipPress); err != nil {
			t.Fatal(err)
		}
		if err := s.next(now); err != nil {
			t.Fatal(err)
		}
	}
	if a.film != b.film || a.bitmap == b.bitmap || a.decoder == b.decoder {
		t.Fatal("窗口应共享压缩动画源并单独维护解码器与位图")
	}
	for range petClipFrames[clipPress] - 1 {
		if err := a.next(now); err != nil {
			t.Fatal(err)
		}
	}
	if b.frameIndex != 1 || a.frameIndex != petClipFrames[clipPress] {
		t.Fatal("两个窗口的播放进度互相干扰")
	}
	if err := a.next(now); err != nil || a.frameIndex != 1 {
		t.Fatalf("循环播放未回到首帧，frameIndex=%d，错误 %v", a.frameIndex, err)
	}
}

func TestPetStreamingMemoryBounded(t *testing.T) {
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)

	var s petState
	now := time.Now()
	for _, clip := range []petClip{clipIdle, clipWorking} {
		if err := s.open(clip); err != nil {
			t.Fatal(err)
		}
		for range petClipFrames[clip] + 2 {
			if err := s.next(now); err != nil {
				t.Fatal(err)
			}
		}
	}

	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(&s)

	var retained int64
	if after.HeapAlloc > before.HeapAlloc {
		retained = int64(after.HeapAlloc - before.HeapAlloc)
	}
	const maxRetained = 12 << 20 // 流式解码下常驻堆内存应远小于 12 MiB（旧全帧缓存单段约 52 MiB）
	if retained > maxRetained {
		t.Fatalf("流式播放后常驻堆内存过大：%.2f MiB（上限 %.2f MiB）",
			float64(retained)/(1<<20), float64(maxRetained)/(1<<20))
	}
	t.Logf("播放 idle+working 共 244 帧后常驻堆内存增量：%.2f MiB", float64(retained)/(1<<20))
}

func TestPetReducedMotion(t *testing.T) {
	isolateThemeHome(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs.PetIgnoreReduceMotion = false
	a, tt := newTestApp(t)
	a.tab().Focus.info.Status = &rex.ProgramStatus{State: "done"}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if a.pet.clip != clipDone || a.pet.frameIndex != 1 {
		t.Fatal("减少动态效果时应停留在完成动作的首帧")
	}
	tt.Advance(petCheer)
	if a.pet.clip != clipIdle || a.pet.frameIndex != 1 {
		t.Fatal("完成动作到期后应自动回到空闲首帧")
	}
	form := newSettingsView(a)
	form.section = sectionPet
	settingsUI := ui.NewTester(form.view, 640, 800)
	rect, ok := settingsUI.Find(form.text.petIgnoreReduceMotion)
	if !ok {
		t.Fatal("找不到宠物动画开关")
	}
	settingsUI.ClickAt(ui.Point{X: 640 - settingsContentInset - 18, Y: rect.Y + rect.H/2})
	tt.Frame()
	tt.Advance(time.Second)
	if a.pet.frameIndex <= 1 {
		t.Fatal("开启宠物动画后应继续播放")
	}
	path, err := settingsPath()
	if err != nil {
		t.Fatal(err)
	}
	saved, err := readSettings(path)
	if err != nil || !saved.PetIgnoreReduceMotion {
		t.Fatalf("未保存宠物动画设置，错误 %v", err)
	}
}

func TestApplyOnlyChangedWindow(t *testing.T) {
	left := &Pane{SID: "左", info: rex.SessionInfo{ID: "左"}}
	right := &Pane{SID: "右", info: rex.SessionInfo{ID: "右"}}
	a := App{tabs: []*Tab{{Root: &Node{A: &Node{Pane: left}, B: &Node{Pane: right}}}}}
	infos := map[string]rex.SessionInfo{"左": left.info, "右": right.info, "其他": {ID: "其他", Output: 42}}
	if a.apply(infos) {
		t.Fatal("其他窗口的输出触发了重绘")
	}
	infos["右"] = rex.SessionInfo{ID: "右", Output: 1}
	if !a.apply(infos) || right.info.Output != 1 || a.apply(infos) {
		t.Fatal("右侧窗格的变化应只触发一次重绘")
	}
}

func BenchmarkTabAttention(b *testing.B) {
	tab := Tab{Root: &Node{Pane: &Pane{}}}
	for range 15 {
		tab.Root = &Node{A: tab.Root, B: &Node{Pane: &Pane{}}}
	}
	b.ReportAllocs()
	for b.Loop() {
		tab.attention()
	}
}

func TestBackTilesSkipFocusAndStopAtTwo(t *testing.T) {
	first, focus, third, last := &Pane{}, &Pane{}, &Pane{}, &Pane{}
	tab := Tab{Focus: focus, Root: &Node{
		A: &Node{A: &Node{Pane: first}, B: &Node{Pane: focus}},
		B: &Node{A: &Node{Pane: third}, B: &Node{Pane: last}},
	}}
	back, n := tab.backTiles()
	if n != 2 || back != [2]*Pane{first, third} {
		t.Fatal("背景图标应按分屏顺序跳过焦点并只保留前两个")
	}
}
