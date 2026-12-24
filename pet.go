package main

import (
	"embed"
	"image"
	"io"
	"math/rand/v2"
	"time"
	"weak"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"gorex/internal/applog"
)

// 默认宠物素材取自 dsh-pet（MIT，见 assets/pet/deepseek/LICENSE）：鲸鱼女仆的动画经
// ffmpeg 抽帧并原生裁成 336×328 的动画 WebP，随程序嵌入，按 OSC 7501 报告的程序
// 状态切换播放。
//
//go:embed assets/pet/deepseek/*.webp
var petFiles embed.FS

// 嵌入的动画 WebP 每个格子的像素尺寸。
const (
	petCellW = 336
	petCellH = 328
)

const (
	// petCheer 是程序完成后她雀跃的时长，petDoze 是平静多久后入睡。
	petCheer = 4 * time.Second
	petDoze  = 5 * time.Minute
	// petPress 是一次点击回应播放一遍的时长。
	petPress = 5 * time.Second
	// petBusyFor 是没有状态上报的前台程序安静下来所需的时长：超过它
	// 没有新输出，就不再当她还在干活。
	petBusyFor = 10 * time.Second
	// petBubbleFor 是一句文案在头顶停留的时长。
	petBubbleFor = 4 * time.Second
	petFadeIn    = 150 * time.Millisecond
	petFadeOut   = 300 * time.Millisecond
	// petFPS 是动画的帧率。
	petFPS = 12
)

// petDims 返回当前设置下宠物的宽高（DIP），保持当前宠物包素材的宽高比。
func petDims() (w, h float32) {
	w = petSizeValue()
	return w, w * activePetPack().aspectRatio()
}

// petMood 是她此刻的心情，由当前窗格的程序状态决定。
type petMood uint8

const (
	petCalm petMood = iota
	petWorking
	petWaiting
	petDone
	petError
)

// String 是调试日志里的中文名字。
func (m petMood) String() string {
	switch m {
	case petCalm:
		return "平静"
	case petWorking:
		return "干活"
	case petWaiting:
		return "等待确认"
	case petDone:
		return "完成"
	case petError:
		return "出错"
	}
	return "未知心情"
}

// petClip 是她播放的一段动画。
type petClip uint8

const (
	clipIdle petClip = iota
	clipWorking
	clipWaiting
	clipDone
	clipError
	clipPress
	clipSleep
)

// petLines 是每段动画配套的文案，逐字取自 dsh-pet 的 assets/config.jsonc：
// workStatusTexts 的 working、waiting、success、error 档，以及
// sleepStartTexts；同一段动作每次随机挑一句，尽量不连着重复。待机与
// 醒着时的点击回应没有文案（dsh-pet 的点击只有动画和音效）。
var petLines = [clipSleep + 1][]string{
	clipWorking: {"正在处理任务呢", "这一步正在进行中哦", "正在继续干活呢，别打扰我~"},
	clipWaiting: {"需要你确认一下呢", "这里要等你看一下哦", "轮到你来决定啦，等你~"},
	clipDone:    {"这一轮搞定啦，真棒！", "任务完成咯，可以摸鱼啦~"},
	clipError:   {"这一步好像没跑通呢", "刚才的操作遇到点问题哦", "这里卡了一下，再等等你呢"},
	clipSleep:   {"好困……我先睡一会儿。", "那我去睡啦，晚安。"},
}

// petWakeLines 是 dsh-pet 的 sleepEndTexts：她被点击叫醒时说的话。
var petWakeLines = []string{"唔……我醒了。", "睡饱啦，主人！"}

// petClipFrames 是每段动画的帧数，用来算点播一段播完一遍的时长。
var petClipFrames = [...]int{
	clipIdle:    120,
	clipWorking: 120,
	clipWaiting: 120,
	clipDone:    120,
	clipError:   59,
	clipPress:   60,
	clipSleep:   120,
}

// seconds 是这段动画播完一遍的时长。
func (c petClip) seconds() float64 {
	return float64(petClipFrames[c]) / petFPS
}

// String 是调试日志里的名字。
func (c petClip) String() string {
	names := [...]string{
		clipIdle:    "idle",
		clipWorking: "working",
		clipWaiting: "waiting",
		clipDone:    "done",
		clipError:   "error",
		clipPress:   "press",
		clipSleep:   "sleep",
	}
	if int(c) >= len(names) {
		return "unknown"
	}
	return names[c]
}

var petClipFiles = [...]string{
	clipIdle:    "assets/pet/deepseek/idle.webp",
	clipWorking: "assets/pet/deepseek/working.webp",
	clipWaiting: "assets/pet/deepseek/waiting.webp",
	clipDone:    "assets/pet/deepseek/done.webp",
	clipError:   "assets/pet/deepseek/error.webp",
	clipPress:   "assets/pet/deepseek/press.webp",
	clipSleep:   "assets/pet/deepseek/sleep.webp",
}

// petState 是她的心情与正在播放的动画。
type petState struct {
	mood  petMood
	since time.Time
	// moodLogAt、moodLogged、moodSig 记录上次写调试日志的时间与内容，
	// 心情或来源变化时立刻再写一条，平时每 5 秒写一条。
	moodLogAt  time.Time
	moodLogged petMood
	moodSig    string
	// pressed 是她上次被点击的时间。
	pressed time.Time
	// 她在窗口里的左上角（DIP）、是否已定位、是否正在拖动、拖动开始时的位置，以及这次按下是否拖动过。
	pos      [2]float32
	posSet   bool
	dragging bool
	dragFrom [2]float32
	moved    bool
	// 窗口独立保留流式解码器、播放位置和位图，压缩动画源由窗口共享。
	pack       *petPack
	clip       petClip
	film       *petFilm
	decoder    ui.VideoDecoder
	frameIndex int
	bitmap     *ui.Bitmap
	bitmapSize image.Point
	reduced    bool
	frameAt    time.Time
	frameDur   time.Duration
	// 解码失败的动画与错误，避免每帧重复报错。
	errPack *petPack
	errClip petClip
	err     error
	// 气泡里的文案、它出现与消失的时间，以及上一句的下标。
	bubble      string
	bubbleShown time.Time
	bubbleUntil time.Time
	lastLine    int
	// everPlayed 表示已经播过一段动画，首段开场不弹文案；
	// epoch 每变一次，advance 就从头重播并再弹一句文案。
	everPlayed  bool
	epoch       uint64
	playedEpoch uint64
	// manual 是右键点播的动作，manualUntil 之前优先于心情。
	manual        petClip
	manualSet     bool
	manualPending bool
	manualUntil   time.Time
}

// resetPack 在切换宠物包后清空当前播放状态与位图，让下一帧无缝切换。
func (s *petState) resetPack() {
	s.pack = nil
	s.film = nil
	s.decoder = nil
	s.frameIndex = 0
	s.bitmap = nil
	s.bitmapSize = image.Point{}
	s.frameAt, s.frameDur = time.Time{}, 0
	s.errPack, s.err = nil, nil
	s.bubble = ""
	s.bubbleShown, s.bubbleUntil = time.Time{}, time.Time{}
	s.manualSet, s.manualPending = false, false
	s.everPlayed = false
	s.epoch++
}

func (s *petState) currentPack() *petPack {
	return activePetPack()
}

// press 记下这次点击，让她的点击回应从第一帧开始播。
func (s *petState) press(now time.Time) {
	s.pressed = now
	s.epoch++
}

// play 点播一段动作，播完一遍后回到当前心情对应的动画。
func (s *petState) play(clip petClip, now time.Time) {
	s.manual, s.manualSet = clip, true
	s.manualPending = true
	s.manualUntil = now.Add(petDefaultPlayDuration)
	s.pressed = time.Time{}
	s.epoch++
}

// feel 在 now 时刻采用 mood，并返回她此刻该播的动画：点击回应优先，其次
// 是心情；完成后先雀跃 cheer，随后平静，平静满 doze 入睡。
func (s *petState) feel(now time.Time, mood petMood) petClip {
	timing := s.currentPack().timing
	if s.since.IsZero() || mood != s.mood {
		s.mood, s.since = mood, now
	}
	if !s.pressed.IsZero() && now.Sub(s.pressed) < timing.press {
		return clipPress
	}
	if s.manualSet {
		if s.manualPending || now.Before(s.manualUntil) {
			return s.manual
		}
		s.manualSet = false
	}
	switch s.mood {
	case petWaiting:
		return clipWaiting
	case petError:
		return clipError
	case petWorking:
		return clipWorking
	case petDone:
		if now.Sub(s.since) < timing.cheer {
			return clipDone
		}
	}
	if !now.Before(s.sleepAt()) {
		return clipSleep
	}
	return clipIdle
}

func (s *petState) sleepAt() time.Time {
	timing := s.currentPack().timing
	calmAt := s.since
	if s.mood == petDone {
		calmAt = s.since.Add(timing.cheer)
	}
	if s.pressed.After(calmAt) {
		calmAt = s.pressed
	}
	return calmAt.Add(timing.doze)
}

// advance 在 now 时刻显示 clip 中应出现的那一帧，并用 p.After 约下一帧；
// 动画换段时弹一句配套文案；默认遵循系统的减少动态效果设置。
func (s *petState) advance(p *ui.Painter, now time.Time, clip petClip) {
	pack := s.currentPack()
	if s.err != nil && s.errPack == pack && s.errClip == clip {
		return
	}
	fresh := s.pack != pack || s.clip != clip || s.film == nil || s.epoch != s.playedEpoch
	if fresh {
		prev, first := s.clip, !s.everPlayed || s.pack != pack
		if err := s.open(clip); err != nil {
			s.fail(pack, clip, err)
			return
		}
		applog.Debugf("宠物动画切换：%s -> %s（心情：%s）", prev, clip, s.mood)
		if s.manualSet && s.manualPending && clip == s.manual {
			dur := s.film.duration
			if dur <= 0 {
				dur = petDefaultPlayDuration
			}
			s.manualUntil = now.Add(dur)
			s.manualPending = false
		}
		s.announce(clip, prev, first, now)
		s.everPlayed = true
		s.playedEpoch = s.epoch
	}
	reduced := p.Preferences().ReduceMotion && !prefs.PetIgnoreReduceMotion
	static := s.film != nil && !s.film.animated
	freeze := reduced && !s.reduced
	if freeze {
		s.frameIndex = 0
		if s.decoder != nil {
			_ = s.decoder.Rewind()
		}
	}
	if fresh || freeze || (!reduced && !static && !now.Before(s.frameAt.Add(s.frameDur))) {
		if err := s.next(now); err != nil {
			s.fail(pack, clip, err)
			return
		}
	}
	s.reduced = reduced
	if reduced || static {
		// 停止逐帧刷新后仍需在动作结束或入睡时切换画面。
		timing := pack.timing
		switch {
		case !s.pressed.IsZero() && now.Before(s.pressed.Add(timing.press)):
			p.RepaintAfter(s.pressed.Add(timing.press).Sub(now))
		case s.manualSet && now.Before(s.manualUntil):
			p.RepaintAfter(s.manualUntil.Sub(now))
		case clip == clipDone && now.Before(s.since.Add(timing.cheer)):
			p.RepaintAfter(s.since.Add(timing.cheer).Sub(now))
		case clip == clipIdle && now.Before(s.sleepAt()):
			p.RepaintAfter(s.sleepAt().Sub(now))
		}
		if s.bubble != "" && now.Before(s.bubbleUntil) {
			p.RepaintAfter(s.bubbleUntil.Sub(now))
		}
		return
	}
	wait := s.frameAt.Add(s.frameDur).Sub(now)
	if wait <= 0 {
		wait = time.Millisecond
	}
	p.RepaintAfter(wait)
}

// announce 在动画换成 clip 时挑一句配套文案；首段开场不出声，叫醒时
// 说醒来的话。
func (s *petState) announce(clip, prev petClip, first bool, now time.Time) {
	if first {
		return
	}
	pack := s.currentPack()
	lines := pack.lines[clip]
	if clip == clipPress && prev == clipSleep {
		lines = pack.wakeLines
	}
	if len(lines) == 0 {
		return
	}
	i := rand.IntN(len(lines))
	if len(lines) > 1 && i == s.lastLine {
		i = (i + 1) % len(lines)
	}
	s.lastLine = i
	s.bubble = lines[i]
	s.bubbleShown = now
	s.bubbleUntil = now.Add(pack.timing.bubble)
}

// bubbleAlpha 是文案气泡此刻的不透明度：出现时淡入，消失前淡出。
func (s *petState) bubbleAlpha(now time.Time) float32 {
	in := min(max(now.Sub(s.bubbleShown), 0), petFadeIn)
	out := min(max(s.bubbleUntil.Sub(now), 0), petFadeOut)
	return min(float32(in)/float32(petFadeIn), float32(out)/float32(petFadeOut))
}

// paintBubble 在她头顶画文案气泡；头顶放不下时改到脚下，始终留在窗口内。
func (a *App) paintBubble(p *ui.Painter, now time.Time, r ui.Rect, winW, winH float32, k *colors) {
	s := &a.pet
	if s.bubble == "" || !now.Before(s.bubbleUntil) {
		return
	}
	alpha := s.bubbleAlpha(now)
	if p.Preferences().ReduceMotion {
		alpha = 1
	}
	const padX, padY = float32(10), float32(7)
	size := uiFontSize(12.5)
	text := p.ShapeText(s.bubble, style.FontSize(size), 0)
	tw, th := text.Width, text.Height
	bw, bh := tw+2*padX, th+2*padY
	bx := min(max(r.X+r.W/2-bw/2, 4), max(winW-bw-4, 4))
	by := r.Y - bh - 8
	if by < 4 {
		by = r.Y + r.H + 8
	}
	by = min(max(by, 4), max(winH-bh-4, 4))
	box := ui.Rect{X: bx, Y: by, W: bw, H: bh}
	p.Shadow(box, 10, 0, 3, 10, 0, k.shadow.Alpha(alpha*2))
	p.Fill(box, k.panel.Alpha(alpha), 10)
	p.Border(box, k.panelBorder.Alpha(alpha), 1, 10)
	p.Text(text, bx+padX, by+padY, k.text.Alpha(alpha))
}

// petFilm 保存压缩态的共享动画源信息，不缓存展开后的全量 RGBA 帧，避免占用数十 MB 内存。
type petFilm struct {
	newDecoder func() ui.VideoDecoder
	frameCount int
	duration   time.Duration
	animated   bool
}

func (s *petState) open(clip petClip) error {
	pack := s.currentPack()
	resolved := pack.resolvedClip(clip)
	film := pack.films[resolved].Value()
	if film == nil {
		data, _, err := pack.readClip(clip)
		if err != nil {
			return err
		}
		media, err := parsePetMedia(data)
		if err != nil {
			return err
		}
		film = &petFilm{
			newDecoder: media.newDecoder,
			frameCount: media.frameCount,
			duration:   media.duration,
			animated:   media.animated,
		}
		pack.films[resolved] = weak.Make(film)
	}
	s.pack, s.clip, s.film, s.decoder, s.frameIndex = pack, clip, film, film.newDecoder(), 0
	s.frameAt, s.frameDur, s.errPack, s.err = time.Time{}, 0, nil, nil
	return nil
}

// 按需流式解码下一帧，直接复用解码器画布写入位图，播完一轮后自动回到首帧循环。
func (s *petState) next(now time.Time) error {
	if s.decoder == nil {
		return io.EOF
	}
	frame, err := s.decoder.Next()
	if err == io.EOF {
		if err := s.decoder.Rewind(); err != nil {
			return err
		}
		s.frameIndex = 0
		frame, err = s.decoder.Next()
	}
	if err != nil {
		if s.pack != nil {
			s.pack.films[s.pack.resolvedClip(s.clip)] = weak.Pointer[petFilm]{}
		}
		return err
	}
	s.frameIndex++
	size := frame.Image.Bounds().Size()
	if s.bitmap == nil || s.bitmapSize != size {
		s.bitmap = ui.NewBitmap(frame.Image)
		s.bitmapSize = size
	} else {
		s.bitmap.Update(frame.Image)
	}
	s.frameDur = frame.Duration
	if s.frameDur <= 0 {
		s.frameDur = 100 * time.Millisecond
	}
	s.frameAt = now
	return nil
}

func (s *petState) fail(pack *petPack, clip petClip, err error) {
	applog.Errorf("宠物动画 %s 播放失败：%v", pack.clipPath(clip), err)
	s.errPack, s.errClip, s.err = pack, clip, err
	s.film = nil
	s.decoder = nil
}

// petMoodFor 取当前标签页焦点窗格的心情：OSC 7501 报告的状态优先；没有
// 报告时按前台程序是否还在输出判断。前台只是有个程序（例如 pi 等交互式
// 程序停在输入上）不算在干活，安静满 petBusyFor 就回到平静。
func (a *App) petMoodFor() petMood {
	t := a.tab()
	if t == nil || t.Focus == nil {
		return petCalm
	}
	p := t.Focus
	mood, why, handled := petCalm, "", false
	if st := p.info.Status; st != nil {
		switch st.State {
		case "blocked":
			mood, why, handled = petWaiting, "上报 blocked", true
		case "error":
			mood, why, handled = petError, "上报 error", true
		case "working":
			mood, why, handled = petWorking, "上报 working", true
		case "done":
			mood, why, handled = petDone, "上报 done", true
		case "idle":
			mood, why, handled = petCalm, "上报 idle", true
		}
	}
	if !handled {
		switch {
		case p.info.Idle || p.info.Program == "":
			mood, why = petCalm, "shell 提示符"
		case p.info.StatusAware:
			// 会上报状态的程序（如 pi）在两次上报之间不该按输出猜：
			// 它空闲时也会不断重绘界面。
			mood, why = petCalm, "上报程序无状态"
		case !p.info.LastOutput.IsZero() && time.Since(p.info.LastOutput) < petBusyFor:
			mood, why = petWorking, "前台还在输出"
		default:
			mood, why = petCalm, "前台已安静"
		}
	}
	a.logPetMood(p, mood, why)
	return mood
}

// logPetMood 在调试级别记下宠物心情与判断依据：心情或依据变化时立刻写，
// 其余每 5 秒写一条，免得逐帧刷屏。
func (a *App) logPetMood(p *Pane, mood petMood, why string) {
	if !applog.Enabled(applog.Debug) {
		return
	}
	now := time.Now()
	if mood == a.pet.moodLogged && why == a.pet.moodSig && now.Sub(a.pet.moodLogAt) < 5*time.Second {
		return
	}
	a.pet.moodLogAt, a.pet.moodLogged, a.pet.moodSig = now, mood, why
	reported := "无"
	if st := p.info.Status; st != nil {
		reported = st.State
		if st.App != "" {
			reported += "(" + st.App + ")"
		}
	}
	quiet := "从未输出"
	if !p.info.LastOutput.IsZero() {
		quiet = time.Since(p.info.LastOutput).Truncate(100 * time.Millisecond).String()
	}
	applog.Debugf("宠物心情：%s（%s）会话=%s 程序=%q 参数=%v shell空闲=%v 会上报=%v 距上次输出=%s 上报=%s",
		mood, why, p.SID, p.info.Program, p.info.Args, p.info.Idle, p.info.StatusAware, quiet, reported)
}

// petOverlay 在窗口里画她，默认在右下角，可以拖到窗口内任意位置；
// 只有她身上才接收指针，周围仍归终端。
func (a *App) petOverlay(k *colors) {
	c := ui.Current()
	if prefs.HidePet {
		a.pet.film, a.pet.decoder, a.pet.bitmap = nil, nil, nil
		return
	}
	ui.DynamicOn(c.Size().Get, func(size ui.Size) {
		w, h := size.Width, size.Height
		pw, ph := petDims()
		maxX, maxY := max(w-pw, 0), max(h-ph, 0)
		if !a.pet.posSet {
			if p := prefs.PetPos; p != nil {
				a.pet.pos = [2]float32{p[0], p[1]}
			} else {
				a.pet.pos = [2]float32{w - pw - 18, h - ph - 10}
			}
			a.pet.posSet = true
		}
		a.pet.pos[0] = min(max(a.pet.pos[0], 0), maxX)
		a.pet.pos[1] = min(max(a.pet.pos[1], 0), maxY)
		ui.Overlay(func() {
			pos := ui.NewSignal(a.pet.pos)
			e := ui.Box().Key("pet").Style(style.Position(style.Absolute), style.Left(func() float32 { return pos.Get()[0] }), style.Top(func() float32 { return pos.Get()[1] }), style.Width(pw), style.Height(ph), style.Cursor(style.CursorPointer)).Label("Pet")
			if a.sessionRevision != nil {
				ui.Effect(func() { a.sessionRevision.Get(); e.Repaint() })
			}
			e.Draw(func(p *ui.Painter, r ui.Rect) {
				now := p.Now()
				clip := a.pet.feel(now, a.petMoodFor())
				a.pet.advance(p, now, clip)
				if bm := a.pet.bitmap; bm != nil && a.pet.err == nil {
					p.ImageRegion(bm, ui.Rect{}, r, ui.ImageOptions{})
				}
				a.paintBubble(p, now, r, w, h, k)
			})
			// 只有她所在的那一圈椭圆接收指针，四角透明处仍可点到终端。
			e.HitTest(func(x, y float32, r ui.Rect) bool {
				dx := (x - (r.X + r.W/2)) / (r.W / 2)
				dy := (y - (r.Y + r.H/2)) / (r.H / 2)
				return dx*dx+dy*dy <= 1
			})
			var start ui.Point
			e.OnPointer(func(ev ui.PointerEvent) {
				if ev.Button != 0 {
					return
				}
				switch ev.Kind {
				case ui.PointerPress:
					start = ev.Window
					a.pet.dragging = true
					a.pet.moved = false
					a.pet.dragFrom = a.pet.pos
				case ui.PointerMove:
					if !a.pet.dragging {
						return
					}
					dx, dy := ev.Window.X-start.X, ev.Window.Y-start.Y
					if dx != 0 || dy != 0 {
						a.pet.moved = true
						a.pet.pos = [2]float32{min(max(a.pet.dragFrom[0]+dx, 0), maxX), min(max(a.pet.dragFrom[1]+dy, 0), maxY)}
						pos.Set(a.pet.pos)
					}
				case ui.PointerRelease:
					a.pet.dragging = false
					if a.pet.moved {
						if err := a.setPetPos(a.pet.pos); err != nil {
							applog.Errorf("保存宠物位置失败：%v", err)
						}
					} else {
						a.pet.press(c.Now())
						e.Repaint()
					}
				case ui.PointerCancel:
					a.pet.dragging = false
					a.pet.pos = a.pet.dragFrom
					pos.Set(a.pet.pos)
				}
			})
			e.ContextMenu(func(m *ui.Menu) { a.petMenu(m) })
		})
	})
}

// petMenu 是右键宠物的菜单：点播 dsh-pet 的动作、回到右下角或隐藏她。
func (a *App) petMenu(m *ui.Menu) {
	text := settingsStringsFor(a.settingsLocale)
	now := time.Now()
	action := func(label string, clip petClip) {
		m.Item(label).OnClick(func() {
			a.pet.play(clip, now)
			a.invalidateAll()
		})
	}
	action(text.petActionIdle, clipIdle)
	action(text.petActionWorking, clipWorking)
	action(text.petActionWaiting, clipWaiting)
	action(text.petActionDone, clipDone)
	action(text.petActionError, clipError)
	action(text.petActionPress, clipPress)
	action(text.petActionSleep, clipSleep)
	m.Separator()
	m.Item(text.petBack).OnClick(func() {
		a.pet.posSet = false
		if err := a.resetPetPos(); err != nil {
			applog.Errorf("重置宠物位置失败：%v", err)
		}
		a.invalidateAll()
	})
	m.Item(text.petHide).OnClick(func() {
		if err := a.setPetVisible(false); err != nil {
			applog.Errorf("隐藏宠物失败：%v", err)
		}
	})
}
