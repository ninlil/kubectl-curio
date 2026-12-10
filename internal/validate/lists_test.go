package validate

import (
	"testing"

	"go.yaml.in/yaml/v3"
)

func node(t *testing.T, text string) *yaml.Node {
	t.Helper()
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(text), &n); err != nil {
		t.Fatal(err)
	}
	return n.Content[0]
}

func TestCanonical(t *testing.T) {
	same := [][2]string{
		{"{a: 1, b: x}", "{b: x, a: 1}"},
		{"{a: 'x'}", `{a: "x"}`},
		{"base: &b {a: 1}\nuse: *b", "base: {a: 1}\nuse: {a: 1}"},
		{"{<<: {a: 1}, b: 2}", "{a: 1, b: 2}"},
	}
	for _, s := range same {
		if a, b := canonical(node(t, s[0])), canonical(node(t, s[1])); a != b {
			t.Errorf("canonical(%q) = %q, canonical(%q) = %q", s[0], a, s[1], b)
		}
	}
	differ := [][2]string{{"1", `"1"`}, {"[1, 2]", "[2, 1]"}, {"{a: 1}", "{a: 2}"}}
	for _, s := range differ {
		if canonical(node(t, s[0])) == canonical(node(t, s[1])) {
			t.Errorf("%q and %q are equal", s[0], s[1])
		}
	}
}

func TestMapKey(t *testing.T) {
	keys := []string{"containerPort", "protocol"}
	a, text, ok := mapKey(node(t, "{containerPort: 80, protocol: TCP}"), keys)
	if !ok || text != `containerPort "80", protocol "TCP"` {
		t.Errorf("mapKey = %q, %v", text, ok)
	}
	if b, _, _ := mapKey(node(t, "{protocol: TCP, containerPort: 80, name: x}"), keys); a != b {
		t.Error("key depends on order or other fields")
	}
	if _, _, ok := mapKey(node(t, "{name: x}"), keys); ok {
		t.Error("an element without keys has a key")
	}
	if _, _, ok := mapKey(node(t, "x"), keys); ok {
		t.Error("a scalar has a key")
	}
}
