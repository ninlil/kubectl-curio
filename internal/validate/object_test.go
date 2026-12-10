package validate

import (
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// checkText parses one YAML document and checks it against the resource of
// its apiVersion and kind in the OpenAPI fixture file.
func checkText(t testing.TB, file, text string) []Problem {
	t.Helper()
	doc, root, n := parseObject(t, file, text)
	return CheckObject(doc, root, n)
}

func parseObject(t testing.TB, file, text string) (*schema.Document, schema.Field, *yaml.Node) {
	t.Helper()
	doc := loadSchema(t, file)
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(text), &n); err != nil {
		t.Fatal(err)
	}
	m := n.Content[0]
	var av, kind string
	for i := 0; i+1 < len(m.Content); i += 2 {
		switch m.Content[i].Value {
		case "apiVersion":
			av = m.Content[i+1].Value
		case "kind":
			kind = m.Content[i+1].Value
		}
	}
	group, version := "", av
	if i := strings.LastIndex(av, "/"); i >= 0 {
		group, version = av[:i], av[i+1:]
	}
	root, ok := doc.Lookup(group, version, kind)
	if !ok {
		t.Fatalf("no %s %s in %s", av, kind, file)
	}
	return doc, root, m
}

func loadSchema(t testing.TB, file string) *schema.Document {
	t.Helper()
	if doc, ok := docs[file]; ok {
		return doc
	}
	data, err := os.ReadFile("../../testdata/openapi/" + file) //nolint:gosec // test fixture name
	if err != nil {
		t.Fatal(err)
	}
	doc, err := schema.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	docs[file] = doc
	return doc
}

func readFixture(t testing.TB, name string) string {
	t.Helper()
	data, err := os.ReadFile("../../testdata/edit/" + name) //nolint:gosec // test fixture name
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func dump(ps []Problem) string {
	var b strings.Builder
	for _, p := range ps {
		fmt.Fprintf(&b, "\n  %d %s %s [%s] %s", p.Line, p.Severity, strings.Join(p.Path, "."), p.Rule, p.Message)
	}
	return b.String()
}

// want is one expected problem: rule, dotted path, severity and line (0
// means any line).
type want struct {
	rule, path string
	sev        Severity
	line       int
}

func find(ps []Problem, rule, path string) []Problem {
	var out []Problem
	for _, p := range ps {
		if p.Rule == rule && strings.Join(p.Path, ".") == path {
			out = append(out, p)
		}
	}
	return out
}

func expect(t *testing.T, ps []Problem, ws ...want) {
	t.Helper()
	for _, w := range ws {
		got := find(ps, w.rule, w.path)
		switch {
		case len(got) != 1:
			t.Errorf("want one %s at %s, got %d:%s", w.rule, w.path, len(got), dump(ps))
		case got[0].Severity != w.sev:
			t.Errorf("%s at %s: severity %s, want %s", w.rule, w.path, got[0].Severity, w.sev)
		case w.line != 0 && got[0].Line != w.line:
			t.Errorf("%s at %s: line %d, want %d", w.rule, w.path, got[0].Line, w.line)
		}
	}
}

// none fails when a problem is reported at or below one of the paths.
func none(t *testing.T, ps []Problem, paths ...string) {
	t.Helper()
	for _, p := range ps {
		got := strings.Join(p.Path, ".")
		for _, path := range paths {
			if got == path || strings.HasPrefix(got, path+".") {
				t.Errorf("unexpected problem at %s:%s", path, dump([]Problem{p}))
			}
		}
	}
}

const (
	crdFile   = "crd-constraints.json"
	appsFile  = "apps-v1.json"
	coreFile  = "v1.json"
	batchFile = "batch-v1.json"
)

// widget wraps spec lines (indented by 2) in a valid Widget.
func widget(spec string) string {
	return "apiVersion: example.com/v1\nkind: Widget\nmetadata:\n  name: w\nspec:\n  retriesMissing: x\n" + spec
}

func TestYAMLKeepsDuplicateKeysAndLines(t *testing.T) {
	var n yaml.Node
	if err := yaml.Unmarshal([]byte("a: 1\nb:\n  c: 2\na: 3\n"), &n); err != nil {
		t.Fatalf("duplicate keys rejected: %v", err)
	}
	m := n.Content[0]
	if len(m.Content) != 6 || m.Content[4].Value != "a" || m.Content[4].Line != 4 || m.Content[3].Content[1].Line != 3 {
		t.Fatalf("keys or lines lost: %+v", m.Content)
	}
}

func TestCheckObjectFixtures(t *testing.T) {
	t.Run("deployment-problems", func(t *testing.T) {
		ps := checkText(t, appsFile, readFixture(t, "deployment-problems.yaml"))
		expect(t, ps,
			want{"unknown-field", "spec.replica", SeverityError, 14},
			want{"type", "spec.revisionHistoryLimit", SeverityError, 16},
			want{"duplicate-key", "spec.progressDeadlineSeconds", SeverityError, 18},
			want{"required", "spec.template.spec.containers.[1].name", SeverityError, 43},
			want{"list-map", "spec.template.spec.containers.[2]", SeverityError, 44},
		)
		if got := find(ps, "unknown-field", "spec.replica"); len(got) == 1 && !strings.Contains(got[0].Message, `did you mean "replicas"?`) {
			t.Errorf("no suggestion: %s", got[0].Message)
		}
		none(t, ps, "status")
	})
	t.Run("widget-problems", func(t *testing.T) {
		ps := checkText(t, crdFile, readFixture(t, "widget-problems.yaml"))
		expect(t, ps,
			want{"required", "spec.retriesMissing", SeverityError, 6},
			want{"value", "spec.count", SeverityError, 7},
			want{"list-set", "spec.keywords.[2]", SeverityError, 8},
			want{"max-items", "spec.items", SeverityError, 9},
			want{"list-map", "spec.items.[1]", SeverityError, 12},
			want{"required", "spec.items.[2].name", SeverityError, 13},
			want{"max-properties", "spec.labels", SeverityError, 15},
			want{"value", "spec.labels.c", SeverityError, 18},
			want{"unique-items", "spec.unique.[2]", SeverityError, 19},
			want{"union", "spec.choice.b", SeverityWarning, 22},
			want{"union", "spec.choice.kind", SeverityWarning, 21},
			want{"deprecated", "spec.deprecatedKnob", SeverityWarning, 26},
			want{"unknown-field", "spec.colour", SeverityError, 27},
			want{"cel", "", SeverityInfo, 0},
		)
		none(t, ps, "spec.free", "spec.nullableText", "spec.retries", "spec.size", "spec.items.[3]")
	})
	t.Run("merge-keys", func(t *testing.T) {
		ps := checkText(t, crdFile, readFixture(t, "merge-keys.yaml"))
		for _, p := range ps {
			if p.Severity != SeverityInfo {
				t.Errorf("merge keys: %s", dump([]Problem{p}))
			}
		}
	})
	t.Run("dup-keys", func(t *testing.T) {
		ps := checkText(t, coreFile, readFixture(t, "dup-keys.yaml"))
		expect(t, ps,
			want{"duplicate-key", "metadata.name", SeverityError, 5},
			want{"duplicate-key", "data.a", SeverityError, 8},
		)
	})
	t.Run("deployment-get has no errors", func(t *testing.T) {
		ps := checkText(t, appsFile, readFixture(t, "deployment-get.yaml"))
		if c := Count(ps); c.Errors != 0 {
			t.Errorf("a recorded object has errors:%s", dump(ps))
		}
	})
}

func TestCheckObjectRules(t *testing.T) {
	tests := []struct {
		name, file, text string
		want             []want
		clean            []string // paths without problems
	}{
		// TEST-002 schema keywords and values already invalid in the file
		{"keywords", crdFile, widget("  count: 0\n  ratio: 0.3\n  name: ABC\n  mode: C\n  exclusive: 10\n"), []want{
			{"value", "spec.count", SeverityError, 7},
			{"value", "spec.ratio", SeverityError, 8},
			{"value", "spec.name", SeverityError, 9},
			{"value", "spec.mode", SeverityError, 10},
			{"value", "spec.exclusive", SeverityError, 11},
		}, nil},
		{"exclusive minimum and lengths", crdFile, widget("  ratio: 0\n  name: abcdef\n"), []want{
			{"value", "spec.ratio", SeverityError, 7},
			{"value", "spec.name", SeverityError, 8},
		}, nil},
		// TEST-003 formats, typed components and YAML tags
		{"formats", crdFile, widget("  when: x\n  id: x\n  size: 1xyz\n  limit: 1.5\n"), []want{
			{"value", "spec.when", SeverityError, 7},
			{"value", "spec.id", SeverityError, 8},
			{"value", "spec.size", SeverityError, 9},
			{"type", "spec.limit", SeverityError, 10},
		}, nil},
		{
			"accepted forms", crdFile, widget("  when: 2024-01-02T03:04:05Z\n  size: 2\n  limit: 50%\n  enabled: TRUE\n  count: 007\n  ratio: 1\n"), nil,
			[]string{"spec"},
		},
		{"tags", crdFile, widget("  count: \"3\"\n  name: 123\n  nullableText: true\n  enabled: \"true\"\n  ratio: \"1\"\n"), []want{
			{"type", "spec.count", SeverityError, 7},
			{"type", "spec.name", SeverityError, 8},
			{"type", "spec.nullableText", SeverityError, 9},
			{"type", "spec.enabled", SeverityError, 10},
			{"type", "spec.ratio", SeverityError, 11},
		}, nil},
		{"yaml 1.1 boolean", crdFile, widget("  enabled: yes\n"), []want{{"type", "spec.enabled", SeverityWarning, 7}}, nil},
		{"shape", crdFile, widget("  ports: 3\n  choice: [a]\n  count: {a: 1}\n  labels: x\n"), []want{
			{"type", "spec.ports", SeverityError, 7},
			{"type", "spec.choice", SeverityError, 8},
			{"type", "spec.count", SeverityError, 9},
			{"type", "spec.labels", SeverityError, 10},
		}, nil},
		// TEST-004 required
		{"required on the parent line", crdFile, "apiVersion: example.com/v1\nkind: Widget\nmetadata:\n  name: w\nspec:\n  count: 2\n", []want{
			{"required", "spec.retriesMissing", SeverityError, 5},
		}, []string{"spec.retries"}},
		{"null is missing", crdFile, "apiVersion: example.com/v1\nkind: Widget\nmetadata:\n  name: w\nspec:\n  retriesMissing: null\n", []want{
			{"required", "spec.retriesMissing", SeverityError, 5},
		}, nil},
		{
			"absent parent", coreFile, "apiVersion: v1\nkind: Pod\nmetadata:\n  name: p\nspec:\n  containers:\n  - name: a\n", nil,
			[]string{"spec.securityContext"},
		},
		{"built-in zero default is no default", coreFile, "apiVersion: v1\nkind: Pod\nmetadata:\n  name: p\nspec:\n  containers:\n  - image: a\n", []want{
			{"required", "spec.containers.[0].name", SeverityError, 7},
		}, nil},
		// TEST-005 unknown fields
		{"unknown fields", appsFile, "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: d\nspec:\n  replicas: 1\n  replica: 2\n  selectr: {}\n  zzzzzz: 1\nstaus: {}\nstatus:\n  bogus: 1\n", []want{
			{"unknown-field", "spec.replica", SeverityError, 7},
			{"unknown-field", "spec.selectr", SeverityError, 8},
			{"unknown-field", "spec.zzzzzz", SeverityError, 9},
			{"unknown-field", "staus", SeverityError, 10},
		}, []string{"status"}},
		{"free-form objects", crdFile, widget("  free:\n    any: 1\n  tags:\n    any: x\n"), nil, []string{"spec"}},
		// TEST-006 duplicate keys and merge keys
		{"duplicate keys", crdFile, widget("  count: 1\n  count: 2\n  labels:\n    a: x\n    a: y\n"), []want{
			{"duplicate-key", "spec.count", SeverityError, 8},
			{"duplicate-key", "spec.labels.a", SeverityError, 11},
		}, nil},
		// TEST-007 item and property counts
		{"counts", crdFile, widget("  ports: []\n  labels: {}\n"), []want{
			{"min-items", "spec.ports", SeverityError, 7},
			{"min-properties", "spec.labels", SeverityError, 8},
		}, nil},
		// TEST-008 list semantics
		{"built-in list-map duplicate is a warning", coreFile, "apiVersion: v1\nkind: Pod\nmetadata:\n  name: p\nspec:\n  containers:\n  - name: a\n    ports:\n    - containerPort: 80\n    - containerPort: 80\n", []want{
			{"list-map", "spec.containers.[0].ports.[1]", SeverityWarning, 10},
		}, nil},
		{"curated lists are errors", coreFile, "apiVersion: v1\nkind: Pod\nmetadata:\n  name: p\nspec:\n  containers:\n  - name: a\n  - name: a\n  initContainers:\n  - name: i\n  - name: i\n  volumes:\n  - name: v\n  - name: v\n", []want{
			{"list-map", "spec.containers.[1]", SeverityError, 8},
			{"list-map", "spec.initContainers.[1]", SeverityError, 11},
			{"list-map", "spec.volumes.[1]", SeverityError, 14},
		}, nil},
		// TEST-009 unions
		// SeccompProfile's union names the value "LocalhostProfile", which is
		// not in the enum of type: its discriminator values are not compared
		{
			"seccomp discriminator not in the enum", coreFile, "apiVersion: v1\nkind: Pod\nmetadata:\n  name: p\nspec:\n  containers:\n  - name: a\n  securityContext:\n    seccompProfile:\n      type: Localhost\n      localhostProfile: x\n", nil,
			[]string{"spec"},
		},
		{"member without its discriminator", crdFile, widget("  choice:\n    a: x\n"), []want{
			{"union", "spec.choice.a", SeverityWarning, 8},
		}, nil},
		{"discriminator without its member", crdFile, widget("  choice:\n    kind: B\n"), []want{
			{"union", "spec.choice.kind", SeverityWarning, 8},
		}, nil},
		{"two members", crdFile, widget("  choice:\n    kind: A\n    a: x\n    b: y\n"), []want{
			{"union", "spec.choice", SeverityWarning, 7},
			{"union", "spec.choice.b", SeverityWarning, 10},
		}, nil},
		// TEST-010 nullable and null
		{"null values", crdFile, widget("  nullableText: null\n  count: ~\n  name:\n"), nil, []string{"spec"}},
		// TEST-012 pattern RE2 fallback
		{"pattern fallback", crdFile, widget("  look: zzz\n"), []want{{"pattern", "spec.look", SeverityWarning, 7}}, nil},
		// TEST-013 deprecated
		{"deprecated set", crdFile, widget("  deprecatedKnob: x\n"), []want{{"deprecated", "spec.deprecatedKnob", SeverityWarning, 7}}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ps := checkText(t, tt.file, tt.text)
			expect(t, ps, tt.want...)
			none(t, ps, tt.clean...)
		})
	}
}

func TestCheckObjectCEL(t *testing.T) {
	ps := checkText(t, crdFile, widget("  count: 1\n"))
	expect(t, ps, want{"cel", "", SeverityInfo, 0})
	if got := find(ps, "cel", ""); len(got) == 1 && got[0].Message != "2 CEL rules are not checked" {
		t.Errorf("message %q", got[0].Message)
	}
	ps = checkText(t, crdFile, widget("  size: 1Gi\n"))
	if got := find(ps, "cel", ""); len(got) != 1 || got[0].Message != "3 CEL rules are not checked" {
		t.Errorf("with size: %s", dump(ps))
	}
	if c := Count(ps); c.Infos != 1 || c.Errors != 0 || c.Warnings != 0 {
		t.Errorf("Count = %+v", c)
	}
}

func TestSortIsDeterministic(t *testing.T) {
	ps := checkText(t, crdFile, readFixture(t, "widget-problems.yaml"))
	again := checkText(t, crdFile, readFixture(t, "widget-problems.yaml"))
	if !reflect.DeepEqual(ps, again) {
		t.Fatal("two checks differ")
	}
	r := rand.New(rand.NewSource(1)) //nolint:gosec // a shuffle in a test
	for range 20 {
		shuffled := append([]Problem(nil), ps...)
		r.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		Sort(shuffled)
		if !reflect.DeepEqual(shuffled, ps) {
			t.Fatalf("Sort of shuffled problems differs:%s", dump(shuffled))
		}
	}
	tie := []Problem{
		{Line: 3, Path: []string{"b"}, Severity: SeverityWarning, Message: "w"},
		{Line: 3, Path: []string{"b"}, Severity: SeverityError, Message: "z"},
		{Line: 3, Path: []string{"a"}, Severity: SeverityInfo, Message: "i"},
		{Line: 1, Path: []string{"z"}, Severity: SeverityInfo, Message: "i"},
		{Line: 3, Path: []string{"b"}, Severity: SeverityError, Message: "a"},
	}
	Sort(tie)
	var got []string
	for _, p := range tie {
		got = append(got, fmt.Sprintf("%d%s%s%s", p.Line, p.Path[0], p.Severity, p.Message))
	}
	if w := []string{"1zinfoi", "3ainfoi", "3berrora", "3berrorz", "3bwarningw"}; !reflect.DeepEqual(got, w) {
		t.Errorf("Sort = %q, want %q", got, w)
	}
}

// bigDeployment repeats the containers of deployment-get.yaml until the
// document has at least lines lines.
func bigDeployment(t testing.TB, lines int) string {
	t.Helper()
	text := readFixture(t, "deployment-get.yaml")
	i := strings.Index(text, "      containers:\n")
	j := strings.Index(text[i:], "      dnsPolicy:")
	if i < 0 || j < 0 {
		t.Fatal("fixture layout changed")
	}
	block := text[i+len("      containers:\n") : i+j]
	var b strings.Builder
	b.WriteString(text[:i+len("      containers:\n")])
	for n := 0; strings.Count(b.String(), "\n") < lines; n++ {
		b.WriteString(strings.Replace(block, "        name: coredns", fmt.Sprintf("        name: c%d", n), 1))
	}
	b.WriteString(text[i+j:])
	return b.String()
}

func BenchmarkCheckObject(b *testing.B) {
	for _, size := range []struct {
		name string
		text string
	}{
		{"deployment-get", readFixture(b, "deployment-get.yaml")},
		{"5000-lines", bigDeployment(b, 5000)},
	} {
		doc, root, n := parseObject(b, appsFile, size.text)
		b.Run(size.name, func(b *testing.B) {
			for b.Loop() {
				CheckObject(doc, root, n)
			}
		})
	}
}

func TestBigDeploymentIsClean(t *testing.T) {
	ps := checkText(t, appsFile, bigDeployment(t, 5000))
	if c := Count(ps); c.Errors != 0 {
		t.Errorf("errors in the repeated document:%s", dump(ps[:min(len(ps), 5)]))
	}
}
