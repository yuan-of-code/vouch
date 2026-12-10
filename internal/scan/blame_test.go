package scan

import "testing"

func TestBlameHeader(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"

	// The first line of a blame group carries the line count.
	m := blameHeader.FindStringSubmatch(sha + " 1 1 5")
	if m == nil || m[1] != sha || m[2] != "1" || m[3] != "5" {
		t.Fatalf("group header not parsed: %#v", m)
	}

	// Continuation lines repeat the sha but must not be counted again.
	if m := blameHeader.FindStringSubmatch(sha + " 2 2"); m != nil {
		t.Fatalf("continuation line should not match: %#v", m)
	}

	// Boundary commits are prefixed with ^ in porcelain output.
	m = blameHeader.FindStringSubmatch("^" + sha + " 10 20 1")
	if m == nil || m[1] != sha {
		t.Fatalf("boundary header not parsed: %#v", m)
	}
}
