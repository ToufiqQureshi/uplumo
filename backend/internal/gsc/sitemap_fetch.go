package gsc

import (
	"bufio"
	"compress/gzip"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	// maxIndexURLs and maxIndexSitemaps bound one indexing read, so a site
	// with a huge sitemap cannot make us fetch or hold the whole thing.
	maxIndexURLs     = 5000
	maxIndexSitemaps = 20
	// maxSitemapBytes caps one sitemap file after decompression (the
	// sitemap protocol allows 50 MB; the cap keeps one read small).
	maxSitemapBytes     = 10 << 20
	sitemapFetchTimeout = 10 * time.Second
	maxSitemapRedirects = 3
)

var errSitemapTooLarge = errors.New("sitemap file is too large")

// SitemapRead says how one sitemap file went.
type SitemapRead struct {
	Path     string `json:"path"`
	URLCount int    `json:"urlCount"`
	// Error is a short plain reason when the file could not be read.
	Error string `json:"error,omitempty"`
}

type fetchedSitemaps struct {
	URLs              []string
	Read              []SitemapRead
	SitemapsTruncated bool
	URLsTruncated     bool
}

// sitemapFetcher reads the customer's own sitemap files. The HTTP client must
// refuse private addresses (audit.Guard's client does) and not follow
// redirects on its own: every hop is checked here against the property.
type sitemapFetcher struct {
	http  *http.Client
	match propertyMatcher
}

// fetch walks the given sitemap files, and the files a sitemap index lists one
// level down or more, until it has maxIndexSitemaps files or maxIndexURLs
// addresses. Files and addresses outside the property are skipped.
func (f sitemapFetcher) fetch(ctx context.Context, roots []string) fetchedSitemaps {
	out := fetchedSitemaps{URLs: []string{}, Read: []SitemapRead{}}
	queue := append([]string(nil), roots...)
	seenFiles := map[string]bool{}
	seenURLs := map[string]bool{}
	for len(queue) > 0 {
		path := queue[0]
		queue = queue[1:]
		if seenFiles[path] {
			continue
		}
		seenFiles[path] = true
		if !f.match.OnHost(path) {
			out.Read = append(out.Read, SitemapRead{Path: path, Error: "Not on this property's website"})
			continue
		}
		if len(seenFiles) > maxIndexSitemaps || ctx.Err() != nil {
			out.SitemapsTruncated = true
			break
		}
		read := SitemapRead{Path: path}
		kind, locs, cut, err := f.get(ctx, path, maxIndexURLs+1)
		if err != nil {
			read.Error = sitemapReadReason(err)
			out.Read = append(out.Read, read)
			continue
		}
		// The file had more entries than we read: pages may be missing.
		if cut {
			if kind == "sitemapindex" {
				out.SitemapsTruncated = true
			} else {
				out.URLsTruncated = true
			}
		}
		for _, loc := range locs {
			if kind == "sitemapindex" {
				queue = append(queue, loc)
				read.URLCount++
				continue
			}
			if !f.match.Covers(loc) {
				continue
			}
			key := joinKey(loc)
			if seenURLs[key] {
				continue
			}
			if len(out.URLs) >= maxIndexURLs {
				out.URLsTruncated = true
				break
			}
			seenURLs[key] = true
			out.URLs = append(out.URLs, loc)
			read.URLCount++
		}
		out.Read = append(out.Read, read)
		if out.URLsTruncated {
			break
		}
	}
	return out
}

func sitemapReadReason(err error) string {
	switch {
	case errors.Is(err, errSitemapTooLarge):
		return "File is too large to read here"
	case errors.Is(err, context.DeadlineExceeded):
		return "Your website took too long to answer"
	default:
		var status statusError
		if errors.As(err, &status) {
			return fmt.Sprintf("Your website answered %d", int(status))
		}
		return "Could not read this file as a sitemap"
	}
}

type statusError int

func (e statusError) Error() string { return fmt.Sprintf("sitemap answered %d", int(e)) }

// get downloads one sitemap file and returns its kind ("urlset" or
// "sitemapindex"), its <loc> values (at most limit of them) and whether the
// file had more.
func (f sitemapFetcher) get(ctx context.Context, raw string, limit int) (string, []string, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, sitemapFetchTimeout)
	defer cancel()
	current := raw
	for hop := 0; ; hop++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, current, nil)
		if err != nil {
			return "", nil, false, fmt.Errorf("build sitemap request: %w", err)
		}
		req.Header.Set("Accept", "application/xml, text/xml, */*;q=0.5")
		req.Header.Set("User-Agent", "Uplumo-Sitemap-Check/1.0")
		resp, err := f.http.Do(req)
		if err != nil {
			return "", nil, false, fmt.Errorf("fetch sitemap: %w", err)
		}
		if resp.StatusCode >= 300 && resp.StatusCode < 400 {
			location := resp.Header.Get("Location")
			_ = resp.Body.Close()
			if hop >= maxSitemapRedirects {
				return "", nil, false, statusError(resp.StatusCode)
			}
			next, err := url.Parse(current)
			if err != nil {
				return "", nil, false, fmt.Errorf("parse sitemap url: %w", err)
			}
			target, err := next.Parse(location)
			if err != nil || !f.match.OnHost(target.String()) {
				return "", nil, false, statusError(resp.StatusCode)
			}
			current = target.String()
			continue
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			return "", nil, false, statusError(resp.StatusCode)
		}
		kind, locs, cut, err := parseSitemap(resp.Body, limit)
		_ = resp.Body.Close()
		return kind, locs, cut, err
	}
}

// capReader fails with errSitemapTooLarge once more than n bytes were read.
type capReader struct {
	r io.Reader
	n int64
}

func (c *capReader) Read(p []byte) (int, error) {
	if c.n <= 0 {
		return 0, errSitemapTooLarge
	}
	if int64(len(p)) > c.n {
		p = p[:c.n]
	}
	read, err := c.r.Read(p)
	c.n -= int64(read)
	return read, err
}

// parseSitemap reads a sitemap or sitemap index, gzip or plain, at most
// maxSitemapBytes after decompression. Only <loc> directly under <url> or
// <sitemap> counts, so image and video extensions are not mistaken for pages.
func parseSitemap(body io.Reader, limit int) (string, []string, bool, error) {
	buffered := bufio.NewReader(&capReader{r: body, n: maxSitemapBytes + 1})
	var reader io.Reader = buffered
	if magic, err := buffered.Peek(2); err == nil && magic[0] == 0x1f && magic[1] == 0x8b {
		zipped, err := gzip.NewReader(buffered)
		if err != nil {
			return "", nil, false, fmt.Errorf("open gzip sitemap: %w", err)
		}
		defer func() { _ = zipped.Close() }()
		reader = &capReader{r: zipped, n: maxSitemapBytes + 1}
	}
	decoder := xml.NewDecoder(reader)
	kind := ""
	locs := []string{}
	cut := false
	var stack []string
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if errors.Is(err, errSitemapTooLarge) {
				return "", nil, false, errSitemapTooLarge
			}
			return "", nil, false, fmt.Errorf("read sitemap xml: %w", err)
		}
		switch element := token.(type) {
		case xml.StartElement:
			name := element.Name.Local
			if kind == "" {
				if name != "urlset" && name != "sitemapindex" {
					return "", nil, false, errors.New("not a sitemap")
				}
				kind = name
			}
			if name == "loc" && len(stack) > 0 && (stack[len(stack)-1] == "url" || stack[len(stack)-1] == "sitemap") {
				var value string
				if err := decoder.DecodeElement(&value, &element); err != nil {
					return "", nil, false, fmt.Errorf("read sitemap loc: %w", err)
				}
				if value = strings.TrimSpace(value); value != "" {
					if len(locs) < limit {
						locs = append(locs, value)
					} else {
						cut = true
					}
				}
				continue
			}
			stack = append(stack, name)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		}
	}
	if kind == "" {
		return "", nil, false, errors.New("not a sitemap")
	}
	return kind, locs, cut, nil
}
