// Command genicons writes office-calculator's icon as PNG files: one a size
// of appicon.PackageSizes into a folder (office-calculator-<size>.png, for
// its desktop entry and packaging), and its page's favicon (gui's
// go:generate runs it).
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/codemodify/office-calculator/internal/appicon"
	"goframework.io/desktop-ui/style"
)

// FaviconSize is the page's favicon's side: sharp on a 2x screen's tab.
const FaviconSize = 64

func main() {
	out := flag.String("out", "", "the folder the packaging sizes are written into")
	favicon := flag.String("favicon", "", "the page's favicon file (PNG)")
	flag.Parse()
	style.UseToolIcons()
	if *out != "" {
		if err := os.MkdirAll(*out, 0o755); err != nil {
			fail(err)
		}
		for _, side := range appicon.PackageSizes {
			if err := appicon.Tile(appicon.Icon, appicon.Colour, side).WritePNGFile(filepath.Join(*out, fmt.Sprintf("%s-%d.png", appicon.Name, side))); err != nil {
				fail(err)
			}
		}
	}
	if *favicon != "" {
		if err := appicon.Tile(appicon.Icon, appicon.Colour, FaviconSize).WritePNGFile(*favicon); err != nil {
			fail(err)
		}
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "genicons:", err)
	os.Exit(1)
}
