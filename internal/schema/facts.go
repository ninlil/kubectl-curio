package schema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const listTypeExtension = "x-kubernetes-list-type"

// extension returns the first value of the extension name on p or the
// schemas its $ref and allOf lead to.
func (d *Document) extension(p *schema, name string) string {
	for _, s := range d.chain(p) {
		if v := s.Extensions[name]; v != "" {
			return v
		}
	}
	return ""
}

// listKeys returns the element keys of a keyed list property.
func (d *Document) listKeys(p *schema) []string {
	for _, s := range d.chain(p) {
		if k := listKeys(s.Extensions); len(k) > 0 {
			return k
		}
	}
	return nil
}

// hasDefault reports a default on p or its type that is not null.
func (d *Document) hasDefault(p *schema) bool {
	for _, s := range d.chain(p) {
		if raw := bytes.TrimSpace(s.Default); len(raw) > 0 && string(raw) != "null" {
			return true
		}
	}
	return false
}

// freeForm reports a field whose object values allow any key.
func (d *Document) freeForm(f Field, p *schema) bool {
	if f.Map || f.Base == "" || slices.Contains(f.Notes, "preserve-unknown-fields") {
		return true
	}
	if f.Base != "object" {
		return false
	}
	t, _ := d.resolve(p)
	if t.Type == "array" && t.Items != nil {
		t, _ = d.resolve(t.Items)
	}
	return t.AdditionalProperties != nil || len(t.Properties) == 0
}

// DefaultSource says where a default comes from.
type DefaultSource int

// The sources of a default.
const (
	DefaultNone DefaultSource = iota
	DefaultSchema
	DefaultDescription
)

func (s DefaultSource) String() string {
	switch s {
	case DefaultSchema:
		return "the schema"
	case DefaultDescription:
		return "the description"
	}
	return "none"
}

// EffectiveDefault is the default of a scalar field: a non-zero schema
// default (built-in documents carry zero defaults that mean nothing), else a
// value read from the description, else "".
func (f Field) EffectiveDefault() (string, DefaultSource) {
	if f.Array || f.Map {
		return "", DefaultNone
	}
	if f.Default != "" {
		return f.Default, DefaultSchema
	}
	if t := descriptionDefault(f); t != "" {
		return t, DefaultDescription
	}
	return "", DefaultNone
}

var (
	defaultSentence = regexp.MustCompile(`^Defaults? (?:to|is) (.+?)\.?$`)
	decimalText     = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`)
	quotedText      = regexp.MustCompile("^(\"[^\"\\s]+\"|'[^'\\s]+'|`[^`\\s]+`)$")
)

// descriptionDefault reads "Defaults to X." or "Default is X." from the
// description. X is accepted only when it fits the field: a decimal number
// for numbers, true or false for booleans, a quoted word for strings, or a
// bare word of the enum. A trailing remark in parentheses is allowed.
func descriptionDefault(f Field) string {
	if f.Array || f.Map || f.Base == "object" {
		return ""
	}
	for _, s := range sentences(f.Description) {
		m := defaultSentence.FindStringSubmatch(s)
		if m == nil {
			continue
		}
		v, rest, _ := strings.Cut(m[1], " ")
		if rest != "" && !strings.HasPrefix(rest, "(") {
			continue
		}
		switch {
		case (f.Base == "integer" || f.Base == "number" || f.Format == "int-or-string") && decimalText.MatchString(v):
			if f.Base == "integer" && strings.Contains(v, ".") {
				continue
			}
			return v
		case f.Base == "boolean" && (v == "true" || v == "false"):
			return v
		case f.Base == "string" && quotedText.MatchString(v):
			return v[1 : len(v)-1]
		case len(f.Enum) > 0 && slices.Contains(f.Enum, v):
			return v
		}
	}
	return ""
}

// Union is one x-kubernetes-unions entry: a discriminator field and the
// member fields with the discriminator value that selects each.
type Union struct {
	Discriminator string
	Members       map[string]string
}

// Unions returns the unions of the field's type (of the element for arrays).
func (f Field) Unions() []Union {
	if f.target == nil {
		return nil
	}
	var raw []struct {
		Discriminator string            `json:"discriminator"`
		Fields        map[string]string `json:"fields-to-discriminateBy"`
	}
	if json.Unmarshal([]byte(f.target.Extensions[unionsExtension]), &raw) != nil {
		return nil
	}
	out := make([]Union, 0, len(raw))
	for _, u := range raw {
		if len(u.Fields) > 0 {
			out = append(out, Union{Discriminator: u.Discriminator, Members: u.Fields})
		}
	}
	return out
}

// Group is the API group of a resource root ("" for the core group and for
// fields that are not roots).
func (f Field) Group() string {
	if f.target == nil {
		return ""
	}
	var list []struct{ Group string }
	if json.Unmarshal([]byte(f.target.Extensions[kindExtension]), &list) != nil || len(list) == 0 {
		return ""
	}
	return list[0].Group
}

// Element returns the field of element i of an array field.
func (f Field) Element(i int) Field {
	el := f
	el.Array = false
	el.Name = fmt.Sprintf("[%d]", i)
	el.Type = strings.TrimPrefix(f.Type, "[]")
	el.Required = false
	el.Limits, el.ItemLimits = f.ItemLimits, Constraints{}
	el.Default, el.HasDefault = "", false
	el.ListType, el.ListKeys = "", nil
	el.Deprecation = ""
	el.prop, el.itemProp = f.itemProp, nil
	return el
}

// MapValue returns the field of the values of a map field: base type,
// format and keywords of additionalProperties, and children for objects.
// Its Name is the map's; it has no Owner, so no curated rule applies to it.
func (d *Document) MapValue(f Field) (Field, bool) {
	if !f.Map || f.prop == nil {
		return Field{}, false
	}
	t, _ := d.resolve(f.prop)
	if t.AdditionalProperties == nil {
		return Field{}, false
	}
	// f.ancestors already holds the value's component when it has one
	anc := f.ancestors
	if f.Component != "" && !f.Cycle && len(anc) > 0 {
		anc = anc[:len(anc)-1]
	}
	v := d.field(Field{}, f.Name, t.AdditionalProperties, anc)
	v.Owner, v.Access = "", f.Access
	return v, true
}
