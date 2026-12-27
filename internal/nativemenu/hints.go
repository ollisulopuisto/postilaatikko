package nativemenu

import (
	"strings"
	"unicode"

	"github.com/wailsapp/wails/v2/pkg/menu"
)

// These are AppKit's device-independent modifier bits, not platform key handlers.
const (
	hintShift   = 1 << 17
	hintControl = 1 << 18
	hintOption  = 1 << 19
	hintCommand = 1 << 20
)

type menuHint struct {
	Title     string     `json:"title"`
	Key       string     `json:"key,omitempty"`
	Modifiers uint       `json:"modifiers,omitempty"`
	Children  []menuHint `json:"children,omitempty"`
}

// shortcutHint translates catalog glyphs into NSMenuItem's native display data.
// It does not install an accelerator or change keyboard ownership.
func shortcutHint(shortcut string) (string, uint) {
	var modifiers uint
	for _, prefix := range []struct {
		glyph string
		mask  uint
	}{
		{"⌘", hintCommand}, {"⇧", hintShift}, {"⌥", hintOption}, {"⌃", hintControl},
	} {
		if strings.Contains(shortcut, prefix.glyph) {
			modifiers |= prefix.mask
			shortcut = strings.ReplaceAll(shortcut, prefix.glyph, "")
		}
	}
	switch shortcut {
	case "Space":
		return " ", modifiers
	case "Esc":
		return "\x1b", modifiers
	case "↩":
		return "\r", modifiers
	case "⇥":
		return "\t", modifiers
	case "⌦":
		return "\uf728", modifiers
	case "⌫":
		return "\x7f", modifiers
	case "↑":
		return "\uf700", modifiers
	case "↓":
		return "\uf701", modifiers
	case "←":
		return "\uf702", modifiers
	case "→":
		return "\uf703", modifiers
	}
	if len([]rune(shortcut)) != 1 {
		return "", 0
	}
	return strings.Map(unicode.ToLower, shortcut), modifiers
}

// decoration is what AppKit applies after Wails has built the menus: shortcut
// hints, and app-language names for the menus Wails writes in English.
type decoration struct {
	Hints  []menuHint        `json:"hints"`
	System map[string]string `json:"system,omitempty"`
	// AppMenu lists, in order, the actions a Mac has in the app menu after About.
	AppMenu []appMenuItem `json:"appMenu"`
}

// appMenuItem is a catalog action that AppKit moves to the app menu. Title
// finds it where Wails built it; Name, if any, is what the app menu calls it.
type appMenuItem struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Name      string `json:"name,omitempty"`
	Key       string `json:"key,omitempty"`
	Modifiers uint   `json:"modifiers,omitempty"`
}

func (c *Controller) appMenuItems() []appMenuItem {
	var result []appMenuItem
	for _, id := range []string{"app.checkForUpdates", "app.preferences"} {
		for _, item := range c.items[id] {
			moved := appMenuItem{ID: id, Title: item.Label, Name: c.system[id]}
			if moved.Name != "" && c.meta[item].ellipsis {
				moved.Name += "…"
			}
			moved.Key, moved.Modifiers = shortcutHint(c.hints[item])
			result = append(result, moved)
		}
	}
	return result
}

// decoration needs c.mu held when the controller is shared.
func (c *Controller) decoration() decoration {
	return decoration{Hints: c.hintTree(c.menu.Items), System: c.system, AppMenu: c.appMenuItems()}
}

func (c *Controller) hintTree(items []*menu.MenuItem) []menuHint {
	result := make([]menuHint, 0, len(items))
	for _, item := range items {
		hint := menuHint{Title: item.Label}
		// True clipboard accelerators keep AppKit's normal responder-chain behavior.
		if item.Accelerator == nil {
			hint.Key, hint.Modifiers = shortcutHint(c.hints[item])
		}
		if item.SubMenu != nil {
			hint.Children = c.hintTree(item.SubMenu.Items)
		}
		if hint.Key != "" || len(hint.Children) > 0 {
			result = append(result, hint)
		}
	}
	return result
}
