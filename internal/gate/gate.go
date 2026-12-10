package gate

import (
	"github.com/yuan-of-code/vouch/internal/config"
	"github.com/yuan-of-code/vouch/internal/scan"
)

// Check is one evaluated threshold.
type Check struct {
	Name    string
	Mode    string // "max" or "min"
	Actual  float64
	Limit   float64
	Pass    bool
	Skipped bool
	Note    string
}

// Evaluate compares scan results against configured thresholds.
func Evaluate(s *scan.Stats, cfg *config.Config) []Check {
	if s == nil || cfg == nil {
		return nil
	}
	t := cfg.Thresholds
	var out []Check

	if t.Total != nil {
		actual := s.AIPercent()
		out = append(out, Check{Name: "total", Mode: "max", Actual: actual, Limit: *t.Total, Pass: actual <= *t.Total})
	}

	if t.Critical != nil {
		if s.CriticalLines == 0 {
			out = append(out, Check{Name: "critical", Mode: "max", Skipped: true, Note: "no critical paths matched"})
		} else {
			actual := percent(s.CriticalAILines, s.CriticalLines)
			out = append(out, Check{Name: "critical", Mode: "max", Actual: actual, Limit: *t.Critical, Pass: actual <= *t.Critical})
		}
	}

	if t.Reviewed != nil {
		switch {
		case !s.ReviewsLoaded:
			out = append(out, Check{Name: "reviewed", Mode: "min", Skipped: true, Note: "no review cache; run vouch reviews"})
		case s.AILines == 0:
			out = append(out, Check{Name: "reviewed", Mode: "min", Actual: 100, Limit: *t.Reviewed, Pass: true})
		default:
			actual := s.ReviewedPercent()
			out = append(out, Check{Name: "reviewed", Mode: "min", Actual: actual, Limit: *t.Reviewed, Pass: actual >= *t.Reviewed})
		}
	}

	return out
}

// Failed reports whether any check failed.
func Failed(checks []Check) bool {
	for _, c := range checks {
		if !c.Skipped && !c.Pass {
			return true
		}
	}
	return false
}

func percent(part, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(part) / float64(total) * 100
}
