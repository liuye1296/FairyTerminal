package main

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"
)

func TestLaunchDir(t *testing.T) {
	wd, current := t.TempDir(), t.TempDir()
	p := &Pane{}
	p.info.Dir = current
	a := &App{tabs: []*Tab{{Focus: p}}}
	if launchDir(a, wd) != current || launchDir(nil, wd) != wd || launchDir(nil, filepath.Join(wd, "missing")) != "" {
		t.Fatal("再次启动应依次使用当前窗格目录、有效启动目录、默认目录")
	}
}

func TestWindowLayoutsAreKeptApart(t *testing.T) {
	a, _ := newTestApp(t)
	one := savedLayout{Tabs: []savedTab{{Name: "one", Root: &savedNode{Dir: "/tmp"}}}}
	two := savedLayout{Active: 1, Tabs: []savedTab{{Name: "two", Root: &savedNode{Dir: "/tmp"}}}}
	putWindowLayout(a.client, "main", one)
	putWindowLayout(a.client, "w2", two)
	doc := savedWindowsNow(a.client)
	if len(doc.Windows) != 2 || doc.Windows[0].ID != "main" || doc.Windows[1].ID != "w2" {
		t.Fatalf("保存了两个窗口的布局：%+v", doc.Windows)
	}
	if l, ok := windowLayout(a.client, "w2"); !ok || l.Tabs[0].Name != "two" || l.Active != 1 {
		t.Fatalf("窗口 w2 的布局不对：%+v", l)
	}
	deleteWindowLayout(a.client, "w2")
	doc = savedWindowsNow(a.client)
	if len(doc.Windows) != 1 || doc.Windows[0].ID != "main" {
		t.Fatalf("删除 w2 后应只剩主窗口：%+v", doc.Windows)
	}
	// 旧版单窗口布局读成主窗口的。
	old := `{"active":1,"tabs":[{"name":"旧窗口","root":{"dir":"/tmp"}}]}`
	if err := a.client.SetLayout([]byte(old)); err != nil {
		t.Fatal(err)
	}
	doc = savedWindowsNow(a.client)
	if len(doc.Windows) != 1 || doc.Windows[0].ID != mainWindowID || doc.Windows[0].Layout.Tabs[0].Name != "旧窗口" {
		t.Fatalf("旧布局没有迁移到主窗口：%+v", doc.Windows)
	}
}

func TestNewWindowKeepsOriginalSession(t *testing.T) {
	first, _ := newTestApp(t)
	first.winID = mainWindowID
	first.saveNow()
	original := first.tab().Focus.SID
	second := &App{client: first.client, winID: newWindowID()}
	second.newTab(testShell.dir)
	second.saveNow()
	if sid := second.tab().Focus.SID; sid == "" || original == "" || sid == original {
		t.Fatalf("新窗口应使用独立会话，原会话 %q，新会话 %q", original, sid)
	}
	second.closeTabNow(second.tab())
	second.finishWindowClose(false, &geometryStore{})
	doc := savedWindowsNow(first.client)
	if len(doc.Windows) != 1 || doc.Windows[0].ID != mainWindowID {
		t.Fatalf("关闭新窗口后应只保留原窗口布局，实际为 %+v", doc.Windows)
	}
	if _, ok := first.liveSessions()[original]; !ok {
		t.Fatal("关闭新窗口后原会话应继续运行")
	}
}

func TestCloseLastTabWithPendingSave(t *testing.T) {
	a, tt := newTestApp(t)
	a.winID = "w2"
	var geometry geometryStore
	putWindowLayout(a.client, mainWindowID, a.snapshot())
	a.saveNow()
	a.newTab(testShell.dir)
	a.closeTabNow(a.tab())
	a.lastSave = time.Now().Add(-2 * time.Second)
	a.closeTabNow(a.tab())
	if a.saveDue {
		t.Fatal("关闭最后一个标签后仍有待保存的布局")
	}
	// 模拟最后一帧和退出应用时的强制保存。
	tt.Frame()
	a.quitting = true
	a.saveNow()
	checkIDs := func(want ...string) {
		t.Helper()
		// 直接检查服务端原始记录，避免读取时过滤空布局掩盖写入错误。
		raw, err := a.client.Layout()
		if err != nil {
			t.Fatal(err)
		}
		var doc savedWindows
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if len(doc.Windows) != len(want) {
			t.Fatalf("预期窗口 %v，实际布局 %s", want, raw)
		}
		for i, w := range doc.Windows {
			if w.ID != want[i] || len(w.Layout.Tabs) == 0 {
				t.Fatalf("预期窗口 %v 且标签非空，实际布局 %s", want, raw)
			}
		}
	}
	checkIDs(mainWindowID, "w2")
	geometry.capture(a.stateKey(), windowGeometry{Width: 900, Height: 600})
	a.finishWindowClose(true, &geometry)
	checkIDs(mainWindowID)
	if _, ok := geometry.state("win-w2"); ok {
		t.Fatal("最后一个标签关闭后仍保留了窗口位置")
	}
}

func TestCloseWindowWithTabs(t *testing.T) {
	a, _ := newTestApp(t)
	a.winID = "w2"
	var geometry geometryStore
	geometry.capture(a.stateKey(), windowGeometry{Width: 900, Height: 600})
	a.finishWindowClose(true, &geometry)
	if _, ok := windowLayout(a.client, "w2"); !ok {
		t.Fatal("退出时应保留有标签的窗口")
	}
	if _, ok := geometry.state("win-w2"); !ok {
		t.Fatal("退出时应保留窗口位置")
	}
	a.finishWindowClose(false, &geometry)
	if _, ok := windowLayout(a.client, "w2"); ok {
		t.Fatal("单独关闭副窗口后仍保留了布局")
	}
}

func TestIgnoreSavedEmptyWindows(t *testing.T) {
	doc := decodeSavedWindows([]byte(`{"windows":[
		{"id":"main","layout":{"tabs":null}},
		{"id":"w2","layout":{"tabs":[{"name":"保留"}]}},
		{"id":"w3","layout":{"tabs":[]}}
	]}`))
	if len(doc.Windows) != 1 || doc.Windows[0].ID != "w2" {
		t.Fatalf("应仅恢复有标签的窗口，实际为 %+v", doc.Windows)
	}
}
