package appicon_test

import (
	"testing"

	"github.com/codemodify/office-calculator/internal/appicon"
	"goframework.io/desktop-ui/style"
)

// TestIcon: the calculator's icon at every size: square, its tile slate
// just inside its edge, light mark pixels on it, the corner clear (the
// owner's pick, 2026-11-21).
func TestIcon(t *testing.T) {
	style.UseToolIcons()
	images := appicon.Images(appicon.PackageSizes...)
	if len(images) != len(appicon.PackageSizes) {
		t.Fatalf("%d images", len(images))
	}
	for i, img := range images {
		side := appicon.PackageSizes[i]
		if b := img.Bounds(); b.Dx() != side || b.Dy() != side {
			t.Fatalf("%d: %v", side, b)
		}
		if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
			t.Errorf("%d: the corner is not clear", side)
		}
		light := 0
		for y := 0; y < side; y++ {
			for x := 0; x < side; x++ {
				if r, g, b, a := img.At(x, y).RGBA(); a > 0xf000 && r > 0xc000 && g > 0xc000 && b > 0xc000 {
					light++
				}
			}
		}
		if light < side/2 {
			t.Errorf("%d: %d light pixels, no mark", side, light)
		}
		r, g, b, _ := img.At(side/32+1, side/2).RGBA()
		near := func(got uint32, c float32) bool { d := float32(got>>8) - c*255; return d > -50 && d < 50 }
		if !near(r, appicon.Colour.R) || !near(g, appicon.Colour.G) || !near(b, appicon.Colour.B) {
			t.Errorf("%d: the tile is %d,%d,%d, not slate", side, r>>8, g>>8, b>>8)
		}
	}
}
