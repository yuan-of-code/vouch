package badge

import (
	"strings"
	"testing"

	"github.com/yuan-of-code/vouch/internal/scan"
)

func TestRender(t *testing.T) {
	s := &scan.Stats{TotalLines: 100, AILines: 34}
	out := string(Render(s))
	if !strings.Contains(out, "34.0% agent") {
		t.Fatalf("badge should contain the percentage, got %s", out)
	}
	if !strings.Contains(out, "#fe7d37") {
		t.Fatalf("34%% should use the orange tier")
	}
	if !strings.HasPrefix(out, "<svg") || !strings.HasSuffix(out, "</svg>") {
		t.Fatal("badge should be a complete svg document")
	}
}

func TestColorTiers(t *testing.T) {
	cases := []struct {
		pct  float64
		want string
	}{
		{0, "#4c1"},
		{9.9, "#4c1"},
		{10, "#dfb317"},
		{24.9, "#dfb317"},
		{25, "#fe7d37"},
		{49.9, "#fe7d37"},
		{50, "#e05d44"},
		{80, "#e05d44"},
	}
	for _, c := range cases {
		if got := colorFor(c.pct); got != c.want {
			t.Fatalf("colorFor(%v) = %s, want %s", c.pct, got, c.want)
		}
	}
}
