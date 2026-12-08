package config

import "testing"

func TestGlob(t *testing.T) {
	c := &Config{
		Ignore:   []string{"vendor/**", "dist", "**/*.generated.ts", "src/**/fixtures"},
		Critical: []string{"src/payments/**", "**/auth/*.go"},
	}
	if err := c.compile(); err != nil {
		t.Fatal(err)
	}

	ignoreCases := map[string]bool{
		"vendor/a/b.go":            true,
		"vendorx/a.go":             false,
		"dist/bundle.js":           true,
		"dist":                     true,
		"src/foo.generated.ts":     true,
		"src/deep/x.generated.ts":  true,
		"src/foo.ts":               false,
		"src/a/b/fixtures/x.json":  true,
		"src/fixtures2/x.json":     false,
	}
	for p, want := range ignoreCases {
		if got := c.Ignored(p); got != want {
			t.Errorf("Ignored(%q) = %v, want %v", p, got, want)
		}
	}

	criticalCases := map[string]bool{
		"src/payments/checkout.go": true,
		"src/payments":             true,
		"src/auth/login.go":        true,
		"src/auth/deep/login.go":   false,
		"src/other/login.go":       false,
	}
	for p, want := range criticalCases {
		if got := c.IsCritical(p); got != want {
			t.Errorf("IsCritical(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestEmptyConfig(t *testing.T) {
	c := &Config{}
	if err := c.compile(); err != nil {
		t.Fatal(err)
	}
	if c.Ignored("anything") || c.IsCritical("anything") {
		t.Fatal("empty config should match nothing")
	}
}
