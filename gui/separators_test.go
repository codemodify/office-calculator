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

// "1k sep" is a tool button again (goframework R225, R353) sized as the
// caption's controls beside it, the owner's: under the desktop's frame
// Undo's height, under desktop-ui's the caption controls' height or, where
// a line of its words needs more, that line (R234); in either the icons'
// gap. Relations, not pixels: its words' width and line are the faces'
// (with the bundled faces alone, GOFRAMEWORK_DESKTOP_UI_SYSTEM_FONTS=0, a
// period pack's words take GoFramework UI's metrics; R179).
func TestTheSeparatorsToolKeepsItsSize(t *testing.T) {
	for _, f := range frames {
		for _, pack := range []string{"officexp", "breeze6", "win95", "win31", "motif", "kde1"} {
			application, window, v := startWith(t, false, f.deco, 1)
			application.SetTheme(style.ThemeOverride{Pack: pack})
			settle(t, application, window, v)
			g, u := v.grouping, v.undo
			x := func(c widget.Component) float32 { return widget.DeviceOrigin(c).X }
			gap := x(u) - x(g) - g.Bounds().Dx()
			tapeGap := x(v.advanced) - x(v.showTape) - v.showTape.Bounds().Dx()
			h, uh := g.Bounds().Dy(), u.Bounds().Dy()
			if gap != tapeGap {
				t.Errorf("%s %s: 1k sep's gap %.0f, the icons' %.0f", f.name, pack, gap, tapeGap)
			}
			if f.deco == platform.DecorationsServer && h != uh || f.deco == platform.DecorationsClient && h < uh {
				t.Errorf("%s %s: 1k sep %.0f high, Undo %.0f", f.name, pack, h, uh)
			}
			if g.Bounds().Dx() < 2*uh {
				t.Errorf("%s %s: 1k sep %.0f wide: not its words", f.name, pack, g.Bounds().Dx())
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
