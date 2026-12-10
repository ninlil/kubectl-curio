package edit

import (
	"slices"
	"strings"
	"testing"
)

func hasText(o *Object, want string) bool { return strings.Contains(o.Text(), want) }

// TEST-E4-007
func TestJournalUndoFollowsFileTime(t *testing.T) {
	w := openMulti(t, "multi.yaml")
	dep, cm := w.Objects()[0], w.Objects()[2]
	commitAt(t, dep.Session(), "spec.replicas", "3")
	commitAt(t, cm.Session(), "metadata.name", "cfg")
	w.cur = 1 // the cursor is elsewhere

	o, ok := w.Undo()
	if !ok || o != cm || w.Current() != cm || hasText(cm, "name: cfg") || !hasText(dep, "replicas: 3") {
		t.Fatalf("first undo: %v %v", ok, o)
	}
	if o, ok = w.Undo(); !ok || o != dep || w.Current() != dep || hasText(dep, "replicas: 3") {
		t.Fatalf("second undo: %v %v", ok, o)
	}
	if _, ok = w.Undo(); ok {
		t.Error("nothing left to undo")
	}
	if o, ok = w.Redo(); !ok || o != dep || !hasText(dep, "replicas: 3") {
		t.Fatalf("redo: %v %v", ok, o)
	}
	if o, ok = w.Redo(); !ok || o != cm || !hasText(cm, "name: cfg") {
		t.Fatalf("second redo: %v %v", ok, o)
	}
	if _, ok = w.Redo(); ok {
		t.Error("nothing left to redo")
	}
}

func TestJournalCoalescedStepsAreOneEntry(t *testing.T) {
	w := openMulti(t, "multi.yaml")
	dep := w.Objects()[0]
	commitAt(t, dep.Session(), "spec.replicas", "3")
	commitAt(t, dep.Session(), "spec.replicas", "4")
	if len(w.jr.entries) != 1 {
		t.Errorf("%d journal entries for two commits on one row", len(w.jr.entries))
	}
	if _, ok := w.Undo(); !ok || dep.Dirty() {
		t.Error("one undo reverts both commits")
	}
}

func TestJournalRestoresDeletedObjectWithItsHistory(t *testing.T) {
	w := openMulti(t, "multi.yaml")
	svc, dep := w.Objects()[1], w.Objects()[0]
	commitAt(t, svc.Session(), "metadata.name", "svc2")
	if err := w.Delete(1); err != nil {
		t.Fatal(err)
	}
	commitAt(t, dep.Session(), "spec.replicas", "5")

	if o, ok := w.Undo(); !ok || o != dep || hasText(dep, "replicas: 5") {
		t.Fatalf("undo of the edit: %v", ok)
	}
	if o, ok := w.Undo(); !ok || o != w.Current() || w.Len() != 3 || w.Objects()[1] != svc || w.UndoNote() != "undid delete object" {
		t.Fatalf("undo of the delete: %v len %d note %q", ok, w.Len(), w.UndoNote())
	}
	if !hasText(svc, "name: svc2") {
		t.Error("the restored object keeps its changes")
	}
	// its own history still works, alone and in the journal
	if o, ok := w.Undo(); !ok || o != svc || hasText(svc, "name: svc2") {
		t.Fatalf("undo inside the restored object: %v", ok)
	}
	if !svc.Session().Redo() || !hasText(svc, "name: svc2") {
		t.Error("Session.Redo works alone")
	}
}

func TestJournalStructureSteps(t *testing.T) {
	w := openMulti(t, "multi.yaml")
	orig := string(w.Bytes())
	if _, err := w.Move(0, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Add(newConfigMap, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Duplicate(1); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"duplicate object", "add object", "move object"} {
		if _, ok := w.Undo(); !ok || w.UndoNote() != "undid "+want {
			t.Fatalf("undo of %s: note %q", want, w.UndoNote())
		}
	}
	if string(w.Bytes()) != orig || w.Dirty() {
		t.Errorf("all steps undone:\n%s", w.Bytes())
	}
	if _, ok := w.Redo(); !ok || w.UndoNote() != "redid move object" || identities(w)[0] != "Service web" {
		t.Errorf("redo of the move: %q %v", w.UndoNote(), identities(w))
	}
	if _, ok := w.Redo(); !ok || w.Len() != 4 {
		t.Errorf("redo of the add: %d objects", w.Len())
	}
}

func TestJournalNewChangeClearsRedo(t *testing.T) {
	w := openMulti(t, "multi.yaml")
	dep := w.Objects()[0]
	commitAt(t, dep.Session(), "spec.replicas", "3")
	w.Undo()
	if _, err := w.Move(0, 1); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.Redo(); ok {
		t.Error("a structure step clears the redo tail")
	}
	w.Undo()
	commitAt(t, dep.Session(), "spec.replicas", "4")
	if _, ok := w.Redo(); ok {
		t.Error("a change clears the redo tail")
	}
}

func TestJournalAddedObjectUndoneWithItsEdits(t *testing.T) {
	w := openMulti(t, "list-get.yaml")
	o, err := w.Add(newConfigMap, 2)
	if err != nil {
		t.Fatal(err)
	}
	cm := parseDoc(t, "../../testdata/openapi/v1.json")
	if err := o.Bind(cm); err != nil {
		t.Fatal(err)
	}
	commitAt(t, o.Session(), "metadata.name", "other")
	w.Undo() // the edit
	w.Undo() // the add
	if w.Len() != 3 || slices.Contains(w.Objects(), o) {
		t.Errorf("objects after undo: %v", identities(w))
	}
}

func TestJournalUndoDropsAPendingElementFirst(t *testing.T) {
	w := openMulti(t, "multi.yaml")
	dep := w.Objects()[0]
	commitAt(t, dep.Session(), "spec.replicas", "3")
	goTo(t, dep.Session(), containersPath)
	if !dep.Session().Add() {
		t.Fatal(dep.Session().Err())
	}
	if o, ok := w.Undo(); !ok || o != dep || !hasText(dep, "replicas: 3") || strings.Count(dep.Text(), "- name:") != 1 {
		t.Fatalf("the pending element goes first:\n%s", dep.Text())
	}
	if o, ok := w.Undo(); !ok || o != dep || hasText(dep, "replicas: 3") {
		t.Fatal("then the change")
	}
}

func TestJournalIsClearedByReload(t *testing.T) {
	path := copyFixture(t, "multi.yaml", 0o600)
	w, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	bindObjects(t, w)
	if _, err := w.Move(0, 1); err != nil {
		t.Fatal(err)
	}
	if err := w.Reload(); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.Undo(); ok {
		t.Error("a reload starts a new journal")
	}
	if w.Dirty() || w.Len() != 3 {
		t.Errorf("reloaded: dirty %v, %d objects", w.Dirty(), w.Len())
	}
	// the journal of the reloaded objects records into the reloaded workspace
	bindObjects(t, w)
	commitAt(t, w.Objects()[0].Session(), "spec.replicas", "3")
	if _, ok := w.Undo(); !ok {
		t.Error("changes after a reload are journaled")
	}
}

func TestJournalSkipsTrimmedHistory(t *testing.T) {
	w := openMulti(t, "multi.yaml")
	dep := w.Objects()[0]
	dep.Session().hist.limit = 2
	for _, v := range []string{"3", "4", "5"} {
		commitAt(t, dep.Session(), "spec.replicas", v+"")
		goTo(t, dep.Session(), "metadata.name") // a different row, so steps do not merge
	}
	n := 0
	for {
		if _, ok := w.Undo(); !ok {
			break
		}
		n++
	}
	if n == 0 || n > 3 {
		t.Errorf("%d undo steps", n)
	}
}
