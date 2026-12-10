package schema

import (
	"fmt"
	"slices"
	"strings"
)

// Access says who writes a field, which decides whether the editor shows it
// and lets users change it.
type Access int

// The access classes, in precedence order after Settable (RUL-004).
const (
	AccessSettable   Access = iota // written by users
	AccessFixed                    // identifies the schema: root apiVersion and kind
	AccessStatus                   // written by controllers: root status
	AccessSystem                   // written by the API server
	AccessDeprecated               // accepted but replaced
)

func (a Access) String() string {
	switch a {
	case AccessFixed:
		return "fixed"
	case AccessStatus:
		return "status field"
	case AccessSystem:
		return "system field"
	case AccessDeprecated:
		return "deprecated"
	}
	return "settable"
}

// Hidden reports a class the editor hides unless asked to show it.
func (a Access) Hidden() bool { return a == AccessStatus || a == AccessSystem }

func (a Access) reason() string {
	switch a {
	case AccessFixed:
		return "identifies the schema"
	case AccessStatus:
		return "written by controllers"
	case AccessSystem:
		return "set by the API server"
	}
	return ""
}

// systemMetaFields are the ObjectMeta fields the API server writes.
var systemMetaFields = []string{
	"uid", "resourceVersion", "generation", "creationTimestamp", "deletionTimestamp",
	"deletionGracePeriodSeconds", "selfLink", "managedFields",
}

// accessOf classifies the child c (property p) of parent; the first match
// wins: Fixed, Status, System, Deprecated, else Settable.
func (d *Document) accessOf(parent Field, p *schema, c Field) Access {
	root := parent.target != nil && isRoot(parent.target.Extensions)
	switch {
	case root && (c.Name == "apiVersion" || c.Name == "kind"):
		return AccessFixed
	case root && c.Name == "status":
		return AccessStatus
	case parent.Component == objectMetaComponent && slices.Contains(systemMetaFields, c.Name),
		d.readOnly(p), readOnlyDescription(c.Description):
		return AccessSystem
	case c.Deprecation != "":
		return AccessDeprecated
	}
	return AccessSettable
}

// readOnly reports the readOnly keyword on the property or its resolved type.
func (d *Document) readOnly(p *schema) bool {
	return slices.ContainsFunc(d.chain(p), func(s *schema) bool { return s.ReadOnly })
}

// sentences splits a description at sentence ends and line breaks.
func sentences(desc string) []string {
	var out []string
	for _, line := range strings.Split(desc, "\n") {
		for _, s := range strings.Split(line, ". ") {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// readOnlyDescription matches the API conventions' "Read-only." and
// "Populated by the system" sentences; case-sensitive so that "This field is
// read-only and ..." does not match.
func readOnlyDescription(desc string) bool {
	return slices.ContainsFunc(sentences(desc), func(s string) bool {
		return s == "Read-only" || s == "Read-only." || strings.HasPrefix(s, "Populated by the system")
	})
}

// deprecation returns the first sentence starting with "Deprecated:" or
// "Deprecated.", "" when there is none.
func deprecation(desc string) string {
	for _, s := range sentences(desc) {
		if s == "Deprecated" || strings.HasPrefix(s, "Deprecated:") || strings.HasPrefix(s, "Deprecated.") {
			return s
		}
	}
	return ""
}

// Facts are the editor's extra detail lines: limits, format, default and
// access, each only when it applies. Detail is left as it is for browse.
func (f Field) Facts() []string {
	var out []string
	if !f.Limits.Empty() {
		if s := f.Limits.String(); s != "" {
			out = append(out, "limits: "+s)
		}
	}
	if f.Array && !f.ItemLimits.Empty() {
		if s := f.ItemLimits.String(); s != "" {
			out = append(out, "items: "+s)
		}
	}
	if f.Format != "" && f.Format != "int-or-string" {
		out = append(out, "format: "+f.Format)
	}
	if v, src := f.EffectiveDefault(); src != DefaultNone {
		out = append(out, "default: "+v+" (from "+src.String()+")")
	}
	if f.Access != AccessSettable {
		s := "access: " + f.Access.String()
		if r := f.Access.reason(); r != "" {
			s += " (" + r + ")"
		}
		out = append(out, s)
	}
	rules := append(append([]string(nil), f.Limits.CEL...), f.ItemLimits.CEL...)
	for i, rule := range rules {
		if i == maxRules {
			out = append(out, fmt.Sprintf("+%d more", len(rules)-maxRules))
			break
		}
		out = append(out, "rule: "+rule)
	}
	if slices.ContainsFunc(rules, func(r string) bool { return strings.ReplaceAll(r, " ", "") == "self==oldSelf" }) {
		out = append(out, "immutable after creation")
	}
	return out
}

// maxRules is the number of CEL rules Facts lists.
const maxRules = 5
