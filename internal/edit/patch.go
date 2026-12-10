package edit

import (
	"slices"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// patchEdit replaces the runes [from, to) of a line (both 0-based, rune
// counts, line 1-based) with text, or, when delTo is set, deletes the lines
// from line to delTo (both 1-based, inclusive).
type patchEdit struct {
	line, from, to int
	text           string
	delTo          int
}

// patchDocument returns raw with every scalar that differs between orig, the
// parse of raw, and cur replaced in place, and every entry of a block
// mapping that cur lacks deleted with its lines, so comments, blank lines,
// indentation and line endings stay. It reports false when the two documents
// differ in anything else (an added or moved key, a changed list), or when
// the patched text does not parse to cur; the caller then encodes cur
// instead.
func patchDocument(raw string, orig, cur *yaml.Node) (string, bool) {
	var edits []patchEdit
	lines := strings.Split(raw, "\n")
	if !collectPatches(lines, orig, cur, false, &edits) {
		return "", false
	}
	if len(edits) == 0 {
		return raw, true
	}
	// Edits are applied from the last to the first so the columns of the
	// earlier ones stay valid.
	sort.SliceStable(edits, func(i, j int) bool {
		a, b := edits[i], edits[j]
		if a.line != b.line {
			return a.line > b.line
		}
		return a.from > b.from
	})
	for _, e := range edits {
		if e.delTo > 0 {
			lines = slices.Delete(lines, e.line-1, e.delTo)
			continue
		}
		lines[e.line-1] = applyPatch(lines[e.line-1], e)
	}
	out := strings.Join(lines, "\n")
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(out), &doc); err != nil || !nodesEqual(&doc, asDocument(cur)) {
		return "", false
	}
	return out, true
}

// asDocument wraps a root node in a document node when it is not one.
func asDocument(n *yaml.Node) *yaml.Node {
	if n.Kind == yaml.DocumentNode {
		return n
	}
	return &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{n}}
}

// applyPatch replaces the span of one line, keeping a trailing \r.
func applyPatch(line string, e patchEdit) string {
	content, cr := strings.CutSuffix(line, "\r")
	r := []rune(content)
	out := string(r[:e.from]) + e.text + string(r[e.to:])
	if cr {
		out += "\r"
	}
	return out
}

// collectPatches walks the original and the edited node together and adds
// an edit for each changed scalar. It reports false at the first structural
// difference or scalar that cannot be patched.
func collectPatches(lines []string, o, c *yaml.Node, inFlow bool, edits *[]patchEdit) bool {
	if o == nil || c == nil {
		return o == c
	}
	if o.Kind == yaml.DocumentNode || c.Kind == yaml.DocumentNode {
		if o.Kind != c.Kind || len(o.Content) != len(c.Content) {
			return false
		}
		for i := range o.Content {
			if !collectPatches(lines, o.Content[i], c.Content[i], inFlow, edits) {
				return false
			}
		}
		return true
	}
	if o.Kind != c.Kind || o.Style&yaml.FlowStyle != c.Style&yaml.FlowStyle {
		return false
	}
	switch o.Kind {
	case yaml.AliasNode:
		return o.Value == c.Value
	case yaml.ScalarNode:
		if nodesEqual(o, c) {
			return true
		}
		e, ok := scalarEdit(lines, o, c, inFlow)
		if ok {
			*edits = append(*edits, e)
		}
		return ok
	case yaml.SequenceNode, yaml.MappingNode:
		if o.Kind == yaml.MappingNode && len(c.Content) < len(o.Content) {
			return collectRemovals(lines, o, c, inFlow || o.Style&yaml.FlowStyle != 0, edits)
		}
		if len(o.Content) != len(c.Content) {
			return false
		}
		flow := inFlow || o.Style&yaml.FlowStyle != 0
		isMap := o.Kind == yaml.MappingNode
		for i := range o.Content {
			if isMap && i%2 == 0 {
				if !sameKey(o.Content[i], c.Content[i]) {
					return false
				}
				continue
			}
			if !collectPatches(lines, o.Content[i], c.Content[i], flow, edits) {
				return false
			}
		}
		return true
	}
	return false
}

// sameKey reports whether two mapping keys are the same text.
func sameKey(a, b *yaml.Node) bool {
	return a.Kind == b.Kind && a.Value == b.Value
}

// scalarEdit makes the edit that turns the original scalar o into c.
func scalarEdit(lines []string, o, c *yaml.Node, inFlow bool) (patchEdit, bool) {
	const unpatchable = yaml.LiteralStyle | yaml.FoldedStyle | yaml.TaggedStyle
	if inFlow || o.Style&unpatchable != 0 || o.Anchor != "" || o.Line < 1 || o.Line > len(lines) {
		return patchEdit{}, false
	}
	from, to, ok := scalarSpan(lines[o.Line-1], o.Column, o)
	if !ok {
		return patchEdit{}, false
	}
	token, ok := scalarToken(o, c)
	if !ok {
		return patchEdit{}, false
	}
	return patchEdit{line: o.Line, from: from, to: to, text: token}, true
}

// scalarSpan finds the rune span of the scalar n on its line: col is the
// 1-based rune column the parser reports. The span is checked by parsing it
// again to the value of n, which also refuses a scalar that goes on over
// several lines.
func scalarSpan(line string, col int, n *yaml.Node) (from, to int, ok bool) {
	r := []rune(strings.TrimSuffix(line, "\r"))
	from = col - 1
	if from < 0 || from >= len(r) || (n.Value == "" && n.Style&(yaml.SingleQuotedStyle|yaml.DoubleQuotedStyle) == 0) {
		return 0, 0, false
	}
	switch {
	case n.Style&yaml.DoubleQuotedStyle != 0:
		to, ok = quotedEnd(r, from, '"', true)
	case n.Style&yaml.SingleQuotedStyle != 0:
		to, ok = quotedEnd(r, from, '\'', false)
	default:
		to, ok = plainEnd(r, from)
	}
	if !ok {
		return 0, 0, false
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(string(r[from:to])), &doc); err != nil ||
		len(doc.Content) != 1 || doc.Content[0].Kind != yaml.ScalarNode || doc.Content[0].Value != n.Value {
		return 0, 0, false
	}
	return from, to, true
}

// quotedEnd returns the end of the quoted scalar starting at r[from], which
// must end on the line.
func quotedEnd(r []rune, from int, quote rune, backslash bool) (int, bool) {
	if r[from] != quote {
		return 0, false
	}
	for i := from + 1; i < len(r); i++ {
		switch {
		case backslash && r[i] == '\\':
			i++
		case r[i] == quote && !backslash && i+1 < len(r) && r[i+1] == quote:
			i++
		case r[i] == quote:
			return i + 1, true
		}
	}
	return 0, false
}

// plainEnd returns the end of the plain scalar starting at r[from]: the end
// of the line, or the start of a trailing comment, without trailing blanks.
func plainEnd(r []rune, from int) (int, bool) {
	end := len(r)
	for i := from + 1; i < len(r); i++ {
		if r[i] == '#' && (r[i-1] == ' ' || r[i-1] == '\t') {
			end = i
			break
		}
	}
	for end > from && (r[end-1] == ' ' || r[end-1] == '\t') {
		end--
	}
	return end, end > from
}

// scalarToken is the text of the new scalar c in the place of o. A quoted
// string stays quoted in the same style when that can express it; the
// encoder decides whether a plain value needs quotes.
func scalarToken(o, c *yaml.Node) (string, bool) {
	if strings.ContainsAny(c.Value, "\r\n") {
		return "", false
	}
	n := &yaml.Node{Kind: yaml.ScalarNode, Tag: c.ShortTag(), Value: c.Value}
	if n.Tag == "!!str" {
		n.Style = o.Style & (yaml.SingleQuotedStyle | yaml.DoubleQuotedStyle)
	}
	out, err := yaml.Marshal(n)
	if err != nil {
		return "", false
	}
	token := strings.TrimSuffix(string(out), "\n")
	if token == "" || strings.ContainsAny(token, "\r\n") {
		return "", false
	}
	return token, true
}

// collectRemovals handles a block mapping that lost entries: the keys of c
// must be those of o in the same order, and each entry that is gone is
// deleted from the text.
func collectRemovals(lines []string, o, c *yaml.Node, flow bool, edits *[]patchEdit) bool {
	if flow {
		return false
	}
	j := 0
	for i := 0; i+1 < len(o.Content); i += 2 {
		if j+1 < len(c.Content) && sameKey(o.Content[i], c.Content[j]) {
			if !collectPatches(lines, o.Content[i+1], c.Content[j+1], false, edits) {
				return false
			}
			j += 2
			continue
		}
		e, ok := entryLines(lines, o.Content[i])
		if !ok {
			return false
		}
		*edits = append(*edits, e)
	}
	return j == len(c.Content)
}

// entryLines is the deletion of a block mapping entry: its key line, the
// comment lines right above it, and the lines below that are indented more
// than the key or are items of a sequence at its indentation. Comments and
// blank lines after the last such line stay.
func entryLines(lines []string, key *yaml.Node) (patchEdit, bool) {
	first := key.Line
	if key.Kind != yaml.ScalarNode || first < 1 || first > len(lines) {
		return patchEdit{}, false
	}
	line := []rune(strings.TrimSuffix(lines[first-1], "\r"))
	indent := key.Column - 1
	if indent < 0 || indent > len(line) || strings.TrimSpace(string(line[:indent])) != "" {
		return patchEdit{}, false // the key follows something on its line, such as the "- " of a list item
	}
	last := first
	for i := first + 1; i <= len(lines); i++ {
		text := strings.TrimSuffix(lines[i-1], "\r")
		trimmed := strings.TrimSpace(text)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		deeper := len(text)-len(strings.TrimLeft(text, " ")) > indent
		item := len(text)-len(strings.TrimLeft(text, " ")) == indent && (trimmed == "-" || strings.HasPrefix(trimmed, "- "))
		if !deeper && !item {
			break
		}
		last = i
	}
	start := first
	if key.HeadComment != "" {
		for n := strings.Count(key.HeadComment, "\n") + 1; n > 0 && start > 1 && strings.HasPrefix(strings.TrimSpace(lines[start-2]), "#"); n-- {
			start--
		}
	}
	return patchEdit{line: start, delTo: last}, true
}
