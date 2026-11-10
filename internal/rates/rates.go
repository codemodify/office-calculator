// Package rates fetches the European Central Bank's daily euro reference
// rates (docs/modes-research.md, 2.7): each currency's units to one euro,
// as the decimal strings the ECB publishes, for Currency's tab
// (engine.Calculator.SetRates). Only the daemon fetches, and only when
// fetching is turned on.
package rates

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	httpclient "goframework.io/networking-http-client"
)

// URL is the ECB's daily reference rates, updated around 16:00 CET on
// TARGET working days.
const URL = "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml"

// Source is the rates' source, as shown beside their date.
const Source = "European Central Bank"

// maxDocument bounds the document read: the daily file is about 1.5 KiB.
const maxDocument = 1 << 20

// answers keeps the last document fetched from each address, with its
// Last-Modified, for every client Client makes: a second "Update rates"
// the same day sends it again and the ECB answers 304, with no body.
var answers = httpclient.NewCache(1 << 20)

// Client is an HTTP client for the rates: goframework's transport, which
// retries a failure of the network, a 429 or a 503 (after its
// Retry-After), each attempt bounded, and the whole, and revalidates the
// document it fetched before. The error is always nil: the options are
// the program's own.
func Client() (*http.Client, error) {
	return httpclient.Client(
		httpclient.AttemptTimeout(15*time.Second),
		httpclient.Timeout(time.Minute),
		httpclient.IdleTimeout(15*time.Second),
		httpclient.Revalidate(answers),
	), nil
}

// Fetch downloads the ECB's daily rates from URL with client (nil: Client's)
// and reads them: their date (YYYY-MM-DD) and each currency's units to one
// euro.
func Fetch(ctx context.Context, client *http.Client) (date string, rates map[string]string, err error) {
	return FetchFrom(ctx, client, URL)
}

// FetchFrom is Fetch from another address: a mirror, a test's server.
func FetchFrom(ctx context.Context, client *http.Client, url string) (date string, rates map[string]string, err error) {
	if client == nil {
		client, _ = Client()
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", nil, err
	}
	request.Header.Set("Accept", "application/xml, text/xml")
	data, _, err := httpclient.Do(client, request, maxDocument)
	if err != nil {
		return "", nil, fmt.Errorf("rates: %w", err)
	}
	return Parse(bytes.NewReader(data))
}

// ecbEnvelope is the ECB's document: an Envelope holding a Cube, holding a
// Cube for the day (its time), holding a Cube for each currency (its
// currency and rate).
type ecbEnvelope struct {
	Cube struct {
		Days []struct {
			Time  string `xml:"time,attr"`
			Rates []struct {
				Currency string `xml:"currency,attr"`
				Rate     string `xml:"rate,attr"`
			} `xml:"Cube"`
		} `xml:"Cube"`
	} `xml:"Cube"`
}

// ErrNoRates is Parse's error for a document that holds no rates.
var ErrNoRates = errors.New("rates: the document holds no rates")

// Parse reads the ECB's reference rates document: the latest day's date and
// its rates. A rate that is not a positive decimal is left out.
func Parse(r io.Reader) (date string, rates map[string]string, err error) {
	var envelope ecbEnvelope
	if err := xml.NewDecoder(r).Decode(&envelope); err != nil {
		return "", nil, fmt.Errorf("rates: %w", err)
	}
	for _, day := range envelope.Cube.Days {
		if _, err := time.Parse(time.DateOnly, day.Time); err != nil {
			continue
		}
		if day.Time < date {
			continue
		}
		found := map[string]string{}
		for _, rate := range day.Rates {
			code := strings.ToUpper(strings.TrimSpace(rate.Currency))
			value := strings.TrimSpace(rate.Rate)
			if len(code) != 3 || !positiveDecimal(value) {
				continue
			}
			found[code] = value
		}
		if len(found) > 0 {
			date, rates = day.Time, found
		}
	}
	if len(rates) == 0 {
		return "", nil, ErrNoRates
	}
	return date, rates, nil
}

// positiveDecimal says text is digits with at most one point, not zero.
func positiveDecimal(text string) bool {
	digits, nonZero, point := 0, false, false
	for _, r := range text {
		switch {
		case r == '.' && !point:
			point = true
		case r >= '0' && r <= '9':
			digits++
			nonZero = nonZero || r != '0'
		default:
			return false
		}
	}
	return digits > 0 && nonZero
}
