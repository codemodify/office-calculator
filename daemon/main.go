// Command office-calculatord is office-calculator's daemon: it owns the
// calculator (what is typed, the memory, the tape and its grand total, the
// settings) that every renderer shows, the terminal, desktop and web UIs,
// and serves them over goframework's application protocol: a Unix socket
// for the programs on this machine, a WebSocket on the loopback interface
// for the web UI's pages. A key pressed in one renderer shows in all of
// them. Every client is let in: the daemon listens on this machine only.
//
// Its folders are the user's (goframework.io/vfs-source-disk's UserPlaces
// for "office-calculator"): office-calculatord.json in the config folder
// configures it (Config), the environment's OFFICE_CALCULATORD_* override
// that; the memory, the tape and the settings are kept in the state
// folder's calculator.json. It runs as a user service too (app-as-service).
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/codemodify/office-calculator/calcapi"
	"github.com/codemodify/office-calculator/engine"
	"github.com/codemodify/office-calculator/internal/rates"
	"github.com/codemodify/office-calculator/internal/service"
	app "goframework.io/app-as-service-w-plugins"
	config "goframework.io/config-json"
	source "goframework.io/config-source-file"
	logconfig "goframework.io/logging-config"
	"goframework.io/vfs"
	disk "goframework.io/vfs-source-disk"
	statefile "goframework.io/vfs-statefile"
)

// Version is office-calculatord's version.
const Version = "0.1.0"

// Name is the application's name, which its folders and lock are named
// after.
const Name = "office-calculator"

// Config is office-calculatord.json.
type Config struct {
	// Listen are where renderers connect; by default the Unix socket
	// office-calculatord.sock in the runtime folder and
	// ws://127.0.0.1:50110/clients.
	Listen []string `json:"listen,omitempty"`
	// Origins are the web UI's pages' origins; by default
	// http://127.0.0.1:50111 and http://localhost:50111.
	Origins []string `json:"origins,omitempty"`
}

func main() {
	places, err := disk.UserPlaces(Name)
	if err != nil {
		fail(err)
	}
	settings := Config{ // the defaults
		Listen:  []string{SocketAddress(places.Runtime), "ws://127.0.0.1:50110/clients"},
		Origins: []string{"http://127.0.0.1:50111", "http://localhost:50111"},
	}
	if _, err := config.Load(&settings,
		source.Open(filepath.Join(places.Config, "office-calculatord.json")),
		source.Environment("OFFICE_CALCULATORD"),
	); err != nil {
		fail(err)
	}
	// one daemon a user: two would each keep a calculator of their own
	lock, err := disk.Single(context.Background(), Name)
	if errors.Is(err, vfs.ErrLocked) {
		fail(errors.New("another office-calculatord runs for this user"))
	} else if err != nil {
		fail(err)
	}
	defer lock.Unlock()

	var clients *app.Clients
	var calculator *service.Service
	var keeper *statefile.Saver
	app.Run(app.App[Config]{
		Name:    "office-calculatord",
		Version: Version,
		Config:  settings,
		Logging: logconfig.Config{Level: logconfig.Info},
		Start: func(ctx context.Context, a *app.Context[Config]) error {
			for _, folder := range []string{places.State, places.Runtime} {
				if err := disk.MkdirAll(folder, 0o700); err != nil {
					return err
				}
			}
			// the memory, the tape and the settings, kept in calculator.json in
			// the state folder: a file that does not read is moved aside
			state, err := disk.Create(places.State, 0o700)
			if err != nil {
				return err
			}
			saved, err := statefile.Load[engine.Saved](ctx, state, "calculator.json")
			if errors.Is(err, statefile.ErrDamaged) {
				a.Log.Warningf("%v: starting anew", err)
			} else if err != nil {
				return err
			}
			calculator = service.New(saved, func(state calcapi.State) {
				if clients != nil {
					clients.Publish(calcapi.StateEvent, state)
				}
			}, func() { keeper.Changed() })
			keeper = statefile.NewSaver(state, "calculator.json", calculator.Saved,
				statefile.Delay(300*time.Millisecond), statefile.Indent("\t"),
				statefile.OnError(func(err error) { a.Log.Errorf("saving: %v", err) }))
			// Currency's "Update rates": the ECB's daily reference rates, fetched
			// only when the person asks
			calculator.Fetch = func(ctx context.Context) (string, string, map[string]string, error) {
				client, err := rates.Client()
				if err != nil {
					return "", "", nil, err
				}
				date, fetched, err := rates.Fetch(ctx, client)
				return date, rates.Source, fetched, err
			}
			config := a.Config()
			clients = app.NewClients(app.ClientsConfig{
				Listen:  config.Listen,
				Origins: config.Origins,
				// everyone on this machine: the daemon listens on a socket of the
				// user's and on the loopback interface
				Local:        true,
				Connected:    func(*app.Client) { calculator.Connected(+1) },
				Disconnected: func(*app.Client, error) { calculator.Connected(-1) },
			}, app.Implement[calcapi.Calculator](calculator, calcapi.Version))
			if err := clients.Start(ctx, app.Info{Name: a.Name, Version: a.Version}, a.LogPipe()); err != nil {
				return err
			}
			a.Log.Infof("serving the calculator at %v", config.Listen)
			return nil
		},
		Stop: func(ctx context.Context, a *app.Context[Config]) error {
			clients.Stop(ctx)
			return keeper.Close(ctx) // what changed last, written
		},
	}, nil)
}

// SocketAddress is the daemon's Unix socket in the runtime folder, where
// the renderers on this machine dial it by default.
func SocketAddress(runtime string) string {
	return "unix://" + filepath.ToSlash(filepath.Join(runtime, calcapi.SocketName))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "office-calculatord:", err)
	os.Exit(1)
}
