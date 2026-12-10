package validate

import (
	"os"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

var docs = map[string]*schema.Document{}

// field walks a dotted path from the root of group/version/kind in a
// recorded OpenAPI document.
func field(t *testing.T, file, gvk, path string) schema.Field {
	t.Helper()
	doc, ok := docs[file]
	if !ok {
		data, err := os.ReadFile("../../testdata/openapi/" + file) //nolint:gosec // test fixture name
		if err != nil {
			t.Fatal(err)
		}
		if doc, err = schema.Parse(data); err != nil {
			t.Fatal(err)
		}
		docs[file] = doc
	}
	parts := strings.Split(gvk, "/")
	root, ok := doc.Lookup(parts[0], parts[1], parts[2])
	if !ok {
		t.Fatalf("no root %s", gvk)
	}
	chain, err := doc.Walk(root, strings.Split(path, "."))
	if err != nil {
		t.Fatal(err)
	}
	return chain[len(chain)-1]
}

func TestCheck(t *testing.T) {
	const crd, widget = "crd-constraints.json", "example.com/v1/Widget"
	const apps, dep = "apps-v1.json", "apps/v1/Deployment"
	const core, pod = "v1.json", "/v1/Pod"
	tests := []struct {
		file, gvk, path, text string
		err                   string // first error, "" when valid
		warn                  string // first warning
	}{
		// type
		{apps, dep, "spec.replicas", "3", "", ""},
		{apps, dep, "spec.replicas", "007", "", ""},
		{apps, dep, "spec.replicas", "x", `"x" is not an integer (int32)`, ""},
		{apps, dep, "spec.replicas", "1e3", `"1e3" is not an integer (int32)`, ""},
		{apps, dep, "spec.replicas", "", `"" is not an integer (int32)`, ""},
		{apps, dep, "spec.replicas", "2147483648", `"2147483648" is out of range for int32`, ""},
		{crd, widget, "spec.ratio", "abc", `"abc" is not a number`, ""},
		{crd, widget, "spec.ratio", "NaN", `"NaN" is not a number`, ""},
		{crd, widget, "spec.enabled", "maybe", `"maybe" is not a boolean (true or false)`, ""},
		{crd, widget, "spec.enabled", "TRUE", "", ""},
		{crd, widget, "spec.enabled", "yes", "", `"yes" is a boolean only in YAML 1.1; write true`},
		{crd, widget, "spec.enabled", "false", "", ""},
		{crd, widget, "spec.limit", "25%", "", ""},
		{crd, widget, "spec.limit", "-3", "", ""},
		{crd, widget, "spec.limit", "99999999999", `"99999999999" is out of range for int32`, ""},
		{apps, dep, "spec.strategy.rollingUpdate.maxSurge", "25%", "", ""},
		// enum
		{core, pod, "spec.containers.imagePullPolicy", "Always", "", ""},
		{core, pod, "spec.containers.imagePullPolicy", "Sometimes", `"Sometimes" is not one of: Always, IfNotPresent, Never`, ""},
		{core, pod, "spec.containers.imagePullPolicy", "", "", ""},
		{crd, widget, "spec.mode", "C", `"C" is not one of: A, B`, ""},
		// limits
		{crd, widget, "spec.count", "0", `"0" is below the minimum 1`, ""},
		{crd, widget, "spec.count", "11", `"11" is above the maximum 10`, ""},
		{crd, widget, "spec.count", "10", "", ""},
		{crd, widget, "spec.ratio", "0", `"0" must be greater than 0`, ""},
		{crd, widget, "spec.ratio", "1.5", "", ""},
		{crd, widget, "spec.ratio", "1.4", `"1.4" is not a multiple of 0.5`, ""},
		{crd, widget, "spec.exclusive", "10", `"10" must be less than 10`, ""},
		{crd, widget, "spec.exclusive", "9", "", ""},
		{crd, widget, "spec.name", "", `"" must be at least 1 characters`, ""},
		{crd, widget, "spec.name", "abcdef", `"abcdef" must be at most 5 characters`, ""},
		{crd, widget, "spec.name", "ab1", `"ab1" does not match the pattern ^[a-z]+$`, ""},
		{crd, widget, "spec.name", "abc", "", ""},
		{crd, widget, "spec.look", "a", "", "pattern not checked: it uses syntax Go does not support"},
		{crd, widget, "spec.look", "b", "", "pattern not checked: it uses syntax Go does not support"},
		// formats
		{crd, widget, "spec.when", "2026-12-07T10:00:00Z", "", ""},
		{crd, widget, "spec.when", "yesterday", `"yesterday" is not a valid date-time`, ""},
		{crd, widget, "spec.id", "not-a-uuid", `"not-a-uuid" is not a valid uuid`, ""},
		{crd, widget, "spec.id", "c9bc17dc-0201-4efc-a878-694cd5e644e7", "", ""},
		{crd, widget, "spec.when", "", "", ""},
		// typed components
		{crd, widget, "spec.size", "1Gi", "", ""},
		{crd, widget, "spec.size", "1 GB", `"1 GB" is not a valid quantity`, ""},
		{core, pod, "spec.containers.resources.limits", "100m", "", ""},
		{core, pod, "spec.containers.resources.limits", "lots", `"lots" is not a valid quantity`, ""},
		{core, pod, "metadata.creationTimestamp", "2023-10-22T19:02:42Z", "", ""},
		{core, pod, "metadata.creationTimestamp", "2023-10-22", `"2023-10-22" is not an RFC 3339 time`, ""},
		{core, pod, "spec.containers.ports.containerPort", "8080", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.path+"="+tt.text, func(t *testing.T) {
			f := field(t, tt.file, tt.gvk, tt.path)
			err := CheckValue(f, tt.text)
			switch {
			case tt.err == "" && err != nil:
				t.Errorf("CheckValue = %v, want nil", err)
			case tt.err != "" && (err == nil || err.Error() != tt.err):
				t.Errorf("CheckValue = %v, want %q", err, tt.err)
			}
			warn := ""
			for _, p := range Check(f, tt.text) {
				if p.Severity == SeverityWarning {
					warn = p.Message
					break
				}
			}
			if warn != tt.warn {
				t.Errorf("warning = %q, want %q", warn, tt.warn)
			}
		})
	}
}

func TestCheckUnknownFormatAndOrder(t *testing.T) {
	f := schema.Field{Base: "string", Format: "no-such-format"}
	if got := Check(f, "anything"); len(got) != 0 {
		t.Errorf("unknown format: %v", got)
	}
	// Errors come before warnings, and the first error stops the rules.
	f = schema.Field{Base: "string", Limits: schema.Constraints{Pattern: "(?=x)"}, Enum: []string{"a"}}
	got := Check(f, "b")
	if len(got) != 1 || got[0].Severity != SeverityError {
		t.Errorf("Check = %v, want only the enum error", got)
	}
}

func TestPatternCache(t *testing.T) {
	const p = "^c[a-z]*$"
	first, second := compile(p), compile(p)
	if first != second {
		t.Error("pattern compiled twice")
	}
	if compile("(?=a)") != nil {
		t.Error("lookahead compiled")
	}
}
