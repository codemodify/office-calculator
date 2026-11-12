// Command office-calculator-wui is office-calculator's web UI: it serves
// the page, which shows the calculator office-calculatord owns in a
// browser (the same one the terminal and desktop UIs show), on the
// loopback interface by default, and passes the page's connection on to
// the daemon.
//
// office-calculator-wui.json in the user's config folder for
// "office-calculator" configures it (Config), the environment's
// OFFICE_CALCULATOR_WUI_* override that.
package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/codemodify/office-calculator/wui/internal/frontend"
	"github.com/codemodify/office-calculator/wui/internal/server"
	app "goframework.io/app-as-service"
	config "goframework.io/config-json"
	source "goframework.io/config-source-file"
	logconfig "goframework.io/logging-config"
	httpserver "goframework.io/networking-http-server"
	disk "goframework.io/vfs-source-disk"
)

// Version is office-calculator-wui's version; a release may set it with
// -ldflags "-X main.Version=...".
var Version = "0.0.1"

// Config is office-calculator-wui.json.
type Config struct {
	// Listen is where the page is served: "127.0.0.1:50111" by default.
	Listen string `json:"listen,omitempty"`
	// Daemon is office-calculatord's clients' WebSocket:
	// "ws://127.0.0.1:50110/clients" by default.
	Daemon string `json:"daemon,omitempty"`
	// Hosts are more names the page is reached by ("calc.lan:50111"),
	// beyond Listen's and, on the loopback interface, localhost's: any
	// other is refused, as a site pointed at this machine would be.
	Hosts []string `json:"hosts,omitempty"`
}

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "--version" || os.Args[1] == "-version") {
		fmt.Println("office-calculator-wui", Version)
		return
	}
	places, err := disk.UserPlaces("office-calculator")
	if err != nil {
		fail(err)
	}
	settings := Config{Listen: "127.0.0.1:50111", Daemon: "ws://127.0.0.1:50110/clients"} // the defaults
	if _, err := config.Load(&settings,
		source.Open(filepath.Join(places.Config, "office-calculator-wui.json")),
		source.Environment("OFFICE_CALCULATOR_WUI"),
	); err != nil {
		fail(err)
	}

	var listener net.Listener
	var web *httpserver.Server
	app.Run(app.App[Config]{
		Name:    "office-calculator-wui",
		Version: Version,
		Config:  settings,
		Logging: logconfig.Config{Level: logconfig.Info},
		Start: func(ctx context.Context, a *app.Context[Config]) error {
			settings := a.Config()
			handler, err := server.New(server.Config{Daemon: settings.Daemon, Page: frontend.Files, Log: a.Log.Warningf, Listen: settings.Listen, Hosts: settings.Hosts})
			if err != nil {
				return err
			}
			if listener, err = net.Listen("tcp", settings.Listen); err != nil {
				return err
			}
			web = &httpserver.Server{HTTP: &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}}
			a.Log.Infof("serving the page at http://%s/, office-calculatord at %s", listener.Addr(), settings.Daemon)
			return nil
		},
		Run: func(ctx context.Context, a *app.Context[Config]) error {
			return web.Serve(listener) // nil once Stop began
		},
		Stop: func(ctx context.Context, a *app.Context[Config]) error {
			return web.Shutdown(ctx)
		},
	})
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "office-calculator-wui:", err)
	os.Exit(1)
}
