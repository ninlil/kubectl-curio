package edit

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestFind(t *testing.T) {
	s := newSession(t)
	goTo(t, s, "spec.template")
	s.Collapse()
	if n := s.Find("IMAGE"); n != 3 {
		t.Fatalf("image matches = %d", n)
	}
	want := []string{containersPath + ".[0].image", containersPath + ".[0].imagePullPolicy", "spec.template.spec.imagePullSecrets"}
	var got []string
	for _, p := range s.find.matches {
		got = append(got, p.String())
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("matches %q, want %q", got, want)
	}
	p, ok, wrapped := s.FindNext(1, Path{"spec"})
	if !ok || wrapped || p.String() != want[0] {
		t.Errorf("next: %s %v %v", p, ok, wrapped)
	}
	s.Select(p)
	if s.Row().Path.String() != want[0] || s.FindIndex() != 1 {
		t.Error("collapsed parents open for a match")
	}
	if p, _, wrapped = s.FindNext(1, pathOf(want[2])); !wrapped || p.String() != want[0] {
		t.Errorf("wraps: %s %v", p, wrapped)
	}
	if p, _, wrapped = s.FindNext(-1, pathOf(want[0])); !wrapped || p.String() != want[2] {
		t.Errorf("wraps back: %s %v", p, wrapped)
	}
	if n := s.Find("nginx"); n == 0 {
		t.Error("values match")
	}
	if n := s.Find("[0] nginx"); n != 2 { // the container and the pull secret
		t.Errorf("labels match: %d", n)
	}
	if n := s.Find("zzz"); n != 0 {
		t.Error("no match")
	}
	if s.Find(""); s.FindQuery() != "" {
		t.Error("cleared")
	}

	// hidden fields only while shown; a change recomputes
	h := NewSession(newEditor(t, "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: x\n  uid: abc\nstatus:\n  replicas: 1\n"))
	if n := h.Find("uid"); n != 0 {
		t.Errorf("hidden: %d", n)
	}
	h.SetShowHidden(true)
	if n := h.Find("uid"); n != 1 {
		t.Errorf("shown hidden: %d", n)
	}
	goTo(t, h, "metadata.name")
	_ = h.Commit("uid-holder")
	if n := h.FindCount(); n != 2 {
		t.Errorf("after a change: %d", n)
	}
}

func TestFindView(t *testing.T) {
	s := newSession(t)
	goTo(t, s, "spec.replicas")
	v := s.SaveView()
	s.Find("imagePull")
	p, _, _ := s.FindNext(0, s.Row().Path)
	s.Select(p)
	s.RestoreView(v)
	if s.Row().Path.String() != "spec.replicas" {
		t.Errorf("restored at %s", s.Row().Path)
	}
}

func TestMarkMatches(t *testing.T) {
	spans := []Span{{Text: "  ▾ ", Role: RoleGlyph}, {Text: "image", Role: RoleKey}, {Text: ": ", Role: RolePunct}, {Text: "My-Image:IMAGE", Role: RoleString}}
	got := MarkMatches(spans, "image")
	want := []Span{
		{Text: "  ▾ ", Role: RoleGlyph},
		{Text: "image", Role: RoleKey, Match: true},
		{Text: ": ", Role: RolePunct},
		{Text: "My-", Role: RoleString},
		{Text: "Image", Role: RoleString, Match: true},
		{Text: ":", Role: RoleString},
		{Text: "IMAGE", Role: RoleString, Match: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("MarkMatches:\n%+v\nwant\n%+v", got, want)
	}
	if got := MarkMatches(spans, ""); !reflect.DeepEqual(got, spans) {
		t.Error("no query")
	}
	if got := MarkMatches([]Span{{Text: "ab", Role: RoleKey}, {Text: "cd", Role: RoleString}}, "bc"); got[0].Match || got[1].Match {
		t.Error("no match across spans")
	}
}

// pathOf splits a dotted path of the fixtures (no dots in keys).
func pathOf(s string) Path { return Path(strings.Split(s, ".")) }

// bigDeployment is a Deployment of about n lines: containers with env.
func bigDeployment(n int) string {
	var b strings.Builder
	b.WriteString("apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: big\nspec:\n  template:\n    spec:\n      containers:\n")
	lines := 8
	for c := 0; lines < n; c++ {
		fmt.Fprintf(&b, "      - name: c%d\n        image: img:%d\n        env:\n", c, c)
		lines += 3
		for e := 0; e < 50 && lines < n; e++ {
			fmt.Fprintf(&b, "        - name: VAR_%d\n          value: \"v%d\"\n", e, e)
			lines += 2
		}
	}
	return b.String()
}

// BenchmarkFind measures a find on a 5,000-line object (RISK-006): the
// first Find walks AllRows, later calls use the cache.
func BenchmarkFind(b *testing.B) {
	t := &testing.T{}
	s := NewSession(newEditor(t, bigDeployment(5000)))
	b.ResetTimer()
	for i := range b.N {
		s.Find(fmt.Sprintf("var_%d", i%50)) // a new query each time: no cache
	}
}
