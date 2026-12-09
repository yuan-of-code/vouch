package reviews

import (
	"os"
	"path/filepath"
	"testing"
)

func TestApprovedByHuman(t *testing.T) {
	pr := pullRequest{User: user{Login: "author", Type: "User"}}

	cases := []struct {
		name    string
		reviews []review
		want    bool
	}{
		{
			name:    "no reviews",
			reviews: nil,
			want:    false,
		},
		{
			name:    "commented only",
			reviews: []review{{State: "COMMENTED", User: user{Login: "reviewer", Type: "User"}}},
			want:    false,
		},
		{
			name:    "human approval",
			reviews: []review{{State: "APPROVED", User: user{Login: "reviewer", Type: "User"}}},
			want:    true,
		},
		{
			name:    "self approval",
			reviews: []review{{State: "APPROVED", User: user{Login: "author", Type: "User"}}},
			want:    false,
		},
		{
			name:    "bot approval",
			reviews: []review{{State: "APPROVED", User: user{Login: "dependabot[bot]", Type: "Bot"}}},
			want:    false,
		},
		{
			name:    "bot by type",
			reviews: []review{{State: "APPROVED", User: user{Login: "ci", Type: "Bot"}}},
			want:    false,
		},
		{
			name: "mixed",
			reviews: []review{
				{State: "COMMENTED", User: user{Login: "a", Type: "User"}},
				{State: "APPROVED", User: user{Login: "b", Type: "User"}},
			},
			want: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := approvedByHuman(pr, tc.reviews); got != tc.want {
				t.Fatalf("approvedByHuman() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSaveLoad(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".vouch", "reviews.json")

	in := &Data{
		GeneratedAt:     "2026-12-09T00:00:00Z",
		Repo:            "acme/api",
		PullRequests:    3,
		ApprovedCommits: []string{"abc", "def"},
	}
	if err := Save(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if out.Repo != in.Repo || out.PullRequests != 3 {
		t.Fatalf("unexpected data: %+v", out)
	}
	if !out.Has("abc") || !out.Has("def") || out.Has("missing") {
		t.Fatal("Has() should match saved commits only")
	}
}

func TestLoadMissing(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "nope.json")); !os.IsNotExist(err) {
		t.Fatalf("want IsNotExist, got %v", err)
	}
}
