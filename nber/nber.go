// Package nber is the library behind the nber command: the HTTP client,
// request shaping, and the typed data models for NBER working papers.
//
// It uses the NBER listing and search API at www.nber.org to retrieve
// working paper metadata. No API key is required.
package nber

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	listingBase = "https://www.nber.org/api/v1/working_page_listing/contentType/working_paper/_/_/search"
)

// DefaultUserAgent identifies the client to NBER.
const DefaultUserAgent = "nber/dev (+https://github.com/tamnd/nber-cli)"

// Config holds constructor parameters.
type Config struct {
	BaseURL   string
	UserAgent string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
}

// DefaultConfig returns sensible defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   "https://www.nber.org",
		UserAgent: DefaultUserAgent,
		Rate:      200 * time.Millisecond,
		Retries:   3,
		Timeout:   30 * time.Second,
	}
}

// Client talks to the NBER API over HTTP.
type Client struct {
	httpClient *http.Client
	userAgent  string
	rate       time.Duration
	retries    int
	baseURL    string
	last       time.Time
}

// NewClient returns a Client with the given config.
func NewClient(cfg Config) *Client {
	base := cfg.BaseURL
	if base == "" {
		base = "https://www.nber.org"
	}
	return &Client{
		httpClient: &http.Client{Timeout: cfg.Timeout},
		userAgent:  cfg.UserAgent,
		rate:       cfg.Rate,
		retries:    cfg.Retries,
		baseURL:    strings.TrimRight(base, "/"),
	}
}

// Latest returns the most recent working papers, up to limit.
func (c *Client) Latest(ctx context.Context, limit int) ([]Paper, error) {
	return c.listPapers(ctx, "", limit)
}

// Search returns working papers matching query, up to limit.
func (c *Client) Search(ctx context.Context, query string, limit int) ([]Paper, error) {
	return c.listPapers(ctx, query, limit)
}

// Paper fetches a single paper by number (e.g. "w33100").
// It parses the paper's HTML page for metadata not available in the list API.
func (c *Client) Paper(ctx context.Context, number string) (Paper, error) {
	if !strings.HasPrefix(number, "w") {
		number = "w" + number
	}
	rawURL := c.baseURL + "/papers/" + number
	body, err := c.get(ctx, rawURL)
	if err != nil {
		return Paper{}, err
	}
	return parsePaperHTML(string(body), number, rawURL), nil
}

func (c *Client) listingURL(query string, page, perPage int) string {
	base := c.baseURL + "/api/v1/working_page_listing/contentType/working_paper/_/_/search"
	params := url.Values{}
	params.Set("page", strconv.Itoa(page))
	params.Set("perPage", strconv.Itoa(perPage))
	params.Set("sortBy", "public_date")
	if query != "" {
		params.Set("q", query)
	}
	return base + "?" + params.Encode()
}

func (c *Client) listPapers(ctx context.Context, query string, limit int) ([]Paper, error) {
	if limit <= 0 {
		limit = 10
	}
	perPage := limit
	if perPage > 100 {
		perPage = 100
	}

	rawURL := c.listingURL(query, 1, perPage)
	body, err := c.get(ctx, rawURL)
	if err != nil {
		return nil, err
	}

	var result APIResult
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("decode: %w", err)
	}

	papers := make([]Paper, 0, len(result.Results))
	for _, ap := range result.Results {
		papers = append(papers, apiPaperToPaper(c.baseURL, ap))
		if len(papers) >= limit {
			break
		}
	}
	return papers, nil
}

// get fetches a URL with pacing and retries.
func (c *Client) get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, rawURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", rawURL, lastErr)
}

func (c *Client) do(ctx context.Context, rawURL string) ([]byte, bool, error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json, text/html")
	req.Header.Set("X-Requested-With", "XMLHttpRequest")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

func (c *Client) pace() {
	if c.rate <= 0 {
		return
	}
	if wait := c.rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// parsePaperHTML extracts paper metadata from NBER's HTML page.
func parsePaperHTML(html, number, pageURL string) Paper {
	title := metaContent(html, "citation_title")
	authors := strings.Join(metaContents(html, "citation_author"), "; ")
	date := metaContent(html, "citation_publication_date")
	// parse date from "2024/11/04" to "2024-11"
	if len(date) >= 7 {
		date = strings.ReplaceAll(date[:7], "/", "-")
	}

	abstract := extractAbstract(html)
	if len([]rune(abstract)) > 200 {
		rs := []rune(abstract)
		abstract = string(rs[:199]) + "…"
	}

	jel := extractJEL(html)

	return Paper{
		Number:   number,
		Title:    title,
		Authors:  authors,
		Abstract: abstract,
		Date:     date,
		URL:      pageURL,
		JEL:      jel,
	}
}

var metaContentRe = regexp.MustCompile(`<meta[^>]+name="([^"]+)"[^>]+content="([^"]*)"`)

func metaContent(html, name string) string {
	for _, m := range metaContentRe.FindAllStringSubmatch(html, -1) {
		if m[1] == name {
			return m[2]
		}
	}
	return ""
}

func metaContents(html, name string) []string {
	var out []string
	for _, m := range metaContentRe.FindAllStringSubmatch(html, -1) {
		if m[1] == name {
			out = append(out, m[2])
		}
	}
	return out
}

func extractAbstract(html string) string {
	// The abstract is in a <p> tag inside page-header__intro-inner
	idx := strings.Index(html, "page-header__intro-inner")
	if idx < 0 {
		return ""
	}
	section := html[idx:]
	start := strings.Index(section, "<p>")
	if start < 0 {
		return ""
	}
	end := strings.Index(section[start:], "</p>")
	if end < 0 {
		return ""
	}
	raw := section[start+3 : start+end]
	return strings.TrimSpace(stripTags(raw))
}

func extractJEL(html string) string {
	// Look for JEL classification codes like A01, B12, etc.
	// They appear in the paper page in various forms
	jelRe := regexp.MustCompile(`(?i)jel[^:]*:?\s*([A-Z]\d+(?:[,;]\s*[A-Z]\d+)*)`)
	if m := jelRe.FindStringSubmatch(html); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func stripTags(s string) string {
	var b strings.Builder
	inTag := false
	for _, r := range s {
		switch {
		case r == '<':
			inTag = true
		case r == '>':
			inTag = false
		case !inTag:
			b.WriteRune(r)
		}
	}
	out := b.String()
	out = strings.ReplaceAll(out, "&amp;", "&")
	out = strings.ReplaceAll(out, "&lt;", "<")
	out = strings.ReplaceAll(out, "&gt;", ">")
	out = strings.ReplaceAll(out, "&quot;", `"`)
	out = strings.ReplaceAll(out, "&#39;", "'")
	out = strings.ReplaceAll(out, "&apos;", "'")
	out = strings.TrimSpace(out)
	return out
}
