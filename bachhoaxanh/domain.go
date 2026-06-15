package bachhoaxanh

import (
	"context"
	"strings"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

func init() { kit.Register(Domain{}) }

// Domain is the Bách Hóa Xanh kit driver.
type Domain struct{}

func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "bachhoaxanh",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "bachhoaxanh",
			Short:  "A command line for Bách Hóa Xanh.",
			Long: `A command line for Bách Hóa Xanh (bachhoaxanh.com).

Fetches product details and category listings from Vietnam's
#1 online grocery chain (MWG subsidiary).
No API key required.`,
			Site: "https://" + Host,
			Repo: "https://github.com/tamnd/bachhoaxanh-cli",
		},
	}
}

func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{Name: "product", Group: "product", Single: true,
		URIType: "product", Resolver: true, Summary: "Fetch a product by path or URL",
		Args: []kit.Arg{{Name: "ref", Help: "product path (category/slug) or URL"}}}, getProduct)

	kit.Handle(app, kit.OpMeta{Name: "products", Group: "product", List: true,
		URIType: "product", Summary: "List products from a category",
		Args: []kit.Arg{{Name: "category", Help: "category slug (e.g. rau-cu-qua)"}}}, listProducts)
}

func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := NewClientWithConfig(DefaultConfig())
	if cfg.UserAgent != "" {
		c.cfg.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.cfg.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.cfg.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.cfg.Timeout = cfg.Timeout
		c.http.Timeout = cfg.Timeout
	}
	return c, nil
}

// --- inputs ---

type productRef struct {
	Ref    string  `kit:"arg" help:"product path or URL"`
	Client *Client `kit:"inject"`
}

type productsIn struct {
	Category string  `kit:"arg" help:"category slug (e.g. rau-cu-qua)"`
	Limit    int     `kit:"flag,inherit" help:"max results"`
	Client   *Client `kit:"inject"`
}

// --- handlers ---

func getProduct(ctx context.Context, in productRef, emit func(*Product) error) error {
	path := productPath(in.Ref)
	if path == "" {
		return errs.Usage("unrecognized Bách Hóa Xanh product reference: %q", in.Ref)
	}
	p, err := in.Client.GetProduct(ctx, path)
	if err != nil {
		return err
	}
	return emit(p)
}

func listProducts(ctx context.Context, in productsIn, emit func(*Product) error) error {
	products, err := in.Client.ListProducts(ctx, in.Category, 1, in.Limit)
	if err != nil {
		return err
	}
	for _, p := range products {
		if err := emit(p); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver ---

func (Domain) Classify(input string) (uriType, id string, err error) {
	path := productPath(input)
	if path != "" {
		return "product", path, nil
	}
	return "", "", errs.Usage("unrecognized Bách Hóa Xanh reference: %q", input)
}

func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "product":
		return baseURL + "/" + strings.Trim(id, "/"), nil
	default:
		return "", errs.Usage("bachhoaxanh has no resource type %q", uriType)
	}
}

// productPath normalises any user input into a canonical path.
func productPath(input string) string {
	input = strings.TrimSpace(input)
	if input == "" {
		return ""
	}
	if strings.Contains(input, "bachhoaxanh.com") || strings.HasPrefix(input, "http") {
		return extractPath(input)
	}
	path := strings.Trim(input, "/")
	if path != "" && !strings.Contains(path, " ") {
		return path
	}
	return ""
}
