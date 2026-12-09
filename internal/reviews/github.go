package reviews

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

const apiBase = "https://api.github.com"

var httpClient = &http.Client{Timeout: 30 * time.Second}

// SyncOptions controls a GitHub review sync.
type SyncOptions struct {
	Owner     string
	Repo      string
	Token     string
	SinceDays int
	MaxPRs    int
}

type user struct {
	Login string `json:"login"`
	Type  string `json:"type"`
}

type pullRequest struct {
	Number    int        `json:"number"`
	MergedAt  *time.Time `json:"merged_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	User      user       `json:"user"`
}

type review struct {
	State string `json:"state"`
	User  user   `json:"user"`
}

type commitRef struct {
	SHA string `json:"sha"`
}

// Sync fetches merged pull requests and records commits that received an
// approving review from someone other than the author.
func Sync(opts SyncOptions) (*Data, error) {
	if opts.Token == "" {
		return nil, fmt.Errorf("a GitHub token is required (set GITHUB_TOKEN or pass --token)")
	}
	if opts.SinceDays <= 0 {
		opts.SinceDays = 180
	}
	if opts.MaxPRs <= 0 {
		opts.MaxPRs = 100
	}
	since := time.Now().AddDate(0, 0, -opts.SinceDays)

	approved := map[string]bool{}
	prCount := 0
	stop := false

	for page := 1; page <= 10 && !stop; page++ {
		var prs []pullRequest
		url := fmt.Sprintf("%s/repos/%s/%s/pulls?state=closed&sort=updated&direction=desc&per_page=100&page=%d",
			apiBase, opts.Owner, opts.Repo, page)
		if err := getJSON(opts.Token, url, &prs); err != nil {
			return nil, err
		}
		if len(prs) == 0 {
			break
		}
		for _, pr := range prs {
			if pr.UpdatedAt.Before(since) {
				stop = true
				break
			}
			if pr.MergedAt == nil {
				continue
			}

			var rv []review
			if err := getJSON(opts.Token, fmt.Sprintf("%s/repos/%s/%s/pulls/%d/reviews?per_page=100",
				apiBase, opts.Owner, opts.Repo, pr.Number), &rv); err != nil {
				return nil, err
			}
			if !approvedByHuman(pr, rv) {
				continue
			}

			var commits []commitRef
			if err := getJSON(opts.Token, fmt.Sprintf("%s/repos/%s/%s/pulls/%d/commits?per_page=250",
				apiBase, opts.Owner, opts.Repo, pr.Number), &commits); err != nil {
				return nil, err
			}
			for _, c := range commits {
				approved[c.SHA] = true
			}
			prCount++
			if prCount >= opts.MaxPRs {
				stop = true
				break
			}
		}
	}

	shas := make([]string, 0, len(approved))
	for sha := range approved {
		shas = append(shas, sha)
	}
	sort.Strings(shas)

	return &Data{
		GeneratedAt:     time.Now().Format(time.RFC3339),
		Repo:            opts.Owner + "/" + opts.Repo,
		Since:           since.Format("2006-01-02"),
		PullRequests:    prCount,
		ApprovedCommits: shas,
	}, nil
}

func approvedByHuman(pr pullRequest, reviews []review) bool {
	for _, r := range reviews {
		if r.State != "APPROVED" {
			continue
		}
		login := r.User.Login
		if login == "" || login == pr.User.Login {
			continue
		}
		if r.User.Type == "Bot" || strings.HasSuffix(login, "[bot]") {
			continue
		}
		return true
	}
	return false
}

func getJSON(token, url string, v any) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "vouch")

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("github %s: %s", url, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}
