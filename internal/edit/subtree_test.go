package edit

import (
	"os"
	"strings"
	"testing"
)

const coreSchema = "../../testdata/openapi/v1.json"

func configMapSession(t *testing.T) *Session {
	t.Helper()
	data, err := os.ReadFile("../../testdata/edit/configmap.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return NewSession(editorFor(t, coreSchema, string(data)))
}

func TestSubtreeYAML(t *testing.T) {
	s := newSession(t)
	tests := []struct {
		path, want string
	}{
		{"spec.replicas", "3"},
		{"metadata.labels", "app: nginx\n"},
		{"metadata.labels.app", "nginx"},
		{containersPath + ".[0].ports", "- containerPort: 8080\n"},
		{containersPath + ".[0].ports.[0]", "containerPort: 8080\n"},
		{containersPath + ".[0].securityContext.capabilities.drop.[0]", "ALL"},
		{"spec.selector", "matchLabels:\n  app: nginx\n"},
	}
	for _, tt := range tests {
		goTo(t, s, tt.path)
		if got, err := s.SubtreeYAML(); err != nil || got != tt.want {
			t.Errorf("%s: %q, %v; want %q", tt.path, got, err, tt.want)
		}
	}
	goTo(t, s, "spec.paused")
	if _, err := s.SubtreeYAML(); err == nil || err.Error() != "nothing to copy: paused is not set" {
		t.Errorf("unset: %v", err)
	}
	cm := configMapSession(t)
	goTo(t, cm, "data.nginx.conf")
	if got, _ := cm.SubtreeYAML(); got != "server {\n  listen 8080;\n}\n" {
		t.Errorf("multi-line: %q", got)
	}
}

func TestSetSubtree(t *testing.T) {
	s := newSession(t)
	goTo(t, s, containersPath+".[0].resources")
	if err := s.SetSubtree("limits:\n  cpu: 500m\n"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "resources:\n            limits:\n              cpu: 500m\n")
	wantNoYAML(t, s, "memory: 1Gi")
	if !s.Undo() {
		t.Fatal("undo")
	}
	wantYAML(t, s, "memory: 1Gi")

	errs := []struct{ path, text, want string }{
		{containersPath + ".[0].resources", "- a\n", "resources expects a mapping, not a list"},
		{containersPath + ".[0].ports", "a: b\n", "ports expects a list, not a mapping"},
		{containersPath + ".[0].ports.[0]", "x\n", "[0] expects a mapping, not a text"},
		{"spec.selector", "a: [\n", "invalid YAML: line "},
		{"spec.replicas", "many", `"many" is not an integer`},
		{"apiVersion", "v2", "apiVersion is read-only"},
	}
	for _, tt := range errs {
		goTo(t, s, tt.path)
		before := s.YAML()
		if err := s.SetSubtree(tt.text); err == nil || !strings.HasPrefix(err.Error(), tt.want) || s.Err() != err.Error() {
			t.Errorf("%s %q: %v, want %q", tt.path, tt.text, err, tt.want)
		}
		if s.YAML() != before {
			t.Errorf("%s: a failed set changes nothing", tt.path)
		}
	}

	// errors deeper inside are accepted and become problems
	goTo(t, s, containersPath+".[0].ports")
	if err := s.SetSubtree("- containerPort: 99999\n- protocol: TCP\n"); err != nil {
		t.Fatal(err)
	}
	if s.Counts().Errors == 0 {
		t.Error("the invalid port is a problem")
	}

	goTo(t, s, "spec.selector")
	if err := s.SetSubtree("null\n"); err != nil {
		t.Fatal(err)
	}
	wantNoYAML(t, s, "selector:")
	goTo(t, s, "spec.minReadySeconds")
	if err := s.SetSubtree("5"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "minReadySeconds: 5")
}

func TestSetSubtreeKeepsComments(t *testing.T) {
	s := NewSession(newEditor(t, "apiVersion: apps/v1\nkind: Deployment\nspec:\n  # the selector\n  selector:\n    matchLabels:\n      app: a\n"))
	goTo(t, s, "spec.selector")
	if err := s.SetSubtree("matchLabels:\n  app: b\n"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "  # the selector\n  selector:\n    matchLabels:\n      app: b\n")
}

func TestMultiLineStrings(t *testing.T) {
	s := configMapSession(t)
	goTo(t, s, "data")
	s.Expand()
	r := goTo(t, s, "data.nginx.conf")
	if r.Value != "server {" || r.Lines != 3 || s.CanEdit() || s.Live() {
		t.Errorf("multi-line row: %+v", r)
	}
	if text, _ := r.Summary(); text != "server { (+2 lines)" {
		t.Errorf("summary %q", text)
	}
	goTo(t, s, "data.mode")
	if err := s.SetSubtree(EditedText("production", "line one\nline two\n")); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "  mode: |-\n    line one\n    line two\n", "  # the server configuration\n  nginx.conf: |\n")
	if !s.CanEdit() && s.Row().Lines != 2 {
		t.Errorf("row %+v", s.Row())
	}
	if err := s.SetSubtree("one line"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "  mode: one line\n")
}

func TestEditedText(t *testing.T) {
	tests := []struct{ orig, edited, want string }{
		{"a", "b\n", "b"},
		{"a", "b\r\n", "b"},
		{"a", "b\n\n", "b\n"},
		{"a", "b", "b"},
		{"a\n", "b\n", "b\n"},
		{"", "x\n", "x"},
	}
	for _, tt := range tests {
		if got := EditedText(tt.orig, tt.edited); got != tt.want {
			t.Errorf("EditedText(%q, %q) = %q, want %q", tt.orig, tt.edited, got, tt.want)
		}
	}
}
