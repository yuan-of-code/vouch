package config

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func TestGlob(t *testing.T) {
	c := &Config{
		Ignore:   []string{"vendor/**", "dist", "**/*.generated.ts", "src/**/fixtures"},
		Critical: []string{"src/payments/**", "**/auth/*.go"},
	}
	if err := c.compile(); err != nil {
		t.Fatal(err)
	}

	ignoreCases := map[string]bool{
		"vendor/a/b.go":           true,
		"vendorx/a.go":            false,
		"dist/bundle.js":          true,
		"dist":                    true,
		"src/foo.generated.ts":    true,
		"src/deep/x.generated.ts": true,
		"src/foo.ts":              false,
		"src/a/b/fixtures/x.json": true,
		"src/fixtures2/x.json":    false,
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

func TestThresholdsYAML(t *testing.T) {
	var c Config
	raw := "thresholds:\n  total: 40\n  critical: 0\n"
	if err := yaml.Unmarshal([]byte(raw), &c); err != nil {
		t.Fatal(err)
	}
	if c.Thresholds.Total == nil || *c.Thresholds.Total != 40 {
		t.Fatalf("total threshold not parsed: %+v", c.Thresholds.Total)
	}
	if c.Thresholds.Critical == nil || *c.Thresholds.Critical != 0 {
		t.Fatalf("a configured zero must be distinguishable from unset: %+v", c.Thresholds.Critical)
	}
	if c.Thresholds.Reviewed != nil {
		t.Fatalf("reviewed should be unset, got %+v", c.Thresholds.Reviewed)
	}
}
