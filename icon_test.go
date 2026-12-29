package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type webTrip func(*http.Request) (*http.Response, error)

func (f webTrip) RoundTrip(q *http.Request) (*http.Response, error) { return f(q) }

// Icons of sites that don't answer once held all six requests a window may have open, and then switching bots waited for them.
func TestSlowIconHoldsNothingUp(t *testing.T) {
	was, wait := public.Transport, iconWait
	defer func() { public.Transport, iconWait = was, wait; clear(icons) }()
	iconWait = 50 * time.Millisecond
	var asked atomic.Int32
	let := make(chan struct{})
	public.Transport = webTrip(func(q *http.Request) (*http.Response, error) {
		asked.Add(1)
		if q.URL.Host == "none.example" {
			return nil, errors.New("no such site")
		}
		<-let
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("\x89PNG\r\n\x1a\n and so on"))}, nil
	})
	get := func(host string) (int, time.Duration) {
		w, began := httptest.NewRecorder(), time.Now()
		siteIcon(w, httptest.NewRequest("GET", "/api/icon?d="+host, nil))
		return w.Code, time.Since(began)
	}
	if code, took := get("slow.example"); code != 404 || took > 2*time.Second {
		t.Fatalf("a slow site: %d after %s", code, took)
	}
	close(let)
	time.Sleep(100 * time.Millisecond)
	if code, _ := get("slow.example"); code != 200 {
		t.Fatal("it isn't there the next time:", code)
	}
	for range 3 {
		if code, _ := get("none.example"); code != 404 {
			t.Fatal("an icon from nowhere:", code)
		}
	}
	if n := asked.Load(); n != 2 {
		t.Fatalf("asked %d times for two sites", n)
	}
}
