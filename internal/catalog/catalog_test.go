package catalog

import (
	"context"
	"sort"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/cluster"
)

func fixtureCatalog(t *testing.T) *Catalog {
	t.Helper()
	d, _, err := cluster.NewFixture("../../testdata").Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return New(d)
}

func find(t *testing.T, c *Catalog, group, version, name string) Entry {
	t.Helper()
	for _, e := range c.Entries() {
		if e.Group == group && e.Version == version && e.Name == name {
			return e
		}
	}
	t.Fatalf("%s/%s %s not in the catalog", group, version, name)
	return Entry{}
}

func TestNewSkipsSubresourcesAndKeepsNames(t *testing.T) {
	c := fixtureCatalog(t)
	for _, e := range c.Entries() {
		if strings.Contains(e.Name, "/") {
			t.Fatalf("subresource %q in the catalog", e.Name)
		}
	}
	d := find(t, c, "apps", "v1", "deployments")
	if d.Singular != "deployment" || d.Kind != "Deployment" || !d.Namespaced || !d.Preferred ||
		len(d.ShortNames) != 1 || d.ShortNames[0] != "deploy" {
		t.Errorf("deployments = %+v", d)
	}
	if n := find(t, c, "", "v1", "nodes"); n.Namespaced || n.GroupVersion() != "v1" || n.QualifiedName() != "nodes" {
		t.Errorf("nodes = %+v", n)
	}
	if d.GroupVersion() != "apps/v1" || d.QualifiedName() != "deployments.apps" {
		t.Errorf("names = %q %q", d.GroupVersion(), d.QualifiedName())
	}
}

func TestPreferredHasOneVersionPerResource(t *testing.T) {
	c := fixtureCatalog(t)
	seen := map[string]bool{}
	for _, e := range c.Preferred() {
		key := e.QualifiedName()
		if seen[key] {
			t.Errorf("%s listed twice", key)
		}
		seen[key] = true
	}
	// autoscaling serves v1 and v2; only the preferred one is listed.
	var hpas []Entry
	for _, e := range c.Entries() {
		if e.Name == "horizontalpodautoscalers" {
			hpas = append(hpas, e)
		}
	}
	if len(hpas) != 2 {
		t.Fatalf("hpa entries = %+v", hpas)
	}
	preferred := 0
	for _, e := range hpas {
		if e.Preferred {
			preferred++
		}
	}
	if preferred != 1 {
		t.Errorf("preferred versions = %d", preferred)
	}
}

func TestEntriesAreSorted(t *testing.T) {
	es := fixtureCatalog(t).Entries()
	if !sort.SliceIsSorted(es, func(i, j int) bool { return lessEntry(es[i], es[j]) }) {
		t.Error("entries are not sorted by name, group, version")
	}
}

func TestCompareVersions(t *testing.T) {
	best := []string{"v2", "v1", "v2beta1", "v1beta2", "v1beta1", "v1alpha1", "weird"}
	for i := 0; i+1 < len(best); i++ {
		if compareVersions(best[i], best[i+1]) >= 0 {
			t.Errorf("%s should rank before %s", best[i], best[i+1])
		}
	}
}

func TestPreferredFallsBackToBestServedVersion(t *testing.T) {
	d := cluster.Discovery{
		Groups: []cluster.APIGroup{{Name: "x.io", Versions: []string{"v1beta1", "v1", "v1alpha1"}}},
		Resources: []cluster.APIResource{
			{Group: "x.io", Version: "v1beta1", Name: "things", Kind: "Thing"},
			{Group: "x.io", Version: "v1", Name: "things", Kind: "Thing"},
		},
	}
	for _, e := range New(d).Entries() {
		if e.Preferred != (e.Version == "v1") {
			t.Errorf("%s preferred = %v", e.GroupVersion(), e.Preferred)
		}
	}
}
