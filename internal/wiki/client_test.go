package wiki

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

const article = `<html><script>RLCONF={"wgRevisionId":123456,"x":1}</script><div id="mw-content-text">hi</div></html>`

func newTestClient(t *testing.T, h http.HandlerFunc) (*Client, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if got := r.Header.Get("User-Agent"); got != "test-agent/1.0" {
			t.Errorf("User-Agent = %q", got)
		}
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	c := NewClient("test-agent/1.0")
	c.BaseURL = srv.URL
	c.Delay = time.Millisecond
	return c, &hits
}

func TestFetchRetriesOn429(t *testing.T) {
	var n atomic.Int32
	c, hits := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/wiki/Eurovision_Song_Contest_2025" {
			t.Errorf("path = %q", r.URL.Path)
		}
		if n.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(article))
	})
	p, err := c.Fetch(context.Background(), "Eurovision Song Contest 2025")
	if err != nil {
		t.Fatal(err)
	}
	if p.RevisionID != 123456 || hits.Load() != 2 {
		t.Fatalf("revision = %d, hits = %d", p.RevisionID, hits.Load())
	}
}

func TestFetchNotFoundIsNotRetried(t *testing.T) {
	c, hits := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	_, err := c.Fetch(context.Background(), "Eurovision Song Contest 2099")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits = %d", hits.Load())
	}
}

func TestFetchGivesUp(t *testing.T) {
	c, hits := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	c.MaxRetries = 2
	if _, err := c.Fetch(context.Background(), "X"); err == nil {
		t.Fatal("expected error")
	}
	if hits.Load() != 3 {
		t.Fatalf("hits = %d, want 3", hits.Load())
	}
}

func TestFetchRejectsNonArticles(t *testing.T) {
	c, _ := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>captive portal</html>"))
	})
	if _, err := c.Fetch(context.Background(), "X"); err == nil {
		t.Fatal("expected error")
	}
}

func TestCacheAndOffline(t *testing.T) {
	c, hits := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(article))
	})
	cache, err := NewCache(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c.Cache = cache
	ctx := context.Background()

	if _, err := c.Fetch(ctx, "Eurovision Song Contest 1975"); err != nil {
		t.Fatal(err)
	}
	p, err := c.Fetch(ctx, "Eurovision Song Contest 1975")
	if err != nil {
		t.Fatal(err)
	}
	if !p.FromCache || string(p.HTML) != article || hits.Load() != 1 {
		t.Fatalf("expected a cache hit; fromCache=%v hits=%d", p.FromCache, hits.Load())
	}

	// Expired entries are refetched.
	c.MaxAge = time.Nanosecond
	time.Sleep(time.Millisecond)
	if _, err := c.Fetch(ctx, "Eurovision Song Contest 1975"); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 2 {
		t.Fatalf("hits = %d, want 2", hits.Load())
	}

	// Offline mode serves stale entries but never touches the network.
	c.Offline = true
	if _, err := c.Fetch(ctx, "Eurovision Song Contest 1975"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Fetch(ctx, "Eurovision Song Contest 1976"); !errors.Is(err, ErrNotCached) {
		t.Fatalf("err = %v, want ErrNotCached", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("offline mode made a request")
	}
}

func TestParseRetryAfter(t *testing.T) {
	if d := parseRetryAfter("18"); d != 18*time.Second {
		t.Errorf("got %v", d)
	}
	if d := parseRetryAfter(""); d != -1 {
		t.Errorf("got %v", d)
	}
	future := time.Now().Add(30 * time.Second).UTC().Format(http.TimeFormat)
	if d := parseRetryAfter(future); d < 25*time.Second || d > 31*time.Second {
		t.Errorf("got %v", d)
	}
}
