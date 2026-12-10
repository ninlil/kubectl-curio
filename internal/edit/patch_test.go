package edit

import (
	"strconv"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// patchDoc parses raw, copies it, and lets change edit the copy.
func patchDoc(t *testing.T, raw string, change func(root *yaml.Node)) (orig, cur *yaml.Node) {
	t.Helper()
	orig = &yaml.Node{}
	if err := yaml.Unmarshal([]byte(raw), orig); err != nil {
		t.Fatal(err)
	}
	cur = copyNode(orig)
	change(cur.Content[0])
	return orig, cur
}

// at finds the node at a dotted path; a number indexes a sequence.
func at(t *testing.T, n *yaml.Node, path string) *yaml.Node {
	t.Helper()
	for _, seg := range strings.Split(path, ".") {
		if i, err := strconv.Atoi(seg); err == nil && n.Kind == yaml.SequenceNode {
			n = n.Content[i]
			continue
		}
		if n = mapGet(n, seg); n == nil {
			t.Fatalf("no %q in path %s", seg, path)
		}
	}
	return n
}

func TestPatchDocument(t *testing.T) {
	tests := []struct {
		name   string
		file   string // a fixture, or raw when empty
		raw    string
		change func(t *testing.T, root *yaml.Node)
		want   string // the patched text; "" for a fallback
	}{
		{
			name: "plain keeps plain", file: "minimal-quotes.yaml", change: setScalar("plain", "!!str", "uno"),
			want: "plain: uno\nsingle: 'two'\ndouble: \"three\"\nnumber: 4\nword: text\nescaped: 'it''s'\ndq: \"say \\\"hi\\\"\"\n",
		},
		{
			name: "single stays single", file: "minimal-quotes.yaml", change: setScalar("single", "!!str", "it's"),
			want: "plain: one\nsingle: 'it''s'\ndouble: \"three\"\nnumber: 4\nword: text\nescaped: 'it''s'\ndq: \"say \\\"hi\\\"\"\n",
		},
		{
			name: "double stays double", file: "minimal-quotes.yaml", change: setScalar("double", "!!str", `a "b"`),
			want: "plain: one\nsingle: 'two'\ndouble: \"a \\\"b\\\"\"\nnumber: 4\nword: text\nescaped: 'it''s'\ndq: \"say \\\"hi\\\"\"\n",
		},
		{name: "old value with escapes", file: "minimal-quotes.yaml", change: func(t *testing.T, r *yaml.Node) {
			setScalar("escaped", "!!str", "x")(t, r)
			setScalar("dq", "!!str", "y")(t, r)
		}, want: "plain: one\nsingle: 'two'\ndouble: \"three\"\nnumber: 4\nword: text\nescaped: 'x'\ndq: \"y\"\n"},
		{
			name: "number to number", file: "minimal-quotes.yaml", change: setScalar("number", "!!int", "5"),
			want: "plain: one\nsingle: 'two'\ndouble: \"three\"\nnumber: 5\nword: text\nescaped: 'it''s'\ndq: \"say \\\"hi\\\"\"\n",
		},
		{
			name: "number to string needs quotes", file: "minimal-quotes.yaml", change: setScalar("number", "!!str", "123"),
			want: "plain: one\nsingle: 'two'\ndouble: \"three\"\nnumber: \"123\"\nword: text\nescaped: 'it''s'\ndq: \"say \\\"hi\\\"\"\n",
		},
		{
			name: "string to number", file: "minimal-quotes.yaml", change: setScalar("word", "!!int", "7"),
			want: "plain: one\nsingle: 'two'\ndouble: \"three\"\nnumber: 4\nword: 7\nescaped: 'it''s'\ndq: \"say \\\"hi\\\"\"\n",
		},
		{
			name: "true as string is quoted", file: "minimal-quotes.yaml", change: setScalar("plain", "!!str", "true"),
			want: "plain: \"true\"\nsingle: 'two'\ndouble: \"three\"\nnumber: 4\nword: text\nescaped: 'it''s'\ndq: \"say \\\"hi\\\"\"\n",
		},
		{
			name: "leading star is quoted", file: "minimal-quotes.yaml", change: setScalar("plain", "!!str", "*x"),
			want: "plain: '*x'\nsingle: 'two'\ndouble: \"three\"\nnumber: 4\nword: text\nescaped: 'it''s'\ndq: \"say \\\"hi\\\"\"\n",
		},
		{
			name: "quoted number string to int is plain", file: "minimal-quotes.yaml", change: setScalar("single", "!!int", "9"),
			want: "plain: one\nsingle: 9\ndouble: \"three\"\nnumber: 4\nword: text\nescaped: 'it''s'\ndq: \"say \\\"hi\\\"\"\n",
		},
		{name: "comments and blanks stay", file: "minimal-comments.yaml", change: func(t *testing.T, r *yaml.Node) {
			setScalar("name", "!!str", "api")(t, r)
			setScalar("replicas", "!!int", "10")(t, r)
			setScalar("spec.image", "!!str", "nginx:1.26")(t, r)
		}, want: "# head comment of the file\nname: api   # trailing comment\n# a comment line\n\nreplicas: 10 # keep me\n\nspec:\n  # about image\n  image: \"nginx:1.26\"\t# tab comment\n"},
		{name: "multibyte before and in value", file: "minimal-multibyte.yaml", change: func(t *testing.T, r *yaml.Node) {
			setScalar("café", "!!str", "è")(t, r)
			setScalar("名前", "!!str", "新しい")(t, r)
			setScalar("list.0.日本", "!!str", "大きい")(t, r)
		}, want: "café: è\n名前: \"新しい\"\nlist:\n  - 日本: 大きい\n"},
		{name: "crlf kept", file: "minimal-crlf.yaml", change: func(t *testing.T, r *yaml.Node) {
			setScalar("name", "!!str", "api")(t, r)
			setScalar("labels.app", "!!str", "api")(t, r)
		}, want: "name: api\r\nreplicas: 3\r\nlabels:\r\n  app: api # note\r\n"},
		{
			name: "no final newline kept", file: "minimal-noeol.yaml", change: setScalar("replicas", "!!int", "4"),
			want: "name: web\nreplicas: 4",
		},
		{name: "unindented sequences", file: "minimal-seq.yaml", change: func(t *testing.T, r *yaml.Node) {
			setScalar("spec.ports.1.port", "!!int", "8443")(t, r)
			setScalar("spec.args.0", "!!str", "--uno")(t, r)
		}, want: "spec:\n  ports:\n  - name: http\n    port: 80\n  - name: https\n    port: 8443\n  args:\n  - --uno\n  - --two\n"},
		{name: "no edit gives raw", file: "minimal-comments.yaml", change: func(*testing.T, *yaml.Node) {}, want: "same"},

		{name: "anchored scalar", file: "minimal-anchor.yaml", change: setScalar("named", "!!str", "x")},
		{
			name: "scalar inside anchored mapping", file: "minimal-anchor.yaml", change: setScalar("base.size", "!!int", "2"),
			want: "base: &base\n  size: 2\ncopy: *base\nnamed: &n value\n",
		},
		{name: "alias changed", file: "minimal-anchor.yaml", change: func(t *testing.T, r *yaml.Node) {
			at(t, r, "copy").Value = "other"
		}},
		{name: "flow mapping", file: "minimal-flow.yaml", change: setScalar("labels.app", "!!str", "api")},
		{name: "flow sequence", file: "minimal-flow.yaml", change: setScalar("ports.0", "!!int", "81")},
		{name: "literal block", file: "minimal-block-scalar.yaml", change: setScalar("script", "!!str", "x")},
		{name: "folded block", file: "minimal-block-scalar.yaml", change: setScalar("folded", "!!str", "x")},
		{name: "multi-line plain", file: "minimal-block-scalar.yaml", change: setScalar("multi", "!!str", "x")},
		{name: "multi-line quoted", file: "minimal-block-scalar.yaml", change: setScalar("quoted", "!!str", "x")},
		{
			name: "merge key", file: "minimal-merge.yaml", change: setScalar("item.name", "!!str", "y"),
			want: "defaults: &defaults\n  size: 1\nitem:\n  <<: *defaults\n  name: y\n",
		},
		{name: "implicit null", raw: "a:\nb: 1\n", change: setScalar("a", "!!str", "x")},
		{name: "explicit tag", raw: "a: !!str 5\n", change: setScalar("a", "!!str", "6")},
		{name: "new value with line break", file: "minimal-quotes.yaml", change: setScalar("plain", "!!str", "a\nb")},
		{name: "key order changed", raw: "a: 1\nb: 2\n", change: func(_ *testing.T, r *yaml.Node) {
			r.Content[0], r.Content[2] = r.Content[2], r.Content[0]
			r.Content[1], r.Content[3] = r.Content[3], r.Content[1]
		}},
		{name: "sequence length changed", file: "minimal-seq.yaml", change: func(t *testing.T, r *yaml.Node) {
			a := at(t, r, "spec.args")
			a.Content = a.Content[:1]
		}},
		{name: "key renamed", raw: "a: 1\n", change: func(_ *testing.T, r *yaml.Node) { r.Content[0].Value = "b" }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			raw := tc.raw
			if tc.file != "" {
				raw = string(readTestdata(t, tc.file))
			}
			orig, cur := patchDoc(t, raw, func(r *yaml.Node) { tc.change(t, r) })
			got, ok := patchDocument(raw, orig, cur)
			switch tc.want {
			case "":
				if ok {
					t.Fatalf("patched, want a fallback:\n%s", got)
				}
			case "same":
				if !ok || got != raw {
					t.Fatalf("ok=%v, want the raw text unchanged:\n%s", ok, got)
				}
			default:
				if !ok || got != tc.want {
					t.Fatalf("ok=%v, got:\n%q\nwant:\n%q", ok, got, tc.want)
				}
			}
		})
	}
}

// setScalar changes the scalar at path.
func setScalar(path, tag, value string) func(*testing.T, *yaml.Node) {
	return func(t *testing.T, root *yaml.Node) {
		n := at(t, root, path)
		n.Value, n.Tag = value, tag
	}
}

func TestPatchSafetyNet(t *testing.T) {
	// A span that holds more than the value would, once replaced, parse
	// to something else than cur: the patched text is refused.
	raw := "a: 1\nb: 2\n"
	orig, cur := patchDoc(t, raw, func(r *yaml.Node) {
		r.Content[1].Value = "9"
		r.Content[3].Value = "8"
	})
	if got, ok := patchDocument(raw, orig, cur); !ok || got != "a: 9\nb: 8\n" {
		t.Fatalf("setup: ok=%v %q", ok, got)
	}
	// The original claims a position that is not the scalar's.
	orig, cur = patchDoc(t, raw, func(r *yaml.Node) { r.Content[1].Value = "9" })
	orig.Content[0].Content[1].Line = 2
	orig.Content[0].Content[1].Column = 4
	if got, ok := patchDocument(raw, orig, cur); ok {
		t.Fatalf("a wrong position was patched:\n%s", got)
	}
}

func TestPatchRepeatedKeys(t *testing.T) {
	raw := "a: 1\na: 2\n"
	orig, cur := patchDoc(t, raw, func(r *yaml.Node) { r.Content[3].Value = "5" })
	if got, ok := patchDocument(raw, orig, cur); !ok || got != "a: 1\na: 5\n" {
		t.Fatalf("ok=%v %q", ok, got)
	}
}

// TestFallbackRate records how often a save is a patch (ALT-001): one scalar
// edit, one removed entry and one added entry on each recorded fixture. It
// logs, it does not fail.
func TestFallbackRate(t *testing.T) {
	tests := []struct {
		file, scalar, removed, added, value string
	}{
		{"deployment-get.yaml", "spec.replicas", "spec.replicas", "spec.minReadySeconds", "5"},
		{"list-get.yaml", "spec.replicas", "spec.replicas", "spec.minReadySeconds", "5"},
		{"multi.yaml", "spec.replicas", "spec.replicas", "spec.minReadySeconds", "5"},
		{"comments.yaml", "spec.replicas", "spec.replicas", "spec.minReadySeconds", "5"},
		{"indent4.yaml", "spec.replicas", "spec.replicas", "spec.minReadySeconds", "5"},
		{"configmap.yaml", "metadata.name", "metadata.labels", "immutable", "true"},
	}
	for _, tt := range tests {
		for _, kind := range []string{"scalar", "removed entry", "added entry"} {
			w := openMulti(t, tt.file)
			in := readFixture(t, tt.file)
			s := w.Objects()[0].Session()
			switch kind {
			case "scalar":
				v := "7"
				if tt.scalar == "metadata.name" {
					v = "other"
				}
				commitAt(t, s, tt.scalar, v)
			case "removed entry":
				if err := s.GoTo(strings.Split(tt.removed, ".")); err != nil || !s.Delete() {
					t.Fatalf("%s: cannot delete %s: %v", tt.file, tt.removed, err)
				}
			default:
				commitAt(t, s, tt.added, tt.value)
			}
			t.Logf("%-20s %-14s lines changed %3d of %3d", tt.file, kind, diffCount(in, string(w.Bytes())), strings.Count(in, "\n"))
		}
	}
}

// removeKey drops the entry at the dotted path from the copy.
func removeKey(path string) func(*testing.T, *yaml.Node) {
	return func(t *testing.T, root *yaml.Node) {
		parent, key := root, path
		if i := strings.LastIndex(path, "."); i >= 0 {
			parent, key = at(t, root, path[:i]), path[i+1:]
		}
		dropKey(parent, key)
	}
}

func TestPatchRemovesEntries(t *testing.T) {
	tests := []struct {
		name   string
		raw    string
		change func(*testing.T, *yaml.Node)
		want   string // "" for a fallback
	}{
		{"a middle entry", "a: 1\nb: 2\nc: 3\n", removeKey("b"), "a: 1\nc: 3\n"},
		{"the first entry", "a: 1\nb: 2\n", removeKey("a"), "b: 2\n"},
		{"the last entry", "a: 1\nb: 2\n", removeKey("b"), "a: 1\n"},
		{"a nested block", "meta:\n  keep: 1\n  drop:\n    x: 1\n    y:\n      - z\n  tail: 2\nnext: 3\n", removeKey("meta.drop"), "meta:\n  keep: 1\n  tail: 2\nnext: 3\n"},
		{"an unindented sequence", "list:\n- a\n- b\nnext: 1\n", removeKey("list"), "next: 1\n"},
		{"the head comment goes with it", "# about a\na: 1\n# about b\nb: 2\n", removeKey("a"), "# about b\nb: 2\n"},
		{"the other head comment stays", "# about a\na: 1\n# about b\nb: 2\n", removeKey("b"), "# about a\na: 1\n"},
		{"a blank line stops the head comment", "# file\n\n# about a\na: 1\nb: 2\n", removeKey("a"), "# file\n\nb: 2\n"},
		{"comments after the entry stay", "a: 1\nb: 2 # note\n\n# foot\n", removeKey("b"), "a: 1\n\n# foot\n"},
		{"a block scalar", "a: |\n  one\n\n  two\nb: 1\n", removeKey("a"), "b: 1\n"},
		{"a removal and a changed value", "a: 1\nb: 2\nc: 3\n", func(t *testing.T, r *yaml.Node) {
			removeKey("b")(t, r)
			setScalar("c", "!!int", "4")(t, r)
		}, "a: 1\nc: 4\n"},
		{"two removals", "a: 1\nb: 2\nc: 3\nd: 4\n", func(t *testing.T, r *yaml.Node) {
			removeKey("b")(t, r)
			removeKey("d")(t, r)
		}, "a: 1\nc: 3\n"},
		{"crlf", "a: 1\r\nb: 2\r\nc: 3\r\n", removeKey("b"), "a: 1\r\nc: 3\r\n"},
		{"no final newline", "a: 1\nb: 2", removeKey("b"), "a: 1"},
		{"the second key of a list item", "items:\n- name: x\n  v: 1\n", removeKey("items.0.v"), "items:\n- name: x\n"},

		{"the first key of a list item", "items:\n- name: x\n  v: 1\n", removeKey("items.0.name"), ""},
		{"a flow mapping", "m: {a: 1, b: 2}\n", removeKey("m.a"), ""},
		{"every entry of a mapping", "m:\n  a: 1\nz: 1\n", removeKey("m.a"), ""},
		{"a key added", "a: 1\n", func(_ *testing.T, r *yaml.Node) {
			r.Content = append(r.Content, scalarNode("b"), scalarNode("2"))
		}, ""},
		{"an entry removed and the order changed", "a: 1\nb: 2\nc: 3\n", func(t *testing.T, r *yaml.Node) {
			removeKey("a")(t, r)
			r.Content[0], r.Content[2] = r.Content[2], r.Content[0]
			r.Content[1], r.Content[3] = r.Content[3], r.Content[1]
		}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			orig, cur := patchDoc(t, tc.raw, func(r *yaml.Node) { tc.change(t, r) })
			got, ok := patchDocument(tc.raw, orig, cur)
			switch {
			case tc.want == "" && ok:
				t.Fatalf("patched, want a fallback:\n%s", got)
			case tc.want != "" && (!ok || got != tc.want):
				t.Fatalf("ok=%v, got:\n%q\nwant:\n%q", ok, got, tc.want)
			}
		})
	}
}

func scalarNode(v string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v}
}
