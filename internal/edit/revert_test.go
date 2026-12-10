package edit

import (
	"strings"
	"testing"
)

// goRow selects the row of a dotted path.
func goRow(t *testing.T, s *Session, path string) Row {
	t.Helper()
	if err := s.GoTo(strings.Split(path, ".")); err != nil {
		t.Fatal(err)
	}
	return s.Row()
}

// TEST-E5-006
func TestRevertScalarKeyAndSubtree(t *testing.T) {
	tests := []struct {
		name   string
		change func(t *testing.T, s *Session)
		revert string // the row to revert
	}{
		{"a changed scalar", func(t *testing.T, s *Session) { commitAt(t, s, "spec.replicas", "5") }, "spec.replicas"},
		{"a deleted key is restored", func(t *testing.T, s *Session) {
			goRow(t, s, "spec.paused")
			if !s.Delete() {
				t.Fatal("not deleted")
			}
		}, "spec.paused"},
		{"an added key is removed", func(t *testing.T, s *Session) { commitAt(t, s, "spec.minReadySeconds", "5") }, "spec.minReadySeconds"},
		{"a changed subtree", func(t *testing.T, s *Session) {
			commitAt(t, s, "spec.template.spec.containers.image", "nginx:2")
			commitAt(t, s, "spec.template.spec.containers.imagePullPolicy", "Always")
		}, "spec.template"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := boundText(t, strings.Replace(liveDeployment, "  replicas: 2\n", "  replicas: 2\n  paused: true\n", 1))
			s := w.Current().Session()
			base := s.Editor().YAML()
			tt.change(t, s)
			if s.Editor().YAML() == base {
				t.Fatal("the change changed nothing")
			}
			r := goRow(t, s, tt.revert)
			if !r.Modified {
				t.Fatalf("%s is not marked modified", tt.revert)
			}
			if !s.Revert() {
				t.Fatalf("Revert refused: %s", s.Notice())
			}
			if got := s.Editor().YAML(); got != base {
				t.Errorf("document after revert:\n%s\nwant:\n%s", got, base)
			}
			if w.Dirty() || s.Row().Modified {
				t.Error("still dirty or marked after the revert")
			}
			if !s.Undo() || s.Editor().YAML() == base {
				t.Error("undo does not undo the revert")
			}
			if !s.Redo() || s.Editor().YAML() != base {
				t.Error("redo does not revert again")
			}
		})
	}
}

func TestRevertElements(t *testing.T) {
	const containers = "spec.template.spec.containers"
	w := boundText(t, liveDeployment)
	s := w.Current().Session()
	base := s.Editor().YAML()

	// an added element is removed
	goRow(t, s, containers)
	if !s.Add() {
		t.Fatal("no element added")
	}
	if err := s.Commit("sidecar"); err != nil {
		t.Fatal(err)
	}
	r := goRow(t, s, containers)
	if !r.Modified {
		t.Fatal("the array is not marked modified")
	}
	if !s.Revert() {
		t.Fatalf("Revert refused: %s", s.Notice())
	}
	if got := s.Editor().YAML(); got != base {
		t.Errorf("added element not removed:\n%s", got)
	}

	// a removed element is restored by reverting its array
	goTo(t, s, containers+".[0]")
	if !s.Delete() {
		t.Fatal("element not deleted")
	}
	goRow(t, s, containers)
	if !s.Revert() {
		t.Fatalf("Revert refused: %s", s.Notice())
	}
	if got := s.Editor().YAML(); got != base {
		t.Errorf("removed element not restored:\n%s", got)
	}
}

func TestRevertRefusals(t *testing.T) {
	w := boundText(t, liveDeployment)
	s := w.Current().Session()
	for _, tt := range []struct{ row, notice string }{
		{"spec.replicas", "nothing to revert"},
		{"spec.paused", "nothing to revert"}, // never set
	} {
		goRow(t, s, tt.row)
		if s.Revert() || s.Notice() != tt.notice {
			t.Errorf("%s: Revert = %q", tt.row, s.Notice())
		}
	}
	s.MoveTo(0)
	if s.Revert() || s.Notice() != "select a field to revert" {
		t.Errorf("the object row: %q", s.Notice())
	}
	if w.Dirty() || s.Undo() {
		t.Error("a refused revert recorded a step")
	}

	// a hidden field that a clean removed shows as modified but is read-only
	if _, ok := s.Clean(); !ok {
		t.Fatal("nothing cleaned")
	}
	s.SetShowHidden(true)
	r := goRow(t, s, "metadata.uid")
	if !r.Modified || !r.Locked {
		t.Fatalf("metadata.uid: modified=%v locked=%v", r.Modified, r.Locked)
	}
	if s.Revert() || s.Notice() != "this row is read-only" {
		t.Errorf("a locked row: %q", s.Notice())
	}
}

func TestRevertAfterASaveUsesTheSavedDocument(t *testing.T) {
	path := copyFixture(t, "comments.yaml", 0o600)
	w := openBound(t, path, schemaFixture)
	s := w.Current().Session()
	commitAt(t, s, "spec.replicas", "4")
	if err := w.Save(SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	commitAt(t, s, "spec.replicas", "6")
	goRow(t, s, "spec.replicas")
	if !s.Revert() {
		t.Fatalf("Revert refused: %s", s.Notice())
	}
	if got := strings.Contains(s.Editor().YAML(), "replicas: 4"); !got {
		t.Errorf("the saved value is not back:\n%s", s.Editor().YAML())
	}
	if w.Dirty() {
		t.Error("dirty after reverting to the saved value")
	}
}
