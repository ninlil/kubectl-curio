package edit

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/validate"
)

// widgetWith is a valid Widget with the given spec lines (indented by 2).
func widgetWith(spec string) string {
	return "apiVersion: example.com/v1\nkind: Widget\nmetadata:\n  name: w\nspec:\n  retriesMissing: x\n" + spec
}

func problemsFixture(t *testing.T) *Session {
	t.Helper()
	data, err := os.ReadFile("../../testdata/edit/deployment-problems.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return NewSession(editorFor(t, schemaFixture, string(data)))
}

// TEST-027
func TestProblemsCache(t *testing.T) {
	ed := editorFor(t, widgetSchema, widgetWith("  count: 20\n  ports: [1]\n"))
	s := NewSession(ed)
	base := ed.recomputes
	s.Problems()
	s.Rows()
	ed.Problems()
	if ed.recomputes != base {
		t.Fatalf("recomputed without a change: %d -> %d", base, ed.recomputes)
	}
	steps := []struct {
		name   string
		change func()
	}{
		{"SetScalar", func() { _ = ed.SetScalar(Path{"spec", "count"}, fieldOf(t, ed, "spec.count"), "3") }},
		{"AppendElement", func() { _, _ = ed.AppendElement(Path{"spec", "ports"}, fieldOf(t, ed, "spec.ports").Element(0)) }},
		{"Remove", func() { ed.Remove(Path{"spec", "ports", "[1]"}) }},
		{"Normalize", ed.Normalize},
		{"Undo", func() { goTo(t, s, "spec.count"); s.Step(1); s.Undo() }},
	}
	for _, st := range steps {
		before := ed.recomputes
		st.change()
		ed.Problems()
		ed.Problems()
		if ed.recomputes == before {
			t.Errorf("%s: problems not recomputed", st.name)
		}
	}
	ed.Problems()
	before := ed.recomputes
	ed.Problems()
	if ed.recomputes != before {
		t.Error("recomputed twice for one revision")
	}
	// undo went back to the loaded document: count 20 is above the maximum
	if c := s.Counts(); c.Errors != 1 || c.Infos != 1 {
		t.Errorf("Counts = %+v", c)
	}
}

// TEST-028
func TestRowMarks(t *testing.T) {
	s := NewSession(editorFor(t, widgetSchema, widgetWith("  count: 20\n  deprecatedKnob: x\n  choice:\n    kind: A\n    a: x\n    b: y\n")))
	rows := rowPaths(s)
	for path, want := range map[string]Mark{
		"spec.count":          MarkError,
		"spec.deprecatedKnob": MarkWarning,
		"spec":                MarkNone, // expanded: its own problems only
		"spec.mode":           MarkNone,
		"":                    MarkNone, // the CEL info gives no mark
	} {
		if got := rows[path].Mark; got != want {
			t.Errorf("%q: Mark %v, want %v", path, got, want)
		}
	}
	goTo(t, s, "spec")
	s.Collapse()
	if r := rowPaths(s)["spec"]; r.Mark != MarkError || r.OwnMark != MarkNone {
		t.Errorf("collapsed spec: Mark %v (want the worst inside), OwnMark %v (want none)", r.Mark, r.OwnMark)
	}
	if got := rowPaths(s)["spec.choice"].Mark; got != MarkNone {
		t.Errorf("hidden row marked: %v", got)
	}

	s = NewSession(editorFor(t, widgetSchema, widgetWith("  choice:\n    a: x\n    b: y\n")))
	goTo(t, s, "spec.choice")
	s.Collapse()
	if r := rowPaths(s)["spec.choice"]; r.Mark != MarkWarning || r.OwnMark != MarkWarning {
		t.Errorf("collapsed choice with its own warning: Mark %v OwnMark %v", r.Mark, r.OwnMark)
	}

	rows = rowPaths(NewSession(editorFor(t, widgetSchema, widgetWith(""))))
	for path, want := range map[string]string{
		"spec.count":     "(unset, default 3)",
		"spec.described": "(unset, default 7)",
		"spec.retries":   "(unset)",
	} {
		if got, _ := rows[path].Summary(); !strings.HasPrefix(got, want) {
			t.Errorf("%s summary %q, want %q", path, got, want)
		}
	}
}

// TEST-029
func TestUnknownRows(t *testing.T) {
	obj := "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: d\nspec:\n  zzz: {a: 1}\n  replica: 2\n  replicas: 1\n  extra: [1, 2]\n"
	ed := editorFor(t, schemaFixture, obj)
	s := NewSession(ed)
	specKids := func() []string {
		var out []string
		for _, r := range s.Rows() {
			if len(r.Path) == 2 && r.Path[0] == "spec" && r.Set {
				out = append(out, r.Name)
			}
		}
		return out
	}
	if got, want := specKids(), []string{"zzz", "replica", "replicas", "extra"}; !reflect.DeepEqual(got, want) {
		t.Errorf("file order: %q, want %q", got, want)
	}
	s.SetOrder(schema.OrderAlpha)
	if got, want := specKids(), []string{"replicas", "zzz", "replica", "extra"}; !reflect.DeepEqual(got, want) {
		t.Errorf("alpha order: %q, want %q", got, want)
	}
	rows := rowPaths(s)
	for path, want := range map[string]string{"spec.zzz": "{…}", "spec.replica": "2", "spec.extra": "[2]"} {
		r := rows[path]
		if r.Kind != RowUnknown || r.Value != want || r.Editable || r.Expandable || r.Mark != MarkError {
			t.Errorf("%s: %+v", path, r)
		}
	}

	goTo(t, s, "spec.replica")
	if !s.Delete() {
		t.Fatal("unknown row not deleted")
	}
	if _, ok := rowPaths(s)["spec.replica"]; ok || strings.Contains(s.YAML(), "replica:") {
		t.Error("replica still there")
	}
	if !s.Undo() || !strings.Contains(s.YAML(), "replica: 2") {
		t.Error("undo did not restore the unknown key")
	}

	// free-form objects show no unknown rows
	s = NewSession(editorFor(t, widgetSchema, widgetWith("  free:\n    any: 1\n")))
	goTo(t, s, "spec.free")
	if _, ok := rowPaths(s)["spec.free.any"]; ok {
		t.Error("unknown row in a free-form object")
	}
}

// TEST-030
func TestNextProblem(t *testing.T) {
	s := problemsFixture(t)
	items := s.ProblemList()
	var paths []string
	for _, it := range items {
		paths = append(paths, it.Path.String())
	}
	for _, p := range paths {
		if strings.HasPrefix(p, "status") {
			t.Errorf("problem in the hidden status: %s", p)
		}
	}
	if first := paths[0]; first != "metadata.name" {
		t.Errorf("first problem %q", first)
	}
	for i := 1; i < len(items); i++ {
		if items[i-1].Severity == validate.SeverityInfo && items[i].Severity != validate.SeverityInfo {
			t.Errorf("info before %s", paths[i])
		}
	}

	s.MoveTo(0)
	var visited []string
	for range 4 {
		if !s.NextProblem(1) {
			t.Fatal("no next problem")
		}
		visited = append(visited, s.here())
	}
	want := []string{"metadata.name", "metadata.namespace", "metadata.labels.bad key!", "metadata.annotations.-bad"}
	if !reflect.DeepEqual(visited, want) {
		t.Errorf("visited %q, want %q", visited, want)
	}

	// backwards from the first wraps to the last error or warning
	if !s.NextProblem(-1) || s.here() != "metadata.labels.bad key!" {
		t.Errorf("previous: %q", s.here())
	}
	s.MoveTo(0)
	if !s.NextProblem(-1) || s.Notice() != "from the bottom" {
		t.Errorf("wrap backwards: %q notice %q", s.here(), s.Notice())
	}
	last := s.here()
	if !s.NextProblem(1) || s.Notice() != "from the top" || s.here() != "metadata.name" {
		t.Errorf("wrap forwards from %q: %q notice %q", last, s.here(), s.Notice())
	}

	// GoToProblem expands the ancestors
	s.ed.SetExpanded(Path{"spec"}, false)
	s.refresh("")
	i := slices.Index(paths, "spec.template.spec.containers.[0].ports.[0].containerPort")
	if i < 0 {
		t.Fatalf("no containerPort problem in %q", paths)
	}
	if err := s.GoToProblem(i); err != nil || s.here() != paths[i] {
		t.Errorf("GoToProblem: %v at %q", err, s.here())
	}
	if err := s.GoToProblem(len(paths)); err == nil {
		t.Error("GoToProblem out of range")
	}

	clean := NewSession(editorFor(t, widgetSchema, widgetWith("")))
	if clean.NextProblem(1) {
		t.Error("next problem without errors or warnings (only the CEL info)")
	}
}

// TEST-031
func TestDetailFactsAndDefaults(t *testing.T) {
	s := NewSession(editorFor(t, widgetSchema, widgetWith("  count: 20\n  size: 1Gi\n")))
	goTo(t, s, "spec.count")
	facts := s.DetailFacts()
	for _, want := range []string{"limits: >= 1, <= 10", "default: 3 (from the schema)", `error: "20" is above the maximum 10`} {
		if !slices.Contains(facts, want) {
			t.Errorf("count facts %q lack %q", facts, want)
		}
	}
	goTo(t, s, "spec.size")
	if facts := s.DetailFacts(); !slices.Contains(facts, "immutable after creation") {
		t.Errorf("size facts %q", facts)
	}
	goTo(t, s, "spec")
	s.Collapse()
	if facts := s.DetailFacts(); !slices.Contains(facts, "inside: 1 error") {
		t.Errorf("collapsed spec facts %q", facts)
	}

	core := NewSession(editorFor(t, "../../testdata/openapi/v1.json", "apiVersion: v1\nkind: Pod\nmetadata:\n  name: p\nspec:\n  containers:\n  - name: a\n    ports:\n    - containerPort: 80\n"))
	goTo(t, core, "spec.containers.[0].ports.[0].containerPort")
	if facts := core.DetailFacts(); !slices.Contains(facts, "kubernetes: a port number from 1 to 65535") {
		t.Errorf("containerPort facts %q", facts)
	}
	goTo(t, core, "metadata.labels")
	if facts := core.DetailFacts(); len(facts) == 0 || !strings.HasPrefix(facts[len(facts)-1], "kubernetes: keys:") {
		t.Errorf("labels facts %q", facts)
	}

	s = NewSession(editorFor(t, widgetSchema, widgetWith("")))
	goTo(t, s, "spec.count")
	if !s.CanInsertDefault() || !s.InsertDefault() || !strings.Contains(s.YAML(), "count: 3") {
		t.Fatalf("InsertDefault: %q", s.YAML())
	}
	if s.CanInsertDefault() || s.InsertDefault() {
		t.Error("a set value takes its default again")
	}
	if !s.Undo() || strings.Contains(s.YAML(), "count:") {
		t.Errorf("undo of the default: %q", s.YAML())
	}
	goTo(t, s, "spec.retries")
	if s.CanInsertDefault() {
		t.Error("a zero schema default is inserted")
	}
}

// TEST-026 (notice part): the first warning of a committed value becomes
// the notice; commit errors depend on the value's place.
func TestCommitWarningsAndContext(t *testing.T) {
	s := NewSession(editorFor(t, "../../testdata/openapi/v1.json", "apiVersion: v1\nkind: Pod\nmetadata:\n  name: p\nspec:\n  containers:\n  - name: a\n    env:\n    - name: A\n"))
	goTo(t, s, "spec.containers.[0].env.[0].name")
	if err := s.Commit("1LEADING"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(s.Notice(), "warning: ") || !strings.Contains(s.Notice(), "relaxed environment variable") {
		t.Errorf("notice %q", s.Notice())
	}
	goTo(t, s, "metadata.name")
	if err := s.Commit("Web_1"); err == nil || !strings.Contains(err.Error(), "not a valid Pod name") {
		t.Errorf("commit of a bad Pod name: %v", err)
	}
	if err := s.CheckInput("Web_1"); err == nil {
		t.Error("CheckInput accepts a bad Pod name")
	}
}

// TEST-032
func TestDiagnosticsLines(t *testing.T) {
	doc := parseDoc(t, widgetSchema)
	body := "apiVersion: example.com/v1\nkind: Widget\nmetadata:\n  name: w\nspec:\n  count: 20\n"
	tests := []struct {
		name, prefix string
		crlf, bom    bool
		countLine    int
	}{
		{"plain", "", false, false, 6},
		{"separator with comment", "--- # the widget\n", false, false, 7},
		{"comment-only document first", "# header\n# more\n---\n", false, false, 9},
		{"crlf and bom", "---\n", true, true, 7},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text := tt.prefix + body
			if tt.crlf {
				text = strings.ReplaceAll(text, "\n", "\r\n")
			}
			if tt.bom {
				text = "\xef\xbb\xbf" + text
			}
			w, err := ParseWorkspace("w.yaml", []byte(text))
			if err != nil {
				t.Fatal(err)
			}
			if err := w.Current().Bind(doc); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, d := range w.Diagnostics() {
				if d.File != "w.yaml" || d.Object != 0 {
					t.Errorf("diagnostic %+v", d)
				}
				if Path(d.Problem.Path).String() == "spec.count" {
					if d.Line != tt.countLine {
						t.Errorf("count on line %d, want %d", d.Line, tt.countLine)
					}
				}
				got = append(got, d.Problem.Rule)
			}
			if !slices.Contains(got, "value") || !slices.Contains(got, "required") {
				t.Errorf("rules %q", got)
			}
		})
	}
}

func TestHiddenSubtreesNotChecked(t *testing.T) {
	obj := deploymentGet(t) + "statsu: {}\n"
	s := NewSession(editorFor(t, schemaFixture, obj))
	for _, p := range s.Problems() {
		path := Path(p.Path).String()
		switch {
		case strings.HasPrefix(path, "status"), strings.HasPrefix(path, "metadata.managedFields"):
			t.Errorf("problem in a hidden field: %s %s", path, p.Message)
		}
	}
	if !slices.ContainsFunc(s.Problems(), func(p validate.Problem) bool {
		return p.Rule == "unknown-field" && Path(p.Path).String() == "statsu" && !strings.Contains(p.Message, `did you mean "status"`)
	}) {
		t.Errorf("misspelled root key not reported (hidden names are not suggested): %v", s.Problems())
	}
}
