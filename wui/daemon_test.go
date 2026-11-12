package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"goframework.io/app-plugin/client/ensure"
)

// The web UI starts office-calculatord (a stand-in for ensure.Daemon here:
// none of the user's is started), says "starting…" meanwhile and why it
// could not after, and starts it again when a page cannot reach it, at
// most every again (R114).
func TestStarter(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	ensureDaemon = func(ctx context.Context, options ensure.Options) (ensure.Result, error) {
		calls.Add(1)
		if options.Name != "office-calculatord" || options.Lock != "/run/x/office-calculatord.sock.start.lock" || options.Service == nil {
			t.Errorf("ensure's options: %+v", options)
		}
		options.Starting(ensure.Program)
		<-release
		return ensure.Result{}, &ensure.Error{Err: ensure.ErrEnded, Text: "office-calculatord ended before it was ready (exit status 1)"}
	}
	defer func() { ensureDaemon = ensure.Daemon }()
	daemons := &starter{ctx: context.Background(), address: DefaultDaemon, lockFile: "/run/x/office-calculatord.sock.start.lock",
		log: func(string, ...any) {}, again: time.Hour}
	daemons.start(true)
	wait := func(want string, problem bool) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			if text, wrong := daemons.status(); text == want && wrong == problem {
				return
			}
			if time.Now().After(deadline) {
				text, wrong := daemons.status()
				t.Fatalf("%q %v, want %q %v", text, wrong, want, problem)
			}
		}
	}
	wait("starting office-calculatord…", false)
	daemons.start(true) // under way: not again
	close(release)
	wait("office-calculatord ended before it was ready (exit status 1)", true)
	daemons.start(false) // too soon
	if calls.Load() != 1 {
		t.Fatalf("%d starts", calls.Load())
	}
	daemons.again = 0
	daemons.start(false)
	for deadline := time.Now().Add(5 * time.Second); calls.Load() != 2; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("not started again")
		}
	}
}
