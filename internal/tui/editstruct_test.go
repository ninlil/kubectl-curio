package tui

import (
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/term"
)

// TEST-013: in edit mode the E3 keys are text; alt+up and alt+down do
// nothing.
func TestEditModeTypesTheE3Keys(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "metadata.name")
	before := yamlOf(d)
	d.press("<enter><end>epPnN/:<a-up><a-dn>")
	m := d.model()
	if !m.ed.editing || m.ed.input.Value() != "corednsepPnN/:" || editPath(d) != "metadata.name" {
		t.Errorf("editing %v value %q at %q", m.ed.editing, m.ed.input.Value(), editPath(d))
	}
	if yamlOf(d) != before || m.ed.overlay != editOverlayNone {
		t.Error("no key ran a command")
	}
}

// TEST-013: E3 keys on rows where they do not apply leave the document
// alone and say why.
func TestE3KeysOnTheWrongRow(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	before := yamlOf(d)
	for _, tt := range []struct{ path, keys, want string }{
		{"spec.replicas", "a", "error: nothing to add here"},
		{"spec.template.spec.containers.image", "a", "error: press a on the list row"},
		{"spec.replicas", "<a-up>", "error: only list elements can move"},
		{"apiVersion", "x", "error: this row cannot be deleted"},
		{"spec.replicas", "e", "error: e edits strings and subtrees; use enter for numbers"},
		{"apiVersion", "e", "error: apiVersion is read-only"},
	} {
		editGoTo(t, d, tt.path)
		d.press(tt.keys)
		if !strings.Contains(d.screen(), tt.want) {
			t.Errorf("%s %s: want %q:\n%s", tt.path, tt.keys, tt.want, d.screen())
		}
	}
	if yamlOf(d) != before {
		t.Error("nothing changed")
	}
}

// TEST-014: a map entry is added key first, then value, as one undo step.
func TestAddLabelInTwoSteps(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "metadata.labels"})
	d.press("a")
	s := d.model().ed.s
	if !d.model().ed.editing || s.Stage() != edit.StageKey || !strings.Contains(d.screen(), "key: ") {
		t.Fatalf("key step:\n%s", d.screen())
	}
	d.press("k8s-app<enter>")
	if !strings.Contains(d.screen(), `error: key "k8s-app" already exists`) || d.model().ed.s.Stage() != edit.StageKey {
		t.Errorf("duplicate key:\n%s", d.screen())
	}
	d.press("<bs><bs><bs>x!")
	if !strings.Contains(d.screen(), "is not a valid label key") {
		t.Errorf("checked on every key after a failed commit:\n%s", d.screen())
	}
	d.press("<bs>")
	if d.model().ed.inputErr != "" {
		t.Errorf("valid again: %q", d.model().ed.inputErr)
	}
	d.press("<c-s>")
	if !strings.Contains(d.screen(), "finish the entry first") || d.model().ed.s.Stage() != edit.StageKey {
		t.Errorf("ctrl+s at the key step:\n%s", d.screen())
	}
	d.press("<tab>")
	if s := d.model().ed.s; s.Stage() != edit.StageValue || !d.model().ed.editing || editPath(d) != "metadata.labels.k8s-x" {
		t.Fatalf("tab commits the key: stage %v at %s", s.Stage(), editPath(d))
	}
	d.press("web<enter>")
	if !strings.Contains(yamlOf(d), "    k8s-x: web\n") || d.model().ed.editing {
		t.Errorf("YAML:\n%s", yamlOf(d))
	}
	d.press("u")
	if strings.Contains(yamlOf(d), "k8s-x") {
		t.Error("one undo step")
	}

	before := yamlOf(d)
	editGoTo(t, d, "metadata.labels")
	d.press("a<esc>")
	d.press("atier<enter><esc>")
	if yamlOf(d) != before || d.model().ed.editing || d.model().ed.s.Stage() != edit.StageNone {
		t.Error("esc at either step adds nothing")
	}
}

func TestRenameEntryInTheTUI(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "metadata.labels"})
	if !d.model().ed.s.Row().Expanded {
		t.Fatal("populated labels should be expanded on opening")
	}
	d.press("<down>")
	m := d.model()
	if !m.ed.s.BeginRename() {
		t.Fatal(m.ed.s.Err())
	}
	m.startKeyStep()
	d.m = m
	if !strings.Contains(d.screen(), "key: k8s-app") {
		t.Errorf("rename shows the key:\n%s", d.screen())
	}
	d.press("<bs><bs><bs>name<enter>")
	if y := yamlOf(d); !strings.Contains(y, "    k8s-name: kube-dns\n") || d.model().ed.editing {
		t.Errorf("YAML:\n%s", y)
	}
}

// TEST-015: elements of lists of objects.
func TestAddMoveAndLabelElements(t *testing.T) {
	d := editDriver(t, 100, 40, options{file: "deployment-get.yaml", resource: "spec.template.spec.containers"})
	before := yamlOf(d)
	d.press("a")
	if m := d.model(); !m.ed.editing || editPath(d) != "spec.template.spec.containers.[1].name" {
		t.Fatalf("a on a container edits the new name: editing %v at %s", m.ed.editing, editPath(d))
	}
	d.press("<esc>")
	if yamlOf(d) != before {
		t.Error("esc drops the new element")
	}
	d.press("a")
	d.press("sidecar<enter>")
	editGoTo(t, d, "spec.template.spec.containers")
	d.press("<down>")
	if editPath(d) != "spec.template.spec.containers.[0]" {
		t.Fatalf("at %s", editPath(d))
	}
	d.press("<a-dn>")
	if editPath(d) != "spec.template.spec.containers.[1]" || !strings.Contains(yamlOf(d), "- name: sidecar\n") {
		t.Errorf("alt+down moves with the cursor: %s", editPath(d))
	}
	if !strings.Contains(d.screen(), "[0] sidecar: Container") || !strings.Contains(d.screen(), "[1] coredns: Container") {
		t.Errorf("labels:\n%s", d.screen())
	}
	m := d.model()
	lines := editLines(m.ed.s.Rows(), m.glyphs, 100, false)
	found := false
	for _, l := range lines {
		found = found || strings.Contains(l.Text, "[1] coredns: Container")
	}
	if !found {
		t.Error("editLines has the labels")
	}
	d.press("<a-dn>")
	if !strings.Contains(d.screen(), "already last") {
		t.Errorf("the end:\n%s", d.screen())
	}
	d.press("x")
	if strings.Contains(yamlOf(d), "coredns") && strings.Count(yamlOf(d), "- name:") != 1 {
		t.Error("x deletes an element")
	}
	_ = term.ASCIIGlyphs
}
