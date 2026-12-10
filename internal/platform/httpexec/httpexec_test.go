package httpexec

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// redirectingServer wraps an httptest.Server counting the requests it received.
type redirectingServer struct {
	*httptest.Server
	hits atomic.Int32
}

func newRedirectingServer(handler http.HandlerFunc) *redirectingServer {
	rs := &redirectingServer{}
	rs.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rs.hits.Add(1)
		handler(w, r)
	}))
	return rs
}

func doGet(t *testing.T, url string, block bool, timeout time.Duration) (*Response, error) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	return Do(context.Background(), Outgoing{Request: req, Timeout: timeout, BlockCrossHostRedirect: block})
}

func TestRedirectSameHostFollowed(t *testing.T) {
	srv := newRedirectingServer(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/a" {
			http.Redirect(w, r, "/b", http.StatusFound)
			return
		}
		_, _ = w.Write([]byte("ok"))
	})
	defer srv.Close()
	resp, err := doGet(t, srv.URL+"/a", true, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != 200 || string(resp.Body) != "ok" || resp.StatusText != "OK" || resp.RedirectBlocked {
		t.Fatalf("resp %+v", resp)
	}
}

func TestRedirectCrossHostBlocked(t *testing.T) {
	dest := newRedirectingServer(func(w http.ResponseWriter, r *http.Request) {})
	defer dest.Close()
	src := newRedirectingServer(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, dest.URL+"/x", http.StatusFound)
	})
	defer src.Close()
	resp, err := doGet(t, src.URL, true, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != 302 || !resp.RedirectBlocked || dest.hits.Load() != 0 {
		t.Fatalf("resp %+v hits %d", resp, dest.hits.Load())
	}
}

func TestRedirectCrossHostAllowed(t *testing.T) {
	dest := newRedirectingServer(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("B")) })
	defer dest.Close()
	src := newRedirectingServer(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, dest.URL, http.StatusFound)
	})
	defer src.Close()
	resp, err := doGet(t, src.URL, false, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != 200 || string(resp.Body) != "B" || resp.RedirectBlocked {
		t.Fatalf("resp %+v", resp)
	}
}

func TestTooManyRedirects(t *testing.T) {
	srv := newRedirectingServer(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/a", http.StatusFound)
	})
	defer srv.Close()
	_, err := doGet(t, srv.URL+"/a", true, time.Second)
	var tooMany *TooManyRedirectsError
	if !errors.As(err, &tooMany) {
		t.Fatalf("err %v", err)
	}
	if tooMany.Count != 11 {
		t.Fatalf("count %d", tooMany.Count)
	}
}

func TestTimeout(t *testing.T) {
	srv := newRedirectingServer(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	})
	defer srv.Close()
	if _, err := doGet(t, srv.URL, true, 50*time.Millisecond); err == nil {
		t.Fatal("esperava erro de timeout")
	}
}

func TestChangesOriginOnSchemeChange(t *testing.T) {
	https, _ := http.NewRequest(http.MethodGet, "https://api.example.com/a", nil)
	httpReq, _ := http.NewRequest(http.MethodGet, "http://api.example.com/a", nil)
	if !changesOrigin(httpReq, https) {
		t.Fatal("https -> http no mesmo host deve contar como mudança de origem")
	}
	if changesOrigin(https, https) {
		t.Fatal("mesma origem não deve bloquear")
	}
}
