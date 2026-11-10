package rates

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	httpclient "goframework.io/networking-http-client"
)

func fixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/eurofxref-daily.xml")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestParse(t *testing.T) {
	date, rates, err := Parse(strings.NewReader(string(fixture(t))))
	if err != nil {
		t.Fatal(err)
	}
	if date != "2026-11-02" {
		t.Errorf("date %q", date)
	}
	if len(rates) != 29 {
		t.Errorf("%d rates", len(rates))
	}
	for code, want := range map[string]string{"USD": "1.0832", "JPY": "162.47", "ISK": "149.10", "IDR": "17079.73", "GBP": "0.83648"} {
		if rates[code] != want {
			t.Errorf("%s: %q, want %q", code, rates[code], want)
		}
	}
	if _, ok := rates["EUR"]; ok {
		t.Error("EUR is not a rate of its own")
	}
}

func TestParseLatestDayAndBadRates(t *testing.T) {
	document := `<?xml version="1.0"?>
<gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01" xmlns="http://www.ecb.int/vocabulary/2002-08-01/eurofxref">
<Cube>
 <Cube time="2026-10-30"><Cube currency="USD" rate="1.07"/></Cube>
 <Cube time="2026-11-02"><Cube currency="usd" rate="1.0832"/><Cube currency="JPY" rate="-1"/><Cube currency="XX" rate="2"/><Cube currency="GBP" rate="0"/><Cube currency="CHF" rate="1e3"/></Cube>
 <Cube time="not a date"><Cube currency="USD" rate="9"/></Cube>
</Cube></gesmes:Envelope>`
	date, rates, err := Parse(strings.NewReader(document))
	if err != nil {
		t.Fatal(err)
	}
	if date != "2026-11-02" || len(rates) != 1 || rates["USD"] != "1.0832" {
		t.Errorf("%q %v", date, rates)
	}
}

func TestParseFails(t *testing.T) {
	for _, document := range []string{"", "<html>not it", `<Envelope><Cube><Cube time="2026-11-02"></Cube></Cube></Envelope>`} {
		if _, _, err := Parse(strings.NewReader(document)); err == nil {
			t.Errorf("%q: no error", document)
		}
	}
	if _, _, err := Parse(strings.NewReader(`<Envelope/>`)); !errors.Is(err, ErrNoRates) {
		t.Errorf("empty envelope: %v", err)
	}
}

func TestPositiveDecimal(t *testing.T) {
	for text, want := range map[string]bool{"1.0832": true, "149.10": true, ".5": true, "0": false, "0.000": false, "": false, ".": false, "1.2.3": false, "-1": false, "1e3": false} {
		if positiveDecimal(text) != want {
			t.Errorf("%q: %v", text, !want)
		}
	}
}

// TestFetchFrom fetches from a server of the test's, through goframework's
// client: a 503 goes again.
func TestFetchFrom(t *testing.T) {
	data := fixture(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/xml")
		w.Write(data)
	}))
	defer server.Close()
	client, err := Client()
	if err != nil {
		t.Fatal(err)
	}
	date, rates, err := FetchFrom(context.Background(), client, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if date != "2026-11-02" || rates["USD"] != "1.0832" {
		t.Errorf("%q %v", date, rates)
	}
	if calls.Load() != 2 {
		t.Errorf("%d calls", calls.Load())
	}
}

func TestFetchFromErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer server.Close()
	if _, _, err := FetchFrom(context.Background(), server.Client(), server.URL); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("404: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := FetchFrom(ctx, nil, server.URL); err == nil {
		t.Error("a context ended: no error")
	}
	if _, _, err := FetchFrom(context.Background(), server.Client(), "://bad"); err == nil {
		t.Error("a bad address: no error")
	}
}

// TestFetchFromRevalidates fetches twice through Client's clients: the
// second asks with the first's Last-Modified, the server answers 304, and
// the rates are those kept from the first.
func TestFetchFromRevalidates(t *testing.T) {
	data := fixture(t)
	const modified = "Mon, 02 Nov 2026 15:00:00 GMT"
	var full, notModified atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-Modified-Since") == modified {
			notModified.Add(1)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		full.Add(1)
		w.Header().Set("Content-Type", "text/xml")
		w.Header().Set("Last-Modified", modified)
		w.Write(data)
	}))
	defer server.Close()
	for round := range 2 {
		client, err := Client()
		if err != nil {
			t.Fatal(err)
		}
		date, rates, err := FetchFrom(context.Background(), client, server.URL)
		if err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if date != "2026-11-02" || len(rates) != 29 || rates["USD"] != "1.0832" {
			t.Errorf("round %d: %q %v", round, date, rates)
		}
	}
	if full.Load() != 1 || notModified.Load() != 1 {
		t.Errorf("%d documents, %d answers of 304", full.Load(), notModified.Load())
	}
}

// TestFetchFromTooLarge refuses a document past maxDocument.
func TestFetchFromTooLarge(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(make([]byte, maxDocument+1))
	}))
	defer server.Close()
	if _, _, err := FetchFrom(context.Background(), server.Client(), server.URL); !errors.Is(err, httpclient.ErrTooLarge) {
		t.Errorf("a document too large: %v", err)
	}
}
