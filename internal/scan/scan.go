package scan

import (
	"bufio"
	"bytes"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/yuan-of-code/vouch/internal/config"
	"github.com/yuan-of-code/vouch/internal/gitx"
	"github.com/yuan-of-code/vouch/internal/reviews"
)

// Options controls how much history and how many files are inspected.
type Options struct {
	MaxFiles    int
	MaxFileSize int64
	LogLimit    int
	ReviewsPath string
	BaseRef     string
}

// DefaultOptions are tuned for a fast first run on typical repositories.
func DefaultOptions() Options {
	return Options{
		MaxFiles:    3000,
		MaxFileSize: 1024 * 1024,
		LogLimit:    20000,
	}
}

func resolveOptions(opts Options, cfg *config.Config) Options {
	o := DefaultOptions()
	if cfg != nil {
		if cfg.MaxFiles > 0 {
			o.MaxFiles = cfg.MaxFiles
		}
		if cfg.MaxFileSize > 0 {
			o.MaxFileSize = cfg.MaxFileSize
		}
		if cfg.LogLimit > 0 {
			o.LogLimit = cfg.LogLimit
		}
	}
	if opts.MaxFiles > 0 {
		o.MaxFiles = opts.MaxFiles
	}
	if opts.MaxFileSize > 0 {
		o.MaxFileSize = opts.MaxFileSize
	}
	if opts.LogLimit > 0 {
		o.LogLimit = opts.LogLimit
	}
	o.ReviewsPath = opts.ReviewsPath
	o.BaseRef = opts.BaseRef
	return o
}

// Commit is a single commit with its AI provenance classification.
type Commit struct {
	SHA     string    `json:"sha"`
	Author  string    `json:"author"`
	Email   string    `json:"email"`
	Date    time.Time `json:"date"`
	Subject string    `json:"subject"`
	IsAI    bool      `json:"is_ai"`
	Agent   string    `json:"agent,omitempty"`
}

// AgentStat aggregates commits and surviving lines per agent.
type AgentStat struct {
	Name    string `json:"name"`
	Commits int    `json:"commits"`
	Lines   int    `json:"lines"`
}

// FileStat holds per-file ownership counts.
type FileStat struct {
	Path    string `json:"path"`
	Lines   int    `json:"lines"`
	AILines int    `json:"ai_lines"`
}

// DirStat aggregates ownership counts for a top-level directory.
type DirStat struct {
	Name    string `json:"name"`
	Files   int    `json:"files"`
	Lines   int    `json:"lines"`
	AILines int    `json:"ai_lines"`
}

// Stats is the full result of a scan.
type Stats struct {
	Repo            string      `json:"repo"`
	Head            string      `json:"head"`
	Branch          string      `json:"branch"`
	Scope           string      `json:"scope"`
	Base            string      `json:"base,omitempty"`
	GeneratedAt     time.Time   `json:"generated_at"`
	TotalCommits    int         `json:"total_commits"`
	AICommits       int         `json:"ai_commits"`
	TotalLines      int         `json:"total_lines"`
	AILines         int         `json:"ai_lines"`
	ReviewedAILines int         `json:"reviewed_ai_lines"`
	ReviewsLoaded   bool        `json:"reviews_loaded"`
	CriticalLines   int         `json:"critical_lines"`
	CriticalAILines int         `json:"critical_ai_lines"`
	FilesScanned    int         `json:"files_scanned"`
	FilesSkipped    int         `json:"files_skipped"`
	Agents          []AgentStat `json:"agents"`
	Dirs            []DirStat   `json:"dirs"`
	TopFiles        []FileStat  `json:"top_files"`
	RecentAI        []Commit    `json:"recent_ai_commits"`
	Truncated       bool        `json:"truncated"`
	Shallow         bool        `json:"shallow"`
}

// AIPercent returns the share of currently tracked lines owned by AI commits.
func (s *Stats) AIPercent() float64 {
	if s.TotalLines == 0 {
		return 0
	}
	return float64(s.AILines) / float64(s.TotalLines) * 100
}

// CommitPercent returns the share of inspected commits authored by an agent.
func (s *Stats) CommitPercent() float64 {
	if s.TotalCommits == 0 {
		return 0
	}
	return float64(s.AICommits) / float64(s.TotalCommits) * 100
}

// ReviewedPercent returns the share of agent-owned lines that went through a
// merged, human-approved pull request.
func (s *Stats) ReviewedPercent() float64 {
	if s.AILines == 0 {
		return 0
	}
	return float64(s.ReviewedAILines) / float64(s.AILines) * 100
}

// Scan inspects the repository at dir and returns ownership statistics.
func Scan(dir string, opts Options) (*Stats, error) {
	root, err := gitx.Root(dir)
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load(root)
	if err != nil {
		return nil, err
	}
	opts = resolveOptions(opts, cfg)

	reviewPath := opts.ReviewsPath
	explicitReviews := reviewPath != ""
	if !explicitReviews {
		reviewPath = filepath.Join(root, ".vouch", "reviews.json")
	}
	var reviewData *reviews.Data
	if d, err := reviews.Load(reviewPath); err == nil {
		reviewData = d
	} else if explicitReviews {
		return nil, err
	}

	scope := "repo"
	var ranges map[string][]lineRange
	if opts.BaseRef != "" {
		r, err := addedRanges(root, opts.BaseRef)
		if err != nil {
			return nil, err
		}
		ranges = r
		scope = "diff"
		// Only changed files are blamed, so the whole-repo cap would be wrong.
		opts.MaxFiles = 1 << 30
	}

	head, err := gitx.Run(root, "rev-parse", "--short", "HEAD")
	if err != nil {
		return nil, fmt.Errorf("repository has no commits yet")
	}
	branch, _ := gitx.Run(root, "rev-parse", "--abbrev-ref", "HEAD")

	commits, truncated, err := loadCommits(root, opts.LogLimit)
	if err != nil {
		return nil, err
	}
	bySHA := make(map[string]Commit, len(commits))
	aiCommits := 0
	totalCommits := len(commits)
	for _, c := range commits {
		bySHA[c.SHA] = c
		if c.IsAI {
			aiCommits++
		}
	}

	files, skipped := listFiles(root, opts, cfg)
	if ranges != nil {
		kept := files[:0]
		for _, f := range files {
			if len(ranges[f.path]) > 0 {
				kept = append(kept, f)
			} else {
				skipped++
			}
		}
		files = kept
	}
	lineCounts, scanned, blameSkipped := blameFiles(root, files, ranges)
	skipped += blameSkipped

	// Some blamed commits can be older than the log window (e.g. long-lived
	// files). Classify those on demand so ownership is not silently wrong.
	var unknown []string
	for sha := range lineCounts {
		if _, ok := bySHA[sha]; !ok {
			unknown = append(unknown, sha)
		}
	}
	if len(unknown) > 0 {
		for _, c := range loadCommitsBySHA(root, unknown) {
			if _, exists := bySHA[c.SHA]; exists {
				continue
			}
			bySHA[c.SHA] = c
			totalCommits++
			if c.IsAI {
				aiCommits++
			}
		}
	}

	stats := &Stats{
		Repo:          path.Base(strings.ReplaceAll(root, "\\", "/")),
		Head:          strings.TrimSpace(string(head)),
		Branch:        strings.TrimSpace(string(branch)),
		Scope:         scope,
		Base:          opts.BaseRef,
		GeneratedAt:   time.Now(),
		TotalCommits:  totalCommits,
		AICommits:     aiCommits,
		FilesScanned:  scanned,
		FilesSkipped:  skipped,
		Truncated:     truncated,
		ReviewsLoaded: reviewData != nil,
	}
	if shallow, err := gitx.Run(root, "rev-parse", "--is-shallow-repository"); err == nil {
		stats.Shallow = strings.TrimSpace(string(shallow)) == "true"
	}

	agentLines := map[string]int{}
	fileStats := make([]FileStat, 0, len(lineCounts))
	for file, counts := range lineCounts {
		var total, ai, reviewed int
		for sha, n := range counts {
			total += n
			if c, ok := bySHA[sha]; ok && c.IsAI {
				ai += n
				agentLines[c.Agent] += n
				if reviewData.Has(sha) {
					reviewed += n
				}
			}
		}
		stats.TotalLines += total
		stats.AILines += ai
		stats.ReviewedAILines += reviewed
		if cfg.IsCritical(file) {
			stats.CriticalLines += total
			stats.CriticalAILines += ai
		}
		fileStats = append(fileStats, FileStat{Path: file, Lines: total, AILines: ai})
	}

	if scope == "diff" {
		uniq := map[string]bool{}
		for _, counts := range lineCounts {
			for sha := range counts {
				uniq[sha] = true
			}
		}
		ai := 0
		for sha := range uniq {
			if c, ok := bySHA[sha]; ok && c.IsAI {
				ai++
			}
		}
		stats.TotalCommits = len(uniq)
		stats.AICommits = ai
		stats.Truncated = false
	}

	stats.Dirs = aggregateDirs(fileStats)
	stats.TopFiles = topFiles(fileStats, 15)
	stats.Agents = aggregateAgents(commits, agentLines)
	stats.RecentAI = recentAI(commits, 12)

	return stats, nil
}

func loadCommits(root string, limit int) ([]Commit, bool, error) {
	args := []string{
		"log", "--no-merges",
		"-n", strconv.Itoa(limit),
		"--pretty=format:%H%x1f%an%x1f%ae%x1f%aI%x1f%s%x1f%B%x1e",
	}
	out, err := gitx.Run(root, args...)
	if err != nil {
		return nil, false, err
	}
	commits := parseCommits(out)
	truncated := len(commits) >= limit
	return commits, truncated, nil
}

func loadCommitsBySHA(root string, shas []string) []Commit {
	var result []Commit
	const chunk = 80
	for start := 0; start < len(shas); start += chunk {
		end := start + chunk
		if end > len(shas) {
			end = len(shas)
		}
		args := append([]string{
			"log", "--no-walk=unsorted",
			"--pretty=format:%H%x1f%an%x1f%ae%x1f%aI%x1f%s%x1f%B%x1e",
		}, shas[start:end]...)
		out, err := gitx.Run(root, args...)
		if err != nil {
			continue
		}
		result = append(result, parseCommits(out)...)
	}
	return result
}

func parseCommits(out []byte) []Commit {
	var commits []Commit
	for _, record := range strings.Split(string(out), "\x1e") {
		record = strings.TrimLeft(record, "\r\n")
		if record == "" {
			continue
		}
		fields := strings.SplitN(record, "\x1f", 6)
		if len(fields) < 6 {
			continue
		}
		date, err := time.Parse(time.RFC3339, strings.TrimSpace(fields[3]))
		if err != nil {
			date = time.Time{}
		}
		c := Commit{
			SHA:     strings.TrimSpace(fields[0]),
			Author:  strings.TrimSpace(fields[1]),
			Email:   strings.TrimSpace(fields[2]),
			Date:    date,
			Subject: strings.TrimSpace(fields[4]),
		}
		c.Agent = detectAgent(c.Author, c.Email, fields[5])
		c.IsAI = c.Agent != ""
		commits = append(commits, c)
	}
	return commits
}

var agentKeys = []struct {
	key  string
	name string
}{
	{"claude", "Claude"},
	{"codex", "Codex"},
	{"copilot", "Copilot"},
	{"cursor", "Cursor"},
	{"aider", "Aider"},
	{"gemini", "Gemini"},
	{"devin", "Devin"},
	{"openhands", "OpenHands"},
	{"deepseek", "DeepSeek"},
	{"windsurf", "Windsurf"},
	{"opencode", "OpenCode"},
	{"amp", "Amp"},
}

// detectAgent returns the agent name behind a commit, or "" for human commits.
// Only explicit signals are used (identity or trailers), never style guessing.
func detectAgent(author, email, body string) string {
	identity := strings.ToLower(author + " " + email)
	for _, a := range agentKeys {
		if a.key == "amp" {
			// "amp" as a bare substring is too noisy; require an exact token.
			if hasToken(identity, "amp") {
				return a.name
			}
			continue
		}
		if strings.Contains(identity, a.key) {
			return a.name
		}
	}

	lower := strings.ToLower(body)
	for _, line := range strings.Split(lower, "\n") {
		l := strings.TrimSpace(line)
		if l == "" {
			continue
		}
		explicit := strings.HasPrefix(l, "co-authored-by:") ||
			strings.HasPrefix(l, "co-authored by:") ||
			strings.HasPrefix(l, "generated with") ||
			strings.HasPrefix(l, "generated by") ||
			strings.HasPrefix(l, "signed-off-by:") ||
			strings.Contains(l, "🤖")
		if !explicit {
			continue
		}
		for _, a := range agentKeys {
			if strings.Contains(l, a.key) {
				return a.name
			}
		}
	}

	// Automation bots (renovate, dependabot, github-actions, release bots) are
	// not coding agents. Counting them as agent-authored would inflate the
	// metric and slander dependency updates, so they are left out on purpose.
	return ""
}

func hasToken(s, token string) bool {
	for _, part := range strings.FieldsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z') && !(r >= '0' && r <= '9')
	}) {
		if part == token {
			return true
		}
	}
	return false
}

var skipExt = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
	".ico": true, ".bmp": true, ".tiff": true, ".psd": true,
	".woff": true, ".woff2": true, ".ttf": true, ".otf": true, ".eot": true,
	".pdf": true, ".zip": true, ".gz": true, ".tgz": true, ".tar": true,
	".7z": true, ".rar": true, ".jar": true, ".exe": true, ".dll": true,
	".so": true, ".dylib": true, ".bin": true, ".class": true, ".pyc": true,
	".wasm": true, ".mp4": true, ".mp3": true, ".wav": true, ".mov": true,
	".avi": true, ".xlsx": true, ".docx": true, ".pptx": true, ".sqlite": true,
	".db": true, ".lockb": true, ".DS_Store": true,
}

type treeFile struct {
	path string
	size int64
}

func listFiles(root string, opts Options, cfg *config.Config) ([]treeFile, int) {
	out, err := gitx.Run(root, "ls-tree", "-r", "-l", "-z", "HEAD")
	if err != nil {
		return nil, 0
	}
	var files []treeFile
	skipped := 0
	for _, record := range bytes.Split(out, []byte{0}) {
		if len(record) == 0 {
			continue
		}
		tab := bytes.IndexByte(record, '\t')
		if tab < 0 {
			continue
		}
		meta := strings.Fields(string(record[:tab]))
		name := string(record[tab+1:])
		if cfg != nil && cfg.Ignored(name) {
			skipped++
			continue
		}
		if len(meta) < 4 || meta[1] != "blob" || meta[0] == "120000" {
			skipped++
			continue
		}
		size, err := strconv.ParseInt(meta[3], 10, 64)
		if err != nil || size > opts.MaxFileSize {
			skipped++
			continue
		}
		if skipExt[strings.ToLower(path.Ext(name))] {
			skipped++
			continue
		}
		files = append(files, treeFile{path: name, size: size})
	}

	if len(files) > opts.MaxFiles {
		sort.Slice(files, func(i, j int) bool { return files[i].size > files[j].size })
		files = files[:opts.MaxFiles]
	}
	sort.Slice(files, func(i, j int) bool { return files[i].path < files[j].path })
	return files, skipped
}

type blameResult struct {
	file   string
	counts map[string]int
	err    error
}

var blameHeader = regexp.MustCompile(`^\^?([0-9a-f]{40}) \d+ (\d+) (\d+)$`)

func blameFiles(root string, files []treeFile, ranges map[string][]lineRange) (map[string]map[string]int, int, int) {
	results := make(map[string]map[string]int, len(files))
	scanned, skipped := 0, 0

	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}

	jobs := make(chan treeFile, workers*2)
	done := make(chan blameResult, workers*2)

	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range jobs {
				counts, err := blameFile(root, f.path, keeper(ranges, f.path))
				done <- blameResult{file: f.path, counts: counts, err: err}
			}
		}()
	}

	go func() {
		for _, f := range files {
			jobs <- f
		}
		close(jobs)
		wg.Wait()
		close(done)
	}()

	for r := range done {
		if r.err != nil || len(r.counts) == 0 {
			skipped++
			continue
		}
		results[r.file] = r.counts
		scanned++
	}
	return results, scanned, skipped
}

func blameFile(root, file string, keep func(int) bool) (map[string]int, error) {
	out, err := gitx.Run(root, "blame", "--line-porcelain", "--", file)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 1024*1024), 32*1024*1024)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		m := blameHeader.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		start, err := strconv.Atoi(m[2])
		if err != nil {
			continue
		}
		count, err := strconv.Atoi(m[3])
		if err != nil || count <= 0 {
			count = 1
		}
		for i := 0; i < count; i++ {
			if keep == nil || keep(start+i) {
				counts[m[1]]++
			}
		}
	}
	return counts, sc.Err()
}

func aggregateDirs(files []FileStat) []DirStat {
	dirs := map[string]*DirStat{}
	for _, f := range files {
		parts := strings.Split(f.Path, "/")
		name := "(root)"
		if len(parts) > 1 {
			name = parts[0]
		}
		d, ok := dirs[name]
		if !ok {
			d = &DirStat{Name: name}
			dirs[name] = d
		}
		d.Files++
		d.Lines += f.Lines
		d.AILines += f.AILines
	}
	out := make([]DirStat, 0, len(dirs))
	for _, d := range dirs {
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].AILines != out[j].AILines {
			return out[i].AILines > out[j].AILines
		}
		return out[i].Lines > out[j].Lines
	})
	if len(out) > 18 {
		out = out[:18]
	}
	return out
}

func topFiles(files []FileStat, n int) []FileStat {
	sorted := make([]FileStat, len(files))
	copy(sorted, files)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].AILines != sorted[j].AILines {
			return sorted[i].AILines > sorted[j].AILines
		}
		return sorted[i].Lines > sorted[j].Lines
	})
	if len(sorted) > n {
		sorted = sorted[:n]
	}
	return sorted
}

func aggregateAgents(commits []Commit, lines map[string]int) []AgentStat {
	byName := map[string]*AgentStat{}
	for _, c := range commits {
		if !c.IsAI {
			continue
		}
		a, ok := byName[c.Agent]
		if !ok {
			a = &AgentStat{Name: c.Agent}
			byName[c.Agent] = a
		}
		a.Commits++
	}
	for name, n := range lines {
		if name == "" {
			name = "Unknown"
		}
		a, ok := byName[name]
		if !ok {
			a = &AgentStat{Name: name}
			byName[name] = a
		}
		a.Lines += n
	}
	out := make([]AgentStat, 0, len(byName))
	for _, a := range byName {
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Lines != out[j].Lines {
			return out[i].Lines > out[j].Lines
		}
		return out[i].Commits > out[j].Commits
	})
	return out
}

func recentAI(commits []Commit, n int) []Commit {
	var out []Commit
	for _, c := range commits {
		if !c.IsAI {
			continue
		}
		out = append(out, c)
		if len(out) >= n {
			break
		}
	}
	return out
}
