package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

// The server answers to its own names only, and passes on only its own
// page's WebSocket: a page of another site, open in the same browser, or
// one whose name was pointed at this machine, cannot drive the daemon.
func TestOnlyItsOwnPage(t *testing.T) {
	handler, err := New(Config{
		Daemon: "ws://127.0.0.1:1/clients", // nothing there: a request let through is a 502
		Page:   fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}},
		Log:    func(string, ...any) {},
		Listen: "127.0.0.1:50111",
		Hosts:  []string{"calc.lan:50111"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, host, path, origin string
		want                     int
	}{
		{"the page", "127.0.0.1:50111", "/", "", http.StatusOK},
		{"the page by localhost", "localhost:50111", "/", "", http.StatusOK},
		{"the page by a name given", "calc.lan:50111", "/", "", http.StatusOK},
		{"a rebound name", "evil.example:50111", "/", "", http.StatusMisdirectedRequest},
		{"a rebound name's WebSocket", "evil.example:50111", "/clients", "http://evil.example:50111", http.StatusMisdirectedRequest},
		{"another site's page", "127.0.0.1:50111", "/clients", "https://evil.example", http.StatusForbidden},
		{"another port's page", "127.0.0.1:50111", "/clients", "http://127.0.0.1:8080", http.StatusForbidden},
		{"another site's page by its own name", "127.0.0.1:50111", "/clients", "http://evil.example", http.StatusForbidden},
		{"a sandboxed page", "127.0.0.1:50111", "/clients", "null", http.StatusForbidden},
		{"its own page", "127.0.0.1:50111", "/clients", "http://127.0.0.1:50111", http.StatusBadGateway},
		{"its own page by localhost", "127.0.0.1:50111", "/clients", "http://localhost:50111", http.StatusBadGateway},
		{"its own page by a name given", "calc.lan:50111", "/clients", "http://calc.lan:50111", http.StatusBadGateway},
		{"a program, no Origin", "127.0.0.1:50111", "/clients", "", http.StatusBadGateway},
	} {
		request := httptest.NewRequest(http.MethodGet, "http://"+c.host+c.path, nil)
		if c.origin != "" {
			request.Header.Set("Origin", c.origin)
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != c.want {
			t.Errorf("%s: %d, want %d", c.name, recorder.Code, c.want)
		}
	}
}
