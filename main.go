package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/yuan-of-code/vouch/internal/badge"
	"github.com/yuan-of-code/vouch/internal/report"
	"github.com/yuan-of-code/vouch/internal/scan"
)

const version = "0.1.1"

// valueFlags are the flags that consume the following argument.
var valueFlags = map[string]bool{
	"o":         true,
	"out":       true,
	"max-files": true,
	"log-limit": true,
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
  vouch version

Flags:
  --json            print machine-readable JSON (scan)
  -o, --out FILE    output path (default vouch-report.html / vouch-badge.svg)
  --max-files N     inspect at most N files (default 3000)
  --log-limit N     classify at most N commits (default 20000)

Examples:
  vouch scan .
  vouch report . -o dark-code.html
  vouch scan --json . > vouch.json
`)
}

func runScan(args []string) {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "print JSON")
	maxFiles := fs.Int("max-files", 3000, "maximum files to inspect")
	logLimit := fs.Int("log-limit", 20000, "maximum commits to classify")
	parseCommandArgs(fs, args, valueFlags)

	path := "."
	if fs.NArg() > 0 {
		path = fs.Arg(0)
	}

	stats, err := scan.Scan(path, scan.Options{
		MaxFiles:    *maxFiles,
		MaxFileSize: scan.DefaultOptions().MaxFileSize,
		LogLimit:    *logLimit,
	})
	if err != nil {
		fail(err)
	}

	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(struct {
			*scan.Stats
			AIPercent   float64 `json:"ai_percent"`
			AICommitPct float64 `json:"ai_commit_percent"`
		}{stats, stats.AIPercent(), stats.CommitPercent()})
		return
	}
	printSummary(stats)
}

func runReport(args []string) {
	fs := flag.NewFlagSet("report", flag.ExitOnError)
	out := fs.String("o", "vouch-report.html", "output HTML file")
	outLong := fs.String("out", "vouch-report.html", "output HTML file")
	maxFiles := fs.Int("max-files", 3000, "maximum files to inspect")
	logLimit := fs.Int("log-limit", 20000, "maximum commits to classify")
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
		MaxFileSize: scan.DefaultOptions().MaxFileSize,
		LogLimit:    *logLimit,
	})
	if err != nil {
		fail(err)
	}

	abs, _ := filepath.Abs(target)
	if err := report.WriteHTML(stats, abs, version); err != nil {
		fail(err)
	}
	fmt.Printf("vouch %s · %s\n", version, stats.Repo)
	fmt.Printf("agent-owned lines: %.1f%% (%s of %s)\n", stats.AIPercent(), commas(stats.AILines), commas(stats.TotalLines))
	fmt.Printf("report written to %s\n", abs)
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

func printSummary(s *scan.Stats) {
	fmt.Printf("vouch %s\n\n", version)
	fmt.Printf("  repo      %s @ %s (%s)\n", s.Repo, s.Head, s.Branch)
	fmt.Printf("  commits   %s inspected · %s by agents (%.1f%%)\n",
		commas(s.TotalCommits), commas(s.AICommits), s.CommitPercent())
	fmt.Printf("  lines     %s · %s agent-owned (%.1f%%)\n",
		commas(s.TotalLines), commas(s.AILines), s.AIPercent())
	fmt.Printf("  files     %s scanned · %s skipped\n", commas(s.FilesScanned), commas(s.FilesSkipped))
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
	fmt.Printf("\n  run `vouch report .` for the full HTML report\n")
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
