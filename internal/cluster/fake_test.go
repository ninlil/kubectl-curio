package cluster

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

const testdata = "../../testdata"

func TestFixtureDiscover(t *testing.T) {
	d, failures, err := NewFixture(testdata).Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(failures) != 1 || failures[0].GroupVersion != "metrics.k8s.io/v1beta1" {
		t.Errorf("failures = %+v", failures)
	}
	if len(d.Groups) < 20 || len(d.Resources) < 100 {
		t.Errorf("groups = %d resources = %d", len(d.Groups), len(d.Resources))
	}

	var deploy *APIResource
	for i, r := range d.Resources {
		if r.Group == "apps" && r.Name == "deployments" {
			deploy = &d.Resources[i]
		}
	}
	if deploy == nil || deploy.Version != "v1" || deploy.Kind != "Deployment" || !deploy.Namespaced ||
		len(deploy.ShortNames) != 1 || deploy.ShortNames[0] != "deploy" {
		t.Fatalf("deployments = %+v", deploy)
	}

	var apps *APIGroup
	for i, g := range d.Groups {
		if g.Name == "apps" {
			apps = &d.Groups[i]
		}
	}
	if apps == nil || apps.PreferredVersion != "v1" {
		t.Errorf("apps group = %+v", apps)
	}
}

func TestFixtureOpenAPIDocumentsParse(t *testing.T) {
	f := NewFixture(testdata)
	for gv := range DefaultFixtureFiles {
		data, err := f.OpenAPI(context.Background(), gv)
		if err != nil {
			t.Fatalf("%s: %v", gv, err)
		}
		if _, err := schema.Parse(data); err != nil {
			t.Fatalf("%s: %v", gv, err)
		}
	}
	if _, err := f.OpenAPI(context.Background(), "nope.io/v1"); err == nil {
		t.Error("expected an error for an unrecorded group-version")
	}
}

func TestFixtureMissingFailuresFileIsFine(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "discovery/resources.json", `{"groups": [], "resourceLists": []}`)
	if _, failures, err := NewFixture(dir).Discover(context.Background()); err != nil || len(failures) != 0 {
		t.Fatalf("failures = %v err = %v", failures, err)
	}
}

func TestFixtureHonoursContext(t *testing.T) {
	f := NewFixture(testdata)
	f.Delay = time.Minute
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if _, _, err := f.Discover(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v", err)
	}
}

func writeFile(t *testing.T, dir, rel, body string) {
	t.Helper()
	p := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFixtureOpenAPIOfUnservedGroupVersion(t *testing.T) {
	_, err := NewFixture(testdata).OpenAPI(context.Background(), "nope.io/v1")
	if !errors.Is(err, ErrNotServed) || err.Error() != `no recorded OpenAPI document for "nope.io/v1"` {
		t.Errorf("OpenAPI of an unserved group-version: %v", err)
	}
}
