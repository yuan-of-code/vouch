package gate

import (
	"testing"

	"github.com/yuan-of-code/vouch/internal/config"
	"github.com/yuan-of-code/vouch/internal/scan"
)

func ptr(v float64) *float64 { return &v }

func TestEvaluateFailures(t *testing.T) {
	cfg := &config.Config{Thresholds: config.Thresholds{
		Total:    ptr(40),
		Critical: ptr(20),
		Reviewed: ptr(60),
	}}
	s := &scan.Stats{
		TotalLines:      100,
		AILines:         50,
		CriticalLines:   10,
		CriticalAILines: 5,
		ReviewsLoaded:   true,
		ReviewedAILines: 20,
	}
	checks := Evaluate(s, cfg)
	if len(checks) != 3 {
		t.Fatalf("got %d checks, want 3", len(checks))
	}
	if checks[0].Pass {
		t.Fatal("total 50%% should fail a 40%% limit")
	}
	if checks[1].Pass {
		t.Fatal("critical 50%% should fail a 20%% limit")
	}
	if checks[2].Pass {
		t.Fatal("reviewed 40%% should fail a 60%% minimum")
	}
	if !Failed(checks) {
		t.Fatal("Failed() should be true")
	}
}

func TestEvaluatePassAndSkip(t *testing.T) {
	cfg := &config.Config{Thresholds: config.Thresholds{
		Total:    ptr(60),
		Critical: ptr(50),
		Reviewed: ptr(30),
	}}
	s := &scan.Stats{TotalLines: 100, AILines: 10}
	checks := Evaluate(s, cfg)
	if len(checks) != 3 {
		t.Fatalf("got %d checks, want 3", len(checks))
	}
	if !checks[0].Pass {
		t.Fatal("total 10%% should pass a 60%% limit")
	}
	if !checks[1].Skipped {
		t.Fatal("critical should be skipped without critical lines")
	}
	if !checks[2].Skipped {
		t.Fatal("reviewed should be skipped without a cache")
	}
	if Failed(checks) {
		t.Fatal("skipped checks must not fail the gate")
	}
}

func TestEvaluateNoThresholds(t *testing.T) {
	if got := Evaluate(&scan.Stats{}, &config.Config{}); len(got) != 0 {
		t.Fatalf("got %d checks, want 0", len(got))
	}
}
