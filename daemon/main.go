// Command office-calculatord is office-calculator's daemon: it owns the
// calculator (what is typed, the memory, the tape and its grand total, the
// settings) that every renderer shows, the terminal, desktop and web UIs,
// and serves them over goframework's application protocol: a Unix socket
// for the programs on this machine, a WebSocket on the loopback interface
// for the web UI's pages. A key pressed in one renderer shows in all of
// them. Only the user's own programs come in: through the socket, which
// only the user may reach (LocalSockets), and over the WebSocket, which
// every user of the machine reaches, with a token: the one in
// office-calculatord.token beside the socket, which only the user may read
// (made when missing, goframework's transport.TokenFile; the renderers and
// office-calculator-wui present it), or one of Config.Tokens.
//
// Its folders are the user's (goframework.io/vfs-source-disk's UserPlaces
// for "office-calculator"): ~/.config/office-calculator/office-calculatord.json
// configures it (Config), the environment's OFFICE_CALCULATORD_* override
// that; the memory, the tape and the settings are kept in
// ~/.data/office-calculator/calculator.json (the same names in the home
// folder on every system). It runs as a user service too (app-as-service):
//
//	office-calculatord             # serve
//	office-calculatord install     # start at every login, as the user's service (and now)
//	office-calculatord uninstall   # stop starting at login
//	office-calculatord --version
//
// A second office-calculatord for the same user says so and ends with 3
// (app-plugin's ensure.ExitAnother), which the service is not restarted
// after.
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
	"goframework.io/app-plugin/client/ensure"
	"goframework.io/app-spec/kit/clienthost"
	"goframework.io/app-spec/protocol/transport"
	config "goframework.io/config-json"
	source "goframework.io/config-source-file"
	logconfig "goframework.io/logging-config"
	httpserver "goframework.io/networking-http-server"
	"goframework.io/terminal/console"
	"goframework.io/vfs"
	disk "goframework.io/vfs-source-disk"
	statefile "goframework.io/vfs-statefile"
)

// Version is office-calculatord's version; a release may set it with
// -ldflags "-X main.Version=...".
var Version = "dev" // the release's date (yyyy.mm.dd), set by build-all.sh's VERSION

// Name is the application's name, which its folders and lock are named
// after.
const Name = "office-calculator"

// Config is office-calculatord.json.
type Config struct {
	// Listen are where renderers connect; by default the Unix socket
	// office-calculatord.sock in the runtime folder and
	// ws://127.0.0.1:50110/clients.
	Listen []string `json:"listen,omitempty"`
	// Tokens are more tokens a ws:// or wss:// client may present, each
	// with the name it comes in as ({"<a secret>": "laptop"}), beside the
	// one in office-calculatord.token. The socket's clients need none.
	Tokens map[string]string `json:"tokens,omitempty"`
	// Origins are the web UI's pages' origins, which may open the
	// WebSocket; by default those of WUI's address and names
	// (httpserver.OriginsOf), the rule office-calculator-wui keeps too.
	Origins []string `json:"origins,omitempty"`
	// WUI is where office-calculator-wui is reached: its listen and hosts,
	// as office-calculator-wui.json gives them. The default origins are
	// made from it.
	WUI WUI `json:"wui"`
}

// WUI is where office-calculator-wui is reached.
type WUI struct {
	// Listen is its address: "127.0.0.1:50111" by default.
	Listen string `json:"listen,omitempty"`
	// Hosts are more names it is reached by ("calc.lan:50111").
	Hosts []string `json:"hosts,omitempty"`
}

// origins are the origins of the web UI's pages, given where it is reached:
// an error for a name that is not a Host value (host[:port]).
func origins(wui WUI) (list []string, err error) {
	defer func() { // OriginsOf panics on such a name
		if problem := recover(); problem != nil {
			list, err = nil, fmt.Errorf("the web UI's names (listen %q, hosts %q): %v", wui.Listen, wui.Hosts, problem)
		}
	}()
	return httpserver.OriginsOf(wui.Listen, wui.Hosts...), nil
}

func main() {
	console.AttachParent() // Windows: no console window at logon, a prompt's when run from one
	// --version answers before the configuration is read (goframework R105).
	app.AnswerVersion("office-calculatord", Version)
	if command(os.Args[1:]) { // install, uninstall
		return
	}
	places, err := disk.UserPlaces(Name)
	if err != nil {
		fail(err)
	}
	settings := Config{ // the defaults
		Listen: []string{SocketAddress(places.Runtime), "ws://127.0.0.1:50110/clients"},
		WUI:    WUI{Listen: "127.0.0.1:50111"},
	}
	if _, err := config.Load(&settings,
		source.Open(filepath.Join(places.Config, "office-calculatord.json")),
		source.Environment("OFFICE_CALCULATORD"),
	); err != nil {
		fail(err)
	}
	if len(settings.Origins) == 0 {
		if settings.Origins, err = origins(settings.WUI); err != nil {
			fail(err)
		}
	}
	// one daemon a user: two would each keep a calculator of their own
	lock, err := disk.Single(context.Background(), Name)
	if errors.Is(err, vfs.ErrLocked) {
		// 3: the renderers' ensure waits for that one, and the user service
		// is not restarted into the same clash (RestartPreventExitStatus)
		fmt.Fprintln(os.Stderr, "office-calculatord: another office-calculatord runs for this user")
		os.Exit(ensure.ExitAnother)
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
			// each change sets the newest state, under the service's lock
			// (R13): a renderer never shows an older state after a newer one
			calculator = service.New(saved, func(state calcapi.State) {
				if clients == nil {
					return
				}
				if _, err := clients.SetState(calcapi.StateEvent, state); err != nil {
					a.Log.Errorf("telling the renderers: %v", err)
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
			// the socket's clients come in without a token: only the user
			// reaches it; a WebSocket's present the token the user's programs
			// share (goframework R112)
			token, err := transport.TokenFile(filepath.Join(places.Runtime, calcapi.TokenFile))
			if err != nil {
				return err
			}
			tokens := map[string]string{token: "owner"}
			for each, name := range config.Tokens {
				tokens[each] = name
			}
			clients = app.NewClients(app.ClientsConfig{
				Listen:  config.Listen,
				Origins: config.Origins,
				// office-calculator-wui, on this machine, says where each
				// browser is (R47)
				Proxies:      clienthost.Proxies{Trusted: []string{clienthost.Loopback}},
				LocalSockets: true,
				Tokens:       tokens,
				Connected:    func(*app.Client) { calculator.Connected(+1) },
				Disconnected: func(*app.Client, error) { calculator.Connected(-1) },
			}, app.Implement[calcapi.Calculator](calculator, calcapi.Version))
			calculator.Publish() // the state as the daemon starts, before any renderer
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
	// a folder where the socket's whole path fits (vfs-source-disk's
	// SocketFolder, R411: Windows' %TEMP% and macOS' $TMPDIR may be too
	// deep), the one the renderers find it in; where none does, the
	// runtime folder, and listening there says why
	folder, err := disk.SocketFolder(runtime, len(calcapi.SocketName))
	if err != nil {
		folder = runtime
	}
	return "unix://" + filepath.ToSlash(filepath.Join(folder, calcapi.SocketName))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "office-calculatord:", err)
	os.Exit(1)
}
