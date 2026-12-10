package edit

import (
	"strings"
	"testing"
)

func TestAddEntry(t *testing.T) {
	s := newSession(t)
	goTo(t, s, "metadata.labels")
	if !s.Add() || s.Stage() != StageKey || !s.Live() || s.Text() != "" || !s.Active() {
		t.Fatalf("Add on a map starts the key step: stage %v err %q", s.Stage(), s.Err())
	}
	for _, bad := range []struct{ key, want string }{
		{"", "a key cannot be empty"},
		{"app", `key "app" already exists`},
		{"bad key!", `"bad key!" is not a valid label key`},
	} {
		if err := s.CommitKey(bad.key); err == nil || !strings.HasPrefix(err.Error(), bad.want) || s.Stage() != StageKey {
			t.Errorf("CommitKey(%q) = %v, stage %v", bad.key, err, s.Stage())
		}
	}
	if err := s.CheckInput("tier"); err != nil {
		t.Errorf("CheckInput(tier) = %v", err)
	}
	if err := s.CommitKey("tier"); err != nil || s.Stage() != StageValue || s.Row().Path.String() != "metadata.labels.tier" {
		t.Fatalf("CommitKey(tier) = %v, stage %v, row %s", err, s.Stage(), s.Row().Path)
	}
	if err := s.Commit("-web"); err == nil || !strings.Contains(err.Error(), "is not a valid label value") {
		t.Errorf("bad label value: %v", err)
	}
	if err := s.Commit("web"); err != nil || s.Stage() != StageNone || s.Active() {
		t.Fatalf("Commit(web) = %v, stage %v", err, s.Stage())
	}
	wantYAML(t, s, "    app: nginx\n    tier: web\n")
	if !s.Undo() {
		t.Fatal("undo")
	}
	wantNoYAML(t, s, "tier")
	if !s.Redo() {
		t.Fatal("redo")
	}
	wantYAML(t, s, "tier: web")
}

func TestAddEntryCreatesMapAndCancels(t *testing.T) {
	s := newSession(t)
	before := s.YAML()
	goTo(t, s, "metadata.annotations")
	if !s.Activate() || s.Stage() != StageKey {
		t.Fatal("enter on an unset map starts the key step")
	}
	s.Cancel()
	if s.Stage() != StageNone || s.YAML() != before || s.Dirty() {
		t.Error("cancel at the key step changes nothing")
	}
	s.Add()
	if err := s.CommitKey("example.com/note"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "annotations:\n    example.com/note: \"\"")
	s.Cancel()
	if s.Stage() != StageNone || s.YAML() != before || s.Row().Path.String() != "metadata.annotations" {
		t.Errorf("cancel at the value step removes the entry and the map; row %s\n%s", s.Row().Path, s.YAML())
	}
	if s.Undo() {
		t.Error("a cancelled add leaves no undo step")
	}

	// leaving at the key step cancels; empty values are kept at the value step
	s.Add()
	if err := s.Leave("x"); err != nil || s.Stage() != StageNone || s.YAML() != before {
		t.Errorf("Leave at the key step: %v", err)
	}
	s.Add()
	_ = s.CommitKey("empty")
	if err := s.Commit(""); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, `empty: ""`)
}

func TestRenameAndDeleteEntry(t *testing.T) {
	s := NewSession(newEditor(t, "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: x\n  labels:\n    a: \"1\" # one\n    b: \"2\"\n"))
	goTo(t, s, "metadata.labels")
	s.Expand()
	s.Move(1)
	if !s.BeginRename() || s.Text() != "a" || s.Stage() != StageKey {
		t.Fatal("BeginRename")
	}
	if err := s.CommitKey("b"); err == nil || err.Error() != `key "b" already exists` {
		t.Errorf("rename to an existing key: %v", err)
	}
	if err := s.CommitKey(""); err == nil {
		t.Error("rename to an empty key")
	}
	if err := s.CommitKey("first"); err != nil || s.Row().Path.String() != "metadata.labels.first" {
		t.Fatalf("rename: %v", err)
	}
	wantYAML(t, s, "    first: \"1\" # one\n    b: \"2\"\n")
	s.Move(1)
	if !s.Delete() {
		t.Fatal("delete b")
	}
	goTo(t, s, "metadata.labels.first")
	if !s.Delete() {
		t.Fatal("delete first")
	}
	wantNoYAML(t, s, "labels")
	for range 3 {
		if !s.Undo() {
			t.Fatal("three undo steps: rename, delete, delete")
		}
	}
	if s.Dirty() {
		t.Errorf("undone back to the start:\n%s", s.YAML())
	}
	goTo(t, s, "metadata.name")
	if s.BeginRename() || s.Err() == "" {
		t.Error("only entries can be renamed")
	}
}

func TestEntriesOfQuantities(t *testing.T) {
	s := newSession(t)
	goTo(t, s, "spec.template.spec.containers.[0].resources.limits")
	if !s.Add() {
		t.Fatal(s.Err())
	}
	if err := s.CommitKey("cpu"); err != nil {
		t.Fatal(err)
	}
	if err := s.Commit("lots"); err == nil {
		t.Error("a quantity is checked")
	}
	if err := s.Commit("500m"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "cpu: 500m")
}

func TestEntriesByPlace(t *testing.T) {
	cm := configMapSession(t)
	goTo(t, cm, "data")
	cm.Add()
	if err := cm.CommitKey("a b"); err == nil || !strings.Contains(err.Error(), "is not a valid data key") {
		t.Errorf("data key: %v", err)
	}
	if err := cm.CommitKey("app.properties"); err != nil {
		t.Fatal(err)
	}
	if err := cm.Commit("x=1"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, cm, "  app.properties: x=1\n")

	w := NewSession(editorFor(t, "../../testdata/openapi/crd-constraints.json", "apiVersion: example.com/v1\nkind: Widget\nmetadata:\n  name: w\nspec:\n  labels:\n    a: b\n"))
	goTo(t, w, "spec.labels")
	w.Add()
	if err := w.CommitKey("any key"); err != nil {
		t.Fatalf("CRD maps have no curated key rule: %v", err)
	}
	if err := w.Commit("toolong"); err == nil {
		t.Error("the value keywords of the map are checked")
	}
	w.Cancel()
	if w.Stage() != StageNone || strings.Contains(w.YAML(), "any key") {
		t.Errorf("cancelled:\n%s", w.YAML())
	}
}

func TestEntryUndoSteps(t *testing.T) {
	s := newSession(t)
	goTo(t, s, "metadata.labels")
	s.Add()
	_ = s.CommitKey("tier")
	_ = s.Commit("web")
	s.BeginRename()
	if err := s.CommitKey("layer"); err != nil {
		t.Fatal(err)
	}
	if !s.Delete() {
		t.Fatal("delete")
	}
	for i := range 3 {
		if !s.Undo() {
			t.Fatalf("undo %d", i)
		}
	}
	if s.Dirty() {
		t.Errorf("add, rename, delete are three undo steps:\n%s", s.YAML())
	}
}
