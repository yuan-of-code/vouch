package scan

import "testing"

func TestDetectAgent(t *testing.T) {
	tests := []struct {
		name   string
		author string
		email  string
		body   string
		want   string
	}{
		{"plain human", "Alice", "alice@example.com", "fix: claude api timeout", ""},
		{"claude identity", "Claude", "noreply@anthropic.com", "feat: add module", "Claude"},
		{"codex trailer", "Alice", "alice@example.com", "feat: x\n\nGenerated with Codex CLI", "Codex"},
		{"cursor coauthor", "Alice", "alice@example.com", "test: y\n\nCo-authored-by: Cursor <cursoragent@cursor.com>", "Cursor"},
		{"copilot bot", "Copilot", "copilot@github.com", "", "Copilot"},
		{"automation bot is not an agent", "github-actions[bot]", "actions@github.com", "", ""},
		{"renovate is not an agent", "renovate[bot]", "renovate@example.com", "chore(deps): update", ""},
		{"amp token", "Amp", "amp@example.com", "", "Amp"},
		{"amp not partial", "Amparo", "amparo@example.com", "", ""},
		{"emoji marker", "Alice", "alice@example.com", "chore\n\n🤖 Generated with DeepSeek", "DeepSeek"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := detectAgent(tc.author, tc.email, tc.body); got != tc.want {
				t.Fatalf("detectAgent() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseCommits(t *testing.T) {
	raw := "abc\x1fClaude\x1fnoreply@anthropic.com\x1f2026-11-01T10:00:00+08:00\x1ffeat: a\x1ffeat: a\n\nCo-authored-by: Claude <noreply@anthropic.com>\x1e" +
		"def\x1fAlice\x1falice@example.com\x1f2026-11-02T10:00:00+08:00\x1fdocs: b\x1fdocs: b\x1e"

	commits := parseCommits([]byte(raw))
	if len(commits) != 2 {
		t.Fatalf("got %d commits, want 2", len(commits))
	}
	if !commits[0].IsAI || commits[0].Agent != "Claude" {
		t.Fatalf("first commit should be Claude, got %+v", commits[0])
	}
	if commits[1].IsAI || commits[1].Agent != "" {
		t.Fatalf("second commit should be human, got %+v", commits[1])
	}
}

func TestPercentages(t *testing.T) {
	s := &Stats{TotalLines: 200, AILines: 50, TotalCommits: 10, AICommits: 4}
	if got := s.AIPercent(); got != 25 {
		t.Fatalf("AIPercent() = %v, want 25", got)
	}
	if got := s.CommitPercent(); got != 40 {
		t.Fatalf("CommitPercent() = %v, want 40", got)
	}
	empty := &Stats{}
	if empty.AIPercent() != 0 || empty.CommitPercent() != 0 {
		t.Fatal("empty stats should report zero percentages")
	}
}
