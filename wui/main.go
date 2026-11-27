// Command office-calculator-wui is office-calculator's web UI: it serves
// the page, which shows the calculator office-calculatord owns in a
// browser (the same one the terminal and desktop UIs show), on the
// loopback interface by default, and passes the page's connection on to
// the daemon.
//
// office-calculator-wui.json in the user's config folder for
// "office-calculator" configures it (Config), the environment's
// OFFICE_CALCULATOR_WUI_* override that.
//
// Sign-in is off by default (the owner, 2026-11-14): the page is at
// http://127.0.0.1:50111/ for every user account on the machine, while
// the Hosts and Origins checks keep other sites' pages out.
//
//	office-calculator-wui link   prints the page's address
//	office-calculator-wui open   opens it in the default browser
//
// With "signIn": true in office-calculator-wui.json
// (OFFICE_CALCULATOR_WUI_SIGNIN=true), or --sign-in on the command line,
// the page is for the person given its link: a launch link, good once,
// for ten minutes, which the browser exchanges for a session
// (goframework.io/networking-http-server's Launch); the page has no Sign out, a
// session ends by its idle time or lifetime. office-calculator-wui prints one at start when its output is a
// terminal, and link and open give a new one (give them --sign-in too when
// the server was given it; the links are signed with the key in
// office-calculator-wui.key, in the user's runtime folder, which only the
// user may read). It reaches office-calculatord over its WebSocket with
// the token in office-calculatord.token beside it.
package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/codemodify/office-calculator/calcapi"
	"github.com/codemodify/office-calculator/wui/internal/frontend"
	"github.com/codemodify/office-calculator/wui/internal/server"
	app "goframework.io/app-as-service"
	"goframework.io/app-spec/protocol/transport"
	config "goframework.io/config-json"
	source "goframework.io/config-source-file"
	logconfig "goframework.io/logging-config"
	httpserver "goframework.io/networking-http-server"
	open "goframework.io/system-open"
	disk "goframework.io/vfs-source-disk"
)

// DefaultDaemon is office-calculatord's clients' WebSocket by default.
const DefaultDaemon = "ws://127.0.0.1:50110/clients"

// KeyFile holds the key the launch links are signed with, in the runtime
// folder.
const KeyFile = "office-calculator-wui.key"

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
	// Token is the token office-calculatord admits this server by, for a
	// daemon whose office-calculatord.token is not in this user's runtime
	// folder (one on another machine, a token of its tokens); by default
	// that file's.
	Token string `json:"token,omitempty"`
	// SignIn turns on the launch link's sign-in (--sign-in does too): off
	// by default, any user account on this machine reaches the page; on,
	// only the person given a link, who can sign out. Turn it on where
	// the machine's other accounts are not trusted.
	SignIn bool `json:"signIn,omitempty"`
}

// SignInFlag is the command line's switch turning sign-in on.
const SignInFlag = "--sign-in"

// signInFlag returns args without SignInFlag, and whether it was there.
func signInFlag(args []string) ([]string, bool) {
	rest, found := make([]string, 0, len(args)), false
	for _, arg := range args {
		if arg == SignInFlag {
			found = true
			continue
		}
		rest = append(rest, arg)
	}
	return rest, found
}

func main() {
	// --version answers before the configuration is read (goframework R105).
	app.AnswerVersion("office-calculator-wui", Version)
	args, signIn := signInFlag(os.Args[1:])
	places, err := disk.UserPlaces("office-calculator")
	if err != nil {
		fail(err)
	}
	settings := Config{Listen: "127.0.0.1:50111", Daemon: DefaultDaemon} // the defaults
	if _, err := config.Load(&settings,
		source.Open(filepath.Join(places.Config, "office-calculator-wui.json")),
		source.Environment("OFFICE_CALCULATOR_WUI"),
	); err != nil {
		fail(err)
	}
	settings.SignIn = settings.SignIn || signIn
	token := func() (string, error) {
		return transport.TokenFile(filepath.Join(places.Runtime, calcapi.TokenFile))
	}
	if settings.Token != "" {
		token = func() (string, error) { return settings.Token, nil }
	}
	if len(args) == 1 && (args[0] == "link" || args[0] == "open") {
		if err := giveLink(args[0], places, settings); err != nil {
			fail(err)
		}
		return
	}

	daemonContext, stopDaemonStarts := context.WithCancel(context.Background())
	defer stopDaemonStarts()
	var listener net.Listener
	var web *httpserver.Server
	app.Run(app.App[Config]{
		Name:    "office-calculator-wui",
		Version: Version,
		Config:  settings,
		Logging: logconfig.Config{Level: logconfig.Info},
		Start: func(ctx context.Context, a *app.Context[Config]) error {
			settings := a.Config()
			key, err := launchKey(places)
			if err != nil {
				return err
			}
			serverConfig := server.Config{Daemon: settings.Daemon, Page: frontend.Files, Log: a.Log.Warningf,
				Listen: settings.Listen, Hosts: settings.Hosts, Key: key, Token: token, SignIn: settings.SignIn}
			// office-calculatord started when it does not answer at the
			// default address, where it listens when started with no
			// arguments (goframework R115): now, and again when a page
			// cannot reach it; the page shows why it could not be
			if settings.Daemon == DefaultDaemon {
				daemons := &starter{ctx: daemonContext, address: settings.Daemon, logs: places.Logs, log: a.Log.Warningf,
					again: 30 * time.Second}
				serverConfig.DaemonStatus = daemons.status
				serverConfig.Unreachable = func() { daemons.start(false) }
				daemons.start(true)
			}
			handler, err := server.New(serverConfig)
			if err != nil {
				return err
			}
			if listener, err = net.Listen("tcp", settings.Listen); err != nil {
				return err
			}
			web = &httpserver.Server{HTTP: &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second}}
			a.Log.Infof("serving the page at http://%s/, office-calculatord at %s", listener.Addr(), settings.Daemon)
			// the link is printed where only the person sees it: a terminal,
			// not a log or a service's journal
			if info, err := os.Stdout.Stat(); err == nil && info.Mode()&os.ModeCharDevice != 0 {
				link, err := handler.Link(pageAddress(listener.Addr().String()))
				if err != nil {
					return err
				}
				if settings.SignIn {
					fmt.Printf("office-calculator-wui: open %s (good once, for ten minutes; office-calculator-wui link gives another)\n", link)
				} else {
					fmt.Printf("office-calculator-wui: open %s\n", link)
				}
			} else {
				a.Log.Infof("for the page's link, run office-calculator-wui link (or office-calculator-wui open)")
			}
			return nil
		},
		Run: func(ctx context.Context, a *app.Context[Config]) error {
			return web.Serve(listener) // nil once Stop began
		},
		Stop: func(ctx context.Context, a *app.Context[Config]) error {
			stopDaemonStarts()
			return web.Shutdown(ctx)
		},
	})
}

// launchKey is the key the links are signed with: office-calculator-wui.key's,
// made when missing, only the user may read it.
func launchKey(places disk.Places) ([]byte, error) {
	text, err := transport.TokenFile(filepath.Join(places.Runtime, KeyFile))
	if err != nil {
		return nil, err
	}
	return []byte(text), nil
}

// giveLink prints a new launch link ("link"), or opens it in the default
// browser ("open") through a page in the runtime folder that sends the
// browser on, so that the link is never on a command line other users of
// the machine may read (xdg-open's, the browser's). With sign-in off, the
// page's plain address, printed or opened as it is: it holds no secret.
// "open" first starts the server when none answers (serving), so that
// App Katalog's Run reaches the page whether it runs or not.
func giveLink(how string, places disk.Places, settings Config) error {
	if how == "open" {
		var args []string
		if settings.SignIn {
			args = append(args, SignInFlag)
		}
		if err := serving("office-calculator-wui", settings.Listen, args, places); err != nil {
			return err
		}
	}
	if !settings.SignIn {
		address := pageAddress(settings.Listen)
		if how == "link" {
			fmt.Println(address)
			return nil
		}
		return openAddress(address)
	}
	key, err := launchKey(places)
	if err != nil {
		return err
	}
	link, err := httpserver.LaunchLink(key, pageAddress(settings.Listen))
	if err != nil {
		return err
	}
	if how == "link" {
		fmt.Println(link)
		return nil
	}
	page, err := writeOpenPage(places.Runtime, link)
	if err != nil {
		return err
	}
	return open.File(page)
}

// openAddress opens the page's plain address in the default browser; a
// variable, for tests.
var openAddress = func(address string) error { return open.URI(address, "http") }

// writeOpenPage writes office-calculator-wui-open.html in folder, only the
// user may read it, a page refreshing to link at once, and returns its
// path.
func writeOpenPage(folder, link string) (string, error) {
	page := filepath.Join(folder, "office-calculator-wui-open.html")
	escaped := strings.NewReplacer("&", "&amp;", `"`, "&quot;", "<", "&lt;", ">", "&gt;").Replace(link)
	content := "<!doctype html><meta charset=utf-8><meta name=referrer content=no-referrer><meta http-equiv=refresh content=\"0;url=" + escaped + "\"><title>office-calculator</title><a href=\"" + escaped + "\">office-calculator</a>\n"
	os.Remove(page)
	file, err := os.OpenFile(page, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", err
	}
	if _, err := file.WriteString(content); err != nil {
		file.Close()
		return "", err
	}
	return page, file.Close()
}

// pageAddress is the page's address for a link, from where the server
// listens: an address of every interface (0.0.0.0, ::, none) is reached at
// 127.0.0.1.
func pageAddress(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return "http://" + listen + "/"
	}
	if ip := net.ParseIP(host); host == "" || ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port) + "/"
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "office-calculator-wui:", err)
	os.Exit(1)
}
