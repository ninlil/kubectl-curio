// Package crd gives the kinds that CustomResourceDefinitions in files define
// a schema, as OpenAPI v3 documents in the shape the cluster serves, so the
// editor works with a CRD that is not installed.
package crd

import (
	"bytes"
	_ "embed" // objectmeta.json
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed objectmeta.json
var objectMetaJSON []byte

// objectMetaComponent is the component of ObjectMeta in the cluster's documents.
const objectMetaComponent = "io.k8s.apimachinery.pkg.apis.meta.v1.ObjectMeta"

const componentRef = "#/components/schemas/"

// Version is one version of a CRD that has a schema.
type Version struct {
	Name   string
	Schema map[string]any // spec.versions[].schema.openAPIV3Schema
}

// CRD is a CustomResourceDefinition as far as the schemas need it.
type CRD struct {
	Name       string // metadata.name, for messages
	Group      string
	Kind       string
	ListKind   string
	Plural     string
	Singular   string
	ShortNames []string
	Namespaced bool
	Versions   []Version // the versions with a schema
	Skipped    []string  // the versions without one
}

// Parse reads every document of r, and the items of a List, and keeps the
// apiextensions.k8s.io/v1 CustomResourceDefinitions. Other documents are
// ignored. A document that is no valid CRD is left out and named in the
// returned error, which holds every problem; the CRDs that are valid are
// returned with it.
func Parse(r io.Reader) ([]CRD, error) {
	var out []CRD
	var errs []error
	dec := yaml.NewDecoder(r)
	for n := 1; ; n++ {
		var doc map[string]any
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			errs = append(errs, fmt.Errorf("document %d: %w", n, err))
			break
		}
		if doc == nil {
			continue
		}
		kind, _ := doc["kind"].(string)
		items, isList := doc["items"].([]any)
		if isList && kind == "List" {
			for i, item := range items {
				if m, ok := item.(map[string]any); ok {
					collect(m, fmt.Sprintf("document %d, item %d", n, i+1), &out, &errs)
				}
			}
			continue
		}
		collect(doc, fmt.Sprintf("document %d", n), &out, &errs)
	}
	return out, errors.Join(errs...)
}

// ParseTexts reads the CRDs of several YAML texts, as Parse reads one.
func ParseTexts(texts []string) ([]CRD, error) {
	return Parse(strings.NewReader(strings.Join(texts, "\n---\n")))
}

// Note says what is wrong with the CRDs of a file in one line: the invalid
// ones and the warnings of Documents. It is empty when there is nothing.
func Note(err error, warnings []string) string {
	var parts []string
	if err != nil {
		parts = append(parts, strings.ReplaceAll(err.Error(), "\n", "; "))
	}
	parts = append(parts, warnings...)
	if len(parts) == 0 {
		return ""
	}
	return "CRD: " + strings.Join(parts, "; ")
}

// collect adds the CRD of doc, if it is one, or its problem.
func collect(doc map[string]any, where string, out *[]CRD, errs *[]error) {
	if kind, _ := doc["kind"].(string); kind != "CustomResourceDefinition" {
		return
	}
	if av, _ := doc["apiVersion"].(string); av != "apiextensions.k8s.io/v1" {
		*errs = append(*errs, fmt.Errorf("%s: CustomResourceDefinition %q has apiVersion %q: only apiextensions.k8s.io/v1 is supported", where, nameOf(doc), av))
		return
	}
	c, err := fromDocument(doc)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s: CustomResourceDefinition %q: %w", where, nameOf(doc), err))
		return
	}
	*out = append(*out, c)
}

func nameOf(doc map[string]any) string {
	meta, _ := doc["metadata"].(map[string]any)
	name, _ := meta["name"].(string)
	return name
}

func fromDocument(doc map[string]any) (CRD, error) {
	spec, _ := doc["spec"].(map[string]any)
	names, _ := spec["names"].(map[string]any)
	str := func(m map[string]any, k string) string { s, _ := m[k].(string); return s }
	c := CRD{
		Name: nameOf(doc), Group: str(spec, "group"), Kind: str(names, "kind"), ListKind: str(names, "listKind"),
		Plural: str(names, "plural"), Singular: str(names, "singular"), Namespaced: str(spec, "scope") == "Namespaced",
	}
	switch {
	case c.Group == "":
		return c, errors.New("spec.group is missing")
	case c.Kind == "":
		return c, errors.New("spec.names.kind is missing")
	case c.Plural == "":
		return c, errors.New("spec.names.plural is missing")
	}
	if c.ListKind == "" {
		c.ListKind = c.Kind + "List"
	}
	if c.Singular == "" {
		c.Singular = strings.ToLower(c.Kind)
	}
	for _, s := range anySlice(names["shortNames"]) {
		if sn, ok := s.(string); ok {
			c.ShortNames = append(c.ShortNames, sn)
		}
	}
	for _, v := range anySlice(spec["versions"]) {
		vm, _ := v.(map[string]any)
		name := str(vm, "name")
		schema, _ := vm["schema"].(map[string]any)
		root, ok := schema["openAPIV3Schema"].(map[string]any)
		if name == "" || !ok {
			c.Skipped = append(c.Skipped, name)
			continue
		}
		c.Versions = append(c.Versions, Version{Name: name, Schema: jsonMap(root)})
	}
	return c, nil
}

func anySlice(v any) []any {
	s, _ := v.([]any)
	return s
}

// jsonMap converts a decoded YAML map to one encoding/json accepts.
func jsonMap(m map[string]any) map[string]any { return jsonValue(m).(map[string]any) }

// jsonValue converts a decoded YAML value to one encoding/json accepts: the
// maps get string keys. It makes a copy.
func jsonValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = jsonValue(e)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[fmt.Sprint(k)] = jsonValue(e)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = jsonValue(e)
		}
		return out
	}
	return v
}

// GroupVersions are the group-versions the CRDs define, sorted.
func GroupVersions(crds []CRD) []string {
	set := map[string]bool{}
	for _, c := range crds {
		for _, v := range c.Versions {
			set[c.Group+"/"+v.Name] = true
		}
	}
	out := make([]string, 0, len(set))
	for gv := range set {
		out = append(out, gv)
	}
	sort.Strings(out)
	return out
}

// ComponentName is the name of the schema component of a kind, as the
// cluster names them: the reversed group, the version and the kind.
func ComponentName(group, version, kind string) string {
	parts := strings.Split(group, ".")
	for i, j := 0, len(parts)-1; i < j; i, j = i+1, j-1 {
		parts[i], parts[j] = parts[j], parts[i]
	}
	return strings.Join(parts, ".") + "." + version + "." + kind
}

// Documents returns an OpenAPI v3 document, as JSON, for each group-version
// the CRDs define, and a warning for each version without a schema. When
// two CRDs define the same kind of a group-version the first one wins. The
// documents do not hold ObjectMeta: AddObjectMeta puts it in when the
// cluster does not provide it.
func Documents(crds []CRD) (docs map[string]map[string]any, warnings []string) {
	byGV := map[string]map[string]any{}
	for _, c := range crds {
		for _, v := range c.Skipped {
			warnings = append(warnings, fmt.Sprintf("CRD %s: version %s has no schema, skipped", c.Name, v))
		}
		for _, v := range c.Versions {
			gv := c.Group + "/" + v.Name
			doc := byGV[gv]
			if doc == nil {
				doc = map[string]any{
					"openapi":    "3.0.0",
					"info":       map[string]any{"title": "CustomResourceDefinitions from files", "version": "v0"},
					"paths":      map[string]any{},
					"components": map[string]any{"schemas": map[string]any{}},
				}
				byGV[gv] = doc
			}
			schemas := doc["components"].(map[string]any)["schemas"].(map[string]any)
			comp := ComponentName(c.Group, v.Name, c.Kind)
			if _, dup := schemas[comp]; dup {
				continue
			}
			schemas[comp] = rootSchema(c, v)
			schemas[comp+"List"] = listSchema(c, v, comp)
			doc["paths"].(map[string]any)["/apis/"+c.Group+"/"+v.Name+"/"+c.Plural] = map[string]any{"get": map[string]any{
				"x-kubernetes-action": "list",
				"responses": map[string]any{"200": map[string]any{"content": map[string]any{
					"application/json": map[string]any{"schema": map[string]any{"$ref": componentRef + comp + "List"}},
				}}},
			}}
		}
	}
	sort.Strings(warnings)
	return byGV, warnings
}

// Marshal encodes a document of Documents or AddObjectMeta as JSON.
func Marshal(doc map[string]any) ([]byte, error) {
	data, err := json.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("encoding the schema of a CRD: %w", err)
	}
	return data, nil
}

// rootSchema is the schema of a kind: the CRD's schema with the envelope the
// API server adds.
func rootSchema(c CRD, v Version) map[string]any {
	root := jsonMap(v.Schema)
	root["type"] = "object"
	props, _ := root["properties"].(map[string]any)
	if props == nil {
		props = map[string]any{}
	}
	props["apiVersion"] = map[string]any{
		"type":        "string",
		"description": "APIVersion defines the versioned schema of this representation of an object. Servers should convert recognized schemas to the latest internal value, and may reject unrecognized values. More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#resources",
	}
	props["kind"] = map[string]any{
		"type":        "string",
		"description": "Kind is a string value representing the REST resource this object represents. Servers may infer this from the endpoint the client submits requests to. Cannot be updated. In CamelCase. More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#types-kinds",
	}
	props["metadata"] = map[string]any{
		"description": "Standard object's metadata. More info: https://git.k8s.io/community/contributors/devel/sig-architecture/api-conventions.md#metadata",
		"default":     map[string]any{},
		"allOf":       []any{map[string]any{"$ref": componentRef + objectMetaComponent}},
	}
	root["properties"] = props
	root["x-kubernetes-group-version-kind"] = []any{map[string]any{"group": c.Group, "kind": c.Kind, "version": v.Name}}
	return root
}

// listSchema is the list type of a kind, which the document's resource
// list is built from.
func listSchema(c CRD, v Version, comp string) map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"apiVersion": map[string]any{"type": "string"},
			"kind":       map[string]any{"type": "string"},
			"items":      map[string]any{"type": "array", "items": map[string]any{"$ref": componentRef + comp}},
		},
		"x-kubernetes-group-version-kind": []any{map[string]any{"group": c.Group, "kind": c.ListKind, "version": v.Name}},
	}
}

// AddObjectMeta puts ObjectMeta and the components it refers to into the
// document, unless it has ObjectMeta, which then is the cluster's.
func AddObjectMeta(doc map[string]any) error {
	comps, _ := doc["components"].(map[string]any)
	if comps == nil {
		comps = map[string]any{}
		doc["components"] = comps
	}
	schemas, _ := comps["schemas"].(map[string]any)
	if schemas == nil {
		schemas = map[string]any{}
		comps["schemas"] = schemas
	}
	if _, ok := schemas[objectMetaComponent]; ok {
		return nil
	}
	var meta map[string]any
	if err := json.NewDecoder(bytes.NewReader(objectMetaJSON)).Decode(&meta); err != nil {
		return fmt.Errorf("embedded ObjectMeta: %w", err)
	}
	for name, s := range meta {
		if _, ok := schemas[name]; !ok {
			schemas[name] = s
		}
	}
	return nil
}
