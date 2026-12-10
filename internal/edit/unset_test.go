package edit

import (
	"os"
	"slices"
	"strings"
	"testing"
)

const unsetDeployment = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  labels:
    app: web
  uid: abc
spec:
  replicas: 0
  paused: false
  revisionHistoryLimit: null
  minReadySeconds: 3
  template:
    spec:
      containers:
        - name: web
          image: nginx
          env: []
  strategy: {}
status:
  readyReplicas: 1
extra: value
`

func unsetSession(t *testing.T, text string) *Session {
	t.Helper()
	return NewSession(editorFor(t, schemaFixture, text))
}

func unsetFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("../../testdata/edit/" + name) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func paths(rows []Row) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Path.String()
	}
	return out
}

func isSchemaField(r Row) bool {
	switch r.Kind {
	case RowObject, RowArray, RowMap, RowScalar:
		return true
	}
	return false
}

// TestHideUnsetIsPresenceOfTheKey is TEST-TV-014: for all four combinations
// of the two filters, a field is hidden by z exactly when the document has
// no key for it, whatever the value is.
func TestHideUnsetIsPresenceOfTheKey(t *testing.T) {
	texts := map[string]string{
		"values":   unsetDeployment,
		"get":      unsetFile(t, "deployment-get.yaml"),
		"problems": unsetFile(t, "deployment-problems.yaml"),
	}
	for name, text := range texts {
		for _, hidden := range []bool{false, true} {
			s := unsetSession(t, text)
			s.ed.SetShowHidden(hidden)
			s.ed.forceAll = true // open every set container
			all := s.ed.Rows()
			s.ed.forceAll = false
			s.ed.SetHideUnset(true)
			s.ed.forceAll = true
			shown := s.ed.Rows()
			s.ed.forceAll = false

			if len(shown) == 0 || shown[0].Path != nil {
				t.Fatalf("%s hidden=%v: the root row is not first", name, hidden)
			}
			for _, r := range shown {
				if isSchemaField(r) && len(r.Path) > 0 && !r.Set {
					t.Errorf("%s hidden=%v: unset field %s is shown", name, hidden, r.Path)
				}
			}
			var gone []Row
			have := map[string]bool{}
			for _, r := range shown {
				have[r.Path.String()] = true
			}
			for _, r := range all {
				if !have[r.Path.String()] {
					gone = append(gone, r)
				}
			}
			for _, r := range gone {
				if !isSchemaField(r) || r.Set {
					t.Errorf("%s hidden=%v: %s (%v, set=%v) disappeared", name, hidden, r.Path, r.Kind, r.Set)
				}
			}
			if len(gone) == 0 {
				t.Errorf("%s hidden=%v: nothing was hidden", name, hidden)
			}
		}
	}
}

func TestHideUnsetKeepsEmptyAndFalseValues(t *testing.T) {
	s := unsetSession(t, unsetDeployment)
	s.SetHideUnset(true)
	have := paths(s.Rows())
	for _, want := range []string{"spec.replicas", "spec.paused", "spec.revisionHistoryLimit", "spec.strategy", "spec.minReadySeconds", "metadata.name", "extra"} {
		if !slices.Contains(have, want) {
			t.Errorf("%s is gone, it has a key:\n%v", want, have)
		}
	}
	for _, gone := range []string{"spec.selector", "spec.progressDeadlineSeconds", "metadata.namespace", "spec.template.metadata"} {
		if slices.Contains(have, gone) {
			t.Errorf("%s is shown, it has no key", gone)
		}
	}
	// hidden (server-written) fields still follow the dot
	if slices.Contains(have, "status") || slices.Contains(have, "metadata.uid") {
		t.Error("hidden fields shown with the dot off")
	}
	s.SetHideUnset(false)
	s.ed.SetShowHidden(true)
	s.SetHideUnset(true)
	if have := paths(s.Rows()); !slices.Contains(have, "status") || !slices.Contains(have, "metadata.uid") {
		t.Error("set hidden fields lost with both filters")
	}
}

func TestHideUnsetKeepsElementsEntriesAndUnknownKeys(t *testing.T) {
	s := unsetSession(t, unsetDeployment)
	s.ed.forceAll = true
	s.ed.SetHideUnset(true)
	rows := s.ed.Rows()
	s.ed.forceAll = false
	have := paths(rows)
	for _, want := range []string{"spec.template.spec.containers.[0]", "metadata.labels.app", "extra"} {
		if !slices.Contains(have, want) {
			t.Errorf("%s is gone: %v", want, have)
		}
	}
}

// TestViewSettingsAreNotEdits is TEST-TV-015.
func TestViewSettingsAreNotEdits(t *testing.T) {
	s := unsetSession(t, unsetFile(t, "deployment-problems.yaml"))
	s.Rows()
	yaml, version, rev := s.ed.YAML(), s.Version(), s.ed.rev
	counts, list := s.Counts(), len(s.ProblemList())
	recomputes, dirty := s.ed.recomputes, s.Dirty()
	for range 3 {
		s.SetHideUnset(true)
		s.SetShowHidden(true)
		s.SetHideUnset(false)
		s.SetShowHidden(false)
	}
	s.SetHideUnset(true)
	if s.ed.YAML() != yaml || s.Version() != version || s.ed.rev != rev || s.Dirty() != dirty {
		t.Error("a view setting changed the document state")
	}
	if s.Counts() != counts || len(s.ProblemList()) != list {
		t.Error("a view setting changed the problems")
	}
	if s.ed.recomputes != recomputes {
		t.Errorf("problems recomputed %d times", s.ed.recomputes-recomputes)
	}
	if s.Undo() {
		t.Error("a view setting is in the undo history")
	}
}

// TestHideUnsetMovesTheSelectionToTheAncestor is TEST-TV-016.
func TestHideUnsetMovesTheSelectionToTheAncestor(t *testing.T) {
	s := unsetSession(t, unsetDeployment)
	goTo(t, s, "spec.template.spec.containers.[0].env")
	s.SetHideUnset(true)
	if got := s.Row().Path.String(); got != "spec.template.spec.containers.[0].env" {
		t.Errorf("selected %q: env has a key, so it stays", got)
	}
	s.SetHideUnset(false)
	goTo(t, s, "spec.template.spec.containers.[0].ports")
	s.SetHideUnset(true)
	if got := s.Row().Path.String(); got != "spec.template.spec.containers.[0]" {
		t.Errorf("selected %q, want the element three levels up", got)
	}

	s = unsetSession(t, unsetDeployment)
	goTo(t, s, "spec.progressDeadlineSeconds")
	s.SetHideUnset(true)
	if got := s.Row().Path.String(); got != "spec" {
		t.Errorf("selected %q, want spec", got)
	}
	s.SetHideUnset(false)
	if got := s.Row().Path.String(); got != "spec" {
		t.Errorf("selection came back to %q", got)
	}
	if !s.ed.expanded["spec"] {
		t.Error("expansion lost")
	}

	// a set row stays selected
	goTo(t, s, "spec.minReadySeconds")
	s.SetHideUnset(true)
	if got := s.Row().Path.String(); got != "spec.minReadySeconds" {
		t.Errorf("selected %q", got)
	}
}

func TestSelectionAfterAFieldBecomesUnset(t *testing.T) {
	s := unsetSession(t, unsetDeployment)
	s.SetHideUnset(true)

	goTo(t, s, "spec.minReadySeconds")
	if !s.Delete() {
		t.Fatal("delete refused")
	}
	if got := s.Row().Path.String(); got != "spec" {
		t.Errorf("after delete: %q, want spec", got)
	}
	if !s.Undo() {
		t.Fatal("undo refused")
	}
	if got := s.Row().Path.String(); got != "spec.minReadySeconds" {
		t.Errorf("after undo of the delete: %q", got)
	}
	if !s.Redo() {
		t.Fatal("redo refused")
	}
	if got := s.Row().Path.String(); got != "spec" {
		t.Errorf("after redo: %q, want spec", got)
	}
	s.Undo()

	// undoing the first value of an unset field makes it unset again
	s.SetHideUnset(false)
	goTo(t, s, "spec.progressDeadlineSeconds")
	s.Activate()
	if err := s.Commit("30"); err != nil {
		t.Fatal(err)
	}
	s.SetHideUnset(true)
	if got := s.Row().Path.String(); got != "spec.progressDeadlineSeconds" {
		t.Fatalf("the new value is not shown: %q", got)
	}
	s.Undo()
	if got := s.Row().Path.String(); got != "spec" {
		t.Errorf("after undo: %q, want spec", got)
	}

	// three levels deep: the whole branch is removed with its parents
	goTo(t, s, "spec.template.spec.containers.[0].image")
	s.Delete()
	if p := s.Row().Path.String(); !strings.HasPrefix(p, "spec.template.spec.containers.[0]") {
		t.Errorf("deep delete selected %q", p)
	}

	// a deleted list element keeps today's behavior: a neighbor
	s2 := unsetSession(t, strings.Replace(unsetDeployment, "          env: []\n", "          env: []\n        - name: b\n          image: b\n", 1))
	s2.SetHideUnset(true)
	goTo(t, s2, "spec.template.spec.containers.[0]")
	s2.Delete()
	if got := s2.Row().Path.String(); got != "spec.template.spec.containers.[0]" {
		t.Errorf("deleted element: %q, want its neighbor at the same place", got)
	}
}

// TestUnsetFilterRollsProblemsUpToTheParent is TEST-TV-017 (DEC-TV-003).
func TestUnsetFilterRollsProblemsUpToTheParent(t *testing.T) {
	text := "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\nspec:\n  replicas: 1\n  template:\n    spec:\n      containers:\n        - name: web\n          image: nginx\n"
	s := unsetSession(t, text) // spec.selector is required and missing
	parent := func() Row {
		for _, r := range s.Rows() {
			if r.Path.String() == "spec" {
				return r
			}
		}
		t.Fatal("no spec row")
		return Row{}
	}
	before := parent()
	if before.Mark != MarkNone {
		t.Fatalf("spec is marked before the filter: %v", before.Mark)
	}
	s.SetHideUnset(true)
	r := parent()
	if r.Mark != MarkError {
		t.Errorf("hidden required field not rolled up: mark %v", r.Mark)
	}
	if r.OwnMark != MarkNone {
		t.Errorf("the parent is tinted (own mark %v)", r.OwnMark)
	}
	s.ed.SetExpanded(Path{"spec"}, false)
	s.refresh("spec")
	if got := parent().Mark; got != MarkError {
		t.Errorf("collapsed parent mark = %v", got)
	}
	s.ed.SetExpanded(Path{"spec"}, true)
	s.SetHideUnset(false)
	if got := parent().Mark; got != MarkNone {
		t.Errorf("with the filter off the mark is %v", got)
	}
}

// TestUnsetFilterCachesFollowTheSetting is TEST-TV-018: the find results
// follow the setting without a change of rev, while the order of problems
// (the full index) does not depend on it.
func TestUnsetFilterCachesFollowTheSetting(t *testing.T) {
	s := unsetSession(t, unsetDeployment)
	all := len(s.ed.fullIndex())
	rev := s.ed.rev
	s.ed.SetHideUnset(true)
	if s.ed.rev != rev {
		t.Error("rev changed")
	}
	if got := len(s.ed.fullIndex()); got != all {
		t.Errorf("the full index has %d rows with the filter, want %d", got, all)
	}
	s.ed.SetHideUnset(false)

	n := s.Find("image")
	s.ed.SetHideUnset(true)
	if got := s.Find("image"); got >= n {
		t.Errorf("find %d with the filter, %d without: unset rows are still searched", got, n)
	}
	s.ed.SetHideUnset(false)
	if got := s.Find("image"); got != n {
		t.Errorf("find %d after showing again, want %d", got, n)
	}
}

const missingSelector = "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\nspec:\n  replicas: 1\n  template:\n    spec:\n      containers:\n        - name: web\n          image: nginx\n"

// TestProblemNavigationRevealsUnsetFields is TEST-TV-019.
func TestProblemNavigationRevealsUnsetFields(t *testing.T) {
	const reveal = "showing unset fields to navigate to problem"
	for name, jump := range map[string]func(s *Session){
		"next":     func(s *Session) { s.NextProblem(1) },
		"previous": func(s *Session) { s.NextProblem(-1) },
		"list":     func(s *Session) { _ = s.GoToProblem(0) },
	} {
		s := unsetSession(t, missingSelector)
		s.SetHideUnset(true)
		jump(s)
		if s.HideUnset() {
			t.Errorf("%s: the filter is still on", name)
		}
		if got := s.Row().Path.String(); got != "spec.selector" {
			t.Errorf("%s: selected %q, want spec.selector", name, got)
		}
		if !strings.Contains(s.Notice(), reveal) {
			t.Errorf("%s: notice %q", name, s.Notice())
		}
	}

	// the order of the list does not depend on the filter
	s := unsetSession(t, missingSelector)
	before := s.ProblemList()
	s.SetHideUnset(true)
	if after := s.ProblemList(); !slices.EqualFunc(before, after, func(a, b ProblemItem) bool { return a.Path.String() == b.Path.String() && a.Message == b.Message }) {
		t.Errorf("the problem list changed with the filter:\n%v\n%v", before, after)
	}

	// a problem on a set field leaves the filter alone
	s = unsetSession(t, "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: Bad_Name\nspec:\n  selector:\n    matchLabels: {a: b}\n  template:\n    spec:\n      containers: [{name: a, image: b}]\n")
	s.SetHideUnset(true)
	if !s.NextProblem(1) {
		t.Fatal("no problem")
	}
	if !s.HideUnset() || strings.Contains(s.Notice(), reveal) {
		t.Errorf("a visible problem turned the filter off (notice %q)", s.Notice())
	}
	if got := s.Row().Path.String(); got != "metadata.name" {
		t.Errorf("selected %q", got)
	}
}

func TestWrapNoticeJoinsTheRevealNotice(t *testing.T) {
	s := unsetSession(t, missingSelector)
	s.SetHideUnset(true)
	s.MoveTo(0)
	s.NextProblem(-1) // nothing before the root: wraps to the bottom
	want := "from the bottom; showing unset fields to navigate to problem"
	if got := s.Notice(); got != want {
		t.Errorf("notice %q, want %q", got, want)
	}
}

func TestProblemWithoutARowSelectsTheNearestField(t *testing.T) {
	s := unsetSession(t, unsetDeployment)
	s.goToProblem(Path{"spec", "template", "spec", "containers", "[7]", "image"}, "")
	if got := s.Row().Path.String(); got != "spec.template.spec.containers" {
		t.Errorf("selected %q", got)
	}
	if want := "no row for this problem; showing the nearest field"; !strings.Contains(s.Notice(), want) {
		t.Errorf("notice %q", s.Notice())
	}
}

// TestGoToRevealsUnsetFields is TEST-TV-020.
func TestGoToRevealsUnsetFields(t *testing.T) {
	s := unsetSession(t, unsetDeployment)
	s.SetHideUnset(true)
	if err := s.GoTo([]string{"spec", "strategy", "type"}); err != nil {
		t.Fatal(err)
	}
	if s.HideUnset() {
		t.Error("the filter is still on for an unset target")
	}
	if got := s.Row().Path.String(); got != "spec.strategy.type" {
		t.Errorf("selected %q", got)
	}

	s = unsetSession(t, unsetDeployment)
	s.SetHideUnset(true)
	if err := s.GoTo([]string{"spec", "minReadySeconds"}); err != nil {
		t.Fatal(err)
	}
	if !s.HideUnset() {
		t.Error("a set target turned the filter off")
	}
}

// TestFindUnderTheUnsetFilter is TEST-TV-021 for the core.
func TestFindUnderTheUnsetFilter(t *testing.T) {
	s := unsetSession(t, unsetDeployment)
	all := s.Find("image")
	s.SetHideUnset(true)
	hidden := s.Find("image")
	if hidden == 0 || hidden >= all {
		t.Fatalf("matches: %d shown, %d with the filter", all, hidden)
	}
	// a match is never a hidden row, and n never selects one
	for range hidden + 1 {
		p, ok, _ := s.FindNext(1, s.Row().Path)
		if !ok {
			t.Fatal("no match")
		}
		s.Select(p)
		if r := s.Row(); isSchemaField(r) && len(r.Path) > 0 && !r.Set {
			t.Errorf("the find selected the unset row %s", r.Path)
		}
	}
	if !s.HideUnset() {
		t.Error("the find turned the filter off")
	}
	// the retained query is recomputed after a toggle
	s.SetHideUnset(false)
	if got := s.Find("image"); got != all {
		t.Errorf("after showing: %d, want %d", got, all)
	}
}
