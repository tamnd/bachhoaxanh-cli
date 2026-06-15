package bachhoaxanh

import (
	"testing"

	"github.com/tamnd/any-cli/kit"
)

func TestDomainInfo(t *testing.T) {
	info := Domain{}.Info()
	if info.Scheme != "bachhoaxanh" {
		t.Errorf("Scheme = %q, want bachhoaxanh", info.Scheme)
	}
	if len(info.Hosts) == 0 || info.Hosts[0] != Host {
		t.Errorf("Hosts = %v, want [%s]", info.Hosts, Host)
	}
	if info.Identity.Binary != "bachhoaxanh" {
		t.Errorf("Identity.Binary = %q, want bachhoaxanh", info.Identity.Binary)
	}
}

func TestClassify(t *testing.T) {
	cases := []struct{ in, typ, id string }{
		{"rau-cu-qua/khoai-tay-500g", "product", "rau-cu-qua/khoai-tay-500g"},
		{"thit-ca/uc-thit-bo-mi-luot", "product", "thit-ca/uc-thit-bo-mi-luot"},
		{"https://" + Host + "/banh-kem/banh-mi-sandwich", "product", "banh-kem/banh-mi-sandwich"},
	}
	for _, tc := range cases {
		typ, id, err := Domain{}.Classify(tc.in)
		if err != nil || typ != tc.typ || id != tc.id {
			t.Errorf("Classify(%q) = (%q, %q, %v), want (%q, %q, nil)",
				tc.in, typ, id, err, tc.typ, tc.id)
		}
	}
}

func TestLocate(t *testing.T) {
	got, err := Domain{}.Locate("product", "rau-cu-qua/khoai-tay-500g")
	want := baseURL + "/rau-cu-qua/khoai-tay-500g"
	if err != nil || got != want {
		t.Errorf("Locate = (%q, %v), want (%q, nil)", got, err, want)
	}
}

func TestLocateUnknownType(t *testing.T) {
	_, err := Domain{}.Locate("unknown", "x")
	if err == nil {
		t.Error("expected error for unknown type, got nil")
	}
}

func TestHostWiring(t *testing.T) {
	h, err := kit.Open()
	if err != nil {
		t.Fatal(err)
	}

	p := &Product{
		Path:  "rau-cu-qua/khoai-tay-500g",
		URL:   baseURL + "/rau-cu-qua/khoai-tay-500g",
		Name:  "Khoai tây 500g",
		Price: 25000,
	}
	u, err := h.Mint(p)
	if err != nil {
		t.Fatalf("Mint: %v", err)
	}
	want := "bachhoaxanh://product/rau-cu-qua/khoai-tay-500g"
	if u.String() != want {
		t.Errorf("Mint = %q, want %q", u.String(), want)
	}

	got, err := h.ResolveOn("bachhoaxanh", "thit-ca/uc-thit-bo-mi-luot")
	if err != nil || got.String() != "bachhoaxanh://product/thit-ca/uc-thit-bo-mi-luot" {
		t.Errorf("ResolveOn = (%q, %v), want bachhoaxanh://product/thit-ca/uc-thit-bo-mi-luot", got.String(), err)
	}
}
