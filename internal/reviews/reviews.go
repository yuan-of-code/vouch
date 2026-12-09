package reviews

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Data is the review cache written by `vouch reviews` and read by scan.
type Data struct {
	GeneratedAt     string   `json:"generated_at"`
	Repo            string   `json:"repo"`
	Since           string   `json:"since,omitempty"`
	PullRequests    int      `json:"pull_requests"`
	ApprovedCommits []string `json:"approved_commits"`

	set map[string]bool
}

// Has reports whether a commit was part of a merged, human-approved PR.
func (d *Data) Has(sha string) bool {
	if d == nil {
		return false
	}
	if d.set == nil {
		d.set = make(map[string]bool, len(d.ApprovedCommits))
		for _, s := range d.ApprovedCommits {
			d.set[s] = true
		}
	}
	return d.set[sha]
}

// Load reads a review cache. Missing files return os.ErrNotExist.
func Load(path string) (*Data, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var d Data
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	d.set = nil
	return &d, nil
}

// Save writes the cache, creating parent directories.
func Save(path string, d *Data) error {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}
