package schema

import (
	"context"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
)

func TestListKeys(t *testing.T) {
	tests := []struct {
		name string
		exts map[string]string
		want []string
	}{
		{"list-map keys", map[string]string{listMapKeysExtension: `["containerPort","protocol"]`}, []string{"containerPort", "protocol"}},
		{"patch merge key only", map[string]string{patchMergeKeyExtension: "name"}, []string{"name"}},
		{"both, list-map wins", map[string]string{listMapKeysExtension: `["type"]`, patchMergeKeyExtension: "name"}, []string{"type"}},
		{"invalid JSON", map[string]string{listMapKeysExtension: `["a"`}, nil},
		{"none", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := listKeys(tt.exts); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("listKeys = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUnionDiscriminators(t *testing.T) {
	valid := map[string]string{unionsExtension: `[{"discriminator":"type","fields-to-discriminateBy":{"localhostProfile":"LocalhostProfile"}},{"fields-to-discriminateBy":{}}]`}
	if got := unionDiscriminators(valid); !reflect.DeepEqual(got, []string{"type"}) {
		t.Errorf("unionDiscriminators = %v, want [type]", got)
	}
	if got := unionDiscriminators(map[string]string{unionsExtension: `{`}); got != nil {
		t.Errorf("unionDiscriminators(invalid) = %v, want nil", got)
	}
}

func TestIsRoot(t *testing.T) {
	if !isRoot(map[string]string{kindExtension: `[{"group":"apps","version":"v1","kind":"Deployment"}]`}) {
		t.Error("a type with a group-version-kind is a root")
	}
	for _, v := range []string{"", "[]", "not json"} {
		if isRoot(map[string]string{kindExtension: v}) {
			t.Errorf("isRoot(%q) = true", v)
		}
	}
}

func TestParseOrder(t *testing.T) {
	tests := []struct {
		in      string
		want    Order
		wantErr bool
	}{
		{"conventional", OrderConventional, false},
		{"alpha", OrderAlpha, false},
		{"file", OrderFile, false},
		{"", OrderConventional, false},
		{"Alpha", OrderConventional, true},
		{"bogus", OrderConventional, true},
	}
	for _, tt := range tests {
		got, err := ParseOrder(tt.in)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("ParseOrder(%q) = %v, %v; want %v, error %v", tt.in, got, err, tt.want, tt.wantErr)
		}
		if err == nil && tt.in != "" && got.String() != tt.in {
			t.Errorf("%v.String() = %q, want %q", got, got.String(), tt.in)
		}
	}
}

func loadNamed(t *testing.T, file string) *Document {
	t.Helper()
	doc, err := FixtureLoader("../../testdata/openapi/"+file, 0)(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestConventionalOrder(t *testing.T) {
	tests := []struct {
		name                 string
		file                 string
		group, version, kind string
		path                 string
		first                []string
		restSorted           bool // the fields after first are alphabetical
		last                 string
	}{
		{
			name: "Deployment root", file: "apps-v1.json", group: "apps", version: "v1", kind: "Deployment",
			first: []string{"apiVersion", "kind", "metadata", "spec", "status"},
		},
		{
			name: "ConfigMap root", file: "v1.json", version: "v1", kind: "ConfigMap",
			first: []string{"apiVersion", "kind", "metadata", "binaryData", "data", "immutable"},
		},
		{
			name: "DeploymentList root", file: "apps-v1.json", group: "apps", version: "v1", kind: "DeploymentList",
			first: []string{"apiVersion", "kind", "metadata", "items"},
		},
		{
			name: "PodTemplateSpec", file: "apps-v1.json", group: "apps", version: "v1", kind: "Deployment",
			path: "spec.template", first: []string{"metadata", "spec"},
		},
		{
			name: "container element", file: "apps-v1.json", group: "apps", version: "v1", kind: "Deployment",
			path: "spec.template.spec.containers", first: []string{"name"}, restSorted: true,
		},
		{
			name: "port element", file: "apps-v1.json", group: "apps", version: "v1", kind: "Deployment",
			path:  "spec.template.spec.containers.ports",
			first: []string{"containerPort", "protocol", "hostIP", "hostPort", "name"},
		},
		{
			name: "condition element", file: "apps-v1.json", group: "apps", version: "v1", kind: "Deployment",
			path:  "status.conditions",
			first: []string{"type", "lastTransitionTime", "lastUpdateTime", "message", "reason", "status"},
		},
		{
			name: "AppArmorProfile", file: "v1.json", version: "v1", kind: "Pod",
			path: "spec.securityContext.appArmorProfile", first: []string{"type", "localhostProfile"},
		},
		{
			name: "DeploymentSpec", file: "apps-v1.json", group: "apps", version: "v1", kind: "Deployment",
			path: "spec", restSorted: true,
		},
		{
			name: "ObjectMeta", file: "apps-v1.json", group: "apps", version: "v1", kind: "Deployment",
			path: "metadata", first: []string{"name", "namespace", "labels", "annotations", "creationTimestamp"},
			restSorted: true, last: "uid",
		},
		{
			name: "ListMeta", file: "apps-v1.json", group: "apps", version: "v1", kind: "DeploymentList",
			path: "metadata", restSorted: true,
		},
		{
			name: "ownerReferences element", file: "apps-v1.json", group: "apps", version: "v1", kind: "Deployment",
			path: "metadata.ownerReferences", first: []string{"uid"},
		},
		{
			name: "CRD root", file: "crd-helm-cattle-io-v1.json", group: "helm.cattle.io", version: "v1", kind: "HelmChart",
			first: []string{"apiVersion", "kind", "metadata", "spec", "status"},
		},
		{
			name: "CRD List root", file: "crd-helm-cattle-io-v1.json", group: "helm.cattle.io", version: "v1", kind: "HelmChartList",
			first: []string{"apiVersion", "kind", "metadata", "items"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := loadNamed(t, tt.file)
			f, ok := doc.Lookup(tt.group, tt.version, tt.kind)
			if !ok {
				t.Fatalf("%s not found", tt.kind)
			}
			if tt.path != "" {
				chain, err := doc.Walk(f, strings.Split(tt.path, "."))
				if err != nil {
					t.Fatal(err)
				}
				f = chain[len(chain)-1]
			}
			got := names(doc.ChildrenIn(f, OrderConventional))
			if len(got) < len(tt.first) || !slices.Equal(got[:len(tt.first)], tt.first) {
				t.Fatalf("children = %v, want to start with %v", got, tt.first)
			}
			if rest := got[len(tt.first):]; tt.restSorted && !sort.StringsAreSorted(rest) {
				t.Errorf("children after %v = %v, want alphabetical", tt.first, rest)
			}
			if tt.last != "" && got[len(got)-1] != tt.last {
				t.Errorf("last child = %q, want %q", got[len(got)-1], tt.last)
			}
		})
	}
}

func TestAlphaOrder(t *testing.T) {
	doc := loadFixture(t)
	root, _ := doc.Lookup("apps", "v1", "Deployment")
	for _, f := range []Field{root, find(t, doc.Children(root), "metadata")} {
		got := names(doc.ChildrenIn(f, OrderAlpha))
		if !sort.StringsAreSorted(got) || len(got) != len(doc.Children(f)) {
			t.Errorf("alpha children of %s = %v", f.Name, got)
		}
	}
}

const orderDoc = `{
  "paths": {},
  "components": {"schemas": {
    "io.k8s.apimachinery.pkg.apis.meta.v1.ObjectMeta": {"type": "object", "properties": {"name": {"type": "string"}}},
    "io.example.v1.Thing": {
      "type": "object",
      "properties": {
        "aaa": {"type": "string"},
        "zzz": {"type": "string"},
        "objectMeta": {"$ref": "#/components/schemas/io.k8s.apimachinery.pkg.apis.meta.v1.ObjectMeta"},
        "aaaList": {"type": "array", "items": {"$ref": "#/components/schemas/io.k8s.apimachinery.pkg.apis.meta.v1.ObjectMeta"}},
        "keyed": {
          "type": "array",
          "x-kubernetes-list-map-keys": ["zzz"],
          "x-kubernetes-list-type": "map",
          "items": {"type": "object", "properties": {
            "aaa": {"type": "string"},
            "metadata": {"type": "object", "properties": {"x": {"type": "string"}}},
            "zzz": {"type": "string"}
          }}
        }
      }
    }
  }}
}`

func TestConventionalOrderHandWritten(t *testing.T) {
	doc, err := Parse([]byte(orderDoc))
	if err != nil {
		t.Fatal(err)
	}
	thing := doc.root("Thing", "io.example.v1.Thing")
	kids := doc.Children(thing)
	if got, want := names(kids), []string{"objectMeta", "aaa", "aaaList", "keyed", "zzz"}; !reflect.DeepEqual(got, want) {
		t.Errorf("children = %v, want %v (ObjectMeta by type first, arrays not moved)", got, want)
	}
	if got, want := names(doc.Children(find(t, kids, "keyed"))), []string{"zzz", "metadata", "aaa"}; !reflect.DeepEqual(got, want) {
		t.Errorf("keyed element = %v, want %v (list key beats metadata)", got, want)
	}
}
