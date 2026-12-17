package gorexmenu

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/internal/platform"
	"github.com/egoist/mygo/internal/surface"
)

// Item 是应用附加到右键菜单的一项；Submenu 非空时它是一个子菜单。
type Item struct {
	Label   string
	Run     func()
	Submenu []Item
}

type contextMenus struct {
	content mygo.Content
	groups  func(x, y float32) [][]Item
}

// Append 保留 MyGo 控件创建的菜单和原有操作，只附加应用提供的菜单项。
// 每一组之前有一条分隔线，各组单独成组。
func Append(content mygo.Content, groups func(x, y float32) [][]Item) mygo.Content {
	return contextMenus{content: content, groups: groups}
}

func (c contextMenus) AttachContent(conn *surface.Conn) {
	popup := conn.PopupMenu
	conn.PopupMenu = func(menu *platform.Menu, x, y float64, chosen func(int)) {
		groups := c.groups(float32(x), float32(y))
		empty := true
		for _, group := range groups {
			if len(group) > 0 {
				empty = false
				break
			}
		}
		if empty {
			popup(menu, x, y, chosen)
			return
		}
		id := 0
		for _, item := range menu.Items {
			id = max(id, item.ID)
		}
		runs := map[int]func(){}
		var add func(parent *platform.Menu, items []Item)
		add = func(parent *platform.Menu, items []Item) {
			for _, item := range items {
				id++
				native := &platform.MenuItem{ID: id, Type: platform.MenuItemNormal, Label: item.Label, Enabled: true, Visible: true}
				if len(item.Submenu) > 0 {
					native.Type = platform.MenuItemSubmenu
					native.Submenu = &platform.Menu{}
					add(native.Submenu, item.Submenu)
				} else if item.Run != nil {
					runs[id] = item.Run
				}
				parent.Items = append(parent.Items, native)
			}
		}
		for _, group := range groups {
			if len(group) == 0 {
				continue
			}
			id++
			menu.Items = append(menu.Items, &platform.MenuItem{ID: id, Type: platform.MenuItemSeparator, Visible: true})
			add(menu, group)
		}
		popup(menu, x, y, func(choice int) {
			if run := runs[choice]; run != nil {
				run()
			} else {
				chosen(choice)
			}
		})
	}
	c.content.AttachContent(conn)
}
