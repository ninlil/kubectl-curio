package schema

import (
	"reflect"
	"testing"
)

func TestDefaults(t *testing.T) {
	widget := loadDoc(t, "crd-constraints.json")
	core := loadDoc(t, "v1.json")
	const w, pod = "example.com/v1/Widget", "/v1/Pod"
	tests := []struct {
		doc        *Document
		gvk, path  string
		hasDefault bool
		want       string
		src        DefaultSource
	}{
		{widget, w, "spec.count", true, "3", DefaultSchema},
		{widget, w, "spec.retries", true, "", DefaultNone}, // zero defaults are not shown
		{widget, w, "spec.name", true, "", DefaultNone},    // empty string is not
		{widget, w, "spec.tags", true, "", DefaultNone},
		{widget, w, "spec.retriesMissing", false, "", DefaultNone},
		{widget, w, "spec.described", false, "7", DefaultDescription},
		{core, pod, "spec.containers.ports.protocol", true, "TCP", DefaultSchema},
		{core, pod, "spec.dnsPolicy", false, "ClusterFirst", DefaultDescription},
		{core, pod, "spec.containers.terminationMessagePolicy", false, "File", DefaultDescription},
		{core, pod, "spec.containers.terminationMessagePath", false, "", DefaultNone}, // bare path
		{core, pod, "spec.containers.imagePullPolicy", false, "", DefaultNone},        // a condition
		{core, pod, "spec.volumes.configMap.defaultMode", false, "", DefaultNone},     // octal 0644
		{core, pod, "spec.containers.name", true, "", DefaultNone},                    // artifact ""
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			f := fieldAt(t, tt.doc, tt.gvk, tt.path)
			if f.HasDefault != tt.hasDefault {
				t.Errorf("HasDefault = %v, want %v", f.HasDefault, tt.hasDefault)
			}
			if got, src := f.EffectiveDefault(); got != tt.want || src != tt.src {
				t.Errorf("EffectiveDefault() = %q, %v; want %q, %v", got, src, tt.want, tt.src)
			}
		})
	}
}

func TestDescriptionDefault(t *testing.T) {
	str := Field{Base: "string"}
	num := Field{Base: "integer"}
	flag := Field{Base: "boolean"}
	enum := Field{Base: "string", Enum: []string{"Always", "Never"}}
	tests := []struct {
		f    Field
		desc string
		want string
	}{
		{num, "Size. Defaults to 1.", "1"},
		{num, "Defaults to 10 seconds. Minimum value is 1.", ""},
		{num, "Defaults to 0644.", ""},
		{num, "Defaults to 1.5.", ""},
		{Field{Base: "number"}, "Defaults to 1.5.", "1.5"},
		{flag, "Defaults to false (read/write).", "false"},
		{flag, "Default is true.", "true"},
		{flag, "Defaults to 1.", ""},
		{str, `Defaults to "TCP".`, "TCP"},
		{str, "Defaults to 'default' (tcp).", "default"},
		{str, "Defaults to `x`.", "x"},
		{str, `Defaults to "" More info: https://x.`, ""},
		{str, "Defaults to the cluster default.", ""},
		{str, "Defaults to Always.", ""},
		{enum, "Defaults to Always.", "Always"},
		{enum, "Defaults to Sometimes.", ""},
		{Field{Base: "string", Array: true}, `Defaults to "x".`, ""},
	}
	for _, tt := range tests {
		tt.f.Description = tt.desc
		if got := descriptionDefault(tt.f); got != tt.want {
			t.Errorf("%+v %q: got %q, want %q", tt.f.Base, tt.desc, got, tt.want)
		}
	}
}

func TestSchemaFacts(t *testing.T) {
	widget := loadDoc(t, "crd-constraints.json")
	core := loadDoc(t, "v1.json")
	const w, pod = "example.com/v1/Widget", "/v1/Pod"

	if got := fieldAt(t, widget, w, "spec.deprecatedKnob").Deprecation; got != "Deprecated: use count." {
		t.Errorf("Deprecation = %q", got)
	}
	if got := fieldAt(t, widget, w, "spec.count").Deprecation; got != "" {
		t.Errorf("Deprecation of count = %q", got)
	}

	lists := []struct {
		doc       *Document
		gvk, path string
		listType  string
		keys      []string
	}{
		{core, pod, "spec.containers", "map", []string{"name"}},
		{core, pod, "spec.containers.env", "map", []string{"name"}},
		{core, pod, "spec.containers.ports", "map", []string{"containerPort", "protocol"}},
		{core, pod, "spec.containers.volumeMounts", "map", []string{"mountPath"}},
		{core, pod, "spec.containers.args", "atomic", nil},
		{core, pod, "spec.tolerations", "atomic", nil},
		{widget, w, "spec.keywords", "set", nil},
		{widget, w, "spec.items", "map", []string{"name"}},
		{widget, w, "spec.ports", "", nil},
	}
	for _, tt := range lists {
		f := fieldAt(t, tt.doc, tt.gvk, tt.path)
		if f.ListType != tt.listType || !reflect.DeepEqual(f.ListKeys, tt.keys) {
			t.Errorf("%s: ListType %q keys %q, want %q %q", tt.path, f.ListType, f.ListKeys, tt.listType, tt.keys)
		}
		if el := f.Element(0); el.ListType != "" || el.ListKeys != nil || el.Name != "[0]" || el.Array {
			t.Errorf("%s: Element(0) = %+v", tt.path, el)
		}
	}

	unions := []struct {
		doc       *Document
		gvk, path string
		want      []Union
	}{
		{core, pod, "spec.securityContext.seccompProfile", []Union{{"type", map[string]string{"localhostProfile": "LocalhostProfile"}}}},
		{widget, w, "spec.choice", []Union{{"kind", map[string]string{"a": "A", "b": "B"}}}},
		{widget, w, "spec", nil},
	}
	for _, tt := range unions {
		if got := fieldAt(t, tt.doc, tt.gvk, tt.path).Unions(); len(got)+len(tt.want) > 0 && !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s Unions() = %+v, want %+v", tt.path, got, tt.want)
		}
	}

	groups := []struct {
		doc       *Document
		gvk, path string
		want      string
	}{
		{widget, w, "", "example.com"},
		{core, pod, "", ""},
		{loadDoc(t, "apps-v1.json"), "apps/v1/Deployment", "", "apps"},
		{widget, w, "spec", ""},
	}
	for _, tt := range groups {
		if got := fieldAt(t, tt.doc, tt.gvk, tt.path).Group(); got != tt.want {
			t.Errorf("%s %q Group() = %q, want %q", tt.gvk, tt.path, got, tt.want)
		}
	}

	free := []struct {
		doc       *Document
		gvk, path string
		want      bool
	}{
		{widget, w, "spec.free", true},
		{widget, w, "spec.tags", true},
		{widget, w, "spec.choice", false},
		{widget, w, "spec.items", false},
		{widget, w, "spec", false},
		{widget, w, "", false},
		{core, pod, "metadata.labels", true},
		{core, pod, "spec.containers", false},
		{loadDoc(t, "crd-helm-cattle-io-v1.json"), "helm.cattle.io/v1/HelmChart", "spec.valuesContent", false},
	}
	for _, tt := range free {
		if got := fieldAt(t, tt.doc, tt.gvk, tt.path).FreeForm; got != tt.want {
			t.Errorf("%s FreeForm = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestElementAndMapValue(t *testing.T) {
	widget := loadDoc(t, "crd-constraints.json")
	core := loadDoc(t, "v1.json")
	const w = "example.com/v1/Widget"

	ports := fieldAt(t, widget, w, "spec.ports")
	el := ports.Element(2)
	if el.Name != "[2]" || el.Array || el.Required || el.Type != "integer" || !reflect.DeepEqual(el.Limits, ports.ItemLimits) || !el.ItemLimits.Empty() {
		t.Errorf("Element(2) = %+v", el)
	}
	items := fieldAt(t, widget, w, "spec.items").Element(0)
	if kids := names(widget.Children(items)); !reflect.DeepEqual(kids, []string{"name", "port"}) {
		t.Errorf("element children = %q", kids)
	}

	maps := []struct {
		doc       *Document
		gvk, path string
		base      string
		maxLength int64
	}{
		{core, "/v1/Pod", "metadata.labels", "string", 0},
		{core, "/v1/Pod", "metadata.annotations", "string", 0},
		{core, "/v1/Pod", "spec.nodeSelector", "string", 0},
		{core, "/v1/ConfigMap", "data", "string", 0},
		{core, "/v1/Secret", "data", "string", 0},
		{widget, w, "spec.labels", "string", 5},
	}
	for _, tt := range maps {
		f := fieldAt(t, tt.doc, tt.gvk, tt.path)
		v, ok := tt.doc.MapValue(f)
		if !ok || v.Base != tt.base || v.Map || v.Owner != "" {
			t.Errorf("%s MapValue = %+v, %v", tt.path, v, ok)
			continue
		}
		if got := v.Limits.MaxLength; (got == nil) != (tt.maxLength == 0) || got != nil && *got != tt.maxLength {
			t.Errorf("%s value MaxLength = %v", tt.path, got)
		}
	}
	if _, ok := widget.MapValue(fieldAt(t, widget, w, "spec.count")); ok {
		t.Error("MapValue of a scalar")
	}

	// a map of objects: the value has the children of its type
	limits := fieldAt(t, core, "/v1/Pod", "spec.containers.resources.limits")
	if v, ok := core.MapValue(limits); !ok || v.ScalarComponent != "io.k8s.apimachinery.pkg.api.resource.Quantity" {
		t.Errorf("resources.limits value = %+v, %v", v, ok)
	}
	if v, ok := core.MapValue(fieldAt(t, core, "/v1/Secret", "data")); !ok || v.Format != "byte" {
		t.Errorf("Secret data value format = %q, %v", v.Format, ok)
	}
	ext := loadDoc(t, "apiextensions-v1.json")
	props := fieldAt(t, ext, "apiextensions.k8s.io/v1/CustomResourceDefinition", "spec.versions.schema.openAPIV3Schema.properties")
	if v, ok := ext.MapValue(props); !ok || v.Base != "object" || v.Type != "JSONSchemaProps" {
		t.Errorf("map of objects value = %+v, %v", v, ok)
	}
}
