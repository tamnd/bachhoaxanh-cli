package bachhoaxanh

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func newTestClient(srv *httptest.Server) *Client {
	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 0
	return NewClientWithConfig(cfg)
}

func sampleProductPageHTML(name, brand, origin string, price float64, isFresh, isOrganic bool) string {
	ld, _ := json.Marshal(map[string]any{
		"@type": "Product",
		"name":  name,
		"brand": map[string]string{"name": brand},
		"offers": map[string]any{
			"price":     fmt.Sprintf("%.0f", price),
			"highPrice": fmt.Sprintf("%.0f", price*1.2),
		},
		"aggregateRating": map[string]string{
			"ratingValue": "4.3",
			"reviewCount": "234",
		},
	})
	body := `<!DOCTYPE html><html><head>
<script type="application/ld+json">` + string(ld) + `</script>
</head><body><h1>` + name + `</h1>`
	if origin != "" {
		body += `<p>Xuất xứ: ` + origin + `</p>`
	}
	if isOrganic {
		body += `<span>Hữu cơ</span>`
	}
	body += `</body></html>`
	return body
}

func sampleListingPageHTML(categorySlug string, slugs []string) string {
	body := `<!DOCTYPE html><html><body>`
	for _, slug := range slugs {
		body += fmt.Sprintf(`<a href="/%s/%s">%s</a>`, categorySlug, slug, slug)
	}
	body += `</body></html>`
	return body
}

func TestGet(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Error("request carried no User-Agent")
		}
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "ok" {
		t.Errorf("body = %q, want ok", body)
	}
}

func TestGetRetriesOn503(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if hits < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("recovered"))
	}))
	defer srv.Close()

	cfg := DefaultConfig()
	cfg.BaseURL = srv.URL
	cfg.Rate = 0
	cfg.Retries = 5
	c := NewClientWithConfig(cfg)

	start := time.Now()
	body, err := c.Get(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "recovered" {
		t.Errorf("body = %q after retries", body)
	}
	if hits != 3 {
		t.Errorf("server saw %d hits, want 3", hits)
	}
	if time.Since(start) < 500*time.Millisecond {
		t.Error("retries did not back off")
	}
}

func TestGetProduct(t *testing.T) {
	html := sampleProductPageHTML("Rau muống 500g", "Rau sạch ABC", "Việt Nam", 15000, false, true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(html))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	p, err := c.GetProduct(context.Background(), "rau-cu-qua/rau-muong-500g")
	if err != nil {
		t.Fatal(err)
	}
	if p.Path != "rau-cu-qua/rau-muong-500g" {
		t.Errorf("Path = %q", p.Path)
	}
	if p.Name != "Rau muống 500g" {
		t.Errorf("Name = %q", p.Name)
	}
	if p.Brand != "Rau sạch ABC" {
		t.Errorf("Brand = %q", p.Brand)
	}
	if p.Rating != 4.3 {
		t.Errorf("Rating = %v, want 4.3", p.Rating)
	}
	if p.ReviewCount != 234 {
		t.Errorf("ReviewCount = %d, want 234", p.ReviewCount)
	}
	if !p.IsOrganic {
		t.Error("IsOrganic should be true")
	}
	if p.Origin != "Việt Nam" {
		t.Errorf("Origin = %q, want Việt Nam", p.Origin)
	}
}

func TestListProducts(t *testing.T) {
	html := sampleListingPageHTML("rau-cu-qua", []string{"rau-muong-500g", "khoai-tay-1kg", "ca-rot-300g"})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(html))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	products, err := c.ListProducts(context.Background(), "rau-cu-qua", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 3 {
		t.Fatalf("got %d products, want 3", len(products))
	}
	if products[0].Path != "rau-cu-qua/rau-muong-500g" {
		t.Errorf("products[0].Path = %q", products[0].Path)
	}
}

func TestListProductsDeduplicates(t *testing.T) {
	html := `<html><body>` +
		`<a href="/rau-cu-qua/khoai-tay-500g">first</a>` +
		`<a href="/rau-cu-qua/khoai-tay-500g">duplicate</a>` +
		`<a href="/rau-cu-qua/ca-rot-300g">other</a>` +
		`</body></html>`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(html))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	products, err := c.ListProducts(context.Background(), "rau-cu-qua", 1, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 2 {
		t.Errorf("got %d products, want 2 (deduplicated)", len(products))
	}
}

func TestListProductsLimit(t *testing.T) {
	html := sampleListingPageHTML("rau-cu-qua", []string{
		"rau-muong-500g", "khoai-tay-1kg", "ca-rot-300g",
		"ca-chua-500g", "hanh-la-200g",
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(html))
	}))
	defer srv.Close()

	c := newTestClient(srv)
	products, err := c.ListProducts(context.Background(), "rau-cu-qua", 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(products) != 3 {
		t.Errorf("got %d products, want 3 (limit respected)", len(products))
	}
}

func TestExtractPath(t *testing.T) {
	cases := []struct{ in, want string }{
		{"https://www.bachhoaxanh.com/rau-cu-qua/khoai-tay-500g", "rau-cu-qua/khoai-tay-500g"},
		{"https://www.bachhoaxanh.com/thit-ca/uc-thit-bo", "thit-ca/uc-thit-bo"},
		{"rau-cu-qua/khoai-tay-500g", "rau-cu-qua/khoai-tay-500g"},
		{"https://www.bachhoaxanh.com/rau-cu-qua/khoai-tay-500g?ref=xyz", "rau-cu-qua/khoai-tay-500g"},
		{"", ""},
	}
	for _, tc := range cases {
		got := extractPath(tc.in)
		if got != tc.want {
			t.Errorf("extractPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseProductPageNoJSONLD(t *testing.T) {
	html := `<html><body><h1>No JSON-LD here</h1></body></html>`
	p := parseProductPage([]byte(html), "rau-cu-qua/some-product", "https://www.bachhoaxanh.com")
	if p != nil {
		t.Errorf("expected nil for page without JSON-LD, got %+v", p)
	}
}
