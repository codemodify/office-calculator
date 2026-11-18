package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	ui "goframework.io/terminal-ui"
	widgets "goframework.io/terminal-ui-widgets"
	disk "goframework.io/vfs-source-disk"
)

// The terminal's theme is the program's own, as the window's is (the
// GUI's Settings › Appearance): Light, the default, or Dark (the owner,
// 2026-11-18: a TUI offers exactly those two), picked in Settings on the
// top line, applied at once and kept in
// ~/.config/office-calculator/office-calculator-tui-theme.json. The same
// three parts every TUI with a Settings dialog needs are goframework
// R301 (terminal-ui-widgets/owntheme); this is the calculator's until
// then.

// themeFileName is the file the theme picked is kept in, in the user's
// settings folder for office-calculator.
const themeFileName = "office-calculator-tui-theme.json"

// themes are what Settings › Appearance offers; the ids are what the
// theme file keeps. The first is the default.
var themes = []struct{ ID, Title string }{
	{"light", "Light"},
	{"dark", "Dark"},
}

// themeFileBody is the theme file: {"theme": "dark"}.
type themeFileBody struct {
	Theme string `json:"theme"`
}

// themeFile is where the theme picked is kept; "" where the folder is not
// known (the pick then holds for the run).
func themeFile() string {
	places, err := disk.UserPlaces("office-calculator")
	if err != nil || places.Config == "" {
		return ""
	}
	return filepath.Join(places.Config, themeFileName)
}

// readTheme is the theme id kept in path; "light" for none (no file, an
// unreadable one, an id not offered).
func readTheme(path string) string {
	if path == "" {
		return themes[0].ID
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return themes[0].ID
	}
	var body themeFileBody
	if json.Unmarshal(data, &body) != nil {
		return themes[0].ID
	}
	for _, theme := range themes {
		if theme.ID == body.Theme {
			return theme.ID
		}
	}
	return themes[0].ID
}

// writeTheme keeps id in path, written whole through a file beside it.
func writeTheme(path, id string) error {
	if path == "" {
		return nil
	}
	data, _ := json.Marshal(themeFileBody{Theme: id})
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

// themeOf is terminal-ui's theme of an id.
func themeOf(id string) *ui.Theme {
	if id == "dark" {
		return ui.DarkTheme()
	}
	return ui.LightTheme()
}

// openSettings opens Settings over the calculator, as the window opens
// its own: Appearance, the theme of this program alone, applied at once
// and kept; Close (or Escape) gives the keys back to the keypad.
func (thisRef *view) openSettings() *widgets.Dialog {
	current, picked := readTheme(thisRef.themePath), 0
	var titles []string
	for index, theme := range themes {
		titles = append(titles, theme.Title)
		if theme.ID == current {
			picked = index
		}
	}
	note := widgets.NewLabel("A theme picked here is this calculator's alone and applies at once. Until one is picked the calculator is light.")
	note.SetTone(widgets.ToneMuted)
	note.SetWrap(true)
	var dialog *widgets.Dialog
	thisRef.themes = widgets.NewRadioGroup(titles, picked, func(index int) {
		id := themes[index].ID
		thisRef.app.SetTheme(themeOf(id))
		// the dialog keeps the surface of the theme it opened in
		// (terminal-ui-widgets newDialog: SetStyle(app.Theme().Surface)):
		// given the new one's, or its blank cells stay the old colour
		// (goframework R303)
		dialog.SetStyle(thisRef.app.Theme().Surface)
		if err := writeTheme(thisRef.themePath, id); err != nil {
			widgets.Notify(thisRef.app, "Couldn't keep the theme: "+err.Error(), widgets.Failure)
		}
	})
	thisRef.themes.SetName("themes")
	appearance := ui.Column(note, thisRef.themes)
	appearance.SetGap(1)
	tabs := widgets.NewTabs()
	tabs.AddTab("Appearance", appearance)
	done := widgets.NewButton("Close", func() { dialog.Close() })
	done.SetPrimary(true)
	dialog = widgets.ShowDialog(thisRef.app, "office-calculator settings", tabs, done)
	dialog.SetWidth(ui.Cells(60))
	dialog.OnClose(func() { thisRef.display.Focus() })
	return dialog
}
