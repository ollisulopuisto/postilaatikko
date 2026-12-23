// Package nativemenu builds native menus from the same catalog used by the UI.
package nativemenu

import (
	"context"
	_ "embed"
	"encoding/json"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/menu/keys"
	wr "github.com/wailsapp/wails/v2/pkg/runtime"
)

//go:embed catalog.json
var catalogJSON []byte

type Item struct {
	Label string `json:"label"`
	// LabelKey names a submenu or action in the app's locale files; actions
	// with a shortcutId are named by the command registry instead.
	LabelKey string `json:"labelKey,omitempty"`
	ID       string `json:"id"`
	Key      string `json:"key"`
	Children []Item `json:"children"`
}

// Catalog returns the shared ordered native-menu definitions.
func Catalog() []Item {
	var items []Item
	if err := json.Unmarshal(catalogJSON, &items); err != nil {
		panic(err)
	}
	return items
}

type State struct {
	View    string   `json:"view"`
	Epoch   uint64   `json:"epoch"`
	Enabled []string `json:"enabled"`
}
type Controller struct {
	mu        sync.Mutex
	updateMu  sync.Mutex
	ctx       context.Context
	items     map[string][]*menu.MenuItem
	epoch     uint64
	menu      *menu.Menu
	taskMenu  *menu.MenuItem
	taskViews map[string]*menu.Menu
	hints     map[*menu.MenuItem]string
	titles    map[string][]*menu.MenuItem // submenus by label key
	meta      map[*menu.MenuItem]itemMeta
	taskNames map[string]string // contextual menu title per view, in the app language
	system    map[string]string // names for the menus Wails builds, by action
}

type itemMeta struct {
	key      string
	accel    bool
	ellipsis bool
}

// Labels are the app-language names the frontend sends for the menu bar:
// actions by id, submenus by label key. System names the app and Window menus,
// which Wails writes in English, by AppKit action; "window" is the menu itself.
type Labels struct {
	Actions map[string]string `json:"actions"`
	Titles  map[string]string `json:"titles"`
	System  map[string]string `json:"system"`
}

// New creates disabled native menus until a frontend publishes valid state.
func New() *Controller { return newController(false) }

// NewComposer preserves AppKit clipboard formats without replacing draft Undo.
func NewComposer() *Controller { return newController(true) }

func newController(nativeEdit bool) *Controller {
	c := &Controller{items: map[string][]*menu.MenuItem{}, hints: map[*menu.MenuItem]string{},
		titles: map[string][]*menu.MenuItem{}, meta: map[*menu.MenuItem]itemMeta{}}
	var build func([]Item) *menu.Menu
	build = func(items []Item) *menu.Menu {
		result := menu.NewMenu()
		for _, def := range items {
			if def.Label == "Window" && def.ID == "" && len(def.Children) == 0 {
				result.Append(menu.WindowMenu())
				continue
			}
			if def.Label == "-" {
				result.Append(menu.Separator())
				continue
			}
			if len(def.Children) > 0 {
				sub := menu.SubMenu(def.Label, build(def.Children))
				if def.LabelKey != "" {
					c.titles[def.LabelKey] = append(c.titles[def.LabelKey], sub)
				}
				result.Append(sub)
				continue
			}
			id := def.ID
			var accelerator *keys.Accelerator
			switch id {
			case "edit.cut":
				accelerator = keys.CmdOrCtrl("x")
			case "edit.copy":
				accelerator = keys.CmdOrCtrl("c")
			case "edit.paste":
				accelerator = keys.CmdOrCtrl("v")
			case "edit.selectAll":
				accelerator = keys.CmdOrCtrl("a")
			}
			item := menu.Text(menuLabel(def.Label, def.Key, accelerator != nil), accelerator, func(*menu.CallbackData) {
				c.mu.Lock()
				ctx, epoch, enabled := c.ctx, c.epoch, !c.items[id][0].Disabled
				c.mu.Unlock()
				if ctx != nil && enabled {
					if nativeEdit && nativeClipboard(id) {
						return
					}
					wr.EventsEmit(ctx, "native-menu:invoke", map[string]interface{}{"id": id, "epoch": epoch})
				}
			})
			c.hints[item] = def.Key
			c.meta[item] = itemMeta{key: def.Key, accel: accelerator != nil, ellipsis: strings.HasSuffix(def.Label, "…")}
			item.Disabled = true
			c.items[id] = append(c.items[id], item)
			result.Append(item)
		}
		return result
	}
	definitions := Catalog()
	c.menu = build(definitions)
	c.taskViews = map[string]*menu.Menu{}
	for _, top := range c.menu.Items {
		if top.Label != "Message" {
			continue
		}
		c.taskMenu = top
		c.taskViews["mail"] = top.SubMenu
		var mailItems []*menu.MenuItem
		for _, item := range top.SubMenu.Items {
			switch item.Label {
			case "Event":
				c.taskViews["calendar"] = item.SubMenu
			case "Contact":
				c.taskViews["contacts"] = item.SubMenu
			default:
				mailItems = append(mailItems, item)
			}
		}
		for len(mailItems) > 0 && mailItems[len(mailItems)-1].Type == menu.SeparatorType {
			mailItems = mailItems[:len(mailItems)-1]
		}
		top.SubMenu.Items = mailItems
	}
	c.menu.Prepend(menu.AppMenu())
	return c
}

// Menu returns the Wails application menu owned by the controller.
func (c *Controller) Menu() *menu.Menu { return c.menu }

// Start connects menu state updates to the current frontend context.
func (c *Controller) Start(ctx context.Context) {
	c.mu.Lock()
	c.ctx = ctx
	c.mu.Unlock()
	c.refreshNativeHints()
	wr.EventsOn(ctx, "native-menu:labels", func(args ...interface{}) {
		if len(args) != 1 {
			return
		}
		raw, err := json.Marshal(args[0])
		if err != nil {
			return
		}
		var labels Labels
		if json.Unmarshal(raw, &labels) != nil {
			return
		}
		c.updateMu.Lock()
		defer c.updateMu.Unlock()
		if c.ApplyLabels(labels) {
			wr.MenuUpdateApplicationMenu(ctx)
			c.refreshNativeHints()
		}
	})
	wr.EventsOn(ctx, "native-menu:state", func(args ...interface{}) {
		if len(args) != 1 {
			return
		}
		raw, err := json.Marshal(args[0])
		if err != nil {
			return
		}
		var state State
		if json.Unmarshal(raw, &state) != nil {
			return
		}
		// Keep each framework rebuild and its native hint snapshot ordered.
		c.updateMu.Lock()
		defer c.updateMu.Unlock()
		changed := c.applyState(state)
		if changed {
			wr.MenuUpdateApplicationMenu(ctx)
			c.refreshNativeHints()
		}
	})
}

// applyState rejects old page states and updates all copies of an action.
func (c *Controller) applyState(state State) bool {
	enabled := map[string]bool{}
	for _, id := range state.Enabled {
		enabled[id] = true
	}
	c.mu.Lock()
	if state.Epoch < c.epoch {
		c.mu.Unlock()
		return false
	}
	c.epoch = state.Epoch
	changed := false
	view := state.View
	submenu, ok := c.taskViews[view]
	if !ok {
		view = "mail"
		submenu = c.taskViews[view]
	}
	label := map[string]string{"mail": "Message", "calendar": "Event", "contacts": "Contact"}[view]
	if name := c.taskNames[view]; name != "" {
		label = name
	}
	if c.taskMenu != nil && (c.taskMenu.Label != label || c.taskMenu.SubMenu != submenu) {
		c.taskMenu.Label = label
		c.taskMenu.SubMenu = submenu
		changed = true
	}
	for id, items := range c.items {
		disabled := !enabled[id]
		for _, item := range items {
			if item.Disabled != disabled {
				item.Disabled = disabled
				changed = true
			}
		}
	}
	c.mu.Unlock()
	return changed
}

// ApplyLabels renames actions and submenus to the app language and reports
// whether anything changed. Every copy of an action gets the same name; a
// name for an entry that opens a dialog keeps its "…".
func (c *Controller) ApplyLabels(labels Labels) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	changed := false
	for id, text := range labels.Actions {
		text = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(text), ".…"))
		if text == "" {
			continue
		}
		for _, item := range c.items[id] {
			meta := c.meta[item]
			name := text
			if meta.ellipsis {
				name += "…"
			}
			if label := menuLabel(name, meta.key, meta.accel); item.Label != label {
				item.Label = label
				changed = true
			}
		}
	}
	for key, text := range labels.Titles {
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		if view, ok := map[string]string{"menu.message": "mail", "menu.event": "calendar", "menu.contact": "contacts"}[key]; ok {
			if c.taskNames == nil {
				c.taskNames = map[string]string{}
			}
			c.taskNames[view] = text
		}
		for _, sub := range c.titles[key] {
			if sub.Label != text {
				sub.Label = text
				changed = true
			}
		}
	}
	for action, text := range labels.System {
		text = strings.TrimSpace(text)
		if text == "" || c.system[action] == text {
			continue
		}
		if c.system == nil {
			c.system = map[string]string{}
		}
		c.system[action] = text
		changed = true
	}
	return changed
}
