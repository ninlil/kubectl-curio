// Package validate checks values against their schema field: type, enum,
// keyword limits, formats and typed components. It is UI-free; the editor
// calls it on commit and for the values already in a file.
package validate

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// Severity orders problems; errors block a commit, warnings do not.
type Severity int

// The severities of a problem.
const (
	SeverityInfo Severity = iota
	SeverityWarning
	SeverityError
)

func (s Severity) String() string {
	switch s {
	case SeverityError:
		return "error"
	case SeverityWarning:
		return "warning"
	}
	return "info"
}

// Problem is one finding about a value. Path holds the segments of the
// value's edit.Path; commit-level checks leave it empty.
type Problem struct {
	Path     []string
	Severity Severity
	Message  string
	// Rule is a stable id of the check, such as "type", "required" or
	// "k8s/container-name"; tests assert on it instead of the wording.
	Rule string
	// Line is the 1-based line in the document, 0 when unknown.
	Line int
	// Relaxed marks a curated Kubernetes error reported as a warning
	// (--relax).
	Relaxed bool
}

// Counts are the numbers of problems by severity.
type Counts struct{ Errors, Warnings, Infos, Relaxed int }

// Count counts problems by severity.
func Count(ps []Problem) Counts {
	var c Counts
	for _, p := range ps {
		if p.Relaxed {
			c.Relaxed++
		}
		switch p.Severity {
		case SeverityError:
			c.Errors++
		case SeverityWarning:
			c.Warnings++
		default:
			c.Infos++
		}
	}
	return c
}

// Sort orders problems by line, path, severity (errors first) and message.
func Sort(ps []Problem) {
	sort.SliceStable(ps, func(i, j int) bool {
		a, b := ps[i], ps[j]
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if c := slices.Compare(a.Path, b.Path); c != 0 {
			return c < 0
		}
		if a.Severity != b.Severity {
			return a.Severity > b.Severity
		}
		if a.Message != b.Message {
			return a.Message < b.Message
		}
		return a.Rule < b.Rule
	})
}

// Context is where a value is: the kind and API group of the object and
// the value's path. Some curated rules depend on it; commit-time checks
// without an object pass the zero Context.
type Context struct {
	RootKind, RootGroup string
	Path                []string
	// Relax reports the curated Kubernetes rules as warnings (--relax).
	Relax bool
}

// Relax returns ps with every error of a curated Kubernetes rule (a Rule
// starting with "k8s/") as a warning marked Relaxed, sorted again. Schema
// errors stay errors.
func Relax(ps []Problem) []Problem {
	out := make([]Problem, len(ps))
	changed := false
	for i, p := range ps {
		if p.Severity == SeverityError && strings.HasPrefix(p.Rule, "k8s/") {
			p.Severity, p.Relaxed, changed = SeverityWarning, true, true
		}
		out[i] = p
	}
	if changed {
		Sort(out)
	}
	return out
}

// rule checks a value text against its field.
type rule func(c Context, f schema.Field, text string) []Problem

// valueRules run in order; the first rule that reports an error ends the
// check, so later rules can rely on the type being right. The curated
// Kubernetes rules come last.
var valueRules = []rule{typeRule, enumRule, limitsRule, formatRule, typedRule, curatedValue}

// Check returns the problems of text as the value of f: errors first, then
// warnings and infos.
func Check(f schema.Field, text string) []Problem { return CheckIn(Context{}, f, text) }

// CheckIn is Check for a value at a known place in an object.
func CheckIn(c Context, f schema.Field, text string) []Problem {
	var errs, rest []Problem
	for _, r := range valueRules {
		failed := false
		for _, p := range r(c, f, text) {
			if p.Rule == "" {
				p.Rule = "value"
			}
			if p.Severity == SeverityError {
				errs = append(errs, p)
				failed = true
			} else {
				rest = append(rest, p)
			}
		}
		if failed {
			break
		}
	}
	errs = append(errs, rest...)
	if c.Relax {
		errs = Relax(errs)
	}
	return errs
}

// CheckValue returns the first error of Check, or nil.
func CheckValue(f schema.Field, text string) error { return CheckValueIn(Context{}, f, text) }

// CheckValueIn returns the first error of CheckIn, or nil.
func CheckValueIn(c Context, f schema.Field, text string) error {
	for _, p := range CheckIn(c, f, text) {
		if p.Severity == SeverityError {
			return errors.New(p.Message)
		}
	}
	return nil
}

func errorf(format string, args ...any) []Problem {
	return []Problem{{Severity: SeverityError, Message: fmt.Sprintf(format, args...)}}
}
