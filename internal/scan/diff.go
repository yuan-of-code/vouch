package scan

import (
	"strconv"
	"strings"

	"github.com/yuan-of-code/vouch/internal/gitx"
)

type lineRange struct {
	start int
	end   int
}

// addedRanges returns the line ranges added by base...HEAD, per file.
func addedRanges(root, base string) (map[string][]lineRange, error) {
	out, err := gitx.Run(root, "diff", "--unified=0", "--no-color", "--no-ext-diff", "--no-prefix",
		base+"...HEAD", "--", ".")
	if err != nil {
		return nil, err
	}
	return parseDiff(out), nil
}

func parseDiff(out []byte) map[string][]lineRange {
	res := map[string][]lineRange{}
	current := ""
	for _, raw := range strings.Split(string(out), "\n") {
		line := strings.TrimRight(raw, "\r")
		switch {
		case strings.HasPrefix(line, "+++ "):
			p := strings.TrimPrefix(line, "+++ ")
			if p == "/dev/null" {
				current = ""
				continue
			}
			p = strings.TrimPrefix(p, "b/")
			current = p
			if _, ok := res[p]; !ok {
				res[p] = nil
			}
		case current == "":
			continue
		case strings.HasPrefix(line, "@@ "):
			// @@ -a,b +c,d @@
			i := strings.Index(line, " +")
			if i < 0 {
				continue
			}
			rest := line[i+2:]
			if sp := strings.IndexByte(rest, ' '); sp >= 0 {
				rest = rest[:sp]
			}
			parts := strings.SplitN(rest, ",", 2)
			start, err := strconv.Atoi(parts[0])
			if err != nil {
				continue
			}
			count := 1
			if len(parts) == 2 {
				if n, err := strconv.Atoi(parts[1]); err == nil {
					count = n
				}
			}
			if count > 0 {
				res[current] = append(res[current], lineRange{start: start, end: start + count - 1})
			}
		}
	}
	return res
}

// keeper returns a line filter for diff scope, or nil for whole-repo scope.
func keeper(ranges map[string][]lineRange, path string) func(int) bool {
	if ranges == nil {
		return nil
	}
	rs := ranges[path]
	return func(n int) bool {
		for _, r := range rs {
			if n >= r.start && n <= r.end {
				return true
			}
		}
		return false
	}
}
