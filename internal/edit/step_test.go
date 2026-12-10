package edit

import (
	"errors"
	"os"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

const widgetSchema = "../../testdata/openapi/crd-constraints.json"

// editorFor binds obj to the OpenAPI fixture file.
func editorFor(t *testing.T, schemaFile, obj string) *Editor {
	t.Helper()
	data, err := os.ReadFile(schemaFile) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatal(err)
	}
	doc, err := schema.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	ed, err := NewEditor(doc, []byte(obj))
	if err != nil {
		t.Fatal(err)
	}
	return ed
}

const widgetObj = "apiVersion: example.com/v1\nkind: Widget\nmetadata:\n  name: w\nspec:\n  count: 5\n"

func widgetField(t *testing.T, path string) schema.Field {
	t.Helper()
	return fieldOf(t, editorFor(t, widgetSchema, widgetObj), path)
}

func TestStepValue(t *testing.T) {
	deploy := newEditor(t, "apiVersion: apps/v1\nkind: Deployment\n")
	replicas := fieldOf(t, deploy, "spec.replicas")
	paused := fieldOf(t, deploy, "spec.paused")
	maxSurge := fieldOf(t, deploy, "spec.strategy.rollingUpdate.maxSurge")
	policy := fieldOf(t, deploy, "spec.template.spec.containers.[0].imagePullPolicy")
	tests := []struct {
		name       string
		f          schema.Field
		cur        string
		n          int
		next, note string
	}{
		{"int up", replicas, "3", 1, "4", ""},
		{"int down", replicas, "3", -1, "2", ""},
		{"int32 maximum", replicas, "2147483647", 1, "2147483647", "at the maximum 2147483647"},
		{"int32 minimum", replicas, "-2147483648", -1, "-2147483648", "at the minimum -2147483648"},
		{"int unset", replicas, "", 1, "0", ""},
		{"limit minimum", widgetField(t, "spec.count"), "1", -1, "1", "at the minimum 1"},
		{"limit maximum clamps", widgetField(t, "spec.count"), "9", 5, "10", "at the maximum 10"},
		{"unset uses default", widgetField(t, "spec.count"), "", 1, "3", ""},
		{"exclusive maximum", widgetField(t, "spec.exclusive"), "9", 1, "9", "at the maximum 9"},
		{"element limits", widgetField(t, "spec.ports.[0]"), "65535", 1, "65535", "at the maximum 65535"},
		{"element unset starts at minimum", widgetField(t, "spec.ports.[0]"), "", 1, "1", ""},
		{"enum next", policy, "Always", 1, "IfNotPresent", ""},
		{"enum wraps up", policy, "Never", 1, "Always", ""},
		{"enum wraps down", policy, "Always", -1, "Never", ""},
		{"enum unset +", policy, "", 1, "Always", ""},
		{"enum unset -", policy, "", -1, "Never", ""},
		{"bool + sets true", paused, "false", 1, "true", ""},
		{"bool + keeps true", paused, "true", 1, "true", ""},
		{"bool - sets false", paused, "True", -1, "false", ""},
		{"bool - on yaml 1.1", paused, "on", -1, "false", ""},
		{"bool unset +", paused, "", 1, "true", ""},
		{"bool unset -", widgetField(t, "spec.enabled"), "", -1, "false", ""},
		{"number", widgetField(t, "spec.ratio"), "1.5", 1, "2.5", ""},
		{"number exclusive minimum", widgetField(t, "spec.ratio"), "0.5", -1, "0.5", "at the minimum 0"},
		{"number unset", widgetField(t, "spec.ratio"), "", 1, "1", ""},
		{"percent", maxSurge, "25%", 1, "26%", ""},
		{"percent 0", maxSurge, "0%", -1, "0%", "at 0%"},
		{"percent 100", maxSurge, "100%", 1, "100%", "at 100%"},
		{"int-or-string number", maxSurge, "2", -1, "1", ""},
		{"int-or-string unset", maxSurge, "", 1, "0", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			next, note, err := StepValue(tt.f, tt.cur, tt.n)
			if err != nil || next != tt.next || note != tt.note {
				t.Errorf("StepValue(%q, %d) = %q, %q, %v; want %q, %q", tt.cur, tt.n, next, note, err, tt.next, tt.note)
			}
		})
	}

	for _, f := range []schema.Field{
		fieldOf(t, deploy, "metadata.name"), widgetField(t, "spec.size"), maxSurge,
	} {
		cur := "abc"
		if f.Name == "maxSurge" {
			cur = "two"
		}
		if _, _, err := StepValue(f, cur, 1); !errors.Is(err, ErrNotSteppable) {
			t.Errorf("StepValue(%s) err = %v, want ErrNotSteppable", f.Name, err)
		}
	}
}

func TestSessionStep(t *testing.T) {
	s := NewSession(editorFor(t, widgetSchema, widgetObj+"  ratio: 1.2\n"))
	goTo(t, s, "spec.count")
	if !s.Step(1) || s.Row().Value != "6" {
		t.Fatalf("Step = %q, err %q", s.Row().Value, s.Err())
	}
	goTo(t, s, "spec.ratio")
	if s.Step(1) || s.Err() != `"2.2" is not a multiple of 0.5` {
		t.Errorf("Step on 1.2: err %q", s.Err())
	}
	wantYAML(t, s, "ratio: 1.2")

	goTo(t, s, "spec.exclusive")
	s.Step(1)
	if s.Row().Value != "0" {
		t.Errorf("unset exclusive stepped to %q", s.Row().Value)
	}
	goTo(t, s, "spec.mode")
	s.Step(-1)
	wantYAML(t, s, "mode: B")

	goTo(t, s, "spec.enabled")
	if !s.ToggleBool() {
		t.Fatal(s.Err())
	}
	wantYAML(t, s, "enabled: false")
	if !s.SetBool(true) || s.SetBool(true) {
		t.Error("SetBool(true) should change once")
	}
	wantYAML(t, s, "enabled: true")
	if s.Step(1) || !s.Step(-1) || s.Step(-1) {
		t.Error("+ sets true and - sets false; repeating changes nothing")
	}
	wantYAML(t, s, "enabled: false")

	goTo(t, s, "spec.name")
	if s.Step(1) || s.Err() != ErrNotSteppable.Error() {
		t.Errorf("string step err = %q", s.Err())
	}
	goTo(t, s, "apiVersion")
	if s.Step(1) || s.Err() != "read-only" {
		t.Errorf("fixed step err = %q", s.Err())
	}
	if s.MoveTo(0); s.Err() != "" {
		t.Error("moving must clear the error")
	}

	goTo(t, s, "spec.count")
	s.Step(10)
	if s.Notice() != "at the maximum 10" || s.Row().Value != "10" {
		t.Errorf("notice %q value %q", s.Notice(), s.Row().Value)
	}
	s.Move(1)
	if s.Notice() != "" {
		t.Error("moving must clear the notice")
	}
}

func TestNextEditableAndCanEdit(t *testing.T) {
	s := NewSession(editorFor(t, widgetSchema, widgetObj))
	s.MoveTo(0)
	if !s.NextEditable(1) || s.here() != "metadata.name" {
		t.Errorf("first editable = %q, want metadata.name (apiVersion and kind are fixed)", s.here())
	}
	if !s.CanEdit() {
		t.Error("metadata.name takes text")
	}
	goTo(t, s, "spec.enabled")
	if s.CanEdit() {
		t.Error("booleans take no text")
	}
	goTo(t, s, "spec.mode")
	if s.CanEdit() {
		t.Error("enums take no text")
	}
	s.MoveTo(len(s.Rows()) - 1)
	if s.NextEditable(1) {
		t.Error("NextEditable wrapped at the end")
	}
	if !s.NextEditable(-1) {
		t.Error("NextEditable(-1) found nothing")
	}
}
