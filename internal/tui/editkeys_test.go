package tui

import (
	"path/filepath"
	"strings"
	"testing"
)

// editGoTo selects a row by its field path, like the -f path argument.
func editGoTo(t *testing.T, d *driver, path string) {
	t.Helper()
	m := d.model()
	if err := m.ed.s.GoTo(strings.Split(path, ".")); err != nil {
		t.Fatal(err)
	}
	m.syncEdit()
	d.m = m
}

func yamlOf(d *driver) string { return d.model().ed.s.YAML() }

func TestEditModeTypesEveryCommandKey(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "metadata.name")
	before := yamlOf(d)
	d.press("<enter>")
	if !d.model().ed.editing {
		t.Fatal("enter on a string should open edit mode")
	}
	const typed = "qax+-tfo/.:?iduYym!"
	d.press(typed + "<f8><s-f8><c-s-o>") // browse shortcuts are not bound in edit mode
	m := d.model()
	if got := m.ed.input.Value(); got != "coredns"+typed {
		t.Errorf("input = %q", got)
	}
	if !m.ed.editing || m.ed.overlay != editOverlayNone || d.quit || yamlOf(d) != before || m.ed.s.ShowHidden() {
		t.Errorf("a typed key ran a command: editing %v overlay %v quit %v", m.ed.editing, m.ed.overlay, d.quit)
	}
	d.press("<esc>")
	if m := d.model(); m.ed.editing || yamlOf(d) != before {
		t.Error("esc should revert and leave edit mode")
	}
}

func TestBrowseModeKeysRunCommands(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.replicas")
	d.press("+")
	if !strings.Contains(yamlOf(d), "replicas: 2") {
		t.Error("+ should step the integer")
	}
	d.press("-<home>")
	d.wantEditCursor("")
	d.press(".")
	if !d.model().ed.s.ShowHidden() {
		t.Error(". should show hidden fields")
	}
	d.press(".o")
	if got := d.model().ed.s.Order().String(); got != "conventional" {
		t.Errorf("o: order %s", got)
	}
	editGoTo(t, d, "spec.replicas")
	d.press("xu")
	if !strings.Contains(yamlOf(d), "replicas: 1") {
		t.Error("x then u should restore replicas")
	}
	before, cursor := yamlOf(d), editPath(d)
	d.press("zZ")
	if yamlOf(d) != before || editPath(d) != cursor || d.model().ed.editing {
		t.Error("unbound keys must do nothing")
	}

	editGoTo(t, d, "spec.paused")
	d.press("t")
	if !strings.Contains(yamlOf(d), "paused: true") {
		t.Error("t should set a boolean")
	}
	d.press("<enter>")
	if !strings.Contains(yamlOf(d), "paused: false") || d.model().ed.editing {
		t.Error("enter should toggle a boolean without edit mode")
	}
	d.press("<space>f")
	if !strings.Contains(yamlOf(d), "paused: false") {
		t.Error("space toggles, f sets false")
	}
	d.press("++")
	if !strings.Contains(yamlOf(d), "paused: true") {
		t.Error("+ sets a boolean to true, also when pressed twice")
	}
	d.press("--")
	if !strings.Contains(yamlOf(d), "paused: false") {
		t.Error("- sets a boolean to false, also when pressed twice")
	}
}

func TestInvalidTextNeverLeavesTheInput(t *testing.T) {
	for _, k := range []string{"<enter>", "<down>", "<up>", "<tab>", "<s-tab>", "<c-s>"} {
		t.Run(k, func(t *testing.T) {
			d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
			editGoTo(t, d, "spec.replicas")
			d.press("<enter><bs>x" + k)
			m := d.model()
			if !m.ed.editing || m.ed.input.Value() != "x" || editPath(d) != "spec.replicas" {
				t.Fatalf("left the input: editing %v value %q at %q", m.ed.editing, m.ed.input.Value(), editPath(d))
			}
			if m.ed.inputErr != `"x" is not an integer (int32)` {
				t.Errorf("error = %q", m.ed.inputErr)
			}
			d.press("<bs>")
			if d.model().ed.inputErr == "" {
				t.Error("empty text is still an error for an integer")
			}
			d.press("4")
			if d.model().ed.inputErr != "" {
				t.Error("the error should clear once the text is valid")
			}
			d.press("<esc>")
			if d.model().ed.editing || !strings.Contains(yamlOf(d), "replicas: 1") {
				t.Error("esc reverts")
			}
		})
	}
}

func TestPartialInputIsNotFlaggedBeforeACommit(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.replicas")
	d.press("<enter><bs>-")
	if d.model().ed.inputErr != "" {
		t.Error("partial input is flagged before a commit")
	}
}

func TestCommitAndMove(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.replicas")
	d.press("<enter><bs>5<up>")
	if m := d.model(); m.ed.editing || !strings.Contains(yamlOf(d), "replicas: 5") || editPath(d) == "spec.replicas" {
		t.Errorf("up should commit and move: editing %v at %q", m.ed.editing, editPath(d))
	}
	editGoTo(t, d, "spec.progressDeadlineSeconds")
	d.press("<enter><bs><bs><bs>700<tab>")
	m := d.model()
	if !strings.Contains(yamlOf(d), "progressDeadlineSeconds: 700") || !m.ed.editing || editPath(d) != "spec.replicas" {
		t.Errorf("tab should commit and edit the next value: editing %v at %q", m.ed.editing, editPath(d))
	}
	if m.ed.input.Value() != "5" {
		t.Errorf("input = %q, want the next value", m.ed.input.Value())
	}
	d.press("<s-tab>")
	if editPath(d) != "spec.progressDeadlineSeconds" || !d.model().ed.editing {
		t.Errorf("shift+tab: at %q", editPath(d))
	}
}

func TestEditModeSurvivesAResize(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "metadata.name")
	d.press("<enter>-x")
	d.send(sizeMsg(60, 10))
	d.send(sizeMsg(120, 40))
	if m := d.model(); !m.ed.editing || m.ed.input.Value() != "coredns-x" || editPath(d) != "metadata.name" {
		t.Errorf("after resize: editing %v value %q at %q", m.ed.editing, m.ed.input.Value(), editPath(d))
	}
}

func TestAddAndActivate(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.template.spec.containers.args")
	d.press("a")
	if m := d.model(); !m.ed.editing || m.ed.input.Value() != "" {
		t.Fatal("a should add an element and edit it")
	}
	d.press("-v<enter>")
	if !strings.Contains(yamlOf(d), "- -v\n") {
		t.Errorf("YAML:\n%s", yamlOf(d))
	}
	editGoTo(t, d, "metadata.generateName")
	d.press("<enter>gen-<enter>")
	if !strings.Contains(yamlOf(d), "generateName: gen-") {
		t.Error("enter on an unset field should activate it")
	}
	editGoTo(t, d, "spec.template.spec.hostname")
	d.press("<enter><enter>")
	if strings.Contains(yamlOf(d), "hostname:") {
		t.Error("committing nothing leaves the field unset")
	}
}

func TestReadOnlyRowsAndUnsetLists(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "apiVersion")
	d.press("<enter>")
	if m := d.model(); m.ed.editing || !strings.Contains(d.screen(), "error: read-only") {
		t.Errorf("enter on a fixed row:\n%s", d.screen())
	}
	editGoTo(t, d, "spec.template.spec.securityContext.supplementalGroups")
	d.press("<enter>abc<enter>")
	if !strings.Contains(d.screen(), "is not an integer (int64)") {
		t.Fatalf("screen:\n%s", d.screen())
	}
	d.press("<bs><bs><bs>1000<enter>a2000<enter>")
	// securityContext is {} in the file, so yaml.v3 keeps the flow style
	if y := yamlOf(d); !strings.Contains(y, "supplementalGroups: [1000, 2000]") {
		t.Errorf("YAML:\n%s", y)
	}
	d.press("a<esc>")
	if !strings.Contains(yamlOf(d), "supplementalGroups: [1000, 2000]}") {
		t.Error("esc drops an unfinished element")
	}
}

func TestEnumPickerOnAnUnsetField(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "indent4.yaml"})
	editGoTo(t, d, "spec.strategy.type")
	d.press("<enter><esc>")
	if strings.Contains(yamlOf(d), "strategy") {
		t.Fatal("cancel must leave the field unset")
	}
	d.press("<enter>rec<enter>")
	if !strings.Contains(yamlOf(d), "strategy:\n        type: Recreate\n") {
		t.Errorf("YAML:\n%s", yamlOf(d))
	}
}

func TestNormalizeKeyKeepsRowsAndCursor(t *testing.T) {
	path := filepath.Join(testdata, "example", "deployment.yaml")
	d := editDriver(t, 140, 30, options{file: tempCopyFrom(t, path)})
	editGoTo(t, d, "spec.template.spec.containers.image")
	rows, here := len(d.model().ed.s.Rows()), editPath(d)
	d.press("<c-o>")
	if len(d.model().ed.s.Rows()) != rows || editPath(d) != here {
		t.Errorf("rows %d at %q, want %d at %q", len(d.model().ed.s.Rows()), editPath(d), rows, here)
	}
	if y := yamlOf(d); !strings.HasPrefix(y, "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n") ||
		strings.Index(y, "imagePullPolicy:") > strings.Index(y, "ports:") {
		t.Errorf("not normalized:\n%s", y)
	}
	d.press("u")
	if y := yamlOf(d); strings.Index(y, "imagePullPolicy:") < strings.Index(y, "ports:") {
		t.Error("normalize is one undo step")
	}
}
