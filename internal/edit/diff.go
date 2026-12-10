package edit

import (
	"bytes"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// maxDiffCells bounds the LCS table of a comparison, after the common start
// and end of the two texts are left out.
const maxDiffCells = 4_000_000

// edit is one step of the script that turns the lines of a into those of b:
// ' ' keeps a[ai] (which is b[bi]), '-' drops a[ai], '+' adds b[bi]. ai and
// bi count the lines of both texts before the step.
type edit struct {
	kind   byte
	ai, bi int
}

// diffScript compares two texts line by line. The common start and end are
// kept without comparing; when the differing middle is too large for the
// table it is one removal of all its old lines and one addition of all its
// new lines, and compared is false.
func diffScript(a, b []string) (script []edit, compared bool) {
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	endA, endB := len(a), len(b)
	for endA > start && endB > start && a[endA-1] == b[endB-1] {
		endA, endB = endA-1, endB-1
	}
	script = make([]edit, 0, len(a)+len(b)-start-(len(a)-endA))
	for i := range start {
		script = append(script, edit{' ', i, i})
	}
	am, bm := a[start:endA], b[start:endB]
	compared = len(am)*len(bm) <= maxDiffCells
	if compared {
		script = appendLCS(script, am, bm, start)
	} else {
		for i := range am {
			script = append(script, edit{'-', start + i, start})
		}
		for j := range bm {
			script = append(script, edit{'+', endA, start + j})
		}
	}
	for k := range len(a) - endA {
		script = append(script, edit{' ', endA + k, endB + k})
	}
	return script, compared
}

// appendLCS adds the steps of the longest common subsequence of a and b,
// which sit at offset in the whole texts.
func appendLCS(script []edit, a, b []string, offset int) []edit {
	// lcs[i][j] is the LCS length of a[i:] and b[j:].
	w := len(b) + 1
	lcs := make([]int32, (len(a)+1)*w)
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i*w+j] = lcs[(i+1)*w+j+1] + 1
			} else {
				lcs[i*w+j] = max(lcs[(i+1)*w+j], lcs[i*w+j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			script = append(script, edit{' ', offset + i, offset + j})
			i, j = i+1, j+1
		case i < len(a) && (j == len(b) || lcs[(i+1)*w+j] >= lcs[i*w+j+1]):
			script = append(script, edit{'-', offset + i, offset + j})
			i++
		default:
			script = append(script, edit{'+', offset + i, offset + j})
			j++
		}
	}
	return script
}

// ChangedLines marks the lines of cur that are not part of the longest
// common subsequence with base. A differing middle too large to compare
// reports no line as changed.
func ChangedLines(base, cur string) []bool {
	a, b := splitLines(base), splitLines(cur)
	out := make([]bool, len(b))
	script, compared := diffScript(a, b)
	if !compared {
		return out
	}
	for _, e := range script {
		if e.kind == '+' {
			out[e.bi] = true
		}
	}
	return out
}

// DiffLine is a line of a unified diff: Kind is ' ' for a line both texts
// have, '+' added, '-' removed and '@' for a hunk header. Old and New are
// 1-based line numbers, 0 on the side that does not have the line.
type DiffLine struct {
	Kind     byte
	Text     string
	Old, New int
}

// UnifiedDiff compares two texts line by line and returns the changes with
// context lines around them, a header line before each hunk. Line endings
// are compared as they are and shown without the carriage return. Texts too
// large to compare are one hunk with the whole differing middle.
func UnifiedDiff(base, cur string, context int) []DiffLine {
	a, b := splitLines(base), splitLines(cur)
	script, _ := diffScript(a, b)
	text := func(e edit) string {
		if e.kind == '+' {
			return strings.TrimSuffix(b[e.bi], "\r")
		}
		return strings.TrimSuffix(a[e.ai], "\r")
	}
	var out []DiffLine
	for i := 0; i < len(script); {
		for i < len(script) && script[i].kind == ' ' {
			i++
		}
		if i == len(script) {
			break
		}
		// the hunk runs from the context before the change to the context
		// after the last change that is closer than two contexts to the next
		first := max(i-context, 0)
		last := i
		for k := i; k < len(script); k++ {
			if script[k].kind != ' ' {
				last = k
				continue
			}
			if k-last > 2*context {
				break
			}
		}
		end := min(last+context+1, len(script))
		out = append(out, hunk(script[first:end], text)...)
		i = end
	}
	return out
}

// hunk is the header and lines of one hunk.
func hunk(steps []edit, text func(edit) string) []DiffLine {
	var oldN, newN int
	lines := make([]DiffLine, 0, len(steps)+1)
	for _, e := range steps {
		l := DiffLine{Kind: e.kind, Text: text(e)}
		if e.kind != '+' {
			l.Old = e.ai + 1
			oldN++
		}
		if e.kind != '-' {
			l.New = e.bi + 1
			newN++
		}
		lines = append(lines, l)
	}
	// a side without lines starts at the line before the hunk
	oldStart, newStart := steps[0].ai+1, steps[0].bi+1
	if oldN == 0 {
		oldStart--
	}
	if newN == 0 {
		newStart--
	}
	header := DiffLine{Kind: '@', Text: fmt.Sprintf("@@ -%d,%d +%d,%d @@", oldStart, oldN, newStart, newN)}
	return append([]DiffLine{header}, lines...)
}

// DiffStat counts the added and removed lines of a diff.
func DiffStat(lines []DiffLine) (added, removed int) {
	for _, l := range lines {
		switch l.Kind {
		case '+':
			added++
		case '-':
			removed++
		}
	}
	return added, removed
}

// HunkStarts are the indexes of the hunk header lines.
func HunkStarts(lines []DiffLine) []int {
	var out []int
	for i, l := range lines {
		if l.Kind == '@' {
			out = append(out, i)
		}
	}
	return out
}

// Diff is the unified diff of the file as loaded or last saved against what a
// save would write, over every object (RUL-004 of the E5 plan).
func (w *Workspace) Diff(context int) []DiffLine {
	return UnifiedDiff(string(bytes.TrimPrefix(w.file.loaded, utf8BOM)), string(bytes.TrimPrefix(w.Bytes(), utf8BOM)), context)
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// nodesEqual compares two values: scalars by short tag and value, mappings
// by their keys in any order, sequences element by element.
func nodesEqual(a, b *yaml.Node) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Kind == yaml.DocumentNode && b.Kind == yaml.DocumentNode {
		return len(a.Content) == len(b.Content) && (len(a.Content) == 0 || nodesEqual(a.Content[0], b.Content[0]))
	}
	if a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case yaml.ScalarNode:
		return a.ShortTag() == b.ShortTag() && a.Value == b.Value
	case yaml.AliasNode:
		return a.Value == b.Value
	case yaml.SequenceNode:
		if len(a.Content) != len(b.Content) {
			return false
		}
		for i := range a.Content {
			if !nodesEqual(a.Content[i], b.Content[i]) {
				return false
			}
		}
		return true
	case yaml.MappingNode:
		if len(a.Content) != len(b.Content) {
			return false
		}
		seen := make(map[string]int, len(a.Content)/2)
		for i := 0; i+1 < len(a.Content); i += 2 {
			k := a.Content[i].Value
			if !nodesEqual(a.Content[i+1], nthValue(b, k, seen[k])) {
				return false
			}
			seen[k]++
		}
		return true
	}
	return true
}

// nthValue is the value of the n-th (from 0) occurrence of key in the
// mapping m: a file can repeat a key.
func nthValue(m *yaml.Node, key string, n int) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			if n == 0 {
				return m.Content[i+1]
			}
			n--
		}
	}
	return nil
}
