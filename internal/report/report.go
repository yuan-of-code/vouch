package report

import (
	"embed"
	"fmt"
	"html/template"
	"os"
	"strconv"
	"strings"

	"github.com/yuan-of-code/vouch/internal/scan"
)

//go:embed template.html
var templateFS embed.FS

// View is the pre-formatted data the HTML template renders.
type View struct {
	Version       string
	Repo          string
	Head          string
	Branch        string
	Generated     string
	AIPercent     string
	HumanPercent  string
	AIWidth       string
	CommitPercent string
	TotalLines    string
	AILines       string
	HumanLines    string
	TotalCommits  string
	AICommits     string
	FilesScanned  string
	FilesSkipped  string
	AgentCount    int
	Truncated     bool
	Shallow       bool
	Critical      string
	Reviewed      string
	Dirs          []DirRow
	Files         []FileRow
	Agents        []AgentRow
	Recent        []CommitRow
}

type DirRow struct {
	Name, Files, Lines, AILines, Percent, Width string
}

type FileRow struct {
	Path, Lines, AILines, Percent, Width string
}

type AgentRow struct {
	Name, Commits, Lines, Percent, Width string
}

type CommitRow struct {
	SHA, Date, Agent, Subject string
}

// Render produces a self-contained HTML report.
func Render(stats *scan.Stats, version string) ([]byte, error) {
	tmpl, err := template.ParseFS(templateFS, "template.html")
	if err != nil {
		return nil, err
	}

	aiPct := stats.AIPercent()
	humanPct := 100 - aiPct
	if stats.TotalLines == 0 {
		humanPct = 0
	}

	v := &View{
		Version:       version,
		Repo:          stats.Repo,
		Head:          stats.Head,
		Branch:        stats.Branch,
		Generated:     stats.GeneratedAt.Format("2006-01-02 15:04"),
		AIPercent:     fmt.Sprintf("%.1f%%", aiPct),
		HumanPercent:  fmt.Sprintf("%.1f%%", humanPct),
		AIWidth:       cssWidth(aiPct),
		CommitPercent: fmt.Sprintf("%.1f%%", stats.CommitPercent()),
		TotalLines:    commas(stats.TotalLines),
		AILines:       commas(stats.AILines),
		HumanLines:    commas(stats.TotalLines - stats.AILines),
		TotalCommits:  commas(stats.TotalCommits),
		AICommits:     commas(stats.AICommits),
		FilesScanned:  commas(stats.FilesScanned),
		FilesSkipped:  commas(stats.FilesSkipped),
		AgentCount:    len(stats.Agents),
		Truncated:     stats.Truncated,
		Shallow:       stats.Shallow,
	}
	if stats.CriticalLines > 0 {
		v.Critical = fmt.Sprintf("%.1f%% of critical-path lines are agent-owned (%s of %s)",
			percent(stats.CriticalAILines, stats.CriticalLines),
			commas(stats.CriticalAILines), commas(stats.CriticalLines))
	}
	if stats.ReviewsLoaded && stats.AILines > 0 {
		v.Reviewed = fmt.Sprintf("%.1f%% of agent-owned lines passed an approving review (%s of %s)",
			stats.ReviewedPercent(), commas(stats.ReviewedAILines), commas(stats.AILines))
	}

	for _, d := range stats.Dirs {
		p := percent(d.AILines, d.Lines)
		v.Dirs = append(v.Dirs, DirRow{
			Name:    d.Name,
			Files:   commas(d.Files),
			Lines:   commas(d.Lines),
			AILines: commas(d.AILines),
			Percent: fmt.Sprintf("%.1f%%", p),
			Width:   cssWidth(p),
		})
	}
	for _, f := range stats.TopFiles {
		p := percent(f.AILines, f.Lines)
		v.Files = append(v.Files, FileRow{
			Path:    f.Path,
			Lines:   commas(f.Lines),
			AILines: commas(f.AILines),
			Percent: fmt.Sprintf("%.1f%%", p),
			Width:   cssWidth(p),
		})
	}
	for _, a := range stats.Agents {
		p := percent(a.Lines, stats.AILines)
		v.Agents = append(v.Agents, AgentRow{
			Name:    a.Name,
			Commits: commas(a.Commits),
			Lines:   commas(a.Lines),
			Percent: fmt.Sprintf("%.1f%%", p),
			Width:   cssWidth(p),
		})
	}
	for _, c := range stats.RecentAI {
		v.Recent = append(v.Recent, CommitRow{
			SHA:     c.SHA[:min(7, len(c.SHA))],
			Date:    c.Date.Format("2006-01-02"),
			Agent:   c.Agent,
			Subject: truncate(c.Subject, 88),
		})
	}

	var buf strings.Builder
	if err := tmpl.Execute(&buf, v); err != nil {
		return nil, err
	}
	return []byte(buf.String()), nil
}

// WriteHTML renders the report and writes it to out.
func WriteHTML(stats *scan.Stats, out, version string) error {
	data, err := Render(stats, version)
	if err != nil {
		return err
	}
	return os.WriteFile(out, data, 0o644)
}

func percent(part, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(part) / float64(total) * 100
}

func cssWidth(p float64) string {
	if p < 0 {
		p = 0
	}
	if p > 100 {
		p = 100
	}
	return strconv.FormatFloat(p, 'f', 2, 64) + "%"
}

func commas(n int) string {
	s := strconv.Itoa(n)
	if n < 0 {
		return s
	}
	var out []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}
	return string(out)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
