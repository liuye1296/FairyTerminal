package main

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"gorex/internal/rex"
)

func TestPetMoodFollowsProgramStatus(t *testing.T) {
	p := &Pane{}
	a := &App{tabs: []*Tab{{Focus: p}}}
	cases := []struct {
		status *rex.ProgramStatus
		want   petMood
	}{
		{&rex.ProgramStatus{State: "idle"}, petCalm},
		{&rex.ProgramStatus{State: "working"}, petWorking},
		{&rex.ProgramStatus{State: "blocked", Kind: "question"}, petWaiting},
		{&rex.ProgramStatus{State: "done"}, petDone},
		{&rex.ProgramStatus{State: "error"}, petError},
	}
	for _, tc := range cases {
		p.info.Status = tc.status
		if got := a.petMoodFor(); got != tc.want {
			t.Errorf("%s: mood %v, want %v", tc.status.State, got, tc.want)
		}
	}
	// Without a report, a foreground program that is still printing is work,
	// and one that has gone quiet is calm: an interactive program waiting at
	// its prompt is not working.
	p.info.Status = nil
	p.info.Idle, p.info.Program = false, "vim"
	p.info.LastOutput = time.Now()
	if got := a.petMoodFor(); got != petWorking {
		t.Errorf("foreground program printing: mood %v", got)
	}
	p.info.LastOutput = time.Now().Add(-time.Minute)
	if got := a.petMoodFor(); got != petCalm {
		t.Errorf("quiet foreground program: mood %v", got)
	}
	// A keystroke drops a program's done record, leaving no report at all:
	// the quiet foreground program must still be calm.
	p.info.LastInput = time.Now()
	if got := a.petMoodFor(); got != petCalm {
		t.Errorf("after typing: mood %v", got)
	}
	// A program that reports through OSC 7501 redraws as it pleases
	// while idle: with no report it is calm, not guessed by its output.
	p.info.StatusAware = true
	p.info.LastOutput = time.Now()
	if got := a.petMoodFor(); got != petCalm {
		t.Errorf("aware program with no report: mood %v", got)
	}
	p.info.StatusAware = false
	p.info.Idle, p.info.Program = true, "zsh"
	if got := a.petMoodFor(); got != petCalm {
		t.Errorf("prompt: mood %v", got)
	}
}

func TestPetClipsFollowMoodPressAndDoze(t *testing.T) {
	start := time.Now()
	var s petState
	if got := s.feel(start, petWorking); got != clipWorking {
		t.Fatalf("working: clip %v", got)
	}
	if got := s.feel(start.Add(time.Second), petWaiting); got != clipWaiting {
		t.Fatalf("waiting: clip %v", got)
	}
	if got := s.feel(start.Add(2*time.Second), petError); got != clipError {
		t.Fatalf("error: clip %v", got)
	}

	// A finish cheers for four seconds, then calms.
	var done petState
	if got := done.feel(start, petDone); got != clipDone {
		t.Fatalf("done: clip %v", got)
	}
	if got := done.feel(start.Add(4100*time.Millisecond), petDone); got != clipIdle {
		t.Fatalf("done after the cheer: clip %v", got)
	}

	// A press plays the click response once, then back to her mood.
	var press petState
	press.feel(start, petWorking)
	press.press(start)
	if got := press.feel(start.Add(time.Second), petWorking); got != clipPress {
		t.Fatalf("pressed: clip %v", got)
	}
	if got := press.feel(start.Add(6*time.Second), petWorking); got != clipWorking {
		t.Fatalf("after the press: clip %v", got)
	}

	// Five calm minutes doze her; a press wakes her and she dozes again
	// five minutes after it.
	var doze petState
	doze.feel(start, petCalm)
	if got := doze.feel(start.Add(400*time.Second), petCalm); got != clipSleep {
		t.Fatalf("calm: clip %v", got)
	}
	doze.press(start.Add(400 * time.Second))
	if got := doze.feel(start.Add(401*time.Second), petCalm); got != clipPress {
		t.Fatalf("awake on a press: clip %v", got)
	}
	if got := doze.feel(start.Add(406*time.Second), petCalm); got != clipIdle {
		t.Fatalf("awake after the press: clip %v", got)
	}
	if got := doze.feel(start.Add(701*time.Second), petCalm); got != clipSleep {
		t.Fatalf("dozing again: clip %v", got)
	}
}

func TestPetFilmsDecode(t *testing.T) {
	for clip, name := range petClipFiles {
		var s petState
		if err := s.open(petClip(clip)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		wantFrames := petClipFrames[clip]
		for i := 0; i < wantFrames+1; i++ {
			if err := s.next(time.Now()); err != nil {
				t.Fatalf("%s frame %d: %v", name, i, err)
			}
		}
		if s.bitmap == nil || s.frameDur <= 0 {
			t.Fatalf("%s: no frame (%v)", name, s.frameDur)
		}
		if got := s.film.frameCount; got != wantFrames {
			t.Fatalf("%s: frameCount %d, want %d", name, got, wantFrames)
		}
		if s.frameIndex != 1 {
			t.Fatalf("%s: frameIndex after loop %d, want 1", name, s.frameIndex)
		}
		if s.bitmapSize.X != petCellW || s.bitmapSize.Y != petCellH {
			t.Fatalf("%s: bitmap size %v, want %dx%d", name, s.bitmapSize, petCellW, petCellH)
		}
	}
}

func TestPetDrawsOverTheWindowAndAnswersPress(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	if _, ok := tt.Find("Pet"); !ok {
		t.Fatal("the pet is not in the window")
	}
	// A program's report switches the clip she plays.
	p := a.tab().Focus
	p.info.Status = &rex.ProgramStatus{State: "working"}
	a.sessionsChanged()
	tt.Frame()
	if a.pet.clip != clipWorking {
		t.Fatalf("clip %v, want working", a.pet.clip)
	}
	// A click plays her response.
	if err := tt.Click("Pet"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pet.clip != clipPress {
		t.Fatalf("clip %v, want press", a.pet.clip)
	}
}

func TestPetSpeaksDshPetLines(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	p := a.tab().Focus
	for _, tc := range []struct {
		state string
		clip  petClip
	}{
		{"working", clipWorking},
		{"blocked", clipWaiting},
		{"error", clipError},
		{"done", clipDone},
	} {
		p.info.Status = &rex.ProgramStatus{State: tc.state}
		a.sessionsChanged()
		a.pet.bubble = ""
		tt.Frame()
		if a.pet.clip != tc.clip {
			t.Fatalf("%s: clip %v, want %v", tc.state, a.pet.clip, tc.clip)
		}
		if !slices.Contains(petLines[tc.clip], a.pet.bubble) {
			t.Fatalf("%s: bubble %q is not a dsh-pet line %q", tc.state, a.pet.bubble, petLines[tc.clip])
		}
	}
}

func TestPetSleepAndWakeLines(t *testing.T) {
	now := time.Now()
	var s petState
	s.announce(clipSleep, clipIdle, false, now)
	if !slices.Contains(petLines[clipSleep], s.bubble) {
		t.Fatalf("sleep bubble %q is not a dsh-pet sleepStartTexts line", s.bubble)
	}
	s.announce(clipPress, clipSleep, false, now)
	if !slices.Contains(petWakeLines, s.bubble) {
		t.Fatalf("wake bubble %q is not a dsh-pet sleepEndTexts line", s.bubble)
	}
	// 醒着时的点击回应没有文案。
	s.bubble = ""
	s.announce(clipPress, clipIdle, false, now)
	if s.bubble != "" {
		t.Fatalf("a click while awake spoke %q", s.bubble)
	}
}

func TestPetSwitchInSettings(t *testing.T) {
	isolateThemeHome(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{FontSize: defaultFontSize}
	a, tt := newTestApp(t)
	tt.Frame()
	if _, ok := tt.Find("Pet"); !ok {
		t.Fatal("the pet should show by default")
	}
	form := newSettingsView(a)
	form.section = sectionPet
	st := ui.NewTester(form.view, 640, 800)
	rect, ok := st.Find(form.text.showPet)
	if !ok {
		t.Fatalf("找不到宠物开关 %q", form.text.showPet)
	}
	st.ClickAt(ui.Point{X: 640 - settingsContentInset - 18, Y: rect.Y + rect.H/2})
	tt.Frame()
	if _, ok := tt.Find("Pet"); ok {
		t.Fatal("the pet still shows after her switch went off")
	}
	path, _ := settingsPath()
	saved, err := readSettings(path, "")
	if err != nil || !saved.HidePet {
		t.Fatalf("saved hidePet is %v (settings %+v, error %v)", saved.HidePet, saved, err)
	}
	if err := a.setPetVisible(true); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, ok := tt.Find("Pet"); !ok {
		t.Fatal("the pet does not show after her switch went on")
	}
}

func TestPetSizeSetting(t *testing.T) {
	isolateThemeHome(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{FontSize: defaultFontSize}
	a, tt := newTestApp(t)
	tt.Frame()
	before, ok := tt.Find("Pet")
	if !ok {
		t.Fatal("no pet to resize")
	}
	form := newSettingsView(a)
	form.section = sectionPet
	st := ui.NewTester(form.view, 640, 800)
	if err := st.Click("160 px"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if prefs.PetSize != 160 {
		t.Fatalf("petSize %v, want 160", prefs.PetSize)
	}
	after, ok := tt.Find("Pet")
	wantH := 160.0 * float64(petCellH) / float64(petCellW)
	if !ok || math.Abs(float64(after.W-160)) > 0.01 || math.Abs(float64(after.H)-wantH) > 0.01 {
		t.Fatalf("her box is %v, want 160×%.2f", after, wantH)
	}
	if after.W <= before.W {
		t.Fatalf("her box did not grow: %v from %v", after, before)
	}
}

func TestPetMenuPlaysActionsAndResetsPlace(t *testing.T) {
	isolateThemeHome(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{FontSize: defaultFontSize}
	a, tt := newTestApp(t)
	a.settingsLocale = "zh-CN"
	tt.Frame()
	// 先拖到左上，再用右键菜单回到右下角。
	r, ok := tt.Find("Pet")
	if !ok {
		t.Fatal("no pet")
	}
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	tt.Frame()
	tt.MoveTo(ui.Point{X: cx - 200, Y: cy - 150})
	tt.Frame()
	tt.Release(ui.Point{X: cx - 200, Y: cy - 150})
	tt.Frame()
	text := settingsStringsFor(a.settingsLocale)
	if err := tt.RightClick("Pet"); err != nil {
		t.Fatal(err)
	}
	items := tt.Menu()
	if !slices.Contains(items, text.petActionSleep) || !slices.Contains(items, text.petBack) || !slices.Contains(items, text.petHide) {
		t.Fatalf("pet menu is %q", items)
	}
	if err := tt.ChooseMenuItem(text.petBack); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	pw, ph := petDims()
	if want := [2]float32{1000 - pw - 18, 620 - ph - 10}; a.pet.pos != want {
		t.Fatalf("back to the corner at %v, want %v", a.pet.pos, want)
	}
	// 右键点播「睡觉-循环」：换成睡觉动画并弹它的文案。
	if err := tt.RightClick("Pet"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(text.petActionSleep); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.pet.clip != clipSleep {
		t.Fatalf("clip %v, want sleep", a.pet.clip)
	}
	if !slices.Contains(petLines[clipSleep], a.pet.bubble) {
		t.Fatalf("sleep bubble %q", a.pet.bubble)
	}
}

func TestPetMenuLeavesOutTerminalItems(t *testing.T) {
	a, tt := newTestApp(t)
	tt.Frame()
	r := a.tab().Focus.terminalBounds
	if r.W == 0 || r.H == 0 {
		t.Fatal("no terminal laid out")
	}
	tt.RightClickAt(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
	if !slices.Contains(tt.Menu(), settingsStringsFor(a.settingsLocale).split) {
		t.Fatal("the terminal lost its context items")
	}
	tt.CloseMenu()
	pet, ok := tt.Find("Pet")
	if !ok {
		t.Fatal("no pet")
	}
	if !r.Contains(ui.Point{X: pet.X + pet.W/2, Y: pet.Y + pet.H/2}) {
		t.Fatal("the pet is not over the terminal, so this checks nothing")
	}
	tt.RightClickAt(ui.Point{X: pet.X + pet.W/2, Y: pet.Y + pet.H/2})
	if groups := tt.Menu(); len(groups) == 0 || slices.Contains(groups, settingsStringsFor(a.settingsLocale).split) {
		t.Fatalf("terminal items appended to the pet's menu: %v", groups)
	}
}

func TestPetDragsAndKeepsHerPlace(t *testing.T) {
	isolateThemeHome(t)
	old := prefs
	t.Cleanup(func() { prefs = old })
	prefs = settings{FontSize: defaultFontSize}
	a, tt := newTestApp(t)
	tt.Frame()
	r, ok := tt.Find("Pet")
	if !ok {
		t.Fatal("no pet to drag")
	}
	start := a.pet.pos
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	tt.Press(ui.Point{X: cx, Y: cy}, 0)
	tt.Frame()
	tt.MoveTo(ui.Point{X: cx - 120, Y: cy - 80})
	tt.Frame()
	tt.Release(ui.Point{X: cx - 120, Y: cy - 80})
	tt.Frame()
	if a.pet.pos[0] >= start[0] || a.pet.pos[1] >= start[1] {
		t.Fatalf("dragged from %v to %v, want up and left", start, a.pet.pos)
	}
	if a.pet.clip == clipPress {
		t.Fatal("a drag should not click her")
	}
	path, _ := settingsPath()
	saved, err := readSettings(path, "")
	if err != nil || saved.PetPos == nil || *saved.PetPos != a.pet.pos {
		t.Fatalf("saved position %v, want %v (error %v)", saved.PetPos, a.pet.pos, err)
	}
	after, ok := tt.Find("Pet")
	if !ok || after.X >= r.X || after.Y >= r.Y {
		t.Fatalf("her box did not follow the drag: %v from %v", after, r)
	}
}
