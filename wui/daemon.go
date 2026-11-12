package main

import (
	"context"
	"sync"
	"time"

	"github.com/codemodify/office-calculator/internal/link"
	"goframework.io/app-plugin/client/ensure"
	"goframework.io/app-plugin/client/ensure/userservice"
)

// ensureDaemon is ensure.Daemon; the tests replace it, so that none starts
// a daemon of the user's.
var ensureDaemon = ensure.Daemon

// starter starts office-calculatord for the page when it does not answer
// at the default address (goframework R114): at start, and again, at most
// every again, whenever a page's connection cannot reach it. It keeps
// what the page shows meanwhile (server.Config.DaemonStatus).
type starter struct {
	ctx      context.Context
	address  string
	logs     string
	lockFile string // the renderers' lock: beside the daemon's socket
	log      func(format string, v ...any)
	again    time.Duration

	mutex   sync.Mutex
	busy    bool
	last    time.Time
	text    string // "starting office-calculatord…", or why it could not be
	problem bool
}

// start starts the daemon unless a start is under way or the last was
// less than again ago (unless forced).
func (thisRef *starter) start(forced bool) {
	thisRef.mutex.Lock()
	if thisRef.busy || !forced && time.Since(thisRef.last) < thisRef.again {
		thisRef.mutex.Unlock()
		return
	}
	thisRef.busy, thisRef.last = true, time.Now()
	thisRef.mutex.Unlock()
	go func() {
		_, err := ensureDaemon(thisRef.ctx, ensure.Options{
			Name: link.Daemon, Address: thisRef.address, Logs: thisRef.logs, Lock: thisRef.lockFile,
			Service: userservice.Starter(link.Daemon),
			Starting: func(ensure.How) {
				thisRef.mutex.Lock()
				thisRef.text, thisRef.problem = "starting "+link.Daemon+"…", false
				thisRef.mutex.Unlock()
			},
		})
		thisRef.mutex.Lock()
		defer thisRef.mutex.Unlock()
		thisRef.busy, thisRef.text, thisRef.problem = false, "", false
		if err != nil && thisRef.ctx.Err() == nil {
			thisRef.text, thisRef.problem = err.Error(), true
			thisRef.log("starting %s: %v", link.Daemon, err)
		}
	}()
}

// status is what the page shows while the daemon is away: "" when nothing
// is to be said.
func (thisRef *starter) status() (string, bool) {
	thisRef.mutex.Lock()
	defer thisRef.mutex.Unlock()
	return thisRef.text, thisRef.problem
}
