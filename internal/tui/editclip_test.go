package tui

import (
	"strings"
	"testing"
)

// TEST-020, TEST-021: yy fills the register, p and P paste it.
func TestCopyRegisterAndPaste(t *testing.T) {
	copies := recordCopies(t)
	d := editDriver(t, 100, 40, options{file: "deployment-get.yaml", resource: "spec.template.spec.containers"})
	d.press("<down>y")
	if lines := d.model().ed.copy.lines(); len(lines) == 0 || lines[0] != "y v  subtree as YAML" {
		t.Fatalf("v first: %q", lines)
	}
	d.press("p")
	if len(*copies) != 1 || (*copies)[0].text != "spec.template.spec.containers" || !d.model().register.Empty() {
		t.Errorf("yp copies the path and leaves the register: %v %+v", *copies, d.model().register)
	}
	d.press("yy")
	if len(*copies) != 2 || !strings.HasPrefix((*copies)[1].text, "args:") || d.model().register.Type != "Container" {
		t.Fatalf("yy: %v %+v", *copies, d.model().register)
	}
	d.press("p")
	if len(*copies) != 2 {
		t.Error("p copies nothing out")
	}
	if !strings.Contains(d.screen(), "pasted Container at spec.template.spec.containers[1]") ||
		editPath(d) != "spec.template.spec.containers.[1]" {
		t.Errorf("paste:\n%s", d.screen())
	}
	if d.model().ed.s.Counts().Errors == 0 {
		t.Error("the duplicate name is a problem")
	}
	d.press("u")
	if strings.Count(yamlOf(d), "image: rancher/") != 1 {
		t.Error("one undo step")
	}
	editGoTo(t, d, "spec.template.spec.containers.resources")
	d.press("p")
	if !strings.Contains(d.screen(), "error: the copy is a Container, not a ResourceRequirements") {
		t.Errorf("mismatch:\n%s", d.screen())
	}
}

func TestPasteEdgeCases(t *testing.T) {
	recordCopies(t)
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "metadata.name"})
	d.press("P")
	if !strings.Contains(d.screen(), "nothing copied yet") || strings.Contains(d.screen(), "error:") {
		t.Errorf("empty register:\n%s", d.screen())
	}
	d.press("yy")
	editGoTo(t, d, "metadata.namespace")
	d.press("<enter><end>p<enter>")
	if !strings.Contains(yamlOf(d), "namespace: kube-systemp") {
		t.Errorf("p in edit mode is text:\n%s", yamlOf(d))
	}
	d.press("p")
	if !strings.Contains(yamlOf(d), "namespace: coredns") {
		t.Errorf("paste a string:\n%s", yamlOf(d))
	}

	// an unset row has no value entry: yy copies the path
	editGoTo(t, d, "metadata.generateName")
	d.press("y")
	if lines := d.model().ed.copy.lines(); len(lines) == 0 || !strings.HasSuffix(lines[0], "field path") {
		t.Errorf("unset: %q", lines)
	}
}
