package edit

import (
	"os"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/term"
)

const containersPath = "spec.template.spec.containers"

func TestAddElement(t *testing.T) {
	s := newSession(t)
	before := s.YAML()
	goTo(t, s, containersPath)
	if !s.Add() || s.Row().Path.String() != containersPath+".[1].name" || !s.Active() || !s.Live() {
		t.Fatalf("Add on containers selects the new name: %s active %v err %q", s.Row().Path, s.Active(), s.Err())
	}
	// esc drops the untouched element without history
	s.Cancel()
	if s.YAML() != before || s.Row().Path.String() != containersPath || s.Undo() {
		t.Fatalf("cancel drops the element: %s\n%s", s.Row().Path, s.YAML())
	}

	goTo(t, s, containersPath+".[0]")
	if !s.Add() || s.Row().Path.String() != containersPath+".[1].name" {
		t.Fatalf("Add on an element inserts after it: %s", s.Row().Path)
	}
	if err := s.Commit("sidecar"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "- name: sidecar")
	if !s.Undo() || s.YAML() != before {
		t.Errorf("element and first field are one undo step:\n%s", s.YAML())
	}

	// moving away keeps the element as one undo step
	goTo(t, s, containersPath)
	s.Add()
	_ = s.Leave("")
	s.Move(1)
	if !strings.Contains(s.YAML(), "- {}") {
		t.Errorf("the element stays when the cursor leaves it:\n%s", s.YAML())
	}
	if !s.Undo() || s.YAML() != before {
		t.Errorf("one undo step:\n%s", s.YAML())
	}
}

func TestAddElementToUnsetList(t *testing.T) {
	s := newSession(t)
	goTo(t, s, "spec.template.spec.initContainers")
	if !s.Add() || s.Row().Path.String() != "spec.template.spec.initContainers.[0].name" {
		t.Fatalf("row %s err %q", s.Row().Path, s.Err())
	}
	if err := s.Commit("init"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "initContainers:\n        - name: init")

	// no required field: the first field is selected
	goTo(t, s, containersPath+".[0].env")
	if s.Add(); s.Row().Path.String() != containersPath+".[0].env.[0].name" {
		t.Errorf("env: row %s", s.Row().Path)
	}
	goTo(t, s, "spec.template.spec.tolerations")
	if s.Add(); !strings.HasPrefix(s.Row().Path.String(), "spec.template.spec.tolerations.[0].") || s.Row().Required {
		t.Errorf("tolerations: row %+v", s.Row())
	}
}

func TestDuplicateElement(t *testing.T) {
	s := newSession(t)
	goTo(t, s, containersPath+".[0]")
	if !s.Duplicate() || s.Row().Path.String() != containersPath+".[1]" {
		t.Fatalf("duplicate selects the copy: %s %q", s.Row().Path, s.Err())
	}
	goTo(t, s, containersPath+".[0]")
	s.Duplicate()
	wantYAML(t, s, "- name: nginx\n", "- name: nginx-copy2\n", "- name: nginx-copy\n")
	if got := strings.Count(s.YAML(), "image: nginxinc/nginx-unprivileged:stable"); got != 3 {
		t.Errorf("deep copies: %d images", got)
	}

	// containerPort is an integer: left to the duplicate-key problem
	goTo(t, s, containersPath+".[0].ports.[0]")
	if !s.Duplicate() {
		t.Fatal(s.Err())
	}
	if got := strings.Count(s.YAML(), "containerPort: 8080"); got != 4 {
		t.Errorf("ports: %d", got)
	}
	dup := false
	for _, p := range s.Problems() {
		dup = dup || strings.HasPrefix(Path(p.Path).String(), containersPath+".[0].ports")
	}
	if !dup {
		t.Error("the duplicate port is a problem")
	}
	for i := range 3 {
		if !s.Undo() {
			t.Fatalf("undo %d", i)
		}
	}
	if s.Dirty() {
		t.Error("each duplicate is one undo step")
	}
	goTo(t, s, "spec.replicas")
	if s.Duplicate() || s.Err() == "" {
		t.Error("only elements can be duplicated")
	}
}

func TestMoveElement(t *testing.T) {
	s := NewSession(newEditor(t, "apiVersion: apps/v1\nkind: Deployment\nspec:\n  template:\n    spec:\n      containers:\n      - name: a\n        image: x\n      - name: b\n"))
	s.ed.SetExpanded(Path{"spec", "template", "spec", "containers", "[1]"}, false)
	goTo(t, s, containersPath+".[0]")
	if s.MoveElement(-1) || s.Notice() != "already first" {
		t.Errorf("first: %q", s.Notice())
	}
	if !s.MoveElement(1) || s.Row().Path.String() != containersPath+".[1]" || !s.Row().Expanded {
		t.Fatalf("move down: %+v", s.Row())
	}
	if r := s.Rows()[s.Cursor()-1]; r.Label != "[0] b" || r.Expanded {
		t.Errorf("the other element keeps its state: %+v", r)
	}
	wantYAML(t, s, "- name: b\n        - name: a\n")
	if s.MoveElement(1) || s.Notice() != "already last" {
		t.Errorf("last: %q", s.Notice())
	}
	s.MoveElement(-1)
	if !s.Undo() || s.Row().Path.String() != containersPath+".[1]" {
		t.Errorf("moves do not coalesce: %s", s.Row().Path)
	}
	goTo(t, s, "spec.template")
	if s.MoveElement(1) || s.Err() != "only list elements can move" {
		t.Errorf("err %q", s.Err())
	}
}

func TestElementLabels(t *testing.T) {
	s := NewSession(newEditor(t, `apiVersion: apps/v1
kind: Deployment
spec:
  template:
    spec:
      containers:
      - name: web
        ports:
        - containerPort: 8080
          protocol: TCP
        - containerPort: 9090
      - image: x
      tolerations:
      - key: a
`))
	s.ed.ExpandSet()
	labels := map[string]string{}
	for _, r := range s.ed.Rows() {
		if r.Label != "" {
			labels[r.Path.String()] = r.Label
		}
	}
	want := map[string]string{
		containersPath + ".[0]":              "[0] web",
		containersPath + ".[0].ports.[0]":    "[0] 8080/TCP",
		containersPath + ".[0].ports.[1]":    "[1] 9090",
		containersPath + ".[1]":              "[1]",
		"spec.template.spec.tolerations.[0]": "[0]",
	}
	for p, l := range want {
		if labels[p] != l {
			t.Errorf("%s label %q, want %q", p, labels[p], l)
		}
	}
	goTo(t, s, containersPath+".[1]")
	if pre := s.Row().Prefix(term.ASCIIGlyphs); !strings.Contains(pre, "[1]: ") {
		t.Errorf("prefix %q", pre)
	}
	goTo(t, s, containersPath+".[1].name")
	s.Activate()
	if err := s.Commit("sidecar"); err != nil {
		t.Fatal(err)
	}
	goTo(t, s, containersPath+".[1]")
	if s.Row().Label != "[1] sidecar" {
		t.Errorf("label after a key edit: %q", s.Row().Label)
	}
}

func TestRemoveKeepsElements(t *testing.T) {
	s := NewSession(newEditor(t, "apiVersion: apps/v1\nkind: Deployment\nspec:\n  template:\n    spec:\n      containers:\n      - name: a\n      securityContext:\n        runAsUser: 1\n"))
	goTo(t, s, containersPath+".[0].name")
	if !s.Delete() {
		t.Fatal("delete")
	}
	wantYAML(t, s, "containers:\n        - {}\n")
	goTo(t, s, "spec.template.spec.securityContext.runAsUser")
	s.Delete()
	wantNoYAML(t, s, "securityContext")
	goTo(t, s, containersPath+".[0]")
	s.Delete()
	wantNoYAML(t, s, "containers")
}

// A new element's first commit never merges with an older step whose path
// is the same after the indexes shifted.
func TestAddElementIsItsOwnUndoStep(t *testing.T) {
	s := newSession(t)
	before := s.YAML()
	for _, name := range []string{"one", "two"} {
		goTo(t, s, containersPath+".[0]")
		if !s.Add() {
			t.Fatal(s.Err())
		}
		if err := s.Commit(name); err != nil {
			t.Fatal(err)
		}
	}
	s.Undo()
	if !strings.Contains(s.YAML(), "name: one") || strings.Contains(s.YAML(), "name: two") {
		t.Errorf("one undo removes only the second element:\n%s", s.YAML())
	}
	s.Undo()
	if s.YAML() != before {
		t.Error("two undo steps")
	}
}

func TestSaveKeepsAPendingElement(t *testing.T) {
	path := copyFixture(t, "indent4.yaml", 0o600)
	w := openBound(t, path, schemaFixture)
	s := w.Current().Session()
	if err := s.GoTo([]string{"spec", "template", "spec", "containers"}); err != nil {
		t.Fatal(err)
	}
	s.Add()
	_ = s.Leave("")
	if err := w.Save(SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path) //nolint:gosec // temporary file
	if !strings.Contains(string(got), "{}") || w.Dirty() {
		t.Errorf("the pending element is saved:\n%s", got)
	}
}
