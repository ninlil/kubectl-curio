package edit

import (
	"fmt"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestHistoryLimitAndCoalescing(t *testing.T) {
	doc := func(i int) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Value: fmt.Sprint(i)} }
	h := newHistory(doc(0), 200)
	for i := 1; i <= 250; i++ {
		h.Push(doc(i), Path{fmt.Sprint(i)}, "")
	}
	steps := 0
	var last *yaml.Node
	for {
		d, _, ok := h.Undo()
		if !ok {
			break
		}
		last = d
		steps++
	}
	if steps != 199 || last.Value != "51" {
		t.Errorf("undo steps %d to %q, want 199 to 51 (oldest dropped)", steps, last.Value)
	}

	h = newHistory(doc(0), 200)
	h.Push(doc(1), Path{"a"}, "edit:a")
	h.Push(doc(2), Path{"a"}, "edit:a")
	h.Push(doc(3), Path{"b"}, "edit:b")
	if d, cur, _ := h.Undo(); d.Value != "2" || cur.String() != "b" {
		t.Errorf("undo = %q at %q, want 2 at b", d.Value, cur)
	}
	if d, cur, _ := h.Undo(); d.Value != "0" || cur.String() != "a" {
		t.Errorf("coalesced undo = %q at %q, want 0 at a", d.Value, cur)
	}
	if d, _, _ := h.Redo(); d.Value != "2" {
		t.Errorf("redo = %q, want 2", d.Value)
	}
	h.Push(doc(4), nil, "")
	if _, _, ok := h.Redo(); ok {
		t.Error("a push must drop the redo tail")
	}
}

func TestSessionUndo(t *testing.T) {
	s := newSession(t)
	goTo(t, s, "spec.replicas")
	s.Step(1)
	s.Step(1)
	if err := s.Commit("9"); err != nil {
		t.Fatal(err)
	}
	if !s.Dirty() {
		t.Error("dirty after commit")
	}
	goTo(t, s, "metadata.name")
	if err := s.Commit("web"); err != nil {
		t.Fatal(err)
	}

	s.MoveTo(0)
	if !s.Undo() || s.here() != "metadata.name" {
		t.Fatalf("undo selects %q", s.here())
	}
	wantYAML(t, s, "name: nginx-deployment", "replicas: 9")
	if !s.Undo() || s.here() != "spec.replicas" {
		t.Fatalf("undo selects %q", s.here())
	}
	wantYAML(t, s, "replicas: 3") // steps and commit on one row are one undo step
	if s.Dirty() {
		t.Error("dirty after undoing everything")
	}
	if s.Undo() {
		t.Error("undo past the start")
	}
	for i, want := range []bool{true, true, false} {
		if got := s.Redo(); got != want {
			t.Errorf("redo %d = %v, want %v", i, got, want)
		}
	}
	wantYAML(t, s, "name: web", "replicas: 9")

	s.MarkSaved()
	goTo(t, s, "spec.replicas")
	s.Step(1)
	s.Step(-1)
	if s.Dirty() {
		t.Error("+ then - is not a change")
	}
}

func TestUndoDeleteAndFreshElement(t *testing.T) {
	s := NewSession(editorFor(t, schemaFixture, deploymentGet(t)))
	s.SetShowHidden(true)
	goTo(t, s, "status")
	if !s.Delete() {
		t.Fatal("status should be deletable")
	}
	wantNoYAML(t, s, "availableReplicas: 1")
	if !s.Undo() || s.here() != "status" {
		t.Fatalf("undo delete selects %q", s.here())
	}
	wantYAML(t, s, "availableReplicas: 1")

	arr := goTo(t, s, "spec.template.spec.containers.[0].args")
	s.Add()
	s.Undo() // drops the unfinished element, then undoes nothing more
	if got := goTo(t, s, arr.Path.String()); got.Count != 2 {
		t.Errorf("args count %d, want 2", got.Count)
	}
}
