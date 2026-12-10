package schema

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// celExtension holds the CEL validation rules of a CRD schema.
const celExtension = "x-kubernetes-validations"

// Constraints are the validation keywords of a field's schema.
type Constraints struct {
	Minimum, Maximum                   *float64
	ExclusiveMinimum, ExclusiveMaximum bool
	MultipleOf                         *float64
	MinLength, MaxLength               *int64
	MinItems, MaxItems                 *int64
	MinProperties, MaxProperties       *int64
	Pattern                            string
	UniqueItems                        bool
	Nullable                           bool
	CEL                                []string // rules of x-kubernetes-validations, shown only
}

// keywords returns the validation keywords of s itself.
func (s *schema) keywords() Constraints {
	return Constraints{
		Minimum: s.Minimum, Maximum: s.Maximum,
		ExclusiveMinimum: s.ExclusiveMinimum, ExclusiveMaximum: s.ExclusiveMaximum,
		MultipleOf: s.MultipleOf,
		MinLength:  s.MinLength, MaxLength: s.MaxLength,
		MinItems: s.MinItems, MaxItems: s.MaxItems,
		MinProperties: s.MinProperties, MaxProperties: s.MaxProperties,
		Pattern:     s.Pattern,
		UniqueItems: s.UniqueItems,
		Nullable:    s.Nullable,
		CEL:         s.CEL,
	}
}

// fill sets the keywords c lacks from o.
func (c *Constraints) fill(o Constraints) {
	if c.Minimum == nil {
		c.Minimum, c.ExclusiveMinimum = o.Minimum, o.ExclusiveMinimum
	}
	if c.Maximum == nil {
		c.Maximum, c.ExclusiveMaximum = o.Maximum, o.ExclusiveMaximum
	}
	fillPtr(&c.MultipleOf, o.MultipleOf)
	fillPtr(&c.MinLength, o.MinLength)
	fillPtr(&c.MaxLength, o.MaxLength)
	fillPtr(&c.MinItems, o.MinItems)
	fillPtr(&c.MaxItems, o.MaxItems)
	fillPtr(&c.MinProperties, o.MinProperties)
	fillPtr(&c.MaxProperties, o.MaxProperties)
	if c.Pattern == "" {
		c.Pattern = o.Pattern
	}
	c.UniqueItems = c.UniqueItems || o.UniqueItems
	c.Nullable = c.Nullable || o.Nullable
	if len(c.CEL) == 0 {
		c.CEL = o.CEL
	}
}

func fillPtr[T any](dst **T, src *T) {
	if *dst == nil {
		*dst = src
	}
}

// constraints returns the keywords of a property, filled from its resolved
// $ref target where the property has none.
func (d *Document) constraints(p *schema) Constraints {
	c := p.keywords()
	for _, s := range d.chain(p)[1:] {
		c.fill(s.keywords())
	}
	return c
}

// chain lists p and the schemas reached from it through $ref and allOf.
func (d *Document) chain(p *schema) []*schema {
	out := []*schema{p}
	s := p
	for range 8 {
		var next *schema
		switch {
		case s.Ref != "":
			next = d.schemas[strings.TrimPrefix(s.Ref, componentPrefix)]
		case len(s.AllOf) == 1 && s.Type == "" && len(s.Properties) == 0:
			next = s.AllOf[0]
		}
		if next == nil {
			return out
		}
		out = append(out, next)
		s = next
	}
	return out
}

// defaultOf returns the default text of a property, from the property or
// its resolved type.
func (d *Document) defaultOf(p *schema) string {
	for _, s := range d.chain(p) {
		if t := defaultText(s.Default); t != "" {
			return t
		}
	}
	return ""
}

// defaultText renders a default value as text; zero values give "".
func defaultText(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	switch string(raw) {
	case "", "null", `""`, "0", "false", "{}", "[]":
		return ""
	}
	var str string
	if json.Unmarshal(raw, &str) == nil {
		return str
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return ""
	}
	switch x := v.(type) {
	case float64:
		if x == 0 {
			return ""
		}
		return string(raw)
	case bool:
		return string(raw)
	case map[string]any:
		if len(x) == 0 {
			return ""
		}
	case []any:
		if len(x) == 0 {
			return ""
		}
	}
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		return string(raw)
	}
	return b.String()
}

// Empty reports that no keyword is set.
func (c Constraints) Empty() bool {
	return c.Minimum == nil && c.Maximum == nil && c.MultipleOf == nil &&
		c.MinLength == nil && c.MaxLength == nil && c.MinItems == nil && c.MaxItems == nil &&
		c.MinProperties == nil && c.MaxProperties == nil && c.Pattern == "" &&
		!c.UniqueItems && !c.Nullable && len(c.CEL) == 0
}

// String describes the keywords briefly, e.g. ">= 0, <= 65535".
func (c Constraints) String() string {
	var parts []string
	if c.Minimum != nil {
		op := ">="
		if c.ExclusiveMinimum {
			op = ">"
		}
		parts = append(parts, op+" "+FormatNumber(*c.Minimum))
	}
	if c.Maximum != nil {
		op := "<="
		if c.ExclusiveMaximum {
			op = "<"
		}
		parts = append(parts, op+" "+FormatNumber(*c.Maximum))
	}
	if c.MultipleOf != nil {
		parts = append(parts, "multiple of "+FormatNumber(*c.MultipleOf))
	}
	if s := rangeText("length", c.MinLength, c.MaxLength); s != "" {
		parts = append(parts, s)
	}
	if c.Pattern != "" {
		parts = append(parts, "pattern "+c.Pattern)
	}
	if s := rangeText("items", c.MinItems, c.MaxItems); s != "" {
		parts = append(parts, s)
	}
	if c.UniqueItems {
		parts = append(parts, "unique items")
	}
	if s := rangeText("properties", c.MinProperties, c.MaxProperties); s != "" {
		parts = append(parts, s)
	}
	if c.Nullable {
		parts = append(parts, "nullable")
	}
	return strings.Join(parts, ", ")
}

func rangeText(what string, lo, hi *int64) string {
	switch {
	case lo != nil && hi != nil:
		return fmt.Sprintf("%s %d..%d", what, *lo, *hi)
	case lo != nil:
		return fmt.Sprintf("%s >= %d", what, *lo)
	case hi != nil:
		return fmt.Sprintf("%s <= %d", what, *hi)
	}
	return ""
}

// FormatNumber renders a keyword number without a needless fraction.
func FormatNumber(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

// celRules returns the rule of each x-kubernetes-validations element.
func celRules(raw json.RawMessage) []string {
	var list []struct {
		Rule string `json:"rule"`
	}
	if json.Unmarshal(raw, &list) != nil {
		return nil
	}
	var out []string
	for _, r := range list {
		if r.Rule != "" {
			out = append(out, r.Rule)
		}
	}
	return out
}

// exclusiveBound reads exclusiveMinimum/exclusiveMaximum: a boolean flag
// (OpenAPI 3.0) or the bound itself (3.1).
func exclusiveBound(raw json.RawMessage, bound **float64, flag *bool) {
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		*flag = b
		return
	}
	var v float64
	if json.Unmarshal(raw, &v) == nil {
		*bound, *flag = &v, true
	}
}
