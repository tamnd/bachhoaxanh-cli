// Package bachhoaxanh is the library behind the bachhoaxanh command line:
// the HTTP client, HTML scraping, and typed data models for Bách Hóa Xanh
// (www.bachhoaxanh.com), Vietnam's #1 grocery chain.
//
// Product detail pages embed JSON-LD Product schema for structured data.
// Category listings are scraped from HTML link tags.
// Product URLs follow the pattern: https://www.bachhoaxanh.com/{category}/{slug}.
package bachhoaxanh

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Host is the canonical site hostname.
const Host = "www.bachhoaxanh.com"

// baseURL is the site root.
const baseURL = "https://www.bachhoaxanh.com"

// DefaultUserAgent mimics a real browser.
const DefaultUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36"

// Config holds the tunable knobs for the HTTP client.
type Config struct {
	BaseURL   string
	Rate      time.Duration
	Retries   int
	Timeout   time.Duration
	UserAgent string
}

// DefaultConfig returns sensible production defaults.
func DefaultConfig() Config {
	return Config{
		BaseURL:   baseURL,
		Rate:      2 * time.Second,
		Retries:   3,
		Timeout:   30 * time.Second,
		UserAgent: DefaultUserAgent,
	}
}

// Client talks to the Bách Hóa Xanh website over HTTP.
type Client struct {
	cfg  Config
	http *http.Client
	last time.Time
}

// NewClient returns a Client from DefaultConfig.
func NewClient() *Client { return NewClientWithConfig(DefaultConfig()) }

// NewClientWithConfig returns a Client built from cfg.
func NewClientWithConfig(cfg Config) *Client {
	return &Client{cfg: cfg, http: &http.Client{Timeout: cfg.Timeout}}
}

// Get fetches rawURL and returns the body bytes, pacing and retrying on transient errors.
func (c *Client) Get(ctx context.Context, rawURL string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.cfg.Retries; attempt++ {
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
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	req.Header.Set("Accept", "text/html,application/json,*/*")
	req.Header.Set("Referer", baseURL+"/")

	resp, err := c.http.Do(req)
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

	b, err := io.ReadAll(resp.Body)
	return b, err != nil, err
}

func (c *Client) pace() {
	if c.cfg.Rate <= 0 {
		return
	}
	if wait := c.cfg.Rate - time.Since(c.last); wait > 0 {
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

// --- wire JSON-LD types ---

type wireJSONLD struct {
	Type    string           `json:"@type"`
	Name    string           `json:"name"`
	Desc    string           `json:"description"`
	Brand   wireJSONLDBrand  `json:"brand"`
	Offers  wireJSONLDOffer  `json:"offers"`
	Rating  wireJSONLDRating `json:"aggregateRating"`
}

type wireJSONLDBrand struct {
	Name string `json:"name"`
}

type wireJSONLDOffer struct {
	Price    string `json:"price"`
	HighPrice string `json:"highPrice"`
}

type wireJSONLDRating struct {
	Value       string `json:"ratingValue"`
	ReviewCount string `json:"reviewCount"`
}

// --- public types ---

// Product is one Bách Hóa Xanh product.
type Product struct {
	Path          string  `json:"path"            kit:"id" table:"path"`
	Name          string  `json:"name"                      table:"name"`
	URL           string  `json:"url,omitempty"             table:"url,url"`
	Price         float64 `json:"price"                     table:"price"`
	OriginalPrice float64 `json:"original_price,omitempty"  table:"orig_price"`
	Unit          string  `json:"unit,omitempty"            table:"unit"`
	WeightG       int     `json:"weight_g,omitempty"        table:"weight_g"`
	Brand         string  `json:"brand,omitempty"           table:"brand"`
	Origin        string  `json:"origin,omitempty"          table:"origin"`
	IsFresh       bool    `json:"is_fresh,omitempty"        table:"fresh"`
	IsOrganic     bool    `json:"is_organic,omitempty"      table:"organic"`
	Rating        float64 `json:"rating,omitempty"          table:"rating"`
	ReviewCount   int     `json:"review_count,omitempty"    table:"reviews"`
	FetchedAt     string  `json:"fetched_at,omitempty"      table:"fetched_at"`
}

// --- regexps ---

var jsonLdRE = regexp.MustCompile(`(?is)<script[^>]+type="application/ld\+json"[^>]*>([\s\S]*?)</script>`)
var productLinkRE = regexp.MustCompile(`href="(?:https://www\.bachhoaxanh\.com)?/([a-z0-9-]+/[a-z0-9][a-z0-9-]+)"`)
var weightRE = regexp.MustCompile(`(\d+)\s*(kg|g)\b`)
var originRE = regexp.MustCompile(`Xuất xứ:\s*([^\n<]+)`)

// --- client methods ---

// GetProduct fetches a product detail page by its two-segment path.
func (c *Client) GetProduct(ctx context.Context, path string) (*Product, error) {
	base := c.cfg.BaseURL
	if base == "" {
		base = baseURL
	}
	path = strings.Trim(path, "/")
	pageURL := base + "/" + path
	body, err := c.Get(ctx, pageURL)
	if err != nil {
		return nil, fmt.Errorf("product %s: %w", path, err)
	}
	p := parseProductPage(body, path, base)
	if p == nil {
		return &Product{Path: path, URL: pageURL, FetchedAt: time.Now().UTC().Format(time.RFC3339)}, nil
	}
	return p, nil
}

// ListProducts fetches products from a category listing page via HTML link scraping.
func (c *Client) ListProducts(ctx context.Context, categorySlug string, page, limit int) ([]*Product, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	base := c.cfg.BaseURL
	if base == "" {
		base = baseURL
	}
	listURL := base + "/" + categorySlug + "?page=" + strconv.Itoa(page)
	body, err := c.Get(ctx, listURL)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", categorySlug, err)
	}
	return parseListingPage(body, categorySlug, limit, base), nil
}

// --- parsers ---

func parseProductPage(body []byte, path, base string) *Product {
	html := string(body)
	now := time.Now().UTC().Format(time.RFC3339)

	for _, m := range jsonLdRE.FindAllStringSubmatch(html, -1) {
		if len(m) < 2 {
			continue
		}
		var ld wireJSONLD
		if err := json.Unmarshal([]byte(m[1]), &ld); err != nil {
			continue
		}
		if ld.Type != "Product" {
			continue
		}
		price, _ := strconv.ParseFloat(strings.ReplaceAll(ld.Offers.Price, ",", ""), 64)
		originalPrice, _ := strconv.ParseFloat(strings.ReplaceAll(ld.Offers.HighPrice, ",", ""), 64)
		rating, _ := strconv.ParseFloat(ld.Rating.Value, 64)
		reviewCount, _ := strconv.Atoi(ld.Rating.ReviewCount)

		// IsFresh: path contains fresh food keywords
		isFresh := strings.Contains(path, "thit") ||
			strings.Contains(path, "ca-") ||
			strings.Contains(path, "rau") ||
			strings.Contains(path, "trai-cay")

		// IsOrganic: html contains Vietnamese/English organic label
		isOrganic := strings.Contains(html, "Hữu cơ") || strings.Contains(html, "Organic")

		// WeightG: from product name
		weightG := 0
		if wm := weightRE.FindStringSubmatch(ld.Name); len(wm) == 3 {
			val, _ := strconv.Atoi(wm[1])
			if wm[2] == "kg" {
				val *= 1000
			}
			weightG = val
		}

		// Origin: from "Xuất xứ:" pattern
		origin := ""
		if om := originRE.FindStringSubmatch(html); len(om) == 2 {
			origin = strings.TrimSpace(om[1])
		}

		return &Product{
			Path:          path,
			Name:          ld.Name,
			URL:           base + "/" + path,
			Price:         price,
			OriginalPrice: originalPrice,
			Brand:         ld.Brand.Name,
			IsFresh:       isFresh,
			IsOrganic:     isOrganic,
			WeightG:       weightG,
			Origin:        origin,
			Rating:        rating,
			ReviewCount:   reviewCount,
			FetchedAt:     now,
		}
	}
	return nil
}

func parseListingPage(body []byte, categorySlug string, limit int, base string) []*Product {
	html := string(body)
	now := time.Now().UTC().Format(time.RFC3339)
	seen := map[string]bool{}
	var out []*Product

	for _, m := range productLinkRE.FindAllStringSubmatch(html, -1) {
		if len(m) < 2 {
			continue
		}
		path := m[1]
		// Filter for categorySlug prefix
		if !strings.HasPrefix(path, categorySlug+"/") {
			continue
		}
		// Dedup
		if seen[path] {
			continue
		}
		seen[path] = true

		out = append(out, &Product{
			Path:      path,
			URL:       base + "/" + path,
			FetchedAt: now,
		})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// extractPath strips scheme+host and query string from a Bách Hóa Xanh URL.
func extractPath(rawURL string) string {
	rawURL = strings.TrimSpace(rawURL)
	if idx := strings.Index(rawURL, "bachhoaxanh.com/"); idx >= 0 {
		rawURL = rawURL[idx+len("bachhoaxanh.com/"):]
	}
	if idx := strings.Index(rawURL, "?"); idx >= 0 {
		rawURL = rawURL[:idx]
	}
	return strings.Trim(rawURL, "/")
}
