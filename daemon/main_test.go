package main

import (
	"slices"
	"testing"
)

// The default origins are the web UI's, made from its address and names as
// office-calculator-wui makes its own (R38): the page by 127.0.0.1 and by
// localhost, as before, and a name the web UI is given.
func TestTheDefaultOriginsAreTheWebUIs(t *testing.T) {
	got, err := origins(WUI{Listen: "127.0.0.1:50111", Hosts: []string{"calc.lan:50111"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"http://127.0.0.1:50111", "http://localhost:50111", "http://calc.lan:50111"} {
		if !slices.Contains(got, want) {
			t.Errorf("%q not in %q", want, got)
		}
	}
	if slices.Contains(got, "http://evil.example:50111") {
		t.Errorf("another name in %q", got)
	}
	if _, err := origins(WUI{Listen: "127.0.0.1:50111", Hosts: []string{"http://calc.lan"}}); err == nil {
		t.Error("a name that is not a Host value: no error")
	}
}
