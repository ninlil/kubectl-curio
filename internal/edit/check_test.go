package edit

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/cluster"
	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/validate"
)

// fixtureLoader loads the recorded OpenAPI documents by apiVersion.
func fixtureLoader(t *testing.T) Loader {
	files := map[string]string{
		"apps/v1":           schemaFixture,
		"v1":                "../../testdata/openapi/v1.json",
		"example.com/v1":    widgetSchema,
		"helm.cattle.io/v1": "../../testdata/openapi/crd-helm-cattle-io-v1.json",
	}
	return func(_ context.Context, apiVersion string) (*schema.Document, error) {
		f, ok := files[apiVersion]
		switch {
		case apiVersion == "unreachable.example/v1":
			return nil, errors.New("cannot reach the cluster")
		case !ok:
			return nil, fmt.Errorf("no OpenAPI document for %s: %w", apiVersion, cluster.ErrNotServed)
		}
		return parseDoc(t, f), nil
	}
}

// checkReport checks data as the file name and returns the report.
func checkReport(t *testing.T, name string, data []byte) (string, error) {
	t.Helper()
	return checkReportRelax(t, name, data, false)
}

func checkReportRelax(t *testing.T, name string, data []byte, relax bool) (string, error) {
	t.Helper()
	w, err := ParseWorkspace(name, data)
	if err != nil {
		var se *SyntaxError
		if !errors.As(err, &se) {
			return "", err
		}
		var b bytes.Buffer
		WriteReport(&b, name, []Diagnostic{SyntaxDiagnostic(se)})
		return b.String(), nil
	}
	w.SetRelax(relax)
	ds, err := w.Check(context.Background(), fixtureLoader(t))
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	WriteReport(&b, name, ds)
	return b.String(), nil
}

// TEST-038
func TestCheckReportGolden(t *testing.T) {
	const name = "testdata/edit/deployment-problems.yaml"
	data, err := os.ReadFile("../../" + name)
	if err != nil {
		t.Fatal(err)
	}
	got, err := checkReport(t, name, data)
	if err != nil {
		t.Fatal(err)
	}
	wantGolden(t, []byte(got), "deployment-problems.check.txt")
	if !strings.HasSuffix(got, name+": 17 errors, 1 warning\n") {
		t.Errorf("summary line:\n%s", got)
	}
}

// TEST-024: --check --relax reports the curated rules as warnings.
func TestCheckReportRelaxGolden(t *testing.T) {
	const name = "testdata/edit/deployment-problems.yaml"
	data, err := os.ReadFile("../../" + name)
	if err != nil {
		t.Fatal(err)
	}
	got, err := checkReportRelax(t, name, data, true)
	if err != nil {
		t.Fatal(err)
	}
	wantGolden(t, []byte(got), "deployment-problems.relax.check.txt")
	if strings.Contains(got, "error: metadata.name") || !strings.Contains(got, " relaxed)\n") {
		t.Errorf("relaxed report:\n%s", got)
	}
}

func TestRelaxedProblems(t *testing.T) {
	data, err := os.ReadFile("../../testdata/edit/deployment-problems.yaml")
	if err != nil {
		t.Fatal(err)
	}
	w, err := ParseWorkspace("x.yaml", data)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Current().Bind(parseDoc(t, schemaFixture)); err != nil {
		t.Fatal(err)
	}
	s := w.Current().Session()
	before := s.Counts()
	w.SetRelax(true)
	after := s.Counts()
	rules := map[string]bool{}
	for _, p := range s.Problems() {
		if p.Severity == validate.SeverityError {
			if strings.HasPrefix(p.Rule, "k8s/") {
				t.Errorf("relaxed error left: %+v", p)
			}
			rules[p.Rule] = true
		}
	}
	if !rules["required"] && !rules["type"] {
		t.Errorf("schema errors stay: %v", rules)
	}
	if after.Relaxed == 0 || after.Errors+after.Relaxed != before.Errors || after.Warnings != before.Warnings+after.Relaxed {
		t.Errorf("counts before %+v after %+v", before, after)
	}
	w.SetRelax(false)
	if s.Counts() != before {
		t.Error("SetRelax(false) restores the errors")
	}
}

func TestCheckReportForms(t *testing.T) {
	tests := []struct {
		name, text string
		want       []string
	}{
		{"clean", "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\n", []string{"x.yaml: no problems\n"}},
		{"root problem and info", "--- # widget\napiVersion: example.com/v1\nkind: Widget\nspec:\n  retriesMissing: x\n", []string{
			"x.yaml: info: 2 CEL rules are not checked\n",
			"x.yaml:2: warning: metadata.name: the object has no name; kubectl apply needs metadata.name\n",
			"x.yaml: 1 warning, 1 info\n",
		}},
		{"paths with indexes", "apiVersion: v1\nkind: Pod\nmetadata:\n  name: p\nspec:\n  containers:\n  - name: A\n", []string{
			"x.yaml:7: error: spec.containers[0].name: \"A\" is not a valid container name",
		}},
		{"bind error", "# c\napiVersion: v1\nkind: NoSuchKind\n", []string{
			"x.yaml:1: error: the schema of v1 has no kind NoSuchKind\n", "x.yaml: 1 error\n",
		}},
		{"no apiVersion", "kind: Pod\n", []string{"x.yaml:1: error: the object has no apiVersion\n"}},
		// the parser's line: yaml.v3 gives the line before an unclosed flow
		{"syntax error", "apiVersion: v1\nkind: Pod\nmetadata:\n  name: [x\n", []string{"x.yaml:3: error: did not find expected ',' or ']'\n", "x.yaml: 1 error\n"}},
		{"syntax error after a separator", "# c\n---\na: 1\n b: 2\n", []string{"x.yaml:4: error: mapping values are not allowed in this context\n"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := checkReport(t, "x.yaml", []byte(tt.text))
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range tt.want {
				if !strings.Contains(got, w) {
					t.Errorf("report lacks %q:\n%s", w, got)
				}
			}
		})
	}
}

// TEST-E4-005
func TestCheckSeveralObjectsGoldens(t *testing.T) {
	for _, name := range []string{"multi", "multi-problems", "list-get", "multi-mixed", "list-mixed"} {
		t.Run(name, func(t *testing.T) {
			path := "testdata/edit/" + name + ".yaml"
			data, err := os.ReadFile("../../" + path) //nolint:gosec // test fixture path
			if err != nil {
				t.Fatal(err)
			}
			got, err := checkReport(t, path, data)
			if err != nil {
				t.Fatal(err)
			}
			wantGolden(t, []byte(got), name+".check.txt")
		})
	}
}

func TestCheckFailures(t *testing.T) {
	// a group-version the cluster does not serve is a bind line of its objects; the others are still checked
	got, err := checkReport(t, "x.yaml", []byte("apiVersion: nope/v1\nkind: X\n---\napiVersion: v1\nkind: Pod\nmetadata:\n  name: A\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"x.yaml:1: error: schema for nope/v1 could not be loaded: no OpenAPI document for nope/v1: group-version not served\n",
		"x.yaml:7: error: metadata.name:",
		"x.yaml: 2 errors\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("report lacks %q:\n%s", want, got)
		}
	}
	one, err := checkReport(t, "x.yaml", []byte("apiVersion: nope/v1\nkind: X\n"))
	if err != nil || !strings.Contains(one, "x.yaml:1: error: schema for nope/v1 could not be loaded") {
		t.Errorf("a file with one object: %v\n%s", err, one)
	}
	// a failure that is not about one group-version ends the check
	_, err = checkReport(t, "x.yaml", []byte("apiVersion: v1\nkind: Pod\n---\napiVersion: unreachable.example/v1\nkind: X\n"))
	if err == nil || !strings.Contains(err.Error(), "cannot reach the cluster") {
		t.Errorf("a failing connection: %v", err)
	}
}

func TestCheckLoadsEachGroupVersionOnce(t *testing.T) {
	w, err := Open("../../testdata/edit/multi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	load, calls := fixtureLoader(t), map[string]int{}
	if _, err := w.Check(context.Background(), func(ctx context.Context, av string) (*schema.Document, error) {
		calls[av]++
		return load(ctx, av)
	}); err != nil {
		t.Fatal(err)
	}
	if calls["apps/v1"] != 1 || calls["v1"] != 1 {
		t.Errorf("loads = %v", calls)
	}
}
