package catalog

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/cluster"
)

func TestResolve(t *testing.T) {
	c := fixtureCatalog(t)
	tests := []struct {
		input      string
		apiVersion string
		want       string // GroupVersion/name of the entry
		path       []string
	}{
		{"deploy", "", "apps/v1 deployments", nil},
		{"deployments", "", "apps/v1 deployments", nil},
		{"Deployment", "", "apps/v1 deployments", nil},
		{"DEPLOY", "", "apps/v1 deployments", nil},
		{"deployments.apps", "", "apps/v1 deployments", nil},
		{"deployments.v1.apps", "", "apps/v1 deployments", nil},
		{"deployments.apps.v1", "", "apps/v1 deployments", nil},
		{"deployments/apps", "", "apps/v1 deployments", nil},
		{"deploy.spec.template", "", "apps/v1 deployments", []string{"spec", "template"}},
		{"deployments.apps.spec", "", "apps/v1 deployments", []string{"spec"}},
		{"po", "", "v1 pods", nil},
		{"pod.spec.containers", "", "v1 pods", []string{"spec", "containers"}},
		{"pods.v1", "", "v1 pods", nil},
		{"events", "", "v1 events", nil},
		{"events.events.k8s.io", "", "events.k8s.io/v1 events", nil},
		{"helmcharts.helm.cattle.io.spec", "", "helm.cattle.io/v1 helmcharts", []string{"spec"}},
		{"hpa", "", "autoscaling/v2 horizontalpodautoscalers", nil},
		{"hpa", "autoscaling/v1", "autoscaling/v1 horizontalpodautoscalers", nil},
		{"hpa", "v1", "autoscaling/v1 horizontalpodautoscalers", nil},
		{"hpa", "autoscaling.v1", "autoscaling/v1 horizontalpodautoscalers", nil},
		{"hpa", "V1.Autoscaling", "autoscaling/v1 horizontalpodautoscalers", nil},
		{"hpa", "autoscaling", "autoscaling/v2 horizontalpodautoscalers", nil},
		{"deploy", "apps/v1", "apps/v1 deployments", nil},
	}
	for _, tt := range tests {
		t.Run(tt.input+"|"+tt.apiVersion, func(t *testing.T) {
			got, err := c.Resolve(tt.input, tt.apiVersion)
			if err != nil {
				t.Fatal(err)
			}
			if s := got.Entry.GroupVersion() + " " + got.Entry.Name; s != tt.want {
				t.Errorf("entry = %q, want %q", s, tt.want)
			}
			if !reflect.DeepEqual(got.FieldPath, tt.path) && len(got.FieldPath)+len(tt.path) > 0 {
				t.Errorf("path = %v, want %v", got.FieldPath, tt.path)
			}
		})
	}
}

func TestResolveListsAlternativesAcrossGroups(t *testing.T) {
	got, err := fixtureCatalog(t).Resolve("events", "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Entry.Group != "" || len(got.Alternatives) != 1 || got.Alternatives[0].QualifiedName() != "events.events.k8s.io" {
		t.Errorf("resolution = %+v", got)
	}
}

func TestResolveNotFound(t *testing.T) {
	c := fixtureCatalog(t)

	_, err := c.Resolve("depl", "")
	var nf *NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(err.Error(), "did you mean: ") || !strings.Contains(err.Error(), "deployments.apps") {
		t.Errorf("message = %q", err)
	}

	_, err = c.Resolve("deploy", "v2")
	if !errors.As(err, &nf) || nf.APIVersion != "v2" || len(nf.Available) != 1 || nf.Available[0] != "apps/v1" {
		t.Fatalf("err = %#v", err)
	}
	if want := `resource "deploy" is not served in API version "v2" (available: apps/v1)`; err.Error() != want {
		t.Errorf("message = %q", err)
	}

	if _, err = c.Resolve("zzzzzz", ""); !errors.As(err, &nf) || err.Error() != `resource "zzzzzz" not found` {
		t.Errorf("err = %v", err)
	}
}

func TestResolveInvalidInput(t *testing.T) {
	c := fixtureCatalog(t)
	for _, in := range []string{"", "  ", "deploy..spec", ".spec"} {
		if _, err := c.Resolve(in, ""); err == nil {
			t.Errorf("Resolve(%q) should fail", in)
		}
	}
}

func TestResolveAmbiguousCustomGroups(t *testing.T) {
	c := New(cluster.Discovery{
		Groups: []cluster.APIGroup{
			{Name: "a.io", PreferredVersion: "v1"}, {Name: "b.io", PreferredVersion: "v1"},
		},
		Resources: []cluster.APIResource{
			{Group: "a.io", Version: "v1", Name: "things", Kind: "Thing"},
			{Group: "b.io", Version: "v1", Name: "things", Kind: "Thing"},
		},
	})

	_, err := c.Resolve("thing", "")
	var amb *AmbiguousError
	if !errors.As(err, &amb) || len(amb.Candidates) != 2 {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(err.Error(), "things.a.io, things.b.io") {
		t.Errorf("message = %q", err)
	}

	got, err := c.Resolve("things.b.io", "")
	if err != nil || got.Entry.Group != "b.io" {
		t.Fatalf("qualified = %+v %v", got, err)
	}
	if got, err = c.Resolve("thing", "a.io/v1"); err != nil || got.Entry.Group != "a.io" {
		t.Fatalf("api version = %+v %v", got, err)
	}
}
