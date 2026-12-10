package catalog

import (
	"reflect"
	"testing"
)

func TestFilter(t *testing.T) {
	es := []Entry{
		{Name: "controllerrevisions", Singular: "", Kind: "ControllerRevision", Group: "apps"},
		{Name: "daemonsets", Singular: "daemonset", Kind: "DaemonSet", Group: "apps", ShortNames: []string{"ds"}},
		{Name: "deployments", Singular: "deployment", Kind: "Deployment", Group: "apps", ShortNames: []string{"deploy"}},
		{Name: "replicasets", Singular: "replicaset", Kind: "ReplicaSet", Group: "apps", ShortNames: []string{"rs"}},
		{Name: "helmcharts", Singular: "helmchart", Kind: "HelmChart", Group: "helm.cattle.io"},
		{Name: "pods", Singular: "pod", Kind: "Pod", ShortNames: []string{"po"}},
	}
	tests := []struct {
		q    string
		want []string
	}{
		{"", []string{"controllerrevisions", "daemonsets", "deployments", "helmcharts", "pods", "replicasets"}},
		{"dep", []string{"deployments"}},
		{"DEP", []string{"deployments"}},
		{"set", []string{"daemonsets", "replicasets"}},
		{"dpl", []string{"deployments"}},
		{"rs", []string{"replicasets"}},
		{"ds", []string{"daemonsets", "pods"}}, // the short name first, then the substring
		{"helm.cattle", []string{"helmcharts"}},
		{"cattle", []string{"helmcharts"}},
		{"po", []string{"pods"}},
		{"zzz", nil},
	}
	for _, tt := range tests {
		t.Run(tt.q, func(t *testing.T) {
			var got []string
			for _, e := range Filter(es, tt.q) {
				got = append(got, e.Name)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Filter(%q) = %v, want %v", tt.q, got, tt.want)
			}
		})
	}
}

func TestFilterRanksPrefixBeforeSubsequence(t *testing.T) {
	es := []Entry{
		{Name: "xdeploymentsx", Kind: "Xdeploymentsx"},
		{Name: "deployments", Kind: "Deployment"},
		{Name: "dxexpxlxoy", Kind: "Dxexpxlxoy"},
	}
	got := Filter(es, "deploy")
	if len(got) != 3 || got[0].Name != "deployments" || got[1].Name != "xdeploymentsx" || got[2].Name != "dxexpxlxoy" {
		t.Fatalf("order = %+v", got)
	}
}

func TestFilterWorksOnTheFixtureCatalog(t *testing.T) {
	c := fixtureCatalog(t)
	got := Filter(c.Preferred(), "deploy")
	if len(got) == 0 || got[0].QualifiedName() != "deployments.apps" {
		t.Fatalf("first = %+v", got)
	}
}

func TestMatchText(t *testing.T) {
	tests := []struct {
		q     string
		cands []string
		score int
		ok    bool
	}{
		{"", []string{"save"}, 0, true},
		{"sa", []string{"save as", "undo"}, 0, true},
		{"AS", []string{"save as"}, 1, true},
		{"svs", []string{"save as"}, 2, true},
		{"sv", []string{"save as"}, 0, false}, // scattered letters need 3
		{"dup", []string{"move", "duplicate element"}, 0, true},
		{"zzz", []string{"save"}, 0, false},
		{"elem", []string{"duplicate element", "elements"}, 0, true},
	}
	for _, tt := range tests {
		s, ok := MatchText(tt.q, tt.cands...)
		if s != tt.score || ok != tt.ok {
			t.Errorf("MatchText(%q, %q) = %d, %v", tt.q, tt.cands, s, ok)
		}
	}
}
