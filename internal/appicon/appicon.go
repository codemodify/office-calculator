// Package appicon draws office-calculator's icon (the owner's pick,
// 2026-11-21): Σ, desktop-ui's IconSum in the refined hand (style's
// classic set), in white on a rounded tile of slate #4b5a6a, lit from the
// top, as office-shared's ui/appicon draws the office apps' (the
// calculator does not use office-shared; the drawing is the same). The
// GUI sets it as its windows' icon (Images); genicons writes it as PNG
// files for packaging and the page's favicon.
package appicon

import (
	"math"

	"goframework.io/desktop-ui/style"
	"goframework.io/graphics-paint2d"
)

// Name is the app's name, its icon files' stem.
const Name = "office-calculator"

// Icon and Colour are its mark and its tile's colour.
var (
	Icon   = style.IconSum
	Colour = paint2d.RGB(0x4b/255.0, 0x5a/255.0, 0x6a/255.0)
)

// WindowSizes are the sizes a window's icon is drawn at (desktop-ui/appicon's).
var WindowSizes = []int{16, 22, 24, 32, 48, 64, 96, 128}

// PackageSizes are the sizes written for a desktop entry and packaging.
var PackageSizes = []int{16, 22, 24, 32, 48, 64, 96, 128, 256, 512}

// Images is the icon at every one of sizes (WindowSizes when none), for
// ui.Application.SetIcon; the program has called style.UseToolIcons.
func Images(sizes ...int) []*paint2d.Image {
	if len(sizes) == 0 {
		sizes = WindowSizes
	}
	out := make([]*paint2d.Image, 0, len(sizes))
	for _, side := range sizes {
		out = append(out, Tile(Icon, Colour, side))
	}
	return out
}

// Tile draws icon in white on a tile of colour bg, side pixels square.
func Tile(icon style.ToolIcon, bg paint2d.Color, side int) *paint2d.Image {
	img := paint2d.NewImage(side, side)
	ctx := paint2d.NewContext(img)
	s := float32(side)
	inset := float32(math.Max(1, math.Round(float64(s)/32)))
	t := paint2d.XYWH(inset, inset, s-2*inset, s-2*inset)
	p := paint2d.NewPath()
	p.AddRoundRect(t, t.Dx()*0.2, t.Dx()*0.2)
	top, bottom := bg.Lerp(paint2d.RGB(1, 1, 1), 0.18), bg.Lerp(paint2d.RGB(0, 0, 0), 0.12)
	ctx.DrawPath(p, paint2d.Linear(paint2d.LinearGradient{
		Start: t.Min, End: paint2d.Pt(t.Min.X, t.Max.Y),
		Stops: []paint2d.GradientStop{{Offset: 0, Color: top}, {Offset: 1, Color: bottom}},
	}))
	frac := 0.6
	if side <= 24 {
		frac = 0.72
	}
	g := math.Round(float64(s) * frac)
	o := float32(math.Round((float64(side) - g) * 0.5))
	white := paint2d.RGB(1, 1, 1)
	if side <= 32 {
		style.DrawToolIcon(ctx, paint2d.XYWH(o, o, float32(g), float32(g)), icon, white, style.IconSetClassic)
		return img
	}
	const design = 24
	k := float32(g) / design
	ctx.Save()
	ctx.Translate(o, o)
	ctx.Scale(k, k)
	style.DrawToolIcon(ctx, paint2d.XYWH(0, 0, design, design), icon, white, style.IconSetClassic)
	ctx.Restore()
	return img
}
