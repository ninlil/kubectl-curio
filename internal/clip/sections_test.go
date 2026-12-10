package clip

import (
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/tree"
)

func fieldAt(t *testing.T, file, group, version, kind string, path []string) schema.Field {
	t.Helper()
	doc := loadDoc(t, file)
	root, ok := doc.Lookup(group, version, kind)
	if !ok {
		t.Fatalf("%s/%s %s not found", group, version, kind)
	}
	tr := tree.New(doc, root, schema.OrderConventional)
	if err := tr.OpenAt(path); err != nil {
		t.Fatal(err)
	}
	return tr.Selected().Field
}

func TestFieldSections(t *testing.T) {
	gvk := "x-kubernetes-group-version-kind: [\n" +
		"          {\n" +
		"            \"group\": \"apps\",\n" +
		"            \"kind\": \"Deployment\",\n" +
		"            \"version\": \"v1\"\n" +
		"          }\n" +
		"        ]"
	tests := []struct {
		name       string
		file       string
		group, ver string
		kind       string
		path       []string // in the tree
		copyPath   []string // passed to FieldSections; nil means path
		keys       string   // sections offered, in order
		want       map[string]string
	}{
		{
			"root", "apps-v1.json", "apps", "v1", "Deployment", nil,
			[]string{"deployments.apps"},
			"pdstxa",
			map[string]string{
				"p": "deployments.apps",
				"d": "Deployment enables declarative updates for Pods and ReplicaSets.",
				"s": "Deployment: Object",
				"t": "io.k8s.api.apps.v1.Deployment",
				"x": gvk,
			},
		},
		{
			"scalar", "apps-v1.json", "apps", "v1", "Deployment",
			[]string{"spec", "replicas"},
			nil, "pdsa",
			map[string]string{
				"p": "spec.replicas",
				"d": "Number of desired pods. This is a pointer to distinguish between explicit zero and not specified. Defaults to 1.",
				"s": "replicas: integer(int32)",
			},
		},
		{
			"nested list", "apps-v1.json", "apps", "v1", "Deployment",
			[]string{"spec", "template", "spec", "containers"},
			nil, "pdstxa",
			map[string]string{
				"p": "spec.template.spec.containers",
				"s": "containers: []Container (required)",
				"t": "io.k8s.api.core.v1.Container",
				"x": "x-kubernetes-patch-merge-key: name\nx-kubernetes-patch-strategy: merge",
			},
		},
		{
			"no description", "v1.json", "", "v1", "WatchEvent",
			[]string{"type"},
			nil, "psa",
			map[string]string{"p": "type", "s": "type: string (required)"},
		},
		{
			"crd root", "crd-helm-cattle-io-v1.json", "helm.cattle.io", "v1", "HelmChart", nil,
			[]string{"helmcharts.helm.cattle.io"},
			"pdstxa",
			map[string]string{"p": "helmcharts.helm.cattle.io", "s": "HelmChart: Object", "t": "io.cattle.helm.v1.HelmChart"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := fieldAt(t, tt.file, tt.group, tt.ver, tt.kind, tt.path)
			copyPath := tt.copyPath
			if copyPath == nil {
				copyPath = tt.path
			}
			got := map[string]string{}
			keys := ""
			for _, s := range FieldSections(f, copyPath) {
				got[s.Key] = s.Text
				keys += s.Key
				if strings.Contains(s.Text, "\x1b") {
					t.Errorf("%s has ANSI codes", s.Key)
				}
				for _, l := range strings.Split(s.Text, "\n") {
					if strings.TrimRight(l, " ") != l {
						t.Errorf("%s has trailing spaces: %q", s.Key, l)
					}
				}
			}
			if keys != tt.keys {
				t.Errorf("sections = %q, want %q", keys, tt.keys)
			}
			for k, want := range tt.want {
				if got[k] != want {
					t.Errorf("%s = %q, want %q", k, got[k], want)
				}
			}
			if want := joinTrimmed(strings.Split(f.Detail(), "\n")); got["a"] != want {
				t.Errorf("a = %q, want Detail()", got["a"])
			}
			if strings.Contains(keys, "x") && !strings.HasPrefix(got["x"], "x-kubernetes-") {
				t.Errorf("x = %q", got["x"])
			}
		})
	}
}

func TestFieldSectionsLeaveOutEmptyText(t *testing.T) {
	secs := FieldSections(schema.Field{Name: "n", Type: "string"}, nil)
	if len(secs) != 2 || secs[0].Key != "s" || secs[1].Key != "a" || secs[1].Text != "n: string" {
		t.Errorf("sections = %+v", secs)
	}
}
