// Package wiki fetches rendered English Wikipedia articles politely: one
// request at a time, a minimum delay between requests, a descriptive
// User-Agent, retries that honour Retry-After, and an on-disk cache so that
// repeated runs do not hit Wikipedia at all.
package wiki

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultBaseURL is the English Wikipedia origin.
const DefaultBaseURL = "https://en.wikipedia.org"

// maxPageBytes bounds the size of a downloaded article.
const maxPageBytes = 32 << 20

// ErrNotFound is returned when the article does not exist.
var ErrNotFound = errors.New("wiki: page not found")

// ErrNotCached is returned in offline mode when a page is missing from the cache.
var ErrNotCached = errors.New("wiki: page not in cache (offline mode)")

// Page is a fetched article.
type Page struct {
	Title      string    `json:"title"`
	URL        string    `json:"url"`
	RevisionID int64     `json:"revision_id"`
	FetchedAt  time.Time `json:"fetched_at"`
	HTML       []byte    `json:"-"`
	FromCache  bool      `json:"-"`
}

// Client downloads articles. The zero value is not usable; use NewClient.
type Client struct {
	HTTP       *http.Client
	BaseURL    string
	UserAgent  string
	Delay      time.Duration // minimum spacing between requests
	MaxRetries int
	Cache      *Cache        // optional
	MaxAge     time.Duration // cached pages older than this are refetched; <= 0 means never expire
	Offline    bool          // serve only from cache
	Logger     *slog.Logger

	mu   sync.Mutex
	last time.Time
}

// NewClient returns a client with conservative defaults.
func NewClient(userAgent string) *Client {
	return &Client{
		HTTP:       &http.Client{Timeout: 60 * time.Second},
		BaseURL:    DefaultBaseURL,
		UserAgent:  userAgent,
		Delay:      time.Second,
		MaxRetries: 5,
		Logger:     slog.New(slog.DiscardHandler),
	}
}

// ArticleURL returns the canonical URL of an article title.
func (c *Client) ArticleURL(title string) string {
	return strings.TrimRight(c.BaseURL, "/") + "/wiki/" + url.PathEscape(strings.ReplaceAll(title, " ", "_"))
}

// Fetch returns the rendered HTML of an article, from cache when possible.
func (c *Client) Fetch(ctx context.Context, title string) (*Page, error) {
	if c.Cache != nil {
		p, err := c.Cache.Get(title)
		switch {
		case err == nil && (c.Offline || c.MaxAge <= 0 || time.Since(p.FetchedAt) < c.MaxAge):
			c.Logger.Debug("cache hit", "title", title, "fetched_at", p.FetchedAt)
			return p, nil
		case err != nil && !errors.Is(err, ErrNotCached):
			c.Logger.Warn("ignoring unreadable cache entry", "title", title, "err", err)
		}
	}
	if c.Offline {
		return nil, fmt.Errorf("%s: %w", title, ErrNotCached)
	}

	p, err := c.download(ctx, title)
	if err != nil {
		return nil, err
	}
	if c.Cache != nil {
		if err := c.Cache.Put(p); err != nil {
			c.Logger.Warn("could not write cache", "title", title, "err", err)
		}
	}
	return p, nil
}

func (c *Client) download(ctx context.Context, title string) (*Page, error) {
	u := c.ArticleURL(title)
	var lastErr error
	for attempt := 0; attempt <= c.MaxRetries; attempt++ {
		if err := c.wait(ctx); err != nil {
			return nil, err
		}
		body, retryAfter, err := c.get(ctx, u)
		if err == nil {
			p := &Page{Title: title, URL: u, FetchedAt: time.Now().UTC(), HTML: body}
			p.RevisionID = RevisionID(body)
			if !strings.Contains(string(body), `id="mw-content-text"`) {
				return nil, fmt.Errorf("%s: response does not look like a Wikipedia article", u)
			}
			c.Logger.Info("fetched", "title", title, "bytes", len(body), "revision", p.RevisionID)
			return p, nil
		}
		if !retryable(err) {
			return nil, err
		}
		lastErr = err
		if attempt == c.MaxRetries {
			break
		}
		backoff := retryAfter
		if backoff < 0 {
			backoff = time.Duration(1<<attempt)*time.Second + time.Duration(rand.Int64N(int64(500*time.Millisecond)))
		}
		backoff = min(backoff, 2*time.Minute)
		c.Logger.Warn("request failed, retrying", "url", u, "attempt", attempt+1, "in", backoff, "err", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(backoff):
		}
	}
	return nil, fmt.Errorf("%s: giving up after %d attempts: %w", u, c.MaxRetries+1, lastErr)
}

// wait enforces the minimum delay between requests.
func (c *Client) wait(ctx context.Context) error {
	c.mu.Lock()
	next := c.last.Add(c.Delay)
	now := time.Now()
	if next.Before(now) {
		next = now
	}
	c.last = next
	c.mu.Unlock()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Until(next)):
		return nil
	}
}

type statusError struct {
	url  string
	code int
}

func (e *statusError) Error() string { return fmt.Sprintf("%s: HTTP %d", e.url, e.code) }

// retryable reports whether a failed request may succeed if repeated:
// rate limiting, server errors and transport failures are; 404s, oversized
// pages and other client errors are not.
func retryable(err error) bool {
	var se *statusError
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, errTooLarge):
		return false
	case errors.As(err, &se):
		return se.code == http.StatusTooManyRequests || se.code >= 500
	default:
		return true
	}
}

var errTooLarge = errors.New("wiki: page too large")

func (c *Client) get(ctx context.Context, u string) ([]byte, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, -1, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", "text/html")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, -1, err
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, 0, fmt.Errorf("%s: %w", u, ErrNotFound)
	case resp.StatusCode != http.StatusOK:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil, parseRetryAfter(resp.Header.Get("Retry-After")), &statusError{url: u, code: resp.StatusCode}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPageBytes+1))
	if err != nil {
		return nil, -1, err
	}
	if len(body) > maxPageBytes {
		return nil, 0, fmt.Errorf("%s: exceeds %d bytes: %w", u, maxPageBytes, errTooLarge)
	}
	return body, 0, nil
}

// parseRetryAfter decodes a Retry-After header (seconds or HTTP date). It
// returns -1 when the header is absent or malformed.
func parseRetryAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return -1
	}
	if secs, err := strconv.Atoi(v); err == nil && secs >= 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return max(time.Until(t), 0)
	}
	return -1
}

var revisionPattern = regexp.MustCompile(`"wgRevisionId":\s*(\d+)`)

// RevisionID extracts the article revision embedded in a rendered page, or 0.
func RevisionID(html []byte) int64 {
	m := revisionPattern.FindSubmatch(html)
	if m == nil {
		return 0
	}
	id, _ := strconv.ParseInt(string(m[1]), 10, 64)
	return id
}
