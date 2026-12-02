package badge

import (
	"fmt"
	"strings"

	"github.com/yuan-of-code/vouch/internal/scan"
)

// Render returns a static SVG badge with the agent-owned share.
func Render(s *scan.Stats) []byte {
	label := fmt.Sprintf("%.1f%% agent", s.AIPercent())
	color := colorFor(s.AIPercent())

	left := 46
	right := 10 + len(label)*7
	width := left + right

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="20" role="img" aria-label="vouch: %s">`, width, label)
	fmt.Fprintf(&b, `<title>vouch: %s-owned lines</title>`, label)
	b.WriteString(`<linearGradient id="s" x2="0" y2="100%"><stop offset="0" stop-color="#bbb" stop-opacity=".1"/><stop offset="1" stop-opacity=".1"/></linearGradient>`)
	fmt.Fprintf(&b, `<clipPath id="r"><rect width="%d" height="20" rx="3" fill="#fff"/></clipPath>`, width)
	b.WriteString(`<g clip-path="url(#r)">`)
	fmt.Fprintf(&b, `<rect width="%d" height="20" fill="#555"/>`, left)
	fmt.Fprintf(&b, `<rect x="%d" width="%d" height="20" fill="%s"/>`, left, right, color)
	fmt.Fprintf(&b, `<rect width="%d" height="20" fill="url(#s)"/>`, width)
	b.WriteString(`</g>`)
	b.WriteString(`<g fill="#fff" text-anchor="middle" font-family="Verdana,Geneva,DejaVu Sans,sans-serif" font-size="11">`)
	fmt.Fprintf(&b, `<text x="%d" y="15" fill="#010101" fill-opacity=".3">vouch</text>`, left/2)
	fmt.Fprintf(&b, `<text x="%d" y="14">vouch</text>`, left/2)
	fmt.Fprintf(&b, `<text x="%d" y="15" fill="#010101" fill-opacity=".3">%s</text>`, left+right/2, label)
	fmt.Fprintf(&b, `<text x="%d" y="14">%s</text>`, left+right/2, label)
	b.WriteString(`</g></svg>`)
	return []byte(b.String())
}

func colorFor(pct float64) string {
	switch {
	case pct < 10:
		return "#4c1"
	case pct < 25:
		return "#dfb317"
	case pct < 50:
		return "#fe7d37"
	default:
		return "#e05d44"
	}
}
