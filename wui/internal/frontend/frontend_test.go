package frontend

import (
	"os"
	"strings"
	"testing"
)

// read is one of the page's files, as embedded.
func read(t *testing.T, name string) string {
	t.Helper()
	data, err := Files.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The page embedded is the one web/build.sh copies: index.html the same.
func TestThePageIsBuilt(t *testing.T) {
	source, err := os.ReadFile("../../web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if read(t, "index.html") != string(source) {
		t.Fatal("index.html differs from web/index.html: run wui/web/build.sh")
	}
}

// The tape and Advanced are boxes with no key (the owner, 2026-11-13):
// the page has both boxes, no tip names Alt+T or Alt+A, and the bundle no
// longer listens for those keys (the code of T or A).
func TestTheBoxesHaveNoKeys(t *testing.T) {
	page := read(t, "index.html")
	for _, want := range []string{`<input type="checkbox" id="show-tape"> Show tape`, `<input type="checkbox" id="advanced"> Advanced`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %q", want)
		}
	}
	for _, gone := range []string{"Alt+T", "Alt+A", "Ctrl+T", "Ctrl+A"} {
		if strings.Contains(page, gone) {
			t.Errorf("the page still names %s", gone)
		}
	}
	script := read(t, "app.js")
	for _, gone := range []string{`"KeyT"`, `"KeyA"`} {
		if strings.Contains(script, gone) {
			t.Errorf("app.js still listens for %s", gone)
		}
	}
}
