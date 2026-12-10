// Package httpexec sends an HTTP request applying the redirect policy.
package httpexec

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// maxRedirects is the number of redirects followed before giving up.
const maxRedirects = 10

// Outgoing is a request ready to be sent.
type Outgoing struct {
	Request                *http.Request
	Timeout                time.Duration
	BlockCrossHostRedirect bool
}

// Response is the fully read HTTP response.
type Response struct {
	Status          int
	StatusText      string
	Header          http.Header
	Body            []byte
	Duration        time.Duration
	RedirectBlocked bool
}

// TooManyRedirectsError reports a redirect chain longer than the limit.
type TooManyRedirectsError struct{ Count int }

// Error implements error.
//
//	(&TooManyRedirectsError{Count: 11}).Error() // "muitos redirects: 11 (máximo 10)"
func (e *TooManyRedirectsError) Error() string {
	return fmt.Sprintf("muitos redirects: %d (máximo %d)", e.Count, maxRedirects)
}

// Do sends o.Request with a fresh client. Network errors are returned as they
// come (root cause); masking is the engine's job.
//
//	resp, err := httpexec.Do(ctx, httpexec.Outgoing{Request: req, Timeout: 30 * time.Second})
func Do(ctx context.Context, o Outgoing) (*Response, error) {
	blocked := false
	client := &http.Client{
		Timeout:       o.Timeout,
		CheckRedirect: redirectPolicy(o, &blocked),
	}
	start := time.Now()
	raw, err := client.Do(o.Request.WithContext(ctx))
	if err != nil {
		return nil, rootError(err)
	}
	defer raw.Body.Close()
	body, err := io.ReadAll(raw.Body)
	if err != nil {
		return nil, err
	}
	return &Response{
		Status: raw.StatusCode, StatusText: http.StatusText(raw.StatusCode),
		Header: raw.Header, Body: body, Duration: time.Since(start), RedirectBlocked: blocked,
	}, nil
}

// redirectPolicy builds the CheckRedirect func; it flips *blocked when a
// cross-host redirect is refused.
func redirectPolicy(o Outgoing, blocked *bool) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) > maxRedirects {
			return &TooManyRedirectsError{Count: len(via)}
		}
		if o.BlockCrossHostRedirect && changesOrigin(req, via[0]) {
			*blocked = true
			return http.ErrUseLastResponse
		}
		return nil
	}
}

// rootError unwraps the client's wrapper when our own policy error caused it.
func rootError(err error) error {
	var tooMany *TooManyRedirectsError
	if errors.As(err, &tooMany) {
		return tooMany
	}
	return err
}

// changesOrigin reports a different host:port or scheme (e.g. https -> http).
func changesOrigin(next, original *http.Request) bool {
	return next.URL.Host != original.URL.Host || next.URL.Scheme != original.URL.Scheme
}
