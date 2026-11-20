package main

import (
	"testing"

	widgets "goframework.io/desktop-ui-widgets"
	"goframework.io/desktop-ui/widget"
)

// The advanced tabs stand under the keys, the look's tabs turned over
// toward them (goframework R263): their edge is the bottom one.
func TestTheTabsAreTurnedTowardTheKeys(t *testing.T) {
	application, window, v := start(t)
	settle(t, application, window, v)
	if v.tabs.Edge != widgets.TabEdgeBottom {
		t.Fatalf("the tabs' edge %v, want the bottom", v.tabs.Edge)
	}
	if tb, kb := widget.DeviceOrigin(v.tabs).Y, widget.DeviceOrigin(v.keypad).Y+v.keypad.Bounds().Dy(); tb < kb {
		t.Fatalf("the tabs at %.0f, the keys end at %.0f", tb, kb)
	}
}
