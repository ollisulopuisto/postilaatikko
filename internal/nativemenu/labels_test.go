package nativemenu

import (
	"reflect"
	"strings"
	"testing"
)

// The menu bar follows the app language (owner 2026-12-11): the frontend
// sends translated names for actions (by id) and submenus (by label key),
// and every copy of an action is renamed. A name that opens a dialog keeps
// the catalog's "…" in every language.
func TestApplyLabelsRenamesActionsAndSubmenus(t *testing.T) {
	c := New()
	changed := c.ApplyLabels(Labels{
		Actions: map[string]string{"calendar.new": "Uusi tapahtuma", "mail.archive": "Arkistoi"},
		Titles:  map[string]string{"menu.file": "Arkisto", "menu.message": "Viesti"},
	})
	if !changed {
		t.Fatal("labels were not applied")
	}
	for _, item := range c.items["calendar.new"] {
		// Linux menus also carry the shortcut after a tab; macOS shows it apart.
		if name, _, _ := strings.Cut(item.Label, "\t"); name != "Uusi tapahtuma…" {
			t.Fatalf("both New Event copies renamed with the dialog ellipsis, got %q", item.Label)
		}
	}
	if got, _, _ := strings.Cut(c.items["mail.archive"][0].Label, "\t"); got != "Arkistoi" {
		t.Fatalf("archive: %q", got)
	}
	titles := map[string]bool{}
	for _, top := range c.menu.Items {
		titles[top.Label] = true
	}
	if !titles["Arkisto"] || !titles["Viesti"] {
		t.Fatalf("submenu titles not renamed: %v", titles)
	}
	if c.ApplyLabels(Labels{Actions: map[string]string{"mail.archive": "Arkistoi"}}) {
		t.Fatal("re-applying the same names must report no change")
	}
}

// Every catalog entry can be named in another language: actions have an id
// and every submenu (except Window, named through Labels.System) has a label key.
func TestEverySubmenuHasALabelKey(t *testing.T) {
	var walk func([]Item)
	walk = func(items []Item) {
		for _, item := range items {
			if len(item.Children) > 0 && item.LabelKey == "" {
				t.Fatalf("submenu %q has no labelKey", item.Label)
			}
			walk(item.Children)
		}
	}
	walk(Catalog())
}

// The contextual menu (Message / Event / Contact) is retitled on every view
// change; it must keep the app-language name instead of the English one.
func TestContextMenuTitleKeepsTranslationAcrossViews(t *testing.T) {
	c := New()
	c.ApplyLabels(Labels{Titles: map[string]string{"menu.message": "Viesti", "menu.event": "Tapahtuma", "menu.contact": "Yhteystieto"}})
	for view, want := range map[string]string{"mail": "Viesti", "calendar": "Tapahtuma", "contacts": "Yhteystieto"} {
		c.applyState(State{View: view, Epoch: c.epoch + 1})
		if c.taskMenu.Label != want {
			t.Fatalf("view %s: menu title %q, want %q", view, c.taskMenu.Label, want)
		}
	}
}

// Wails writes the Window and app menus in English (owner 2026-12-23). Their
// app-language names travel by action, reach AppKit with the shortcut hints,
// and stay when a later message leaves them out.
func TestApplyLabelsKeepsNamesForTheSystemMenus(t *testing.T) {
	c := New()
	names := map[string]string{"window": "Ikkuna", "performMiniaturize:": "Pienennä", "performZoom:": " "}
	if !c.ApplyLabels(Labels{System: names}) {
		t.Fatal("system names were not applied")
	}
	if c.ApplyLabels(Labels{System: names}) {
		t.Fatal("re-applying the same names must report no change")
	}
	got := c.decoration().System
	if got["window"] != "Ikkuna" || got["performMiniaturize:"] != "Pienennä" {
		t.Fatalf("names for AppKit: %v", got)
	}
	if _, ok := got["performZoom:"]; ok {
		t.Fatal("an empty name must leave the English one")
	}
}

// Owner 2026-12-27: on a Mac the app menu holds Check for Updates and Settings.
func TestAppMenuItemsAreSentWithTheirNamesAndKeys(t *testing.T) {
	c := New()
	c.ApplyLabels(Labels{
		Actions: map[string]string{"app.checkForUpdates": "Tarkista päivitykset…", "app.preferences": "Avaa asetukset"},
		System:  map[string]string{"app.preferences": "Asetukset"},
	})
	want := []appMenuItem{
		{ID: "app.checkForUpdates", Title: "Tarkista päivitykset…"},
		{ID: "app.preferences", Title: menuLabel("Avaa asetukset…", "⌘,", false), Name: "Asetukset…", Key: ",", Modifiers: hintCommand},
	}
	if got := c.decoration().AppMenu; !reflect.DeepEqual(got, want) {
		t.Fatalf("app menu: %+v, want %+v", got, want)
	}
}
