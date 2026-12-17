package main

import "testing"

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
