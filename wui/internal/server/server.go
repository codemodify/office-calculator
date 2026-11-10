// Package server is the web UI's HTTP side: it serves the page and passes
// the page's WebSocket on to office-calculatord (one port to reach, the
// daemon's own staying on the loopback interface), as commander-wui's does.
//
// It answers only to its own names (Config.Listen's and Config.Hosts): a
// page of another site whose name was pointed at this machine (DNS
// rebinding) is refused, 421; and it passes on only its own page's
// WebSocket: one opened by a page of any other origin is refused, 403. The
// page's Origin goes on to the daemon, which checks it again against the
// origins it lists (app.ClientsConfig.Origins). Without these, any web page
// open in the person's browser could drive the daemon through it
// (goframework's review, 2026-11-03; ledger R25).
package server

import (
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	httpserver "goframework.io/networking-http-server"
)

// Config is what the server needs.
type Config struct {
	// Daemon is office-calculatord's clients' WebSocket:
	// "ws://127.0.0.1:50110/clients".
	Daemon string
	// Page is the page's files (frontend.Files).
	Page fs.FS
	// Log hears what goes wrong.
	Log func(format string, v ...any)
	// Listen is where the server is reached, "127.0.0.1:50111": its own
	// names are the host there and, on the loopback interface, localhost,
	// 127.0.0.1 and [::1], at that port.
	Listen string
	// Hosts are more names it answers to ("calc.example.lan:50111"), for
	// a server reached through a proxy or by another name.
	Hosts []string
}

// hosts are the Host headers the server answers to.
func hosts(config Config) (map[string]bool, error) {
	host, port, err := net.SplitHostPort(config.Listen)
	if err != nil {
		return nil, fmt.Errorf("the server's address %q: %w", config.Listen, err)
	}
	names := map[string]bool{}
	add := func(name string) { names[strings.ToLower(net.JoinHostPort(name, port))] = true }
	add(host)
	if ip := net.ParseIP(host); host == "" || host == "localhost" || ip != nil && (ip.IsLoopback() || ip.IsUnspecified()) {
		for _, name := range []string{"localhost", "127.0.0.1", "::1"} {
			add(name)
		}
	}
	for _, name := range config.Hosts {
		names[strings.ToLower(name)] = true
	}
	return names, nil
}

// guard refuses a request for a name the server is not (421), and a
// WebSocket a page of another origin opens (403): the page's origin must
// be http:// or https:// and one of names, the list made from Listen and
// Hosts, never compared with the request's own Host. A handshake with no
// Origin is a program's, not a page's (a browser always sends one): it
// goes on, as it could reach the daemon directly.
//
// R12, R6: goframework's networking-http-server has neither the Host check
// nor the Origin check yet; drop guard for them once it does.
func guard(names map[string]bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !names[strings.ToLower(r.Host)] {
			http.Error(w, "this server does not answer to "+r.Host, http.StatusMisdirectedRequest)
			return
		}
		if origin := r.Header.Get("Origin"); r.URL.Path == "/clients" && origin != "" {
			page, err := url.Parse(origin)
			if err != nil || !names[strings.ToLower(page.Host)] || (page.Scheme != "http" && page.Scheme != "https") {
				http.Error(w, "only this server's own page may connect", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// New returns the server's handler.
func New(config Config) (http.Handler, error) {
	target, err := url.Parse(config.Daemon)
	if err != nil || (target.Scheme != "ws" && target.Scheme != "wss") {
		return nil, fmt.Errorf("the daemon's address %q is not a ws:// or wss:// URL", config.Daemon)
	}
	index, err := fs.ReadFile(config.Page, "index.html")
	if err != nil {
		return nil, err
	}
	names, err := hosts(config)
	if err != nil {
		return nil, err
	}
	mux := httpserver.NewMux(httpserver.Recover(nil))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(index)
	})
	files := http.FileServerFS(config.Page)
	for _, pattern := range []string{"GET /app.js", "GET /app.js.map"} {
		mux.Handle(pattern, files)
	}
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write([]byte(favicon))
	})
	mux.Handle("/clients", proxy(target, config.Log))
	return guard(names, mux), nil
}

// proxy passes the page's WebSocket on to the daemon with the page's Origin
// as the browser sent it, so that the daemon's own check (its Origins:
// this server's address by default) refuses what guard let through by
// mistake, 403, which comes back to the browser as it is (R25).
func proxy(target *url.URL, log func(string, ...any)) http.Handler {
	upstream := *target
	upstream.Scheme = map[string]string{"ws": "http", "wss": "https"}[target.Scheme]
	return &httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			request.Out.URL.Scheme, request.Out.URL.Host, request.Out.URL.Path = upstream.Scheme, upstream.Host, upstream.Path
			request.Out.URL.RawPath = ""
			request.Out.Host = upstream.Host
		},
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			log("passing a page's connection on to office-calculatord: %v", err)
			http.Error(w, "office-calculatord cannot be reached", http.StatusBadGateway)
		},
	}
}

// favicon is a calculator's outline.
const favicon = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect x="5" y="2" width="22" height="28" rx="4" fill="#2b5fb4"/><rect x="8" y="5" width="16" height="7" rx="1.5" fill="#e8eef9"/><g fill="#fff"><rect x="8" y="15" width="4" height="3" rx="1"/><rect x="14" y="15" width="4" height="3" rx="1"/><rect x="20" y="15" width="4" height="3" rx="1"/><rect x="8" y="20" width="4" height="3" rx="1"/><rect x="14" y="20" width="4" height="3" rx="1"/><rect x="20" y="20" width="4" height="8" rx="1"/><rect x="8" y="25" width="10" height="3" rx="1"/></g></svg>`
