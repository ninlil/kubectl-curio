package crd

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	"github.com/ninlil/kubectl-curio/internal/cluster"
)

// Source adds the kinds of CRDs read from files to a cluster source: the
// resource lists and the OpenAPI documents of their group-versions. A kind
// from a file wins over the same kind of the cluster; the other kinds of a
// cluster document stay. Precedence among files: the CRDs given to NewSource
// (--schema), then those of SetFile (the edited file), then the cluster.
type Source struct {
	base  cluster.Source
	fixed []CRD

	mu       sync.Mutex
	file     []CRD
	docs     map[string]map[string]any // by group-version, nil until needed
	warnings []string
}

var _ cluster.Source = (*Source)(nil)

// NewSource decorates base with the CRDs of the --schema files.
func NewSource(base cluster.Source, schemaFiles ...[]CRD) *Source {
	s := &Source{base: base}
	for _, crds := range schemaFiles {
		s.fixed = append(s.fixed, crds...)
	}
	return s
}

// SetFile replaces the CRDs of the edited file. It returns the
// group-versions whose documents change: those of the old and the new CRDs.
func (s *Source) SetFile(crds []CRD) (changed []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	changed = GroupVersions(append(slices.Clone(s.file), crds...))
	s.file, s.docs = slices.Clone(crds), nil
	return changed
}

// Warnings are the problems of the CRDs worth showing, such as a version
// without a schema.
func (s *Source) Warnings() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.build()
	return slices.Clone(s.warnings)
}

// build makes the documents; the caller holds the lock.
func (s *Source) build() {
	if s.docs != nil {
		return
	}
	s.docs, s.warnings = Documents(s.crds())
}

// crds are the CRDs in the order of precedence.
func (s *Source) crds() []CRD { return append(slices.Clone(s.fixed), s.file...) }

func (s *Source) document(gv string) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.build()
	return s.docs[gv]
}

// Context is the base's.
func (s *Source) Context() string { return s.base.Context() }

// OpenAPI returns the base's document of gv with the kinds of the CRDs
// added. When CRDs define gv any failure of the base only means there is no
// document of the cluster; otherwise the base's result is returned as it is.
func (s *Source) OpenAPI(ctx context.Context, gv string) ([]byte, error) {
	crdDoc := s.document(gv)
	data, err := s.base.OpenAPI(ctx, gv)
	if crdDoc == nil {
		return data, err
	}
	doc := map[string]any{}
	if err == nil {
		if jerr := json.Unmarshal(data, &doc); jerr != nil {
			return nil, fmt.Errorf("parsing the openapi document of %s: %w", gv, jerr)
		}
	}
	mergeDocument(doc, crdDoc)
	if err := AddObjectMeta(doc); err != nil {
		return nil, err
	}
	return Marshal(doc)
}

// mergeDocument adds the paths and schemas of src to dst; src wins.
func mergeDocument(dst, src map[string]any) {
	for _, key := range []string{"openapi", "info"} {
		if _, ok := dst[key]; !ok {
			dst[key] = src[key]
		}
	}
	paths, _ := dst["paths"].(map[string]any)
	if paths == nil {
		paths = map[string]any{}
		dst["paths"] = paths
	}
	for p, v := range src["paths"].(map[string]any) {
		paths[p] = v
	}
	comps, _ := dst["components"].(map[string]any)
	if comps == nil {
		comps = map[string]any{}
		dst["components"] = comps
	}
	schemas, _ := comps["schemas"].(map[string]any)
	if schemas == nil {
		schemas = map[string]any{}
		comps["schemas"] = schemas
	}
	for name, v := range src["components"].(map[string]any)["schemas"].(map[string]any) {
		schemas[name] = v
	}
}

// Discover returns the base's resources with those of the CRDs. When there
// are CRDs a failure of the base only means they are all there is.
func (s *Source) Discover(ctx context.Context) (cluster.Discovery, []cluster.GroupFailure, error) {
	d, failures, err := s.base.Discover(ctx)
	s.mu.Lock()
	crds := s.crds()
	s.mu.Unlock()
	if !slices.ContainsFunc(crds, func(c CRD) bool { return len(c.Versions) > 0 }) {
		return d, failures, err
	}
	if err != nil {
		d, failures = cluster.Discovery{}, nil
	}
	return withCRDs(d, crds), failures, nil
}

// withCRDs adds the resources and group-versions of the CRDs to d. A
// resource of the cluster with the same group, version and name goes; of
// two CRDs for the same resource the first wins.
func withCRDs(d cluster.Discovery, crds []CRD) cluster.Discovery {
	out := cluster.Discovery{Groups: slices.Clone(d.Groups), Resources: slices.Clone(d.Resources)}
	seen := map[[3]string]bool{}
	for _, c := range crds {
		for _, v := range c.Versions {
			key := [3]string{c.Group, v.Name, c.Plural}
			if seen[key] {
				continue
			}
			seen[key] = true
			out.Resources = slices.DeleteFunc(out.Resources, func(r cluster.APIResource) bool {
				return r.Group == c.Group && r.Version == v.Name && r.Name == c.Plural
			})
			out.Resources = append(out.Resources, cluster.APIResource{
				Group: c.Group, Version: v.Name, Name: c.Plural, SingularName: c.Singular, Kind: c.Kind,
				ShortNames: c.ShortNames, Namespaced: c.Namespaced,
			})
			addVersion(&out, c.Group, v.Name)
		}
	}
	return out
}

func addVersion(d *cluster.Discovery, group, version string) {
	i := slices.IndexFunc(d.Groups, func(g cluster.APIGroup) bool { return g.Name == group })
	if i < 0 {
		d.Groups = append(d.Groups, cluster.APIGroup{Name: group, PreferredVersion: version, Versions: []string{version}})
		return
	}
	g := d.Groups[i]
	if !slices.Contains(g.Versions, version) {
		g.Versions = append(slices.Clone(g.Versions), version)
		d.Groups[i] = g
	}
}

// Unavailable is a source of a cluster that cannot be reached: every call
// returns err. It is the base of a Source that only has its CRDs.
func Unavailable(err error) cluster.Source { return unavailable{err} }

type unavailable struct{ err error }

func (u unavailable) Discover(context.Context) (cluster.Discovery, []cluster.GroupFailure, error) {
	return cluster.Discovery{}, nil, u.err
}

func (u unavailable) OpenAPI(context.Context, string) ([]byte, error) { return nil, u.err }

func (u unavailable) Context() string { return "none" }
