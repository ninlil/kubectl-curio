package edit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/ninlil/kubectl-curio/internal/cluster"
	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/validate"
)

// Loader returns the OpenAPI document of an apiVersion.
type Loader func(ctx context.Context, apiVersion string) (*schema.Document, error)

// Check binds every object to its schema and returns the problems of all
// objects with file lines, in file order. An object that cannot be bound
// (no object, a nested List, an unknown kind, an apiVersion the cluster
// does not serve) is one error diagnostic on its first line, and the other
// objects are still checked. The loader runs once per apiVersion; a failure
// that is not about one group-version ends the check with its error.
func (w *Workspace) Check(ctx context.Context, load Loader) ([]Diagnostic, error) {
	docs := make(map[string]*schema.Document)
	failed := make(map[string]error)
	var out []Diagnostic
	for i, o := range w.objects {
		reason := o.Reason()
		if reason == "" {
			doc, err := w.loadFor(ctx, load, o.APIVersion(), docs, failed)
			if err != nil && !errors.Is(err, cluster.ErrNotServed) {
				return nil, err
			}
			if err = o.bindChecked(doc, err); err == nil {
				out = append(out, w.objectDiagnostics(i)...)
				continue
			}
			reason = err.Error()
		}
		out = append(out, Diagnostic{
			Object: i, File: w.SourceName(), Line: o.FirstLine(),
			Problem: validate.Problem{Severity: validate.SeverityError, Message: reason, Rule: "bind"},
		})
	}
	return out, nil
}

// loadFor loads the document of apiVersion once; "" has none and no error,
// so Bind can say that the object has no apiVersion.
func (w *Workspace) loadFor(ctx context.Context, load Loader, apiVersion string, docs map[string]*schema.Document, failed map[string]error) (*schema.Document, error) {
	if apiVersion == "" {
		return nil, nil //nolint:nilnil // no apiVersion: Bind reports it
	}
	if err, ok := failed[apiVersion]; ok {
		return nil, err
	}
	if doc, ok := docs[apiVersion]; ok {
		return doc, nil
	}
	doc, err := load(ctx, apiVersion)
	if err != nil {
		failed[apiVersion] = err
		return nil, err
	}
	docs[apiVersion] = doc
	return doc, nil
}

// SyntaxDiagnostic is the report line of a file the YAML parser rejects.
func SyntaxDiagnostic(e *SyntaxError) Diagnostic {
	return Diagnostic{
		File: e.Path, Line: e.Line,
		Problem: validate.Problem{Severity: validate.SeverityError, Message: e.Message, Rule: "syntax"},
	}
}

// WriteReport prints one line per diagnostic,
//
//	FILE:LINE: severity: FIELD.PATH: message
//
// (no path for the object itself, no line when unknown), then a summary
// line "FILE: 2 errors, 1 warning, 1 info" or "FILE: no problems". It
// returns the counts.
func WriteReport(out io.Writer, file string, ds []Diagnostic) validate.Counts {
	ps := make([]validate.Problem, 0, len(ds))
	for _, d := range ds {
		var b strings.Builder
		b.WriteString(d.File)
		if d.Line > 0 {
			fmt.Fprintf(&b, ":%d", d.Line)
		}
		b.WriteString(": " + d.Problem.Severity.String() + ": ")
		if len(d.Problem.Path) > 0 {
			b.WriteString(Path(d.Problem.Path).Display() + ": ")
		}
		b.WriteString(d.Problem.Message)
		_, _ = fmt.Fprintln(out, b.String())
		ps = append(ps, d.Problem)
	}
	c := validate.Count(ps)
	_, _ = fmt.Fprintln(out, file+": "+summary(c))
	return c
}

func summary(c validate.Counts) string {
	var parts []string
	if c.Errors > 0 {
		parts = append(parts, plural(c.Errors, "error", "errors"))
	}
	if c.Warnings > 0 {
		parts = append(parts, plural(c.Warnings, "warning", "warnings"))
	}
	if c.Infos > 0 {
		parts = append(parts, fmt.Sprintf("%d info", c.Infos))
	}
	if len(parts) == 0 {
		return "no problems"
	}
	if c.Relaxed > 0 {
		return strings.Join(parts, ", ") + fmt.Sprintf(" (%d relaxed)", c.Relaxed)
	}
	return strings.Join(parts, ", ")
}
