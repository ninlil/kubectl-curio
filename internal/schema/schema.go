// Package schema parses OpenAPI v3 group-version documents and resolves their
// types lazily into a cycle-safe tree of fields.
package schema

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

const componentPrefix = "#/components/schemas/"

// kindExtension lists the group-version-kinds a component describes.
const kindExtension = "x-kubernetes-group-version-kind"

type schema struct {
	Ref                  string             `json:"$ref"`
	Description          string             `json:"description"`
	Type                 string             `json:"type"`
	Format               string             `json:"format"`
	Enum                 []any              `json:"enum"`
	Required             []string           `json:"required"`
	Properties           map[string]*schema `json:"properties"`
	Items                *schema            `json:"items"`
	AllOf                []*schema          `json:"allOf"`
	AdditionalProperties *schema            `json:"-"`
	Extensions           map[string]string  `json:"-"`

	Minimum          *float64        `json:"minimum"`
	Maximum          *float64        `json:"maximum"`
	ExclusiveMinimum bool            `json:"-"`
	ExclusiveMaximum bool            `json:"-"`
	MultipleOf       *float64        `json:"multipleOf"`
	MinLength        *int64          `json:"minLength"`
	MaxLength        *int64          `json:"maxLength"`
	MinItems         *int64          `json:"minItems"`
	MaxItems         *int64          `json:"maxItems"`
	MinProperties    *int64          `json:"minProperties"`
	MaxProperties    *int64          `json:"maxProperties"`
	Pattern          string          `json:"pattern"`
	UniqueItems      bool            `json:"uniqueItems"`
	Nullable         bool            `json:"nullable"`
	ReadOnly         bool            `json:"readOnly"`
	Default          json.RawMessage `json:"default"`
	CEL              []string        `json:"-"`
}

// UnmarshalJSON also picks up the x-kubernetes-* extensions, the CEL rules,
// additionalProperties, which may be a boolean instead of a schema, and
// exclusiveMinimum/exclusiveMaximum, which may be booleans or numbers.
func (s *schema) UnmarshalJSON(b []byte) error {
	type plain schema
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*s = schema(p)

	var rest map[string]json.RawMessage
	if err := json.Unmarshal(b, &rest); err != nil {
		return err
	}
	for k, v := range rest {
		switch {
		case k == "additionalProperties":
			var allowed bool
			var sub schema
			switch {
			case json.Unmarshal(v, &allowed) == nil:
				if allowed {
					s.AdditionalProperties = &schema{}
				}
			case json.Unmarshal(v, &sub) == nil:
				s.AdditionalProperties = &sub
			}
		case k == "exclusiveMinimum":
			exclusiveBound(v, &s.Minimum, &s.ExclusiveMinimum)
		case k == "exclusiveMaximum":
			exclusiveBound(v, &s.Maximum, &s.ExclusiveMaximum)
		case strings.HasPrefix(k, "x-"):
			if k == celExtension {
				s.CEL = celRules(v)
			}
			if s.Extensions == nil {
				s.Extensions = make(map[string]string)
			}
			s.Extensions[k] = extensionString(v)
		}
	}
	return nil
}

func extensionString(raw json.RawMessage) string {
	var str string
	if json.Unmarshal(raw, &str) == nil {
		return str
	}
	return string(raw)
}

// Resource is a top-level kind served by the group-version document.
type Resource struct {
	Name      string // plural, e.g. "deployments"
	Kind      string
	Group     string
	Version   string
	Component string
}

// GroupVersion formats the resource's API group and version.
func (r Resource) GroupVersion() string {
	if r.Group == "" {
		return r.Version
	}
	return r.Group + "/" + r.Version
}

// Document is one parsed OpenAPI v3 group-version document.
type Document struct {
	schemas   map[string]*schema
	resources []Resource
	kinds     map[gvk]string // group-version-kind -> component name
}

type gvk struct{ group, version, kind string }

type rawDocument struct {
	Paths      map[string]rawPath `json:"paths"`
	Components struct {
		Schemas map[string]*schema `json:"schemas"`
	} `json:"components"`
}

type rawPath struct {
	Get *struct {
		Action    string `json:"x-kubernetes-action"`
		Responses map[string]struct {
			Content map[string]struct {
				Schema schema `json:"schema"`
			} `json:"content"`
		} `json:"responses"`
	} `json:"get"`
}

// Parse reads an OpenAPI v3 document as served by /openapi/v3/apis/<g>/<v>.
func Parse(data []byte) (*Document, error) {
	var raw rawDocument
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parsing openapi document: %w", err)
	}
	d := &Document{schemas: raw.Components.Schemas, kinds: indexKinds(raw.Components.Schemas)}

	for path, p := range raw.Paths {
		g, v, name, ok := splitListPath(path)
		if !ok || p.Get == nil || p.Get.Action != "list" {
			continue
		}
		ref := p.Get.Responses["200"].Content["application/json"].Schema.Ref
		comp := strings.TrimSuffix(strings.TrimPrefix(ref, componentPrefix), "List")
		if _, found := d.schemas[comp]; !found {
			continue
		}
		d.resources = append(d.resources, Resource{
			Name: name, Kind: shortName(comp), Group: g, Version: v, Component: comp,
		})
	}
	sort.Slice(d.resources, func(i, j int) bool { return d.resources[i].Name < d.resources[j].Name })
	return d, nil
}

// splitListPath matches /apis/<group>/<version>/<plural> and /api/<version>/<plural>.
func splitListPath(path string) (group, version, name string, ok bool) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	switch {
	case len(parts) == 4 && parts[0] == "apis":
		return parts[1], parts[2], parts[3], true
	case len(parts) == 3 && parts[0] == "api":
		return "", parts[1], parts[2], true
	}
	return "", "", "", false
}

// Resources lists the resources of the document, sorted by name.
func (d *Document) Resources() []Resource { return d.resources }

// Field is one row of the schema tree. Its children are resolved lazily by
// Document.Children.
type Field struct {
	Name        string
	Type        string
	Required    bool
	Description string
	Component   string // defining component of the type shown, if any
	Extensions  map[string]string
	Cycle       bool // type is already expanded in an ancestor

	// Notes are the type annotations of the Kubernetes extensions that apply:
	// "preserve-unknown-fields", "int-or-string", "embedded-resource".
	Notes []string
	// NoSchema is set on a resource root whose schema describes nothing beyond
	// apiVersion, kind and metadata, as for a CRD without structural schema.
	NoSchema bool
	// Value shape, used by the editor. Base and Format describe the element
	// type for arrays.
	Base   string // string, integer, number, boolean, object
	Format string
	Array  bool
	Map    bool
	Enum   []string // allowed values of a scalar string field

	// Limits are the validation keywords of the field; for an array, of the
	// array itself. ItemLimits are those of an array's elements.
	Limits     Constraints
	ItemLimits Constraints
	// Default is the text of a non-zero schema default, "" when none.
	Default string
	// ScalarComponent is the component of a scalar type such as
	// io.k8s.apimachinery.pkg.api.resource.Quantity (of the element for
	// arrays, of the value for maps); empty for objects.
	ScalarComponent string
	// Owner is the component of the parent object, if any.
	Owner string
	// Access says who writes the field (RUL-004).
	Access Access
	// HasDefault reports a schema default that is not null, also a zero one.
	HasDefault bool
	// Deprecation is the "Deprecated: ..." sentence of the description.
	Deprecation string
	// ListType is x-kubernetes-list-type of an array: atomic, set, map or "".
	ListType string
	// ListKeys are the keys of a keyed list's elements.
	ListKeys []string
	// FreeForm reports an object whose unknown keys are allowed (for arrays,
	// of the element): maps, preserve-unknown-fields, objects without schema.
	FreeForm bool

	target    *schema
	prop      *schema // the property's schema, for MapValue and defaults
	itemProp  *schema // the items schema of an array
	ancestors []string
}

// Expandable reports whether the field has children to resolve.
func (f Field) Expandable() bool { return f.target != nil && !f.Cycle }

// Label is the single-line tree row text.
func (f Field) Label() string {
	s := f.Name
	if f.Required {
		s += "*"
	}
	s += "  " + f.Type
	if f.Cycle {
		s += " (cycle)"
	}
	return s
}

// Detail is the plain multi-line text for the detail pane (callers wrap it).
func (f Field) Detail() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s", f.Name, f.Type)
	if f.Required {
		b.WriteString(" (required)")
	}
	if f.Component != "" {
		fmt.Fprintf(&b, "\ntype defined in %s", f.Component)
	}
	if f.Description != "" {
		b.WriteString("\n\n" + f.Description)
	}
	if len(f.Extensions) > 0 {
		keys := make([]string, 0, len(f.Extensions))
		for k := range f.Extensions {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("\n")
		for _, k := range keys {
			fmt.Fprintf(&b, "\n%s: %s", k, f.Extensions[k])
		}
	}
	return b.String()
}

// indexKinds maps each x-kubernetes-group-version-kind of the components to
// the component, which is how resources and their types are tied together.
func indexKinds(schemas map[string]*schema) map[gvk]string {
	out := make(map[gvk]string)
	for name, s := range schemas {
		var list []struct{ Group, Version, Kind string }
		if json.Unmarshal([]byte(s.Extensions[kindExtension]), &list) != nil {
			continue
		}
		for _, k := range list {
			out[gvk{k.Group, k.Version, k.Kind}] = name
		}
	}
	return out
}

// Lookup returns the root field of the resource with the given group, version
// and kind. The core group is the empty string.
func (d *Document) Lookup(group, version, kind string) (Field, bool) {
	comp, ok := d.kinds[gvk{group, version, kind}]
	if !ok {
		return Field{}, false
	}
	return d.root(kind, comp), true
}

// RootField is the top of the tree for a resource.
func (d *Document) RootField(r Resource) Field { return d.root(r.Kind, r.Component) }

func (d *Document) root(kind, component string) Field {
	t := d.schemas[component]
	f := Field{
		Name:        kind,
		Type:        "Object",
		Base:        "object",
		Description: t.Description,
		Component:   component,
		Extensions:  t.Extensions,
		Notes:       notesOf(t.Extensions),
		NoSchema:    describesOnlyEnvelope(t),
		target:      t,
		ancestors:   []string{component},
	}
	f.FreeForm = f.NoSchema || slices.Contains(f.Notes, "preserve-unknown-fields")
	return f
}

// noteExtensions maps the extensions shown as type annotations to their note,
// in display order.
var noteExtensions = []struct{ extension, note string }{
	{"x-kubernetes-int-or-string", "int-or-string"},
	{"x-kubernetes-preserve-unknown-fields", "preserve-unknown-fields"},
	{"x-kubernetes-embedded-resource", "embedded-resource"},
}

// notesOf lists the notes whose extension is true in any of the given sets.
func notesOf(sets ...map[string]string) []string {
	var out []string
	for _, n := range noteExtensions {
		for _, exts := range sets {
			if exts[n.extension] == "true" {
				out = append(out, n.note)
				break
			}
		}
	}
	return out
}

// describesOnlyEnvelope reports a root schema that has no field besides
// apiVersion, kind and metadata.
func describesOnlyEnvelope(t *schema) bool {
	for name := range t.Properties {
		switch name {
		case "apiVersion", "kind", "metadata":
		default:
			return false
		}
	}
	return true
}

// Children resolves $ref and allOf lazily and returns the child fields of f
// in conventional order.
func (d *Document) Children(f Field) []Field { return d.ChildrenIn(f, OrderConventional) }

// ChildrenIn returns the child fields of f in mode o. OrderFile sorts like
// OrderConventional.
func (d *Document) ChildrenIn(f Field, o Order) []Field {
	kids := d.children(f)
	SortFields(f, kids, o)
	return kids
}

// children returns the child fields of f sorted by name.
func (d *Document) children(f Field) []Field {
	if !f.Expandable() {
		return nil
	}
	required := make(map[string]bool, len(f.target.Required))
	for _, n := range f.target.Required {
		required[n] = true
	}
	names := make([]string, 0, len(f.target.Properties))
	for n := range f.target.Properties {
		names = append(names, n)
	}
	sort.Strings(names)

	out := make([]Field, 0, len(names))
	for _, n := range names {
		child := d.field(f, n, f.target.Properties[n], f.ancestors)
		child.Required = required[n]
		out = append(out, child)
	}
	return out
}

// field builds the field name of parent with the property schema p;
// ancestors are the components expanded above it.
func (d *Document) field(parent Field, name string, p *schema, ancestors []string) Field {
	typ, expand, comp := d.describe(p)
	base, format, isArray, isMap := d.classify(p)
	t, _ := d.resolve(p)
	child := Field{
		Name:        name,
		Type:        typ,
		Description: p.Description,
		Component:   comp,
		Extensions:  p.Extensions,
		Notes:       d.notes(p),
		Base:        base,
		Format:      format,
		Array:       isArray,
		Map:         isMap,
		Enum:        d.enum(p),
		Limits:      d.constraints(p),
		Default:     d.defaultOf(p),
		Owner:       parent.Component,
		ListType:    d.extension(p, listTypeExtension),
		ListKeys:    d.listKeys(p),
		target:      expand,
		prop:        p,
		ancestors:   ancestors,
	}
	child.HasDefault = d.hasDefault(p)
	child.ScalarComponent = d.scalarComponent(p)
	if t.Type == "array" && t.Items != nil {
		child.ItemLimits = d.constraints(t.Items)
		child.itemProp = t.Items
	}
	// access and deprecation use the property's own description
	child.Deprecation = deprecation(child.Description)
	child.Access = d.accessOf(parent, p, child)
	if child.Description == "" && t != nil {
		child.Description = t.Description
	}
	child.FreeForm = d.freeForm(child, p)
	if comp != "" {
		if contains(ancestors, comp) {
			child.Cycle = true
		} else {
			child.ancestors = append(append([]string(nil), ancestors...), comp)
		}
	}
	return child
}

// resolve follows $ref and the allOf:[{$ref}] wrapper used by built-in types.
func (d *Document) resolve(s *schema) (*schema, string) {
	comp := ""
	for range 8 {
		switch {
		case s.Ref != "":
			comp = strings.TrimPrefix(s.Ref, componentPrefix)
			next, ok := d.schemas[comp]
			if !ok {
				return s, comp
			}
			s = next
		case len(s.AllOf) == 1 && s.Type == "" && len(s.Properties) == 0:
			s = s.AllOf[0]
		default:
			return s, comp
		}
	}
	return s, comp
}

// scalarComponent returns the component of a scalar type, looking through
// arrays and maps to their elements.
func (d *Document) scalarComponent(p *schema) string {
	t, c := d.resolve(p)
	switch {
	case t.Type == "array" && t.Items != nil:
		return d.scalarComponent(t.Items)
	case len(t.Properties) > 0:
		return ""
	case t.Type == "object" && t.AdditionalProperties != nil:
		return d.scalarComponent(t.AdditionalProperties)
	case t.Type == "object":
		return ""
	}
	return c
}

// notes collects the annotations of a property, its type and, for arrays,
// its element type.
func (d *Document) notes(p *schema) []string {
	t, _ := d.resolve(p)
	sets := []map[string]string{p.Extensions, t.Extensions}
	if t.Type == "array" && t.Items != nil {
		et, _ := d.resolve(t.Items)
		sets = append(sets, t.Items.Extensions, et.Extensions)
	}
	return notesOf(sets...)
}

func isIntOrString(t *schema) bool { return t.Extensions["x-kubernetes-int-or-string"] == "true" }

// classify describes the value shape of a property: base type and format
// (of the element for arrays) plus whether it is an array or a map.
func (d *Document) classify(s *schema) (base, format string, array, isMap bool) {
	t, _ := d.resolve(s)
	switch {
	case t.Type == "array" && t.Items != nil:
		et, _ := d.resolve(t.Items)
		if isIntOrString(et) {
			return "string", "int-or-string", true, false
		}
		base = et.Type
		if len(et.Properties) > 0 {
			base = "object"
		}
		return base, et.Format, true, false
	case isIntOrString(t):
		return "string", "int-or-string", false, false
	case len(t.Properties) > 0:
		return "object", "", false, false
	case t.Type == "object" && t.AdditionalProperties != nil:
		return "object", "", false, true
	}
	return t.Type, t.Format, false, false
}

// enum returns the allowed values of a scalar string property. Enums with
// non-string values, and enums on array elements, are ignored.
func (d *Document) enum(s *schema) []string {
	t, _ := d.resolve(s)
	if len(t.Enum) == 0 {
		return nil
	}
	out := make([]string, 0, len(t.Enum))
	for _, v := range t.Enum {
		str, ok := v.(string)
		if !ok {
			return nil
		}
		out = append(out, str)
	}
	return out
}

// describe returns the display type, plus the schema and component to expand
// when the type has fields.
func (d *Document) describe(s *schema) (typ string, expand *schema, comp string) {
	t, c := d.resolve(s)
	switch {
	case t.Type == "array" && t.Items != nil:
		et, ex, ec := d.describe(t.Items)
		return "[]" + et, ex, ec
	case len(t.Properties) > 0:
		return nameOr(c, "Object"), t, c
	case t.Type == "object" && t.AdditionalProperties != nil:
		vt, ex, ec := d.describe(t.AdditionalProperties)
		return "map[string]" + vt, ex, ec
	}
	fallback := t.Type
	switch {
	case isIntOrString(t):
		fallback = "IntOrString"
	case t.Type == "":
		fallback = "any"
	case t.Type == "object":
		fallback = "Object"
	}
	if t.Format != "" && !isIntOrString(t) {
		fallback += "(" + t.Format + ")"
	}
	return nameOr(c, fallback), nil, ""
}

func nameOr(component, fallback string) string {
	if component != "" {
		return shortName(component)
	}
	return fallback
}

func shortName(component string) string {
	return component[strings.LastIndex(component, ".")+1:]
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
