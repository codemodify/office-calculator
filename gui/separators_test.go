package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"goframework.io/desktop-ui/platform"
	"goframework.io/desktop-ui/style"
	"goframework.io/desktop-ui/widget"
)

// "1k sep" is a tool button again (goframework R225, R353) at the size the
// push button had, the owner's: under desktop-ui's frame the caption's
// controls' height (or the line its words take, R234) and gap, under the
// desktop's a push button's width at least. The numbers are the push
// button's, measured before the change.
func TestTheSeparatorsToolKeepsItsSize(t *testing.T) {
	type size struct{ h, w, gap float32 }
	want := map[platform.Decorations]map[string]size{
		platform.DecorationsServer: {"officexp": {30, 84, 4}, "breeze6": {36, 89, 4}, "win95": {28, 84, 4}, "win31": {28, 86, 4}, "motif": {32, 84, 4}, "kde1": {28, 84, 4}},
		platform.DecorationsClient: {"officexp": {22, 84, 2}, "breeze6": {26, 89, 4}, "win95": {22, 84, 0}, "win31": {18, 71, 0}, "motif": {18, 75, 0}, "kde1": {20, 84, 1}},
	}
	for _, f := range frames {
		for pack, w := range want[f.deco] {
			application, window, v := startWith(t, false, f.deco, 1)
			application.SetTheme(style.ThemeOverride{Pack: pack})
			settle(t, application, window, v)
			g := v.grouping
			x := func(c widget.Component) float32 { return widget.DeviceOrigin(c).X }
			got := size{g.Bounds().Dy(), g.Bounds().Dx(), x(v.undo) - x(g) - g.Bounds().Dx()}
			tapeGap := x(v.advanced) - x(v.showTape) - v.showTape.Bounds().Dx()
			if got != w || got.gap != tapeGap {
				t.Errorf("%s %s: 1k sep %+v, want %+v (the icons' gap %.0f)", f.name, pack, got, w, tapeGap)
			}
		}
	}
}

// "1k sep" on and off are drawn apart in Office XP (the default), Breeze
// and a classic pack, under both frames: the tool button pressed while on
// (R225), the caption controls' held face in a merged caption (R353).
func TestTheSeparatorsToolShowsOnAndOff(t *testing.T) {
	for _, f := range frames {
		for _, pack := range []string{"officexp", "breeze6", "win95"} {
			application, window, v := startWith(t, false, f.deco, 1)
			application.SetTheme(style.ThemeOverride{Pack: pack})
			settle(t, application, window, v)
			quiet := func() image.Image {
				window.RequestFocus(nil)
				window.Inject(platform.Event{Kind: platform.EventPointerLeave}) // no hover on it
				for range 6 {
					application.PumpOnce()
				}
				return crop(t, window, v.grouping)
			}
			on := quiet()
			window.ClickComponent(v.grouping)
			wait(t, application, func() bool { return !v.state.Settings.Grouping && !v.grouping.Checked })
			off := quiet()
			if n := differing(on, off); n < 20 {
				t.Errorf("%s %s: on and off differ in %d pixels: not drawn apart", f.name, pack, n)
			}
			if folder := os.Getenv("OFFICE_CALCULATOR_FRAMES"); folder != "" {
				for name, img := range map[string]image.Image{"on": on, "off": off} {
					if file, err := os.Create(filepath.Join(folder, fmt.Sprintf("gui-1ksep-%d-%s-%s.png", f.deco, pack, name))); err == nil {
						_ = png.Encode(file, img)
						file.Close()
					}
				}
			}
			window.ClickComponent(v.grouping)
			wait(t, application, func() bool { return v.state.Settings.Grouping && v.grouping.Checked })
		}
	}
}

// differing counts the pixels two pictures of one size do not share.
func differing(a, b image.Image) int {
	n := 0
	r := a.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			ar, ag, ab, _ := a.At(x, y).RGBA()
			br, bg, bb, _ := b.At(x-r.Min.X+b.Bounds().Min.X, y-r.Min.Y+b.Bounds().Min.Y).RGBA()
			if ar != br || ag != bg || ab != bb {
				n++
			}
		}
	}
	return n
}
