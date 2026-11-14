package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/codemodify/office-calculator/wui/internal/frontend"
)

// With sign-in on, the page served, the real one, has no Sign out (the
// owner, 2026-11-14) and has the notice of a session ended, naming
// `office-calculator-wui open`. POST /logout stays on the server, linked
// from nothing: from the page's own origin it ends the session, after which
// the page's probe (GET / with no-store) is 401, which the page reads as
// the session ended (not the daemon away), and its WebSocket's /clients
// too; from another site's, 403.
func TestLogoutUnlinked(t *testing.T) {
	web, err := New(Config{
		SignIn: true,
		Daemon: "ws://127.0.0.1:1/clients",
		Page:   frontend.Files,
		Log:    func(string, ...any) {},
		Listen: "127.0.0.1:50111",
		Key:    []byte("0123456789abcdef0123456789abcdef"),
	})
	if err != nil {
		t.Fatal(err)
	}
	session := signInTo(t, web, "127.0.0.1:50111")
	do := func(method, path, origin string) *httptest.ResponseRecorder {
		request := httptest.NewRequest(method, "http://127.0.0.1:50111"+path, nil)
		if origin != "" {
			request.Header.Set("Origin", origin)
		}
		request.Header.Set("Cache-Control", "no-store")
		request.AddCookie(session)
		recorder := httptest.NewRecorder()
		web.ServeHTTP(recorder, request)
		return recorder
	}

	page := do(http.MethodGet, "/", "")
	if page.Code != http.StatusOK {
		t.Fatalf("the page: %d", page.Code)
	}
	if strings.Contains(page.Body.String(), "sign-out") || strings.Contains(page.Body.String(), "Sign out") {
		t.Error("the page served has a Sign out")
	}
	for _, want := range []string{`id="session-ended" role="alert" hidden`, "Session ended",
		"This page's session has ended. To open a new one, run <code>office-calculator-wui open</code> in a terminal."} {
		if !strings.Contains(page.Body.String(), want) {
			t.Errorf("the page served has no %q", want)
		}
	}

	if got := do(http.MethodPost, "/logout", "http://evil.example").Code; got != http.StatusForbidden {
		t.Errorf("another site's logout: %d", got)
	}
	if got := do(http.MethodGet, "/", "").Code; got != http.StatusOK {
		t.Errorf("the page after another site's logout: %d", got)
	}
	if got := do(http.MethodPost, "/logout", "http://127.0.0.1:50111").Code; got != http.StatusSeeOther {
		t.Errorf("logout: %d", got)
	}
	for _, path := range []string{"/", "/daemon", "/clients"} {
		if got := do(http.MethodGet, path, "http://127.0.0.1:50111").Code; got != http.StatusUnauthorized {
			t.Errorf("%s after logout: %d, want 401 (the page's sign of a session ended)", path, got)
		}
	}
}
