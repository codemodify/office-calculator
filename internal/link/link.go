// Package link is the Go renderers' connection to office-calculatord: the
// calculator's API, callable at once, and the calculator's state as it
// changes, whether the daemon is up yet or comes and goes.
package link

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/codemodify/office-calculator/calcapi"
	client "goframework.io/app-plugin/client"
	"goframework.io/app-spec/protocol"
	disk "goframework.io/vfs-source-disk"

	// ws:// addresses too: --daemon ws://host:50110/clients
	_ "goframework.io/app-spec/protocol/transport/websocket"
)

// DefaultAddress is where the daemon listens on this machine by default.
func DefaultAddress() (string, error) {
	places, err := disk.UserPlaces("office-calculator")
	if err != nil {
		return "", err
	}
	return "unix://" + filepath.ToSlash(filepath.Join(places.Runtime, calcapi.SocketName)), nil
}

// Options are what a renderer hears; both are called from the
// connection's goroutines, so a renderer posts them to its UI's.
type Options struct {
	Address, Name, Version string
	// State is told the calculator each time it changes, and as each
	// connection is made.
	State func(calcapi.State)
	// Connected is told when a connection is made (true) and ends (false).
	Connected func(bool)
	// Failed is told why connecting stopped for good (a refusal, an
	// address that does not parse).
	Failed func(error)
	// Status is told how the connection stands, in words for the person
	// (StatusText's), each time that changes: "connecting…", "can't reach
	// the daemon, retrying in 4s" (short: a terminal's display is 40
	// cells), and "" once connected.
	Status func(text string, problem bool)
}

// StatusText is a connection's status in words for the person, and
// whether it is a problem: "" once connected, so the renderer shows
// what it shows there otherwise (the UIs connected).
func StatusText(status client.Status) (string, bool) {
	switch status.Phase {
	case client.Connecting:
		if status.Attempt > 1 {
			return "can't reach the daemon, retrying…", true
		}
		return "connecting…", false
	case client.Waiting:
		retry := "retrying in " + strconv.Itoa(int((status.Retry+time.Second-1)/time.Second)) + "s"
		if status.Attempt == 0 {
			return "lost the daemon, " + retry, true
		}
		return "can't reach the daemon, " + retry, true
	case client.Closed:
		return "not connected to the daemon", status.Err != nil
	}
	return "", false
}

// Start connects, again whenever the connection ends, until ctx ends, and
// returns the calculator's API at once: its calls fail with
// client.ErrNotConnected while there is no connection.
func Start(ctx context.Context, options Options) calcapi.Calculator {
	var calculator calcapi.Calculator
	var shown latest
	show := func(state calcapi.State) {
		if shown.newer(state.Revision) {
			options.State(state)
		}
	}
	connection, err := client.New(client.Options{
		Address: options.Address, Name: options.Name, Version: options.Version, Reconnect: true,
		Status: func(status client.Status) {
			if options.Status != nil {
				options.Status(StatusText(status))
			}
		},
		Connected: func(ctx context.Context, _ *client.Connection) {
			options.Connected(true)
			<-ctx.Done()
			options.Connected(false)
		},
		// at each connection the calculator as it is now, read again while
		// the call fails (the daemon keeps no events: no cursor)
		Reload: func(ctx context.Context, _ *client.Connection) (protocol.Cursor, error) {
			state, err := calculator.State(ctx)
			if err == nil {
				show(state)
			}
			return protocol.Cursor{}, err
		},
	}, client.OnEvent(calcapi.StateEvent, func(_ context.Context, next calcapi.State) { show(next) }))
	if err != nil {
		if options.Failed != nil {
			options.Failed(err)
		}
		return calcapi.NewCalculator(failing{err})
	}
	calculator = calcapi.NewCalculator(connection)
	connection.Start()
	go func() {
		select {
		case <-ctx.Done():
		case <-connection.Done():
			// a refusal before the first connection ends the dialling
			if err := connection.Err(); err != nil && !errors.Is(err, context.Canceled) && options.Failed != nil {
				options.Failed(err)
			}
		}
		connection.Close()
	}()
	return calculator
}

// latest is the Revision of the state a renderer was told last: the
// answer to State may come after a newer state's event.
type latest struct {
	lock     sync.Mutex
	revision uint64
}

// newer says whether a state of revision is to be shown, and keeps it if so.
func (thisRef *latest) newer(revision uint64) bool {
	thisRef.lock.Lock()
	defer thisRef.lock.Unlock()
	if revision < thisRef.revision {
		return false
	}
	thisRef.revision = revision
	return true
}

// failing is the caller of a connection that could not be made: every call
// fails with why.
type failing struct{ err error }

func (failing) Use(string, string)                                     {}
func (thisRef failing) Invoke(context.Context, string, any, any) error { return thisRef.err }
