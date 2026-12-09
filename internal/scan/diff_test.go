package scan

import "testing"

func TestParseDiff(t *testing.T) {
	raw := `diff --git a/a.ts b/a.ts
--- a/a.ts
+++ a.ts
@@ -1,2 +1,4 @@
-old
-old
+one
+two
+three
+four
@@ -10,0 +12,2 @@
+x
+y
diff --git a/gone.txt b/gone.txt
--- a/gone.txt
+++ /dev/null
@@ -1,3 +0,0 @@
-a
-b
-c
`
	ranges := parseDiff([]byte(raw))

	got := ranges["a.ts"]
	if len(got) != 2 {
		t.Fatalf("a.ts: got %d ranges, want 2: %+v", len(got), got)
	}
	if got[0] != (lineRange{start: 1, end: 4}) {
		t.Fatalf("first range = %+v", got[0])
	}
	if got[1] != (lineRange{start: 12, end: 13}) {
		t.Fatalf("second range = %+v", got[1])
	}
	if _, ok := ranges["gone.txt"]; ok {
		t.Fatal("deleted files should not produce ranges")
	}

	if keeper(ranges, "a.ts")(2) != true || keeper(ranges, "a.ts")(9) != false {
		t.Fatal("keeper should match only added lines")
	}
	if keeper(nil, "a.ts") != nil {
		t.Fatal("repo scope should use a nil keeper")
	}
}
