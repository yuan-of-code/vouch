package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/yuan-of-code/vouch/internal/badge"
	"github.com/yuan-of-code/vouch/internal/config"
	"github.com/yuan-of-code/vouch/internal/gate"
	"github.com/yuan-of-code/vouch/internal/gitx"
	"github.com/yuan-of-code/vouch/internal/report"
	"github.com/yuan-of-code/vouch/internal/reviews"
	"github.com/yuan-of-code/vouch/internal/scan"
)

const version = "0.3.0"

// valueFlags are the flags that consume the following argument.
var valueFlags = map[string]bool{
	"o":         true,
	"out":       true,
	"max-files": true,
	"log-limit": true,
	"agent":     true,
	"json-out":  true,
	"github":    true,
	"token":     true,
	"since":     true,
	"max-prs":   true,
	"reviews":   true,
	"base":      true,
}

// parseCommandArgs allows flags and the repository path in any order.
// Go's flag package stops at the first non-flag argument, so we move
// positionals to the end before parsing.
func parseCommandArgs(fs *flag.FlagSet, args []string, takesValue map[string]bool) {
	var flags, positionals []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			positionals = append(positionals, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			positionals = append(positionals, a)
			continue
		}
		flags = append(flags, a)
		name := strings.TrimLeft(a, "-")
		if strings.ContainsRune(name, '=') {
			continue
		}
		if takesValue[name] && i+1 < len(args) {
			flags = append(flags, args[i+1])
			i++
		}
	}
	_ = fs.Parse(append(flags, positionals...))
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "scan":
		runScan(os.Args[2:])
	case "report":
		runReport(os.Args[2:])
	case "badge":
		runBadge(os.Args[2:])
	case "mark":
		runMark(os.Args[2:])
	case "hook":
		runHook(os.Args[2:])
	case "reviews":
		runReviews(os.Args[2:])
	case "gate":
		runGate(os.Args[2:])
	case "version", "--version", "-v":
		fmt.Printf("vouch %s\n", version)
	case "help", "--help", "-h":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `vouch — see how much of your codebase is agent-owned and unverified.

Usage:
  vouch scan [flags] [path]     print a summary of the repository
  vouch report [flags] [path]   write a self-contained HTML report
  vouch badge [flags] [path]    write a static SVG badge
  vouch mark --agent NAME       mark the current session as agent-authored
  vouch hook install|uninstall  capture provenance in commit messages
  vouch reviews --github O/R    sync merged, human-approved pull requests
  vouch gate [flags] [path]     fail when .vouch.yaml thresholds are exceeded
  vouch version

Flags:
  --json            print machine-readable JSON (scan)
  -o, --out FILE    output path (default vouch-report.html / vouch-badge.svg)
  --agent NAME      agent identity for vouch mark (claude, codex, cursor, ...)
  --force           overwrite an existing hook (hook install)
  --reviews FILE    review cache to load (default .vouch/reviews.json)
  --base REF        only analyze lines added since REF (PR scope)
  --github O/R      repository for vouch reviews
  --since DAYS      review history window (default 180)
  --token TOKEN     GitHub token for vouch reviews (default GITHUB_TOKEN)
  --max-files N     inspect at most N files (default 3000 or .vouch.yaml)
  --log-limit N     classify at most N commits (default 20000 or .vouch.yaml)

Examples:
  vouch scan .
  vouch report . -o dark-code.html
  vouch scan --json . > vouch.json
`)
}

func runScan(args []string) {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "print JSON")
	maxFiles := fs.Int("max-files", 0, "maximum files to inspect (default 3000 or .vouch.yaml)")
	logLimit := fs.Int("log-limit", 0, "maximum commits to classify (default 20000 or .vouch.yaml)")
	reviewsPath := fs.String("reviews", "", "review cache to load (default .vouch/reviews.json)")
	baseRef := fs.String("base", "", "only analyze lines added since this ref (PR scope)")
	parseCommandArgs(fs, args, valueFlags)

	path := "."
	if fs.NArg() > 0 {
		path = fs.Arg(0)
	}

	stats, err := scan.Scan(path, scan.Options{
		MaxFiles:    *maxFiles,
		LogLimit:    *logLimit,
		ReviewsPath: *reviewsPath,
		BaseRef:     *baseRef,
	})
	if err != nil {
		fail(err)
	}

	if *asJSON {
		data, err := encodeStats(stats)
		if err != nil {
			fail(err)
		}
		fmt.Println(string(data))
		return
	}
	printSummary(stats)
	fmt.Printf("\n  run `vouch report .` for the full HTML report\n")
}

func runReport(args []string) {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	out := fs.String("o", "vouch-report.html", "output HTML file")
	outLong := fs.String("out", "vouch-report.html", "output HTML file")
	maxFiles := fs.Int("max-files", 0, "maximum files to inspect (default 3000 or .vouch.yaml)")
	logLimit := fs.Int("log-limit", 0, "maximum commits to classify (default 20000 or .vouch.yaml)")
	jsonOut := fs.String("json-out", "", "also write JSON stats to this file")
	summary := fs.Bool("summary", false, "print the terminal summary")
	reviewsPath := fs.String("reviews", "", "review cache to load (default .vouch/reviews.json)")
	parseCommandArgs(fs, args, valueFlags)

	path := "."
	if fs.NArg() > 0 {
		path = fs.Arg(0)
	}
	target := *out
	if *outLong != "vouch-report.html" {
		target = *outLong
	}

	stats, err := scan.Scan(path, scan.Options{
		MaxFiles:    *maxFiles,
		LogLimit:    *logLimit,
		ReviewsPath: *reviewsPath,
	})
	if err != nil {
		fail(err)
	}

	abs, _ := filepath.Abs(target)
	if err := report.WriteHTML(stats, abs, version); err != nil {
		fail(err)
	}
	if *jsonOut != "" {
		data, err := encodeStats(stats)
		if err != nil {
			fail(err)
		}
		if err := os.WriteFile(*jsonOut, data, 0o644); err != nil {
			fail(err)
		}
	}
	if *summary {
		printSummary(stats)
	} else {
		fmt.Printf("vouch %s · %s\n", version, stats.Repo)
		fmt.Printf("agent-owned lines: %.1f%% (%s of %s)\n", stats.AIPercent(), commas(stats.AILines), commas(stats.TotalLines))
	}
	fmt.Printf("report written to %s\n", abs)
}

func encodeStats(stats *scan.Stats) ([]byte, error) {
	return json.MarshalIndent(struct {
		*scan.Stats
		AIPercent   float64 `json:"ai_percent"`
		AICommitPct float64 `json:"ai_commit_percent"`
	}{stats, stats.AIPercent(), stats.CommitPercent()}, "", "  ")
}

func runBadge(args []string) {
	fs := flag.NewFlagSet("badge", flag.ExitOnError)
	out := fs.String("o", "vouch-badge.svg", "output SVG file")
	outLong := fs.String("out", "vouch-badge.svg", "output SVG file")
	parseCommandArgs(fs, args, valueFlags)

	path := "."
	if fs.NArg() > 0 {
		path = fs.Arg(0)
	}
	target := *out
	if *outLong != "vouch-badge.svg" {
		target = *outLong
	}

	stats, err := scan.Scan(path, scan.DefaultOptions())
	if err != nil {
		fail(err)
	}

	abs, _ := filepath.Abs(target)
	if err := os.WriteFile(abs, badge.Render(stats), 0o644); err != nil {
		fail(err)
	}
	fmt.Printf("vouch %s · %s\n", version, stats.Repo)
	fmt.Printf("agent-owned lines: %.1f%%\n", stats.AIPercent())
	fmt.Printf("badge written to %s\n", abs)
}

type agentIdentity struct {
	Name  string
	Email string
}

var knownAgents = map[string]agentIdentity{
	"claude":   {"Claude", "noreply@anthropic.com"},
	"codex":    {"Codex", "noreply@openai.com"},
	"cursor":   {"Cursor", "cursoragent@cursor.com"},
	"copilot":  {"Copilot", "copilot@github.com"},
	"gemini":   {"Gemini", "gemini-code@google.com"},
	"aider":    {"Aider", "aider@aider.chat"},
	"devin":    {"Devin", "devin@cognition.ai"},
	"windsurf": {"Windsurf", "windsurf@codeium.com"},
	"opencode": {"OpenCode", "opencode@localhost"},
	"amp":      {"Amp", "amp@sourcegraph.com"},
}

type agentSession struct {
	Agent string `json:"agent"`
	Email string `json:"email"`
	Since string `json:"since"`
}

func runMark(args []string) {
	fs := flag.NewFlagSet("mark", flag.ExitOnError)
	agent := fs.String("agent", "", "agent name (claude, codex, cursor, copilot, ...)")
	clear := fs.Bool("clear", false, "clear the current session")
	parseCommandArgs(fs, args, valueFlags)

	path := "."
	if fs.NArg() > 0 {
		path = fs.Arg(0)
	}
	root, err := gitx.Root(path)
	if err != nil {
		fail(err)
	}
	gitDir, err := gitx.Run(root, "rev-parse", "--git-dir")
	if err != nil {
		fail(err)
	}
	dir := strings.TrimSpace(string(gitDir))
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}
	sessionPath := filepath.Join(dir, "vouch-session.json")

	if *clear {
		if err := os.Remove(sessionPath); err != nil && !os.IsNotExist(err) {
			fail(err)
		}
		fmt.Println("vouch: session cleared")
		return
	}
	if *agent == "" {
		fail(fmt.Errorf("--agent is required, e.g. vouch mark --agent claude"))
	}
	info, ok := knownAgents[strings.ToLower(*agent)]
	if !ok {
		var names []string
		for k := range knownAgents {
			names = append(names, k)
		}
		sort.Strings(names)
		fail(fmt.Errorf("unknown agent %q (known: %s)", *agent, strings.Join(names, ", ")))
	}

	data, _ := json.MarshalIndent(agentSession{
		Agent: info.Name,
		Email: info.Email,
		Since: time.Now().Format(time.RFC3339),
	}, "", "  ")
	if err := os.WriteFile(sessionPath, data, 0o644); err != nil {
		fail(err)
	}
	fmt.Printf("vouch: session marked as %s <%s>\n", info.Name, info.Email)
	fmt.Println("commits will carry a Co-authored-by trailer if the hook is installed (vouch hook install)")
}

func runHook(args []string) {
	fs := flag.NewFlagSet("hook", flag.ExitOnError)
	force := fs.Bool("force", false, "overwrite an existing prepare-commit-msg hook")
	remove := fs.Bool("uninstall", false, "remove the vouch hook")
	parseCommandArgs(fs, args, valueFlags)

	if fs.NArg() == 0 {
		fail(fmt.Errorf("usage: vouch hook install|uninstall [path]"))
	}
	action := fs.Arg(0)
	if action != "install" && action != "uninstall" {
		fail(fmt.Errorf("unknown hook action %q (use install or uninstall)", action))
	}
	path := "."
	if fs.NArg() > 1 {
		path = fs.Arg(1)
	}
	root, err := gitx.Root(path)
	if err != nil {
		fail(err)
	}
	hooks, err := gitx.Run(root, "rev-parse", "--git-path", "hooks")
	if err != nil {
		fail(err)
	}
	dir := strings.TrimSpace(string(hooks))
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}
	target := filepath.Join(dir, "prepare-commit-msg")

	if *remove || action == "uninstall" {
		data, err := os.ReadFile(target)
		if err != nil {
			fail(err)
		}
		if !strings.Contains(string(data), "installed by vouch") {
			fail(fmt.Errorf("%s was not installed by vouch", target))
		}
		if err := os.Remove(target); err != nil {
			fail(err)
		}
		fmt.Println("vouch: hook removed")
		return
	}

	data, err := os.ReadFile(target)
	switch {
	case err == nil && strings.Contains(string(data), "installed by vouch"):
		// Reinstalling our own hook is fine.
	case err == nil && !*force:
		fail(fmt.Errorf("%s already exists; re-run with --force to overwrite", target))
	case err != nil && !os.IsNotExist(err):
		fail(err)
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		fail(err)
	}
	if err := os.WriteFile(target, []byte(commitMsgHook), 0o755); err != nil {
		fail(err)
	}
	_ = os.Chmod(target, 0o755)
	fmt.Printf("vouch: installed %s\n", target)
	fmt.Println("now run: vouch mark --agent claude")
}

const commitMsgHook = `#!/bin/sh
# installed by vouch - https://github.com/yuan-of-code/vouch
# Appends an agent Co-authored-by trailer when a session is marked.
msgfile="$1"
gitdir=$(git rev-parse --git-dir 2>/dev/null) || exit 0
session="$gitdir/vouch-session.json"
[ -f "$session" ] || exit 0
agent=$(sed -n 's/.*"agent"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$session" | head -n 1)
email=$(sed -n 's/.*"email"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$session" | head -n 1)
[ -n "$agent" ] || exit 0
grep -qi "co-authored-by:.*$agent" "$msgfile" && exit 0
printf '\nCo-authored-by: %s <%s>\n' "$agent" "$email" >> "$msgfile"
`

func runReviews(args []string) {
	fs := flag.NewFlagSet("reviews", flag.ExitOnError)
	repoFlag := fs.String("github", "", "repository as owner/name")
	token := fs.String("token", "", "GitHub token (default GITHUB_TOKEN)")
	since := fs.Int("since", 180, "days of history")
	out := fs.String("out", ".vouch/reviews.json", "cache output path")
	maxPRs := fs.Int("max-prs", 100, "maximum merged pull requests")
	parseCommandArgs(fs, args, valueFlags)

	if *repoFlag == "" {
		fail(fmt.Errorf("--github owner/repo is required"))
	}
	parts := strings.SplitN(*repoFlag, "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		fail(fmt.Errorf("--github must look like owner/repo"))
	}
	tk := *token
	if tk == "" {
		tk = os.Getenv("GITHUB_TOKEN")
	}

	data, err := reviews.Sync(reviews.SyncOptions{
		Owner:     parts[0],
		Repo:      parts[1],
		Token:     tk,
		SinceDays: *since,
		MaxPRs:    *maxPRs,
	})
	if err != nil {
		fail(err)
	}
	if err := reviews.Save(*out, data); err != nil {
		fail(err)
	}
	fmt.Printf("vouch %s · %s\n", version, data.Repo)
	fmt.Printf("approved pull requests: %d\n", data.PullRequests)
	fmt.Printf("approved commits: %d\n", len(data.ApprovedCommits))
	fmt.Printf("cache written to %s\n", *out)
}

func runGate(args []string) {
	fs := flag.NewFlagSet("gate", flag.ExitOnError)
	maxFiles := fs.Int("max-files", 0, "maximum files to inspect (default 3000 or .vouch.yaml)")
	logLimit := fs.Int("log-limit", 0, "maximum commits to classify (default 20000 or .vouch.yaml)")
	reviewsPath := fs.String("reviews", "", "review cache to load (default .vouch/reviews.json)")
	baseRef := fs.String("base", "", "only analyze lines added since this ref (PR scope)")
	parseCommandArgs(fs, args, valueFlags)

	path := "."
	if fs.NArg() > 0 {
		path = fs.Arg(0)
	}
	root, err := gitx.Root(path)
	if err != nil {
		fail(err)
	}
	cfg, err := config.Load(root)
	if err != nil {
		fail(err)
	}
	stats, err := scan.Scan(path, scan.Options{
		MaxFiles:    *maxFiles,
		LogLimit:    *logLimit,
		ReviewsPath: *reviewsPath,
		BaseRef:     *baseRef,
	})
	if err != nil {
		fail(err)
	}

	checks := gate.Evaluate(stats, cfg)
	if len(checks) == 0 {
		fmt.Println("vouch gate: no thresholds configured in .vouch.yaml")
		return
	}

	fmt.Printf("vouch %s · %s @ %s\n\n", version, stats.Repo, stats.Head)
	if stats.Scope == "diff" {
		fmt.Printf("  scope     lines added since %s\n\n", stats.Base)
	}
	for _, c := range checks {
		if c.Skipped {
			fmt.Printf("  %-9s skipped — %s\n", c.Name, c.Note)
			continue
		}
		status := "PASS"
		if !c.Pass {
			status = "FAIL"
		}
		fmt.Printf("  %-9s %6.1f%%  %s %.1f%%  %s\n", c.Name, c.Actual, c.Mode, c.Limit, status)
	}

	if gate.Failed(checks) {
		fmt.Println("\ngate failed")
		os.Exit(2)
	}
	fmt.Println("\ngate passed")
}

func printSummary(s *scan.Stats) {
	fmt.Printf("vouch %s\n\n", version)
	fmt.Printf("  repo      %s @ %s (%s)\n", s.Repo, s.Head, s.Branch)
	if s.Scope == "diff" {
		fmt.Printf("  scope     lines added since %s\n", s.Base)
	}
	fmt.Printf("  commits   %s inspected · %s by agents (%.1f%%)\n",
		commas(s.TotalCommits), commas(s.AICommits), s.CommitPercent())
	fmt.Printf("  lines     %s · %s agent-owned (%.1f%%)\n",
		commas(s.TotalLines), commas(s.AILines), s.AIPercent())
	fmt.Printf("  files     %s scanned · %s skipped\n", commas(s.FilesScanned), commas(s.FilesSkipped))
	if s.ReviewsLoaded {
		fmt.Printf("  reviewed  %.1f%% of agent-owned lines passed an approving review\n", s.ReviewedPercent())
	}
	if len(s.Agents) > 0 {
		var parts []string
		for i, a := range s.Agents {
			if i == 4 {
				break
			}
			parts = append(parts, fmt.Sprintf("%s %s", a.Name, commas(a.Lines)))
		}
		fmt.Printf("  agents    %s\n", strings.Join(parts, " · "))
	}
	if len(s.Dirs) > 0 {
		var parts []string
		for i, d := range s.Dirs {
			if i == 4 {
				break
			}
			p := 0.0
			if d.Lines > 0 {
				p = float64(d.AILines) / float64(d.Lines) * 100
			}
			parts = append(parts, fmt.Sprintf("%s %.0f%%", d.Name, p))
		}
		fmt.Printf("  top dirs  %s\n", strings.Join(parts, " · "))
	}
	if s.Truncated {
		fmt.Printf("\n  note      history window reached; raise --log-limit for exact numbers\n")
	}
	if s.Shallow {
		fmt.Printf("\n  warning   shallow clone detected: history and blame are incomplete\n")
		fmt.Printf("            run `git fetch --unshallow` (or actions/checkout with fetch-depth: 0)\n")
	}
}

func commas(n int) string {
	s := fmt.Sprintf("%d", n)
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

func fail(err error) {
	fmt.Fprintln(os.Stderr, "vouch:", err)
	os.Exit(1)
}
