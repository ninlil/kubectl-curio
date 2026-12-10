package tree

import (
	"reflect"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

func TestFindNamesFirstThenDescriptions(t *testing.T) {
	tests := []struct {
		q    string
		want []string
	}{
		// maxSurge comes first in the tree, but only its description matches
		{"MaxUnavailable", []string{"spec.strategy.rollingUpdate.maxUnavailable", "spec.strategy.rollingUpdate.maxSurge"}},
		{"rollback", []string{"spec.revisionHistoryLimit"}},
		{"no such field", nil},
		{"", nil},
	}
	for _, tt := range tests {
		t.Run(tt.q, func(t *testing.T) {
			tr := deployment(t)
			if n := tr.Find(tt.q); n != len(tt.want) {
				t.Errorf("Find = %d, want %d", n, len(tt.want))
			}
			var got []string
			for range tt.want {
				if ok, _ := tr.FindNext(1); !ok {
					t.Fatal("FindNext found nothing")
				}
				got = append(got, joinPath(tr.Selected().Path))
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("matches = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFindNextOpensAncestorsAndWraps(t *testing.T) {
	tr := deployment(t)
	tr.Find("maxunavailable")
	steps := []struct {
		d           int
		path        string
		index       int
		wantWrapped bool
	}{
		{1, "spec.strategy.rollingUpdate.maxUnavailable", 1, false},
		{1, "spec.strategy.rollingUpdate.maxSurge", 2, false},
		{1, "spec.strategy.rollingUpdate.maxUnavailable", 1, true},
		{-1, "spec.strategy.rollingUpdate.maxSurge", 2, true},
		{-1, "spec.strategy.rollingUpdate.maxUnavailable", 1, false},
	}
	for i, s := range steps {
		ok, wrapped := tr.FindNext(s.d)
		if got := joinPath(tr.Selected().Path); !ok || got != s.path || wrapped != s.wantWrapped || tr.FindIndex() != s.index {
			t.Fatalf("step %d: at %q (ok %v, wrapped %v, index %d), want %q (wrapped %v, index %d)",
				i, got, ok, wrapped, tr.FindIndex(), s.path, s.wantWrapped, s.index)
		}
	}
	for _, p := range []string{"spec", "spec.strategy", "spec.strategy.rollingUpdate"} {
		if !rowAt(t, tr, p).Expanded {
			t.Errorf("%s is not open", p)
		}
	}
}

func TestFindNextFromAnotherRow(t *testing.T) {
	tests := []struct {
		name, q, from string
		d             int
		want          string
		wantWrapped   bool
	}{
		{"after the row", "paused", "metadata", 1, "spec.paused", false},
		{"wraps to a name match", "paused", "status", 1, "spec.paused", true},
		{"before the row wraps", "paused", "kind", -1, "spec.paused", true},
		{"the row itself counts with 0", "paused", "spec.paused", 0, "spec.paused", false},
		{"descriptions when no name matches", "rollback", "metadata", 1, "spec.revisionHistoryLimit", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := deployment(t)
			if err := tr.OpenAt(strings.Split(tt.from, ".")); err != nil {
				t.Fatal(err)
			}
			tr.Find(tt.q)
			ok, wrapped := tr.FindNext(tt.d)
			if got := joinPath(tr.Selected().Path); !ok || got != tt.want || wrapped != tt.wantWrapped {
				t.Errorf("at %q (ok %v, wrapped %v), want %q (wrapped %v)", got, ok, wrapped, tt.want, tt.wantWrapped)
			}
		})
	}
}

func TestFindRestoreView(t *testing.T) {
	tr := deployment(t)
	moveTo(t, tr, "kind")
	before := paths(tr)
	v := tr.SaveView()
	tr.Find("maxsurge")
	tr.FindNext(1)
	if joinPath(tr.Selected().Path) != "spec.strategy.rollingUpdate.maxSurge" {
		t.Fatalf("selected %v", tr.Selected().Path)
	}
	tr.RestoreView(v)
	if got := joinPath(tr.Selected().Path); got != "kind" || !reflect.DeepEqual(paths(tr), before) {
		t.Errorf("after restore at %q with rows %v, want kind with %v", got, paths(tr), before)
	}
}

func TestFindSurvivesOrderChange(t *testing.T) {
	tr := deployment(t)
	n := tr.Find("seconds")
	tr.SetOrder(schema.OrderAlpha)
	if tr.FindQuery() != "seconds" || tr.FindCount() != n {
		t.Errorf("after the order change: query %q with %d matches, want %q with %d", tr.FindQuery(), tr.FindCount(), "seconds", n)
	}
}

func TestSplitMatches(t *testing.T) {
	tests := []struct {
		text, q string
		want    []Piece
	}{
		{"imagePullPolicy", "pull", []Piece{{Text: "image"}, {Text: "Pull", Match: true}, {Text: "Policy"}}},
		{"aXa", "a", []Piece{{Text: "a", Match: true}, {Text: "X"}, {Text: "a", Match: true}}},
		{"name", "", []Piece{{Text: "name"}}},
		{"name", "x", []Piece{{Text: "name"}}},
		{"", "x", []Piece{{Text: ""}}},
	}
	for _, tt := range tests {
		if got := SplitMatches(tt.text, tt.q); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("SplitMatches(%q, %q) = %v, want %v", tt.text, tt.q, got, tt.want)
		}
	}
}

func TestMarkMatchesOnlyNames(t *testing.T) {
	spans := []Span{{Text: "  ▸ ", Role: RoleGlyph}, {Text: "image", Role: RoleName}, {Text: "  image", Role: RoleType}}
	got := MarkMatches(spans, "MAG")
	want := []Span{
		{Text: "  ▸ ", Role: RoleGlyph},
		{Text: "i", Role: RoleName},
		{Text: "mag", Role: RoleName, Match: true},
		{Text: "e", Role: RoleName},
		{Text: "  image", Role: RoleType},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("MarkMatches = %v, want %v", got, want)
	}
	if cut := Truncate(got, 8, "…"); cut[2].Text != "ma" || !cut[2].Match {
		t.Errorf("Truncate dropped the match: %v", cut)
	}
}
