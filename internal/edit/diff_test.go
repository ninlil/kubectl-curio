package edit

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestChangedLines(t *testing.T) {
	tests := []struct {
		base, cur string
		want      []bool
	}{
		{"a\nb\nc\n", "a\nb\nc\n", []bool{false, false, false}},
		{"a\nb\nc\n", "a\nx\nc\n", []bool{false, true, false}},
		{"a\nb\n", "a\nb\nc\n", []bool{false, false, true}},
		{"a\nb\nc\n", "a\nc\n", []bool{false, false}},
		{"", "a\n", []bool{true}},
		{"a\n", "", []bool{}},
	}
	for _, tt := range tests {
		if got := ChangedLines(tt.base, tt.cur); !slices.Equal(got, tt.want) {
			t.Errorf("ChangedLines(%q, %q) = %v, want %v", tt.base, tt.cur, got, tt.want)
		}
	}
	var x, y strings.Builder
	for i := range 2100 {
		fmt.Fprintf(&x, "x%d\n", i)
		fmt.Fprintf(&y, "y%d\n", i)
	}
	if got := ChangedLines(x.String(), y.String()); slices.Contains(got, true) {
		t.Error("large inputs should not be compared")
	}
	big := strings.Repeat("x\n", 5000)
	if got := ChangedLines(big, big+"y\n"); !slices.Equal(got[4999:], []bool{false, true}) {
		t.Error("a large text with a small change is compared")
	}
}

func TestNodesEqualWithDuplicateKeys(t *testing.T) {
	parse := func(s string) *yaml.Node {
		var n yaml.Node
		if err := yaml.Unmarshal([]byte(s), &n); err != nil {
			t.Fatal(err)
		}
		return &n
	}
	a := parse("a: 1\nb: 2\na: 3\n")
	if !nodesEqual(a, copyNode(a)) {
		t.Error("a document with a repeated key differs from its copy")
	}
	if nodesEqual(a, parse("a: 1\nb: 2\na: 4\n")) {
		t.Error("the second value of a repeated key is not compared")
	}
}

func diffText(lines []DiffLine) string {
	var b strings.Builder
	for _, l := range lines {
		if l.Kind == '@' {
			b.WriteString(l.Text + "\n")
			continue
		}
		b.WriteString(string(l.Kind) + l.Text + "\n")
	}
	return b.String()
}

// TEST-E5-004
func TestUnifiedDiff(t *testing.T) {
	lines := func(n int) string {
		var b strings.Builder
		for i := 1; i <= n; i++ {
			fmt.Fprintf(&b, "l%d\n", i)
		}
		return b.String()
	}
	replace := func(s string, pairs ...string) string { return strings.NewReplacer(pairs...).Replace(s) }
	tests := []struct {
		name, base, cur string
		context         int
		want            string
	}{
		{"no change", "a\nb\n", "a\nb\n", 3, ""},
		{"one changed line", "a\nb\nc\n", "a\nx\nc\n", 3, "@@ -1,3 +1,3 @@\n a\n-b\n+x\n c\n"},
		{"added and removed", "a\nb\nc\nd\n", "a\nc\nd\ne\n", 1, "@@ -1,4 +1,4 @@\n a\n-b\n c\n d\n+e\n"},
		{"change at first line", "a\nb\n", "x\nb\n", 1, "@@ -1,2 +1,2 @@\n-a\n+x\n b\n"},
		{"change at last line", "a\nb\n", "a\nx\n", 1, "@@ -1,2 +1,2 @@\n a\n-b\n+x\n"},
		{
			"overlapping context merges", lines(8), replace(lines(8), "l2\n", "x\n", "l6\n", "y\n"), 2,
			"@@ -1,8 +1,8 @@\n l1\n-l2\n+x\n l3\n l4\n l5\n-l6\n+y\n l7\n l8\n",
		},
		{
			"far changes are two hunks", lines(12), replace(lines(12), "l2\n", "x\n", "l11\n", "y\n"), 1,
			"@@ -1,3 +1,3 @@\n l1\n-l2\n+x\n l3\n@@ -10,3 +10,3 @@\n l10\n-l11\n+y\n l12\n",
		},
		{"new file", "", "a\nb\n", 3, "@@ -0,0 +1,2 @@\n+a\n+b\n"},
		{"empty result", "a\nb\n", "", 3, "@@ -1,2 +0,0 @@\n-a\n-b\n"},
		{"no final newline", "a\nb", "a\nx", 3, "@@ -1,2 +1,2 @@\n a\n-b\n+x\n"},
		{"crlf shown without carriage return", "a\r\nb\r\n", "a\r\nx\r\n", 3, "@@ -1,2 +1,2 @@\n a\n-b\n+x\n"},
		{"line endings changed", "a\n", "a\r\n", 3, "@@ -1,1 +1,1 @@\n-a\n+a\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := diffText(UnifiedDiff(tt.base, tt.cur, tt.context)); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
		})
	}
}

func TestUnifiedDiffNumbersStatAndHunks(t *testing.T) {
	d := UnifiedDiff("a\nb\nc\n", "a\nx\ny\nc\n", 1)
	if added, removed := DiffStat(d); added != 2 || removed != 1 {
		t.Errorf("DiffStat = +%d -%d", added, removed)
	}
	if got := HunkStarts(d); !slices.Equal(got, []int{0}) {
		t.Errorf("HunkStarts = %v", got)
	}
	wantNums := [][2]int{{0, 0}, {1, 1}, {2, 0}, {0, 2}, {0, 3}, {3, 4}}
	for i, l := range d {
		if [2]int{l.Old, l.New} != wantNums[i] {
			t.Errorf("line %d (%c) numbers %d/%d, want %v", i, l.Kind, l.Old, l.New, wantNums[i])
		}
	}
}

func TestUnifiedDiffLargeInput(t *testing.T) {
	var x, y strings.Builder
	for i := range 2100 {
		fmt.Fprintf(&x, "x%d\n", i)
		fmt.Fprintf(&y, "y%d\n", i)
	}
	base, cur := "top\n"+x.String()+"end\n", "top\n"+y.String()+"end\n"
	d := UnifiedDiff(base, cur, 3)
	if added, removed := DiffStat(d); added != 2100 || removed != 2100 {
		t.Errorf("DiffStat = +%d -%d", added, removed)
	}
	if got := HunkStarts(d); len(got) != 1 {
		t.Errorf("%d hunks, want one", len(got))
	}
	if d[0].Text != "@@ -1,2102 +1,2102 @@" {
		t.Errorf("header %q", d[0].Text)
	}
}

func TestWorkspaceDiff(t *testing.T) {
	path := copyFixture(t, "deployment-get.yaml", 0o600)
	w := openBound(t, path, schemaFixture)
	if d := w.Diff(3); len(d) != 0 {
		t.Fatalf("a clean workspace has a diff: %v", d)
	}
	commitAt(t, w.Current().Session(), "spec.replicas", "3")
	d := w.Diff(3)
	if a, r := DiffStat(d); a != 1 || r != 1 || len(HunkStarts(d)) != 1 {
		t.Fatalf("diff after an edit:\n%s", diffText(d))
	}
	if !strings.Contains(diffText(d), "-  replicas: 1\n+  replicas: 3\n") {
		t.Errorf("diff:\n%s", diffText(d))
	}
	if err := w.Save(SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	if d := w.Diff(3); len(d) != 0 {
		t.Errorf("the diff after a save is against the saved file: %v", d)
	}
}

func TestWorkspaceDiffAfterMove(t *testing.T) {
	w := openMulti(t, "multi.yaml")
	before := w.Diff(3)
	if len(before) != 0 {
		t.Fatalf("diff before a move: %v", before)
	}
	if _, err := w.Move(0, 1); err != nil {
		t.Fatal(err)
	}
	d := w.Diff(3)
	if added, removed := DiffStat(d); added == 0 || removed == 0 {
		t.Errorf("a move shows no moved text:\n%s", diffText(d))
	}
}

func TestWorkspaceDiffNewFile(t *testing.T) {
	w, err := NewSkeleton(filepath.Join(t.TempDir(), "new.yaml"), loadSchema(t, coreSchema), "v1", "ConfigMap")
	if err != nil {
		t.Fatal(err)
	}
	d := w.Diff(3)
	if added, removed := DiffStat(d); added == 0 || removed != 0 || d[0].Text[:8] != "@@ -0,0 " {
		t.Errorf("a new file is all added:\n%s", diffText(d))
	}
}
