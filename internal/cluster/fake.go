package cluster

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// DefaultFixtureFiles maps group-versions to the recorded OpenAPI documents in
// testdata/openapi.
var DefaultFixtureFiles = map[string]string{
	"v1":                      "v1.json",
	"apps/v1":                 "apps-v1.json",
	"apiextensions.k8s.io/v1": "apiextensions-v1.json",
	"helm.cattle.io/v1":       "crd-helm-cattle-io-v1.json",
	"example.com/v1":          "crd-constraints.json",
}

// Fixture is a Source that reads recorded cluster data, for tests and for
// developing the UI without a cluster. Dir holds discovery/resources.json,
// an optional discovery/failed.json and the openapi/ documents.
type Fixture struct {
	Dir   string
	Files map[string]string // group-version -> file in Dir/openapi
	Delay time.Duration     // waited before every call, to see loading states
}

var _ Source = (*Fixture)(nil)

// NewFixture reads from the testdata directory dir with the default files.
func NewFixture(dir string) *Fixture {
	return &Fixture{Dir: dir, Files: DefaultFixtureFiles}
}

// Context returns a fixed name.
func (f *Fixture) Context() string { return "fixture" }

type recordedDiscovery struct {
	Groups        []*metav1.APIGroup        `json:"groups"`
	ResourceLists []*metav1.APIResourceList `json:"resourceLists"`
}

// Discover returns the recorded groups and resources plus the failed
// group-versions listed in failed.json, if the file exists.
func (f *Fixture) Discover(ctx context.Context) (Discovery, []GroupFailure, error) {
	if err := f.wait(ctx); err != nil {
		return Discovery{}, nil, err
	}
	var rec recordedDiscovery
	if err := f.readJSON(filepath.Join("discovery", "resources.json"), &rec); err != nil {
		return Discovery{}, nil, err
	}
	var failures []GroupFailure
	if err := f.readJSON(filepath.Join("discovery", "failed.json"), &failures); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Discovery{}, nil, err
	}
	return convertDiscovery(rec.Groups, rec.ResourceLists), failures, nil
}

// OpenAPI returns the recorded document of a group-version.
func (f *Fixture) OpenAPI(ctx context.Context, groupVersion string) ([]byte, error) {
	if err := f.wait(ctx); err != nil {
		return nil, err
	}
	name, ok := f.Files[groupVersion]
	if !ok {
		return nil, &notServedError{fmt.Sprintf("no recorded OpenAPI document for %q", groupVersion)}
	}
	data, err := os.ReadFile(filepath.Join(f.Dir, "openapi", name)) //nolint:gosec // developer-supplied fixture directory
	if err != nil {
		return nil, fmt.Errorf("reading fixture: %w", err)
	}
	return data, nil
}

func (f *Fixture) readJSON(rel string, v any) error {
	data, err := os.ReadFile(filepath.Join(f.Dir, rel)) //nolint:gosec // developer-supplied fixture directory
	if err != nil {
		return fmt.Errorf("reading fixture: %w", err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("parsing fixture %s: %w", rel, err)
	}
	return nil
}

func (f *Fixture) wait(ctx context.Context) error {
	if f.Delay <= 0 {
		return ctx.Err()
	}
	select {
	case <-time.After(f.Delay):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
