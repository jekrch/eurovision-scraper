// Command mkfixtures turns cached Wikipedia articles into small test
// fixtures for the parser: the article body is kept, but navigation,
// references, images, irrelevant sections and most attributes are stripped,
// and the result is gzipped.
//
// Usage:
//
//	go run ./internal/tools/mkfixtures -cache-dir ~/.cache/eurovision-scraper -out internal/parser/testdata
package main

import (
	"bytes"
	"compress/gzip"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/net/html"

	"github.com/jekrch/eurovision-scraper/internal/wiki"
)

// Sections the parser never reads.
var dropSections = regexp.MustCompile(`(?i)^(broadcasts?|international broadcasts.*|notes.*|references|bibliography|external links|see also|official album|incidents.*|controvers.*|other awards|reception|marcel bezen.*|ogae|barbara dex.*|location|production.*|format|bidding phase|venue)$`)

var keepAttrs = map[string]bool{"class": true, "href": true, "title": true, "rowspan": true, "colspan": true, "scope": true, "id": true}

func main() {
	cacheDir := flag.String("cache-dir", "", "article cache populated by eurovision-scraper")
	out := flag.String("out", "internal/parser/testdata", "fixture directory")
	from := flag.Int("from", 1956, "first year")
	to := flag.Int("to", 2026, "last year")
	flag.Parse()
	if *cacheDir == "" {
		fmt.Fprintln(os.Stderr, "-cache-dir is required")
		os.Exit(2)
	}
	cache := &wiki.Cache{Dir: *cacheDir}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fail(err)
	}
	total := 0
	for y := *from; y <= *to; y++ {
		p, err := cache.Get(fmt.Sprintf("Eurovision Song Contest %d", y))
		if err != nil {
			fmt.Fprintf(os.Stderr, "%d: %v\n", y, err)
			continue
		}
		min, err := minimize(p)
		if err != nil {
			fail(fmt.Errorf("%d: %w", y, err))
		}
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		zw.Write(min)
		zw.Close()
		path := filepath.Join(*out, fmt.Sprintf("%d.html.gz", y))
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			fail(err)
		}
		total += buf.Len()
		fmt.Printf("%d: %d -> %d bytes\n", y, len(p.HTML), buf.Len())
	}
	fmt.Printf("total %d bytes\n", total)
}

func minimize(p *wiki.Page) ([]byte, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(p.HTML))
	if err != nil {
		return nil, err
	}
	body := doc.Find("#mw-content-text").First()
	if body.Length() == 0 {
		return nil, fmt.Errorf("no article body")
	}
	body.Find("script, noscript, img, figure, audio, video, .navbox, .reflist, .references, .mw-references-wrap, .hatnote, .shortdescription, .ambox, .sidebar, .mw-editsection, link, meta").Remove()
	body.Find("section").Each(func(_ int, s *goquery.Selection) {
		h := s.ChildrenFiltered(".mw-heading").Find("h2,h3,h4").First()
		if dropSections.MatchString(strings.TrimSpace(h.Text())) {
			s.Remove()
		}
	})
	// Keep inline styles only where they hide content, and only the
	// attributes the parser looks at.
	for _, n := range body.Nodes {
		stripAttrs(n)
	}
	inner, err := goquery.OuterHtml(body)
	if err != nil {
		return nil, err
	}
	// Collapse runs of whitespace between tags; a single space is kept
	// because it can be significant between inline elements.
	inner = regexp.MustCompile(`>\s+<`).ReplaceAllString(inner, "> <")
	return []byte(fmt.Sprintf("<!DOCTYPE html><html><head><title>%s</title><script>RLCONF={\"wgRevisionId\":%d};</script></head><body>%s</body></html>\n",
		html.EscapeString(p.Title), p.RevisionID, inner)), nil
}

func stripAttrs(n *html.Node) {
	if n.Type == html.ElementNode {
		kept := n.Attr[:0]
		for _, a := range n.Attr {
			switch {
			case a.Key == "style" && strings.Contains(strings.ReplaceAll(a.Val, " ", ""), "display:none"):
				kept = append(kept, a)
			case a.Key == "id" && !strings.HasPrefix(n.Data, "h") && n.Data != "div":
			case keepAttrs[a.Key]:
				kept = append(kept, a)
			}
		}
		n.Attr = kept
	}
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		stripAttrs(c)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
