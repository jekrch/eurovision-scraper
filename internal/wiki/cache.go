package wiki

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Cache stores fetched pages on disk as <key>.html.gz plus <key>.json
// metadata. Writes are atomic so an interrupted run never leaves a corrupt
// entry behind.
type Cache struct {
	Dir string
}

// NewCache returns a cache rooted at dir, creating it if necessary.
func NewCache(dir string) (*Cache, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create cache dir: %w", err)
	}
	return &Cache{Dir: dir}, nil
}

var unsafeChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func (c *Cache) key(title string) string {
	return unsafeChars.ReplaceAllString(strings.ReplaceAll(title, " ", "_"), "_")
}

// Get returns the cached page or an error wrapping ErrNotCached.
func (c *Cache) Get(title string) (*Page, error) {
	base := filepath.Join(c.Dir, c.key(title))
	meta, err := os.ReadFile(base + ".json")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", title, ErrNotCached)
	}
	if err != nil {
		return nil, err
	}
	var p Page
	if err := json.Unmarshal(meta, &p); err != nil {
		return nil, fmt.Errorf("decode cache metadata: %w", err)
	}
	f, err := os.Open(base + ".html.gz")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", title, ErrNotCached)
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("decode cached page: %w", err)
	}
	if p.HTML, err = io.ReadAll(zr); err != nil {
		return nil, fmt.Errorf("decode cached page: %w", err)
	}
	p.FromCache = true
	return &p, nil
}

// Put stores a page.
func (c *Cache) Put(p *Page) error {
	base := filepath.Join(c.Dir, c.key(p.Title))
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if _, err := zw.Write(p.HTML); err != nil {
		return err
	}
	if err := zw.Close(); err != nil {
		return err
	}
	meta, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	// Write the body first: Get treats a missing .json as a cache miss.
	if err := writeAtomic(base+".html.gz", buf.Bytes()); err != nil {
		return err
	}
	return writeAtomic(base+".json", meta)
}

func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
