package gorexmenu

import (
	"testing"

	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
)

type testContent func(*surface.Conn)

func (f testContent) AttachContent(conn *surface.Conn) { f(conn) }

func TestAppendPreservesExistingMenu(t *testing.T) {
	copyItem := &platform.MenuItem{ID: 1, Label: "复制", Enabled: false, Visible: true}
	pasteItem := &platform.MenuItem{ID: 2, Label: "粘贴", Enabled: true, Visible: true}
	var pasted, opened, splitRight, closed, newTab bool
	conn := &surface.Conn{PopupMenu: func(m *platform.Menu, x, y float64, choose func(int)) {
		if x != 21 || y != 42 || len(m.Items) != 8 || m.Items[0] != copyItem || m.Items[1] != pasteItem {
			t.Fatal("附加菜单项应保留原有菜单项及弹出位置")
		}
		// 原菜单两项，后面每组：分隔线、分屏子菜单 / 分隔线、标签子菜单 / 分隔线、打开目录。
		for _, i := range []int{2, 4, 6} {
			if m.Items[i].Type != platform.MenuItemSeparator || !m.Items[i].Visible {
				t.Fatalf("第 %d 项应为分组分隔线", i)
			}
		}
		splitItem, tabItem, openItem := m.Items[3], m.Items[5], m.Items[7]
		if splitItem.Type != platform.MenuItemSubmenu || splitItem.Label != "分屏" || splitItem.Submenu == nil {
			t.Fatal("分屏应为子菜单")
		}
		children := splitItem.Submenu.Items
		if len(children) != 2 || children[0].Label != "向右分屏" || children[1].Label != "关闭分屏" || !children[0].Enabled {
			t.Fatal("分屏子菜单的菜单项不对")
		}
		if tabItem.Type != platform.MenuItemSubmenu || tabItem.Label != "标签" || tabItem.Submenu == nil {
			t.Fatal("标签应为子菜单")
		}
		tabs := tabItem.Submenu.Items
		if len(tabs) != 1 || tabs[0].Label != "新建标签" {
			t.Fatal("标签子菜单的菜单项不对")
		}
		if openItem.Label != "打开目录" || !openItem.Enabled {
			t.Fatal("追加的打开目录菜单项应可用")
		}
		choose(pasteItem.ID)
		choose(children[0].ID)
		choose(children[1].ID)
		choose(tabs[0].ID)
		choose(openItem.ID)
	}}
	content := testContent(func(conn *surface.Conn) {
		conn.PopupMenu(&platform.Menu{Items: []*platform.MenuItem{copyItem, pasteItem}},
			21, 42, func(id int) { pasted = id == pasteItem.ID })
	})
	Append(content, func(x, y float32) [][]Item {
		return [][]Item{
			{{Label: "分屏", Submenu: []Item{
				{Label: "向右分屏", Run: func() { splitRight = true }},
				{Label: "关闭分屏", Run: func() { closed = true }},
			}}},
			{{Label: "标签", Submenu: []Item{
				{Label: "新建标签", Run: func() { newTab = true }},
			}}},
			{{Label: "打开目录", Run: func() { opened = true }}},
		}
	}).AttachContent(conn)
	if !pasted || !opened || !splitRight || !closed || !newTab {
		t.Fatal("原有菜单操作和新菜单操作都应收到各自的点击")
	}
}

func TestAppendLeavesMenuAloneWithoutItems(t *testing.T) {
	var popped bool
	conn := &surface.Conn{PopupMenu: func(m *platform.Menu, x, y float64, choose func(int)) {
		popped = true
		if len(m.Items) != 1 {
			t.Fatal("没有附加菜单项时不应改动菜单")
		}
	}}
	content := testContent(func(conn *surface.Conn) {
		conn.PopupMenu(&platform.Menu{Items: []*platform.MenuItem{{ID: 1, Label: "复制"}}}, 1, 2, func(int) {})
	})
	Append(content, func(x, y float32) [][]Item { return nil }).AttachContent(conn)
	if !popped {
		t.Fatal("没有附加菜单项时仍应弹出原菜单")
	}
}
