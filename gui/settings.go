package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui-widgets/owntheme"
	"goframework.io/desktop-ui/style"
	disk "goframework.io/vfs-source-disk"
)

// The window's theme is its own (goframework R218): a pack picked in
// Settings › Appearance (desktop-ui-widgets/owntheme), kept in
// ~/.config/office-calculator/office-calculator-gui-theme.json, over the
// theme every desktop-ui program shares (look.json). Until a pack is
// picked the calculator is light (the owner, 2026-11-14): Office XP
// (officexp, the owner's pick for the office apps, 2026-11-16; Breeze 6
// before), whatever look.json says (Breeze 6, then the framework's own
// light starter, where the build has no Office XP); "Use the shared theme" there follows look.json from
// then on (the file then states no pack). Corners, icons and fonts keep
// following look.json either way.

// themeFileName is the file the theme picked is kept in, in the user's
// settings folder for office-calculator.
const themeFileName = "office-calculator-gui-theme.json"

// themeFile is where the theme picked is kept; "" where the folder is not
// known (the pick then holds for the run).
func themeFile() string {
	places, err := disk.UserPlaces("office-calculator")
	if err != nil || places.Config == "" {
		return ""
	}
	return filepath.Join(places.Config, themeFileName)
}

// lightPack is the calculator's theme until one is picked: Office XP, the
// office apps' default (the owner, 2026-11-16; Breeze 6, every suite app's
// light default, before); its face draws every sign the keypad shows (√
// among them, which some packs' machine faces lack, goframework R226).
const lightPack = "officexp"

// lightByDefault is the theme the calculator starts with: the theme kept
// in path, or, while nothing is kept there, a light pack (lightPack). A
// file that cannot be read is said in err, and the calculator is light.
func lightByDefault(path string) (style.ThemeOverride, error) {
	light := style.ThemeOverride{Pack: style.StarterName(style.ThemeLight)}
	for _, pack := range []string{lightPack, "breeze6", "breeze"} {
		if style.ThemePackAvailable(pack) {
			light.Pack = pack
			break
		}
	}
	if path == "" {
		return light, nil
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return light, nil
	}
	own, err := style.LoadThemeOverride(path)
	if err != nil {
		return light, err
	}
	return own, nil
}

// openSettings opens Settings in a window of its own, beside the
// calculator (which is too small to hold it): Appearance, the theme of
// this window alone. A second click opens it afresh.
func (thisRef *view) openSettings() {
	if thisRef.closeSettings != nil {
		thisRef.closeSettings()
	}
	page := owntheme.New(thisRef.window.App(), thisRef.themePath, "office-calculator")
	note := widgets.NewLabel("A theme picked here is this calculator's alone and applies at once. Until one is picked the calculator is light.")
	note.Tone, note.Wrap = widgets.ToneMuted, true
	appearance := widgets.NewColumn(note, page.Component()).WithGap(8)
	appearance.AddFlex(page.Component(), 1)
	tabs := widgets.NewTabView(widgets.Tab{Title: "Appearance", Content: widgets.NewPad(10, appearance)})
	var closeIt func()
	done := widgets.NewButton("Close", func() {
		if closeIt != nil {
			closeIt()
		}
	})
	done.Primary = true
	buttons := widgets.NewRow(widgets.NewStretch(), done)
	content := widgets.NewColumn(tabs, buttons).WithGap(8)
	content.AddFlex(tabs, 1)
	box := widgets.NewBox(widgets.BackgroundWindow, content).WithPadding(12, 12, 12, 12)
	closed, ok := thisRef.window.OpenDialogWindow("office-calculator settings", 560, 480, box, func() {
		if closeIt != nil {
			closeIt()
		}
	})
	if !ok {
		return
	}
	closeIt = func() {
		closed()
		thisRef.closeSettings = nil
	}
	thisRef.closeSettings = closeIt
}
