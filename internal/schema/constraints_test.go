package schema

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func loadDoc(t *testing.T, file string) *Document {
	t.Helper()
	data, err := os.ReadFile("../../testdata/openapi/" + file) //nolint:gosec // test fixture name
	if err != nil {
		t.Fatal(err)
	}
	doc, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// fieldAt walks a dotted path from the root of group/version/kind.
func fieldAt(t *testing.T, doc *Document, gvk, path string) Field {
	t.Helper()
	parts := strings.Split(gvk, "/")
	root, ok := doc.Lookup(parts[0], parts[1], parts[2])
	if !ok {
		t.Fatalf("no root %s", gvk)
	}
	if path == "" {
		return root
	}
	chain, err := doc.Walk(root, strings.Split(path, "."))
	if err != nil {
		t.Fatal(err)
	}
	return chain[len(chain)-1]
}

func ptr[T any](v T) *T { return &v }

func TestConstraintsWidget(t *testing.T) {
	doc := loadDoc(t, "crd-constraints.json")
	const w = "example.com/v1/Widget"
	tests := []struct {
		path string
		want Constraints
	}{
		{"spec.count", Constraints{Minimum: ptr(1.0), Maximum: ptr(10.0)}},
		{"spec.ratio", Constraints{Minimum: ptr(0.0), ExclusiveMinimum: true, MultipleOf: ptr(0.5)}},
		{"spec.name", Constraints{MinLength: ptr(int64(1)), MaxLength: ptr(int64(5)), Pattern: "^[a-z]+$"}},
		{"spec.look", Constraints{Pattern: "^(?=a)a$"}},
		{"spec.exclusive", Constraints{Maximum: ptr(10.0), ExclusiveMaximum: true}},
		{"spec.ports", Constraints{MinItems: ptr(int64(1))}},
		{"spec.tags", Constraints{MaxProperties: ptr(int64(3))}},
		{"spec.mode", Constraints{}},
		{"spec", Constraints{CEL: []string{"self.count <= 5 || self.mode == 'B'", "!has(self.ratio) || self.ratio < 100"}}},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			if got := fieldAt(t, doc, w, tt.path).Limits; !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Limits = %+v, want %+v", got, tt.want)
			}
		})
	}

	ports := fieldAt(t, doc, w, "spec.ports")
	if want := (Constraints{Minimum: ptr(1.0), Maximum: ptr(65535.0)}); !reflect.DeepEqual(ports.ItemLimits, want) {
		t.Errorf("ports ItemLimits = %+v, want %+v", ports.ItemLimits, want)
	}
	if got := fieldAt(t, doc, w, "spec.count").ItemLimits; !got.Empty() {
		t.Errorf("scalar ItemLimits = %+v, want empty", got)
	}
}

func TestFieldDefaultComponentOwner(t *testing.T) {
	doc := loadDoc(t, "crd-constraints.json")
	const w = "example.com/v1/Widget"
	tests := []struct {
		path, def, comp, owner string
	}{
		{"spec.count", "3", "", "com.example.v1.WidgetSpec"},
		{"spec.mode", "A", "", "com.example.v1.WidgetSpec"},
		{"spec.enabled", "true", "", "com.example.v1.WidgetSpec"},
		{"spec.name", "", "", "com.example.v1.WidgetSpec"},
		{"spec.tags", "", "", "com.example.v1.WidgetSpec"},
		{"spec.size", "", "io.k8s.apimachinery.pkg.api.resource.Quantity", "com.example.v1.WidgetSpec"},
		{"spec", "", "", "com.example.v1.Widget"},
		{"status.ready", "", "", ""},
	}
	for _, tt := range tests {
		f := fieldAt(t, doc, w, tt.path)
		if f.Default != tt.def || f.ScalarComponent != tt.comp || f.Owner != tt.owner {
			t.Errorf("%s: Default %q ScalarComponent %q Owner %q, want %q %q %q",
				tt.path, f.Default, f.ScalarComponent, f.Owner, tt.def, tt.comp, tt.owner)
		}
	}

	core := loadDoc(t, "v1.json")
	const pod = "/v1/Pod"
	if got := fieldAt(t, core, pod, "metadata.creationTimestamp").ScalarComponent; got != "io.k8s.apimachinery.pkg.apis.meta.v1.Time" {
		t.Errorf("creationTimestamp ScalarComponent = %q", got)
	}
	if got := fieldAt(t, core, pod, "spec.containers.resources.limits").ScalarComponent; got != "io.k8s.apimachinery.pkg.api.resource.Quantity" {
		t.Errorf("limits ScalarComponent = %q", got)
	}
	if got := fieldAt(t, core, pod, "spec.containers.image").Owner; got != "io.k8s.api.core.v1.Container" {
		t.Errorf("image Owner = %q", got)
	}
}

func TestDefaultText(t *testing.T) {
	tests := []struct{ raw, want string }{
		{"", ""},
		{"null", ""},
		{`""`, ""},
		{"0", ""},
		{"0.0", ""},
		{"false", ""},
		{"{}", ""},
		{"[]", ""},
		{`"Always"`, "Always"},
		{"1", "1"},
		{"0.5", "0.5"},
		{"true", "true"},
		{`{ "a": 1 }`, `{"a":1}`},
		{`[ "x" ]`, `["x"]`},
	}
	for _, tt := range tests {
		if got := defaultText(json.RawMessage(tt.raw)); got != tt.want {
			t.Errorf("defaultText(%s) = %q, want %q", tt.raw, got, tt.want)
		}
	}
}

func TestConstraintsString(t *testing.T) {
	tests := []struct {
		c    Constraints
		want string
	}{
		{Constraints{}, ""},
		{Constraints{Minimum: ptr(0.0)}, ">= 0"},
		{Constraints{Minimum: ptr(0.0), ExclusiveMinimum: true}, "> 0"},
		{Constraints{Maximum: ptr(65535.0)}, "<= 65535"},
		{Constraints{Maximum: ptr(10.0), ExclusiveMaximum: true}, "< 10"},
		{Constraints{MultipleOf: ptr(5.0)}, "multiple of 5"},
		{Constraints{MultipleOf: ptr(0.5)}, "multiple of 0.5"},
		{Constraints{MinLength: ptr(int64(1)), MaxLength: ptr(int64(63))}, "length 1..63"},
		{Constraints{MaxLength: ptr(int64(63))}, "length <= 63"},
		{Constraints{Pattern: "^[a-z]+$"}, "pattern ^[a-z]+$"},
		{Constraints{MinItems: ptr(int64(1))}, "items >= 1"},
		{Constraints{Minimum: ptr(1.0), Maximum: ptr(10.0)}, ">= 1, <= 10"},
		{Constraints{UniqueItems: true, MaxProperties: ptr(int64(3))}, "unique items, properties <= 3"},
	}
	for _, tt := range tests {
		if got := tt.c.String(); got != tt.want {
			t.Errorf("String() = %q, want %q", got, tt.want)
		}
		if tt.c.Empty() != (tt.want == "") {
			t.Errorf("Empty() = %v for %q", tt.c.Empty(), tt.want)
		}
	}
}
