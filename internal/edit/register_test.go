package edit

import (
	"errors"
	"strings"
	"testing"
)

// copyAt copies the row at path.
func copyAt(t *testing.T, s *Session, path string) Register {
	t.Helper()
	goTo(t, s, path)
	r, err := s.Copy()
	if err != nil {
		t.Fatalf("copy %s: %v", path, err)
	}
	return r
}

const c0 = containersPath + ".[0]"

func TestCopyRegister(t *testing.T) {
	s := newSession(t)
	tests := []struct {
		path      string
		shape     Shape
		typ, comp string
		elem, m   bool
	}{
		{c0 + ".image", ShapeScalar, "string", "", false, false},
		{"spec.replicas", ShapeScalar, "integer(int32)", "", false, false},
		{c0, ShapeMapping, "Container", "io.k8s.api.core.v1.Container", true, false},
		{containersPath, ShapeSequence, "[]Container", "io.k8s.api.core.v1.Container", false, false},
		{"metadata.labels", ShapeMapping, "map[string]string", "", false, true},
		{c0 + ".resources", ShapeMapping, "ResourceRequirements", "io.k8s.api.core.v1.ResourceRequirements", false, false},
	}
	for _, tt := range tests {
		r := copyAt(t, s, tt.path)
		if r.Shape != tt.shape || r.Type != tt.typ || r.Component != tt.comp || r.Elem != tt.elem || r.Map != tt.m || r.Source == "" {
			t.Errorf("%s: %+v", tt.path, r)
		}
	}
}

func TestPaste(t *testing.T) {
	str := Register{Text: "nginx", Shape: ShapeScalar, Type: "string", Base: "string"}
	num := Register{Text: "8080", Shape: ShapeScalar, Type: "integer(int32)", Base: "integer"}
	always := Register{Text: "Always", Shape: ShapeScalar, Type: "string", Base: "string"}
	sometimes := Register{Text: "Sometimes", Shape: ShapeScalar, Type: "string", Base: "string"}

	type tc struct {
		name   string
		reg    func(t *testing.T, s *Session) Register
		target string
		before bool
		err    string // prefix of the error, "" for success
		at     string // selected row after the paste
		yaml   []string
	}
	fixed := func(r Register) func(*testing.T, *Session) Register {
		return func(*testing.T, *Session) Register { return r }
	}
	from := func(path string) func(*testing.T, *Session) Register {
		return func(t *testing.T, s *Session) Register { return copyAt(t, s, path) }
	}
	tests := []tc{
		{name: "string on string", reg: fixed(str), target: c0 + ".image", at: c0 + ".image", yaml: []string{"image: nginx\n"}},
		{name: "string on integer", reg: fixed(str), target: "spec.minReadySeconds", err: `"nginx" is not an integer`},
		{name: "integer on string", reg: fixed(num), target: c0 + ".image", yaml: []string{`image: "8080"`}},
		{name: "enum", reg: fixed(always), target: c0 + ".imagePullPolicy", yaml: []string{"imagePullPolicy: Always"}},
		{name: "bad enum", reg: fixed(sometimes), target: c0 + ".imagePullPolicy", err: `"Sometimes" is not one of`},
		{name: "scalar after element", reg: fixed(str), target: c0 + ".securityContext.capabilities.drop.[0]", at: c0 + ".securityContext.capabilities.drop.[1]", yaml: []string{"- ALL\n                - nginx\n"}},
		{name: "scalar element after", reg: fixed(Register{Text: "NET_RAW", Shape: ShapeScalar, Type: "string"}), target: c0 + ".securityContext.capabilities.drop.[0]", at: c0 + ".securityContext.capabilities.drop.[1]", yaml: []string{"- ALL\n                - NET_RAW\n"}},
		{name: "scalar element before", reg: fixed(Register{Text: "NET_RAW", Shape: ShapeScalar, Type: "string"}), target: c0 + ".securityContext.capabilities.drop.[0]", before: true, at: c0 + ".securityContext.capabilities.drop.[0]", yaml: []string{"- NET_RAW\n                - ALL\n"}},
		{name: "scalar on unset array", reg: fixed(str), target: c0 + ".args", at: c0 + ".args.[0]", yaml: []string{"args:\n            - nginx\n"}},
		{name: "string on object", reg: fixed(str), target: c0 + ".resources", err: "the copy is a string, not a ResourceRequirements"},
		{name: "string on map", reg: fixed(str), target: "metadata.labels", err: "the copy is a string, not a map[string]string"},
		{name: "container after element", reg: from(c0), target: c0, at: containersPath + ".[1]", yaml: []string{"- name: nginx\n          image: nginxinc"}},
		{name: "container first", reg: from(c0), target: containersPath, before: true, at: containersPath + ".[0]"},
		{name: "container to initContainers", reg: from(c0), target: "spec.template.spec.initContainers", at: "spec.template.spec.initContainers.[0]", yaml: []string{"initContainers:\n        - name: nginx"}},
		{name: "container on resources", reg: from(c0), target: c0 + ".resources", err: "the copy is a Container, not a ResourceRequirements"},
		{name: "port on container", reg: from(c0 + ".ports.[0]"), target: c0, err: "the copy is a ContainerPort, not a Container"},
		{name: "port to ports", reg: from(c0 + ".ports.[0]"), target: c0 + ".ports", at: c0 + ".ports.[1]"},
		{name: "containers on containers", reg: from(containersPath), target: containersPath, at: containersPath},
		{name: "containers on element", reg: from(containersPath), target: c0, err: "the copy is a []Container, not a Container"},
		{name: "resources on resources", reg: from(c0 + ".resources"), target: c0 + ".resources", at: c0 + ".resources"},
		{name: "labels on annotations", reg: from("metadata.labels"), target: "metadata.annotations", at: "metadata.annotations", yaml: []string{"annotations:\n    app: nginx\n"}},
		{name: "labels on entry", reg: from("metadata.labels"), target: "metadata.labels.app", err: "the copy is a map[string]string, not a string"},
		{name: "read-only", reg: fixed(str), target: "apiVersion", err: "apiVersion is read-only"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newSession(t)
			reg := tt.reg(t, s)
			goTo(t, s, tt.target)
			before := s.YAML()
			err := s.Paste(reg, tt.before)
			if tt.err != "" {
				if err == nil || !strings.HasPrefix(err.Error(), tt.err) || s.Err() != err.Error() {
					t.Fatalf("err %v, want %q", err, tt.err)
				}
				if s.YAML() != before || s.Undo() {
					t.Error("a failed paste changes nothing")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tt.at != "" && s.Row().Path.String() != tt.at {
				t.Errorf("selected %s, want %s", s.Row().Path, tt.at)
			}
			wantYAML(t, s, tt.yaml...)
			if !s.Undo() || s.YAML() != before {
				t.Errorf("one undo step:\n%s", s.YAML())
			}
		})
	}

	s := newSession(t)
	if err := s.Paste(Register{}, false); !errors.Is(err, ErrNothingCopied) || s.Notice() != "nothing copied yet" {
		t.Errorf("empty register: %v", err)
	}
}

func TestPasteMapChecksEntries(t *testing.T) {
	s := NewSession(editorFor(t, coreSchema, "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\n  annotations:\n    Bad Key: x\n"))
	reg := copyAt(t, s, "metadata.annotations")
	goTo(t, s, "metadata.labels")
	if err := s.Paste(reg, false); err == nil || !strings.Contains(err.Error(), "is not a valid label key") {
		t.Errorf("err %v", err)
	}
}

func TestPasteFreeForm(t *testing.T) {
	s := NewSession(editorFor(t, "../../testdata/openapi/crd-constraints.json", "apiVersion: example.com/v1\nkind: Widget\nmetadata:\n  name: w\nspec:\n  free:\n    a: 1\n"))
	reg := copyAt(t, s, "spec.free")
	if reg.Component != "" || reg.Shape != ShapeMapping {
		t.Fatalf("%+v", reg)
	}
	if err := s.Paste(Register{Text: "x", Shape: ShapeScalar, Type: "string"}, false); err == nil {
		t.Error("a string is no free-form object")
	}
	if err := s.Paste(reg, false); err != nil {
		t.Errorf("free-form on free-form: %v", err)
	}
}
