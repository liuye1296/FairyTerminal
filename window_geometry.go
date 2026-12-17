package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// Window geometry is kept here rather than in MyGo's WindowOptions.StateKey
// so that a window remembers the physical display it was on, and restored
// windows stay inside the work area when a display changes size or goes
// away. Older versions kept their geometry in MyGo's window-state.json,
// keyed the same way; it is read when this store has no file yet.

const (
	windowGeometryFile    = "window-geometry.json"
	legacyWindowStateFile = "window-state.json"
	geometryCaptureDelay  = 300 * time.Millisecond
	geometryCascadeStep   = 32
)

// windowGeometry is a window's normal bounds, whether it was maximized or
// full screen, and the display it was on. DisplayWorkX/Y let the bounds
// follow a display that moved (its origin changed) without jumping to
// another display that now occupies its old coordinates.
type windowGeometry struct {
	// X and Y need a tag each: one tag on "X, Y int" would name both
	// fields "x", and encoding/json drops JSON names that clash, so
	// neither position was ever saved.
	X          int  `json:"x"`
	Y          int  `json:"y"`
	Width      int  `json:"width"`
	Height     int  `json:"height"`
	Maximized  bool `json:"maximized,omitempty"`
	FullScreen bool `json:"fullScreen,omitempty"`

	HasDisplay   bool   `json:"hasDisplay,omitempty"`
	DisplayID    int64  `json:"displayId,omitempty"`
	DisplayLabel string `json:"displayLabel,omitempty"`
	DisplayWorkX int    `json:"displayWorkX,omitempty"`
	DisplayWorkY int    `json:"displayWorkY,omitempty"`
}

type geometryDoc struct {
	Windows map[string]windowGeometry `json:"windows"`
	Default *windowGeometry           `json:"default,omitempty"`
}

// legacyWindowState is one entry of MyGo's window-state.json.
type legacyWindowState struct {
	X          int  `json:"x"`
	Y          int  `json:"y"`
	Width      int  `json:"width"`
	Height     int  `json:"height"`
	Maximized  bool `json:"maximized,omitempty"`
	FullScreen bool `json:"fullScreen,omitempty"`
}

// geometryPlacement is where a window opens after applying its saved
// geometry to the displays connected now.
type geometryPlacement struct {
	X, Y, Width, Height   int
	Maximized, FullScreen bool
	// Fallback reports that the saved display is gone and the window was
	// moved to the primary display.
	Fallback bool
}

// geometryStore keeps the geometry of all windows in memory and writes it
// to PathUserData when a window closes or the app quits.
type geometryStore struct {
	mu     sync.Mutex
	loaded bool
	doc    geometryDoc
	dirty  bool
}

var winGeomStore geometryStore

// geometryFallbackSeq counts windows restored to the primary display
// because their display is gone, so that they cascade instead of stacking
// exactly on top of each other. Main thread only.
var geometryFallbackSeq int

func geometryDir() (string, error) {
	if dir := os.Getenv("GOREX_DIR"); dir != "" {
		return dir, nil
	}
	return mygo.App.Path(mygo.PathUserData)
}

func (s *geometryStore) loadLocked() {
	if s.loaded {
		return
	}
	s.loaded = true
	s.doc = geometryDoc{Windows: map[string]windowGeometry{}}
	dir, err := geometryDir()
	if err != nil {
		return
	}
	if data, err := os.ReadFile(filepath.Join(dir, windowGeometryFile)); err == nil {
		var doc geometryDoc
		if json.Unmarshal(data, &doc) == nil {
			if doc.Windows == nil {
				doc.Windows = map[string]windowGeometry{}
			}
			s.doc = doc
			s.restoreDroppedPositionsLocked(dir, data)
			return
		}
	}
	// No geometry file yet: migrate MyGo's old window-state.json. Its keys
	// ("main", "win-<id>") are the same ones this app uses.
	data, err := os.ReadFile(filepath.Join(dir, legacyWindowStateFile))
	if err != nil {
		return
	}
	var old map[string]legacyWindowState
	if json.Unmarshal(data, &old) != nil {
		return
	}
	for key, st := range old {
		if st.Width <= 0 || st.Height <= 0 {
			continue
		}
		s.doc.Windows[key] = windowGeometry{
			X: st.X, Y: st.Y, Width: st.Width, Height: st.Height,
			Maximized: st.Maximized, FullScreen: st.FullScreen,
		}
		// An old state has no display identity: it is matched by where it
		// shows next time.
		s.dirty = s.dirty || len(old) > 0
	}
}

// restoreDroppedPositionsLocked gives back the position of windows whose
// entry in the geometry file has no x or y: older versions tagged X and Y
// with the same JSON name, so both were dropped and every window opened
// in the top-left corner. Those windows take their position from the
// legacy window-state.json when it still has them.
func (s *geometryStore) restoreDroppedPositionsLocked(dir string, data []byte) {
	var raw struct {
		Windows map[string]map[string]json.RawMessage `json:"windows"`
		Default map[string]json.RawMessage            `json:"default"`
	}
	if json.Unmarshal(data, &raw) != nil {
		return
	}
	legacyData, err := os.ReadFile(filepath.Join(dir, legacyWindowStateFile))
	if err != nil {
		return
	}
	var legacy map[string]legacyWindowState
	if json.Unmarshal(legacyData, &legacy) != nil {
		return
	}
	for key, fields := range raw.Windows {
		_, hasX := fields["x"]
		_, hasY := fields["y"]
		if hasX && hasY {
			continue
		}
		old, ok := legacy[key]
		if !ok || old.Width <= 0 || old.Height <= 0 {
			continue
		}
		g := s.doc.Windows[key]
		g.X, g.Y = old.X, old.Y
		s.doc.Windows[key] = g
		s.dirty = true
	}
	if s.doc.Default != nil {
		_, hasX := raw.Default["x"]
		_, hasY := raw.Default["y"]
		if !hasX || !hasY {
			old, ok := legacy[mainWindowID]
			if !ok || old.Width <= 0 || old.Height <= 0 {
				return
			}
			s.doc.Default.X, s.doc.Default.Y = old.X, old.Y
			s.dirty = true
		}
	}
}

func (s *geometryStore) state(key string) (windowGeometry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	g, ok := s.doc.Windows[key]
	return g, ok
}

// resolve places key from the saved states; a fresh window without a
// state of its own opens with the last geometry any window had, but
// without inheriting its maximized or full screen state.
func (s *geometryStore) resolve(key string, fresh bool, displays []mygo.Display, cascade int) (geometryPlacement, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	return resolveGeometry(s.doc.Windows, s.doc.Default, key, fresh, displays, cascade)
}

// capture records g for key and as the default geometry of new windows.
func (s *geometryStore) capture(key string, g windowGeometry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	changed := false
	if prev, ok := s.doc.Windows[key]; !ok || prev != g {
		s.doc.Windows[key] = g
		changed = true
	}
	def := g
	def.Maximized, def.FullScreen = false, false
	if s.doc.Default == nil || *s.doc.Default != def {
		s.doc.Default = &def
		changed = true
	}
	if changed {
		s.dirty = true
	}
}

// forget removes a closed window's state, keeping the default geometry
// new windows open with.
func (s *geometryStore) forget(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loadLocked()
	if _, ok := s.doc.Windows[key]; ok {
		delete(s.doc.Windows, key)
		s.dirty = true
	}
}

func (s *geometryStore) save() {
	s.mu.Lock()
	if !s.loaded || !s.dirty {
		s.mu.Unlock()
		return
	}
	s.loadLocked()
	data, err := json.MarshalIndent(s.doc, "", "  ")
	dir, dirErr := geometryDir()
	if err != nil || dirErr != nil {
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	path := filepath.Join(dir, windowGeometryFile)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return
	}
	s.mu.Lock()
	s.dirty = false
	s.mu.Unlock()
}

// resolveGeometry applies key's saved state to the displays connected now.
func resolveGeometry(windows map[string]windowGeometry, def *windowGeometry, key string, fresh bool, displays []mygo.Display, cascade int) (geometryPlacement, bool) {
	st, ok := windows[key]
	if !ok && fresh && def != nil {
		st = *def
		st.Maximized, st.FullScreen = false, false
		ok = true
	}
	if !ok || st.Width <= 0 || st.Height <= 0 {
		return geometryPlacement{}, false
	}
	return placeGeometry(st, displays, cascade), true
}

// placeGeometry keeps a window on the display it was on (following it if
// the display moved), clamps it into that display's work area, and sends
// windows whose display is gone to the primary display in a cascade.
func placeGeometry(st windowGeometry, displays []mygo.Display, cascade int) geometryPlacement {
	p := geometryPlacement{
		X: st.X, Y: st.Y, Width: st.Width, Height: st.Height,
		Maximized: st.Maximized, FullScreen: st.FullScreen,
	}
	if st.Width <= 0 || st.Height <= 0 || len(displays) == 0 {
		return p
	}
	if st.HasDisplay {
		if d, ok := matchGeometryDisplay(st, displays); ok {
			x := d.WorkArea.X + (st.X - st.DisplayWorkX)
			y := d.WorkArea.Y + (st.Y - st.DisplayWorkY)
			p.X, p.Y, p.Width, p.Height = fitInWorkArea(x, y, st.Width, st.Height, d.WorkArea)
			return p
		}
	} else if d, ok := displayShowingRect(mygo.Rectangle{X: st.X, Y: st.Y, Width: st.Width, Height: st.Height}, displays); ok {
		// State from an older version, which did not record the display:
		// keep it if enough of it shows on a display, but fit the display
		// as it is now (its resolution may have changed).
		p.X, p.Y, p.Width, p.Height = fitInWorkArea(st.X, st.Y, st.Width, st.Height, d.WorkArea)
		return p
	}

	d, ok := primaryDisplay(displays)
	if !ok || d.WorkArea.Width <= 0 || d.WorkArea.Height <= 0 {
		return p
	}
	work := d.WorkArea
	w := min(st.Width, work.Width)
	h := min(st.Height, work.Height)
	off := max(cascade, 0) * geometryCascadeStep
	x := work.X + (work.Width-w)/2 + off
	y := work.Y + (work.Height-h)/2 + off
	p.X, p.Y, p.Width, p.Height = fitInWorkArea(x, y, w, h, work)
	p.Fallback = true
	return p
}

// matchGeometryDisplay finds the display a saved state named. A unique
// label (the physical monitor's model or device path) wins over the ID:
// on Linux the ID is the monitor's index, which changes when monitors are
// reordered or unplugged.
func matchGeometryDisplay(st windowGeometry, displays []mygo.Display) (mygo.Display, bool) {
	var labeled []mygo.Display
	if st.DisplayLabel != "" {
		for _, d := range displays {
			if d.Label == st.DisplayLabel {
				labeled = append(labeled, d)
			}
		}
	}
	if len(labeled) == 1 {
		return labeled[0], true
	}
	if len(labeled) > 1 {
		for _, d := range labeled {
			if d.ID == st.DisplayID {
				return d, true
			}
		}
		return labeled[0], true
	}
	for _, d := range displays {
		if d.ID == st.DisplayID {
			return d, true
		}
	}
	return mygo.Display{}, false
}

func primaryDisplay(displays []mygo.Display) (mygo.Display, bool) {
	for _, d := range displays {
		if d.Primary {
			return d, true
		}
	}
	if len(displays) > 0 {
		return displays[0], true
	}
	return mygo.Display{}, false
}

// displayShowingRect returns the display whose work area shows enough of r
// to reach it (the same threshold MyGo used).
func displayShowingRect(r mygo.Rectangle, displays []mygo.Display) (mygo.Display, bool) {
	var best mygo.Display
	bestArea := -1
	for _, d := range displays {
		a := d.WorkArea
		w := min(a.X+a.Width, r.X+r.Width) - max(a.X, r.X)
		h := min(a.Y+a.Height, r.Y+r.Height) - max(a.Y, r.Y)
		if w < min(100, r.Width) || h < min(50, r.Height) {
			continue
		}
		if area := w * h; area > bestArea {
			best, bestArea = d, area
		}
	}
	return best, bestArea >= 0
}

// displayMatchingRect returns the display a window at r is on: the one
// showing most of it, or the nearest one when it is entirely off screen.
func displayMatchingRect(r mygo.Rectangle, displays []mygo.Display) (mygo.Display, bool) {
	var best mygo.Display
	bestArea := 0
	for _, d := range displays {
		b := d.Bounds
		w := min(b.X+b.Width, r.X+r.Width) - max(b.X, r.X)
		h := min(b.Y+b.Height, r.Y+r.Height) - max(b.Y, r.Y)
		if w <= 0 || h <= 0 {
			continue
		}
		if area := w * h; area > bestArea {
			best, bestArea = d, area
		}
	}
	if bestArea > 0 {
		return best, true
	}
	if len(displays) == 0 {
		return mygo.Display{}, false
	}
	cx, cy := r.X+r.Width/2, r.Y+r.Height/2
	best = displays[0]
	bestDist := -1
	for _, d := range displays {
		b := d.Bounds
		dx := max(max(b.X-cx, cx-(b.X+b.Width)), 0)
		dy := max(max(b.Y-cy, cy-(b.Y+b.Height)), 0)
		if dist := dx*dx + dy*dy; bestDist < 0 || dist < bestDist {
			best, bestDist = d, dist
		}
	}
	return best, true
}

// fitInWorkArea makes a window at most the work area's size and keeps it
// fully inside it.
func fitInWorkArea(x, y, w, h int, work mygo.Rectangle) (int, int, int, int) {
	if work.Width <= 0 || work.Height <= 0 {
		return x, y, w, h
	}
	w = min(max(w, 1), work.Width)
	h = min(max(h, 1), work.Height)
	x = min(max(x, work.X), work.X+work.Width-w)
	y = min(max(y, work.Y), work.Y+work.Height-h)
	return x, y, w, h
}

// geometryWithBounds records b's bounds and the display it is on.
func geometryWithBounds(g windowGeometry, b mygo.Rectangle, displays []mygo.Display) windowGeometry {
	g.X, g.Y, g.Width, g.Height = b.X, b.Y, b.Width, b.Height
	if d, ok := displayMatchingRect(b, displays); ok {
		g.HasDisplay = true
		g.DisplayID = d.ID
		g.DisplayLabel = d.Label
		g.DisplayWorkX = d.WorkArea.X
		g.DisplayWorkY = d.WorkArea.Y
	}
	return g
}

func captureWindowGeometry(win *mygo.Window, prev windowGeometry) (windowGeometry, bool) {
	if win == nil || win.IsDestroyed() {
		return prev, false
	}
	g := prev
	g.Maximized = win.IsMaximized()
	g.FullScreen = win.IsFullScreen()
	if !g.Maximized && !g.FullScreen && !win.IsMinimized() {
		if b := win.Bounds(); b.Width > 0 && b.Height > 0 {
			g = geometryWithBounds(g, b, mygo.Screen.Displays())
		}
	}
	if g.Width <= 0 || g.Height <= 0 {
		return g, false
	}
	return g, true
}

// windowGeometry returns where a new window of this app opens: its own
// saved geometry, or for a fresh window the last geometry any window had.
func (a *App) windowGeometry(fresh bool) (geometryPlacement, bool) {
	p, ok := winGeomStore.resolve(a.stateKey(), fresh, mygo.Screen.Displays(), geometryFallbackSeq)
	if ok && p.Fallback {
		geometryFallbackSeq++
	}
	return p, ok
}

// watchWindowGeometry records a window's geometry as it settles, and
// before it closes (after that its native window is gone).
func (a *App) watchWindowGeometry(win *mygo.Window) {
	schedule := func() { a.scheduleGeometryCapture(win) }
	win.OnResize(schedule)
	win.OnMove(schedule)
	win.OnMaximize(schedule)
	win.OnUnmaximize(schedule)
	win.OnEnterFullScreen(schedule)
	win.OnLeaveFullScreen(schedule)
	win.OnMinimize(schedule)
	win.OnRestore(schedule)
	win.OnClose(func(*mygo.CloseEvent) {
		a.stopGeometryTimer()
		a.captureGeometry(win)
		winGeomStore.save()
	})
}

func (a *App) scheduleGeometryCapture(win *mygo.Window) {
	if a.win != win {
		return
	}
	a.geomGen++
	gen := a.geomGen
	if a.geomTimer != nil {
		a.geomTimer.Stop()
	}
	a.geomTimer = time.AfterFunc(geometryCaptureDelay, func() {
		win.Update(func() {
			if a.geomGen != gen || a.win != win {
				return
			}
			a.geomTimer = nil
			a.captureGeometry(win)
		})
	})
}

func (a *App) stopGeometryTimer() {
	a.geomGen++
	if a.geomTimer != nil {
		a.geomTimer.Stop()
		a.geomTimer = nil
	}
}

func (a *App) captureGeometry(win *mygo.Window) {
	if win == nil || a.win != win {
		return
	}
	key := a.stateKey()
	prev, _ := winGeomStore.state(key)
	if g, ok := captureWindowGeometry(win, prev); ok {
		winGeomStore.capture(key, g)
	}
}

// flushGeometry captures and saves a window's geometry, before the app
// quits and its windows are closed.
func (a *App) flushGeometry() {
	if a.win == nil {
		return
	}
	a.stopGeometryTimer()
	a.captureGeometry(a.win)
	winGeomStore.save()
}
