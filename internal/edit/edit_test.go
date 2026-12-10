package edit

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/term"
)

const (
	schemaFixture  = "../../testdata/openapi/apps-v1.json"
	exampleFixture = "../../testdata/example/deployment.yaml"
)

func newSession(t *testing.T) *Session {
	t.Helper()
	obj, err := os.ReadFile(exampleFixture)
	if err != nil {
		t.Fatal(err)
	}
	return NewSession(newEditor(t, string(obj)))
}

// goTo expands the ancestors of the dotted path and selects its row.
func goTo(t *testing.T, s *Session, path string) Row {
	t.Helper()
	segs := strings.Split(path, ".")
	for i := 1; i < len(segs); i++ {
		s.ed.SetExpanded(Path(segs[:i]), true)
	}
	s.refresh("")
	for i, r := range s.rows {
		if r.Path.String() == path {
			s.MoveTo(i)
			return r
		}
	}
	t.Fatalf("row %q not found", path)
	return Row{}
}

func wantYAML(t *testing.T, s *Session, lines ...string) {
	t.Helper()
	got := s.ed.YAML()
	for _, l := range lines {
		if !strings.Contains(got, l) {
			t.Errorf("YAML lacks %q:\n%s", l, got)
		}
	}
}

func wantNoYAML(t *testing.T, s *Session, lines ...string) {
	t.Helper()
	got := s.ed.YAML()
	for _, l := range lines {
		if strings.Contains(got, l) {
			t.Errorf("YAML unexpectedly has %q:\n%s", l, got)
		}
	}
}

func TestRowsMixSchemaAndValues(t *testing.T) {
	s := newSession(t)

	r := goTo(t, s, "spec.replicas")
	if !r.Editable || !r.Set || r.Value != "3" || r.Type != "integer(int32)" {
		t.Errorf("replicas row = %+v", r)
	}
	r = goTo(t, s, "metadata.namespace")
	if !r.Editable || r.Set {
		t.Errorf("namespace should be an unset editable field: %+v", r)
	}
	r = goTo(t, s, "spec.template.spec.containers.[0].image")
	if r.Kind != RowScalar || r.Value != "nginxinc/nginx-unprivileged:stable" {
		t.Errorf("image row = %+v", r)
	}
	r = goTo(t, s, "spec.template.spec.containers.[0].args")
	if r.Kind != RowArray || r.Set || r.Editable {
		t.Errorf("args should be an unset array: %+v", r)
	}
	if r = goTo(t, s, "spec.paused"); !r.Editable || KindOf(r.Field) != ScalarBoolean || s.Live() {
		t.Errorf("booleans are editable without text: %+v", r)
	}
	if r = goTo(t, s, "apiVersion"); r.Editable || r.Access != schema.AccessFixed {
		t.Errorf("apiVersion is fixed: %+v", r)
	}
	if r = goTo(t, s, "metadata.labels"); r.Kind != RowMap || r.Editable || r.Count != 1 {
		t.Errorf("labels row = %+v", r)
	}
}

func TestSessionExpandsPopulatedContainers(t *testing.T) {
	data, err := os.ReadFile("../../testdata/deployment-example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	s := NewSession(newEditor(t, string(data)))
	before := s.YAML()
	rows := rowPaths(s)
	for _, p := range []string{
		"metadata.labels.app",
		"spec.selector.matchLabels.app",
		"spec.template.metadata.labels.app",
		"spec.template.spec.containers.[0].image",
		"spec.template.spec.containers.[0].ports.[0].containerPort",
		"spec.template.spec.containers.[0].resources.limits.memory",
		"spec.template.spec.containers.[0].resources.requests.memory",
		"spec.template.spec.containers.[0].securityContext.capabilities.drop.[0]",
		"spec.template.spec.imagePullSecrets.[0].name",
	} {
		if r, ok := rows[p]; !ok || !r.Set {
			t.Errorf("populated field %s is not visible", p)
		}
	}
	for _, p := range []string{"metadata.annotations", "spec.strategy"} {
		if r, ok := rows[p]; !ok || r.Set || r.Expanded {
			t.Errorf("unset container %s should remain collapsed: %+v", p, r)
		}
	}

	s.Select(Path{"metadata", "labels"})
	s.Collapse()
	s.SetOrder(schema.OrderAlpha)
	if _, ok := rowPaths(s)["metadata.labels.app"]; ok {
		t.Error("refresh reopened a manually collapsed map")
	}
	s.Select(Path{"spec"})
	s.Collapse()
	s.ExpandBelow()
	if r, ok := rowPaths(s)["spec.template.spec.containers.[0].resources.limits.memory"]; !ok || !r.Set {
		t.Error("expanding below spec should include nested map entries")
	}
	s.Select(nil)
	s.ExpandBelow()
	if r, ok := rowPaths(s)["metadata.labels.app"]; !ok || !r.Set {
		t.Error("expanding below the root should reopen populated maps")
	}
	if s.Dirty() || s.YAML() != before || s.Undo() {
		t.Error("expansion must not change the document or history")
	}
}

func TestEditInteger(t *testing.T) {
	s := newSession(t)
	goTo(t, s, "spec.replicas")

	for _, bad := range []string{"x", "", "1.5", "3000000000"} {
		if err := s.Commit(bad); err == nil || s.Err() == "" {
			t.Errorf("Commit(%q) should fail", bad)
		}
	}
	wantYAML(t, s, "replicas: 3")

	if err := s.Commit(" 007 "); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "replicas: 7")
	if s.Err() != "" {
		t.Errorf("error not cleared: %q", s.Err())
	}
}

func TestEditString(t *testing.T) {
	s := newSession(t)
	goTo(t, s, "metadata.name")
	if err := s.Commit("web"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "name: web\n")

	if err := s.Commit("123"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, `name: "123"`) // must not turn into an integer
}

func TestActivateUnsetField(t *testing.T) {
	s := newSession(t)
	goTo(t, s, "metadata.namespace")

	if s.Live() {
		t.Fatal("unset field must not be live before activation")
	}
	if !s.Activate() || !s.Live() || s.Text() != "" {
		t.Fatal("Activate should make the field live with empty text")
	}
	// Leaving with nothing typed leaves the field unset.
	if err := s.Leave(""); err != nil {
		t.Fatal(err)
	}
	wantNoYAML(t, s, "namespace")

	s.Activate()
	if err := s.Leave("prod"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "  namespace: prod\n")
	if !s.Row().Set {
		t.Error("row should be set after commit")
	}
}

func TestEnumIsChosenNotTyped(t *testing.T) {
	s := newSession(t)
	goTo(t, s, "spec.template.spec.dnsPolicy")
	if s.Live() {
		t.Error("enum rows must not accept typed text")
	}
	if got := strings.Join(s.Choices(), ","); got != "ClusterFirst,ClusterFirstWithHostNet,Default,None" {
		t.Fatalf("choices = %q", got)
	}
	if err := s.Choose("Bogus"); err == nil || !strings.Contains(s.Err(), `"Bogus" is not one of: ClusterFirst,`) {
		t.Errorf("Choose(Bogus) err = %v, Err() = %q", err, s.Err())
	}
	if err := s.Choose("Default"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "dnsPolicy: Default\n")

	goTo(t, s, "metadata.name")
	if s.Choices() != nil {
		t.Error("plain strings have no choices")
	}
}

func TestEnumActivateCreatesParents(t *testing.T) {
	s := newSession(t)
	goTo(t, s, "spec.strategy.type")
	if !s.Activate() || s.Live() || !s.Active() {
		t.Fatal("Activate on an unset enum should wait for a choice, not go live")
	}
	s.Cancel()
	wantNoYAML(t, s, "strategy")

	s.Activate()
	if err := s.Choose("Recreate"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "strategy:\n    type: Recreate\n")
}

func TestSetCreatesParents(t *testing.T) {
	s := newSession(t)
	r := goTo(t, s, "spec.strategy.rollingUpdate.maxSurge")
	if KindOf(r.Field) != ScalarIntOrString {
		t.Fatalf("maxSurge kind = %v", KindOf(r.Field))
	}
	wantNoYAML(t, s, "strategy")

	s.Activate()
	if err := s.Commit("25%"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "strategy:\n", "rollingUpdate:\n", "maxSurge: 25%")

	if err := s.Commit("2"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "maxSurge: 2\n")

	s.Delete()
	wantNoYAML(t, s, "strategy", "rollingUpdate") // pruned when left empty
}

func TestStringArray(t *testing.T) {
	s := newSession(t)
	arr := goTo(t, s, "spec.template.spec.containers.[0].securityContext.capabilities.drop")
	if arr.Count != 1 {
		t.Fatalf("drop = %+v", arr)
	}

	if !s.Add() {
		t.Fatal("Add failed")
	}
	if !s.Live() || s.Text() != "" || s.Row().Path.String() != arr.Path.String()+".[1]" {
		t.Fatalf("new element not live: %+v", s.Row())
	}
	if err := s.Leave("NET_RAW"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "- ALL\n", "- NET_RAW\n")

	goTo(t, s, arr.Path.String()+".[0]")
	if err := s.Commit("NET_ADMIN"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "- NET_ADMIN\n", "- NET_RAW\n")
	wantNoYAML(t, s, "- ALL\n")

	if !s.Delete() {
		t.Fatal("Delete element failed")
	}
	goTo(t, s, arr.Path.String()+".[0]")
	if !s.Delete() {
		t.Fatal("Delete last element failed")
	}
	wantNoYAML(t, s, "drop:", "capabilities:") // empty array and object pruned
	wantYAML(t, s, "allowPrivilegeEscalation: false")
}

func TestIntegerArrayFromUnset(t *testing.T) {
	s := newSession(t)
	arr := goTo(t, s, "spec.template.spec.securityContext.supplementalGroups")
	if arr.Set || KindOf(arr.Field) != ScalarInteger {
		t.Fatalf("supplementalGroups = %+v", arr)
	}

	if !s.Activate() || !s.Live() || !s.Row().Set {
		t.Fatalf("activating an unset array should add its first element: %+v", s.Row())
	}
	if err := s.Commit("abc"); err == nil {
		t.Fatal("non-integer accepted")
	}
	if err := s.Commit(""); err == nil {
		t.Fatal("empty integer accepted")
	}
	if err := s.Leave("1000"); err != nil {
		t.Fatal(err)
	}
	if !s.Add() {
		t.Fatal("second Add failed")
	}
	if err := s.Leave("2000"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "supplementalGroups:\n", "- 1000\n", "- 2000\n")

	// A third element left unfinished is dropped when the session ends.
	s.Add()
	got := s.Finish()
	if strings.Count(got, "- 1000") != 1 || strings.Contains(got, "- 0\n") {
		t.Errorf("unfinished element leaked:\n%s", got)
	}
}

func TestCancelFreshElement(t *testing.T) {
	s := newSession(t)
	arr := goTo(t, s, "spec.template.spec.containers.[0].securityContext.capabilities.drop")
	s.Add()
	s.Cancel()
	if s.Row().Path.String() == arr.Path.String()+".[1]" {
		t.Error("cursor still on removed element")
	}
	wantNoYAML(t, s, "- \"\"")
	if got := goTo(t, s, arr.Path.String()); got.Count != 1 {
		t.Errorf("drop count = %d, want 1", got.Count)
	}
}

func TestStructuralLimits(t *testing.T) {
	s := newSession(t)
	goTo(t, s, "spec.paused")
	if s.Activate() || s.Live() || s.Commit("maybe") == nil {
		t.Error("booleans take no typed text")
	}
	goTo(t, s, "metadata.labels")
	s.Expand()
	s.Move(1)
	if r := s.Row(); r.Kind != RowEntry || !r.Editable || r.Type != "string" {
		t.Errorf("string map entries are editable: %+v", r)
	}
	if !s.Delete() {
		t.Error("map entries can be deleted")
	}
}

func TestCollapseGoesToParent(t *testing.T) {
	s := newSession(t)
	goTo(t, s, "spec.replicas")
	s.Collapse()
	if got := s.Row().Path.String(); got != "spec" {
		t.Fatalf("parent = %q", got)
	}
	s.Collapse()
	if s.Row().Expanded {
		t.Error("spec should be collapsed")
	}
	s.Expand()
	if !s.Row().Expanded {
		t.Error("spec should be expanded")
	}
}

func TestRowSpansCarryRoles(t *testing.T) {
	s := newSession(t)
	roles := func(path string, live bool) (out []string) {
		r := goTo(t, s, path)
		for _, sp := range r.Spans(term.UnicodeGlyphs, live) {
			out = append(out, fmt.Sprintf("%d:%s", sp.Role, strings.TrimSpace(sp.Text)))
		}
		return out
	}
	want := func(path string, live bool, spec ...string) {
		t.Helper()
		if got := strings.Join(roles(path, live), "|"); got != strings.Join(spec, "|") {
			t.Errorf("%s spans = %s, want %s", path, got, strings.Join(spec, "|"))
		}
	}

	want("spec.replicas", false, "0:", "1:replicas", "2::", "4:3")
	want("spec.replicas", true, "0:", "1:replicas", "2::")
	want("metadata.name", false, "0:", "1:name", "2::", "3:nginx-deployment")
	want("spec.paused", false, "0:", "1:paused", "2::", "6:(unset)", "7:boolean")
	want("spec.selector", false, "0:\u25be", "1:selector*", "2::", "7:LabelSelector")
	want("spec.template.spec.containers.[0].ports", false, "0:\u25be", "1:ports", "2::", "7:[]ContainerPort", "8:(1)")

	// An IntOrString takes its role from the value it holds.
	goTo(t, s, "spec.strategy.rollingUpdate.maxSurge")
	s.Activate()
	_ = s.Commit("25%")
	if r := s.Row(); r.ValueRole() != RoleString {
		t.Errorf("25%% role = %d", r.ValueRole())
	}
	_ = s.Commit("2")
	if r := s.Row(); r.ValueRole() != RoleNumber {
		t.Errorf("2 role = %d", r.ValueRole())
	}
}

func TestWithoutTypes(t *testing.T) {
	s := newSession(t)
	text := func(path string, live bool) string {
		r := goTo(t, s, path)
		spans := r.Spans(term.UnicodeGlyphs, live)
		var b strings.Builder
		for _, sp := range WithoutTypes(spans) {
			b.WriteString(sp.Text)
		}
		return b.String()
	}
	tests := []struct{ path, want string }{
		{"spec.replicas", "\u25be replicas: 3"},
		{"spec.paused", "\u25be paused: (unset)"},
		{"spec.selector", "\u25be selector*:"},
		{"spec.template.spec.containers.[0].ports", "\u25be ports: (1)"},
		{"metadata.name", "\u25be name: nginx-deployment"},
	}
	for _, tt := range tests {
		got := strings.TrimLeft(text(tt.path, false), " ")
		if !strings.HasSuffix(got, strings.TrimLeft(tt.want, "\u25be ")) || strings.HasSuffix(got, " ") {
			t.Errorf("%s: %q, want suffix %q without trailing space", tt.path, got, tt.want)
		}
	}
	r := goTo(t, s, "spec.paused")
	once := WithoutTypes(r.Spans(term.UnicodeGlyphs, false))
	twice := WithoutTypes(once)
	if len(once) != len(twice) {
		t.Errorf("not idempotent: %d vs %d spans", len(once), len(twice))
	}
	for _, sp := range r.valueSpans() {
		if sp.Role == RoleType && strings.Contains(sp.Text, "(") && !strings.Contains(sp.Text, "unset") {
			t.Errorf("a count is in a type span: %q", sp.Text)
		}
	}
}

func TestMultiLineAndUnknownAreNotes(t *testing.T) {
	for _, r := range []Row{
		{Kind: RowUnknown, Value: "x"},
		{Kind: RowScalar, Lines: 3, Value: "first"},
	} {
		for _, sp := range WithoutTypes(r.valueSpans()) {
			if sp.Text == "" {
				t.Errorf("%v: empty span", r.Kind)
			}
		}
		if got := len(WithoutTypes(r.valueSpans())); got != 2 {
			t.Errorf("%v: %d spans left, want value and note", r.Kind, got)
		}
	}
}

func newEditor(t *testing.T, obj string) *Editor {
	t.Helper()
	data, err := os.ReadFile(schemaFixture)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := schema.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	ed, err := NewEditor(doc, []byte(obj))
	if err != nil {
		t.Fatal(err)
	}
	return ed
}

// fieldOf follows a dotted path of field names through the schema; "[0]"
// selects an array element.
func fieldOf(t *testing.T, ed *Editor, path string) schema.Field {
	t.Helper()
	f := ed.rootField
	for _, seg := range strings.Split(path, ".") {
		if i, ok := isIndex(seg); ok {
			f = elementField(f, i)
			continue
		}
		var ok bool
		if f, ok = ed.fieldNamed(f, seg); !ok {
			t.Fatalf("no field %q in %s", seg, path)
		}
	}
	return f
}

// keysAt lists the YAML keys of the mapping at path, in document order.
func keysAt(ed *Editor, path ...string) []string {
	var out []string
	n := ed.node(Path(path))
	for i := 0; n != nil && i+1 < len(n.Content); i += 2 {
		out = append(out, n.Content[i].Value)
	}
	return out
}

func topRows(ed *Editor) []string {
	var out []string
	for _, r := range ed.Rows() {
		if r.Depth == 1 {
			out = append(out, r.Name)
		}
	}
	return out
}

func set(t *testing.T, ed *Editor, path, value string) {
	t.Helper()
	if err := ed.SetScalar(Path(strings.Split(path, ".")), fieldOf(t, ed, path), value); err != nil {
		t.Fatal(err)
	}
}

func TestElementFieldKeepsListKeys(t *testing.T) {
	ed := newEditor(t, "apiVersion: apps/v1\nkind: Deployment\n")
	el := fieldOf(t, ed, "spec.template.spec.containers.[0]")
	if el.Extensions["x-kubernetes-list-map-keys"] == "" && el.Extensions["x-kubernetes-patch-merge-key"] == "" {
		t.Errorf("container element lost the list keys: %v", el.Extensions)
	}
	if got := names(ed.schema.Children(el)); got[0] != "name" {
		t.Errorf("container element children = %v, want name first", got)
	}
}

func names(fs []schema.Field) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.Name
	}
	return out
}

func TestFileOrderRows(t *testing.T) {
	ed := newEditor(t, "kind: Deployment\napiVersion: apps/v1\nspec:\n  replicas: 1\n")
	if ed.Order() != schema.OrderFile {
		t.Fatalf("an editor starts in file order, got %v", ed.Order())
	}
	if got, want := topRows(ed), []string{"kind", "apiVersion", "spec", "metadata"}; !slices.Equal(got, want) {
		t.Errorf("file order rows = %v, want %v", got, want)
	}
	ed.SetOrder(schema.OrderConventional)
	if got, want := topRows(ed), []string{"apiVersion", "kind", "metadata", "spec"}; !slices.Equal(got, want) {
		t.Errorf("conventional rows = %v, want %v", got, want)
	}
}

func TestNewKeysAreInsertedByRank(t *testing.T) {
	tests := []struct {
		name  string
		order schema.Order
		obj   string
		path  string
		at    []string // the mapping to inspect
		want  []string
	}{
		{
			"conventional: metadata before spec", schema.OrderConventional,
			"apiVersion: apps/v1\nkind: Deployment\nspec:\n  replicas: 1\n",
			"metadata.name", nil,
			[]string{"apiVersion", "kind", "metadata", "spec"},
		},
		{
			"conventional: name before labels", schema.OrderConventional,
			"apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  labels:\n    a: b\n",
			"metadata.name",
			[]string{"metadata"},
			[]string{"name", "labels"},
		},
		{
			"conventional: existing keys keep their order", schema.OrderConventional,
			"spec:\n  replicas: 1\nkind: Deployment\napiVersion: apps/v1\n",
			"metadata.name", nil,
			[]string{"metadata", "spec", "kind", "apiVersion"},
		},
		{
			"alpha: by name", schema.OrderAlpha,
			"kind: Deployment\nspec:\n  replicas: 1\napiVersion: apps/v1\n",
			"metadata.name", nil,
			[]string{"kind", "metadata", "spec", "apiVersion"},
		},
		{
			"file: appended", schema.OrderFile,
			"apiVersion: apps/v1\nkind: Deployment\nspec:\n  replicas: 1\n",
			"metadata.name", nil,
			[]string{"apiVersion", "kind", "spec", "metadata"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ed := newEditor(t, tt.obj)
			ed.SetOrder(tt.order)
			set(t, ed, tt.path, "x")
			if got := keysAt(ed, tt.at...); !slices.Equal(got, tt.want) {
				t.Errorf("keys = %v, want %v\n%s", got, tt.want, ed.YAML())
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	ed := newEditor(t, `spec:
  replicas: 2 # two
  template:
    spec:
      containers:
        - image: nginx
          name: web
metadata:
  labels:
    z: "1"
    a: "2"
  name: demo
# the kind
kind: Deployment
apiVersion: apps/v1
`)
	ed.Normalize()
	if ed.Order() != schema.OrderFile {
		t.Errorf("normalize changed the mode to %v", ed.Order())
	}
	for _, c := range []struct {
		at   []string
		want []string
	}{
		{nil, []string{"apiVersion", "kind", "metadata", "spec"}},
		{[]string{"metadata"}, []string{"name", "labels"}},
		{[]string{"metadata", "labels"}, []string{"z", "a"}},
		{[]string{"spec", "template", "spec", "containers", "[0]"}, []string{"name", "image"}},
	} {
		if got := keysAt(ed, c.at...); !slices.Equal(got, c.want) {
			t.Errorf("keys at %v = %v, want %v", c.at, got, c.want)
		}
	}
	out := ed.YAML()
	for _, want := range []string{"# the kind\nkind: Deployment\n", "replicas: 2 # two\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("YAML lacks %q:\n%s", want, out)
		}
	}
	file := topRows(ed)
	ed.SetOrder(schema.OrderConventional)
	if conv := topRows(ed); !slices.Equal(file, conv) {
		t.Errorf("after normalize, file rows %v differ from conventional rows %v", file, conv)
	}
}

func TestSessionOrderKeepsTheCursor(t *testing.T) {
	s := newSession(t)
	goTo(t, s, "spec.replicas")
	for _, want := range []schema.Order{schema.OrderConventional, schema.OrderAlpha, schema.OrderFile} {
		s.CycleOrder()
		if s.Order() != want || s.here() != "spec.replicas" {
			t.Errorf("after CycleOrder: order %v at %q, want %v at spec.replicas", s.Order(), s.here(), want)
		}
	}
	s.Normalize()
	if s.Order() != schema.OrderFile || s.here() != "spec.replicas" {
		t.Errorf("after Normalize: order %v at %q", s.Order(), s.here())
	}
	if !strings.HasPrefix(s.YAML(), "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n") {
		t.Errorf("YAML:\n%s", s.YAML())
	}
}

func deploymentGet(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("../../testdata/edit/deployment-get.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func rowPaths(s *Session) map[string]Row {
	out := make(map[string]Row)
	for _, r := range s.Rows() {
		out[r.Path.String()] = r
	}
	return out
}

func TestHiddenFields(t *testing.T) {
	s := NewSession(editorFor(t, schemaFixture, deploymentGet(t)))
	rows := rowPaths(s)
	for _, p := range []string{"status", "metadata.uid", "metadata.managedFields", "metadata.resourceVersion", "metadata.creationTimestamp"} {
		if _, ok := rows[p]; ok {
			t.Errorf("%s should be hidden", p)
		}
	}
	if r, ok := rows["spec.template.spec.serviceAccount"]; !ok || !r.Hidden || !r.Editable {
		t.Errorf("a set deprecated field is shown dimmed and editable: %+v", r)
	}
	pod := NewSession(editorFor(t, "../../testdata/openapi/v1.json", "apiVersion: v1\nkind: Pod\nspec:\n  volumes:\n  - name: a\n"))
	pod.ed.ExpandSet()
	pod.refresh("")
	podRows := rowPaths(pod)
	for _, p := range []string{"spec.serviceAccount", "spec.volumes.[0].awsElasticBlockStore"} {
		if _, ok := podRows[p]; ok {
			t.Errorf("unset deprecated field %s should be hidden", p)
		}
	}
	if _, ok := podRows["spec.serviceAccountName"]; !ok {
		t.Error("spec.serviceAccountName should be shown")
	}
	if got := s.HiddenCount(); got != 6 {
		t.Errorf("HiddenCount = %d, want 6 (status and five metadata fields)", got)
	}
	for _, p := range []string{"apiVersion", "kind"} {
		if r := rows[p]; r.Editable || r.Access != schema.AccessFixed {
			t.Errorf("%s should be fixed: %+v", p, r)
		}
	}

	s.SetShowHidden(true)
	rows = rowPaths(s)
	for _, p := range []string{"status", "metadata.uid", "metadata.managedFields"} {
		if r, ok := rows[p]; !ok || !r.Hidden {
			t.Errorf("%s should be shown dimmed: %+v", p, r)
		}
	}
	if r := goTo(t, s, "metadata.uid"); r.Editable {
		t.Error("hidden fields are read-only")
	}
	if r := goTo(t, s, "status.replicas"); r.Editable || !r.Hidden {
		t.Errorf("rows below a hidden field are locked: %+v", r)
	}
	if s.Step(1) || s.Err() != "read-only" {
		t.Errorf("step on a locked row: %q", s.Err())
	}

	goTo(t, s, "status")
	s.Delete()
	s.SetShowHidden(false)
	if got := s.HiddenCount(); got != 5 {
		t.Errorf("HiddenCount after deleting status = %d", got)
	}
	wantYAML(t, s, "uid: c9bc17dc-0201-4efc-a878-694cd5e644e7", "manager: k3s")
}

func TestModifiedMarkers(t *testing.T) {
	s := newSession(t)
	goTo(t, s, "spec.replicas")
	if s.Row().Modified {
		t.Error("nothing changed yet")
	}
	s.Step(1)
	rows := rowPaths(s)
	for p, want := range map[string]bool{"spec.replicas": true, "spec": true, "": true, "spec.selector": false, "metadata": false} {
		if rows[p].Modified != want {
			t.Errorf("%q Modified = %v, want %v", p, rows[p].Modified, want)
		}
	}
	goTo(t, s, "spec")
	s.Collapse()
	if !s.Row().Modified {
		t.Error("a collapsed parent shows the change inside")
	}
	goTo(t, s, "spec.replicas")
	s.Delete()
	if r := goTo(t, s, "spec.replicas"); !r.Modified || r.Set {
		t.Errorf("a deleted value stays modified: %+v", r)
	}
	s.MarkSaved()
	if s.Row().Modified {
		t.Error("saving clears the markers")
	}
}

func TestGoTo(t *testing.T) {
	s := newSession(t)
	if err := s.GoTo([]string{"spec", "template", "spec", "containers", "image"}); err != nil {
		t.Fatal(err)
	}
	if got := s.here(); got != "spec.template.spec.containers.[0].image" {
		t.Errorf("GoTo selected %q", got)
	}
	if err := s.GoTo([]string{"spec", "template", "spec", "initContainers", "image"}); err != nil {
		t.Fatal(err)
	}
	if got := s.here(); got != "spec.template.spec.initContainers" {
		t.Errorf("unset array: selected %q", got)
	}
	err := s.GoTo([]string{"spec", "replica"})
	if err == nil || !strings.HasPrefix(err.Error(), `field "replica" not found in spec; available: `) {
		t.Errorf("GoTo error = %v", err)
	}
	if err := s.GoTo([]string{"status"}); err != nil || s.here() != "status" || !s.ShowHidden() {
		t.Errorf("GoTo a hidden field shows hidden fields: %v at %q", err, s.here())
	}
}

func TestProblems(t *testing.T) {
	ed := editorFor(t, widgetSchema, widgetObj+"  ratio: 0.3\n  name: Bad1\n  ports: [80, 70000]\n"+
		"  size: lots\n  look: x\nstatus:\n  ready: maybe\n")
	got := map[string]string{}
	for _, p := range ed.Problems() {
		if p.Rule == "value" || p.Rule == "pattern" {
			got[Path(p.Path).String()] = p.Message
		}
	}
	want := map[string]string{
		"spec.ratio":     `"0.3" is not a multiple of 0.5`,
		"spec.name":      `"Bad1" does not match the pattern ^[a-z]+$`,
		"spec.ports.[1]": `"70000" is above the maximum 65535`,
		"spec.size":      `"lots" is not a valid quantity`,
		"spec.look":      "pattern not checked: it uses syntax Go does not support",
	}
	if len(got) != len(want) {
		t.Errorf("Problems = %v, want %v", got, want)
	}
	for p, m := range want {
		if got[p] != m {
			t.Errorf("problem at %s = %q, want %q", p, got[p], m)
		}
	}
}

func TestBindByGroupVersionKind(t *testing.T) {
	data, err := os.ReadFile(schemaFixture)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := schema.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	for obj, want := range map[string]string{
		"apiVersion: extensions/v1beta1\nkind: Deployment\n": "no resource extensions/v1beta1 Deployment in the schema",
		"apiVersion: v1\nkind: Deployment\n":                 "no resource v1 Deployment in the schema",
		"kind: Deployment\n":                                 "no resource  Deployment in the schema",
	} {
		if _, err := NewEditor(doc, []byte(obj)); err == nil || err.Error() != want {
			t.Errorf("NewEditor(%q) = %v, want %q", obj, err, want)
		}
	}
	if _, err := NewEditor(doc, []byte("apiVersion: apps/v1\nkind: Deployment\n")); err != nil {
		t.Error(err)
	}
}

func TestYAMLKeepsDocumentComments(t *testing.T) {
	ed := newEditor(t, "# head\napiVersion: apps/v1\nkind: Deployment\n# foot\n")
	ed.SetIndent(4)
	set(t, ed, "spec.replicas", "2")
	got := ed.YAML()
	for _, want := range []string{"# head\n", "# foot\n", "spec:\n    replicas: 2\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("YAML lacks %q:\n%s", want, got)
		}
	}
}

func TestEditsKeepCommentsAnchorsAndQuotes(t *testing.T) {
	s := NewSession(newEditor(t, `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web # the service name
  namespace: "prod"
spec:
  replicas: &n 2
  minReadySeconds: *n
  template:
    spec:
      containers:
      - name: web # main container
        args:
        # first argument
        - -v
`))
	commitAt := func(path, text string) {
		t.Helper()
		goTo(t, s, path)
		if err := s.Commit(text); err != nil {
			t.Fatal(err)
		}
	}
	commitAt("metadata.name", "api")
	commitAt("metadata.namespace", "dev")
	commitAt("spec.replicas", "3")
	commitAt("spec.template.spec.containers.[0].name", "api")
	commitAt("spec.template.spec.containers.[0].args.[0]", "-q")
	wantYAML(t, s, "name: api # the service name\n", `namespace: "dev"`, "replicas: &n 3\n",
		"minReadySeconds: *n\n", "- name: api # main container\n", "# first argument\n")
	goTo(t, s, "metadata.namespace")
	if err := s.Commit("123"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, `namespace: "123"`)
}

func TestEditsUnderNullContainers(t *testing.T) {
	s := NewSession(newEditor(t, `apiVersion: apps/v1
kind: Deployment
spec:
  template:
    spec:
      securityContext: # filled in later
      containers:
      - name: web
        args:
`))
	goTo(t, s, "spec.template.spec.securityContext.runAsNonRoot")
	if !s.SetBool(true) {
		t.Fatal(s.Err())
	}
	wantYAML(t, s, "securityContext: # filled in later\n", "runAsNonRoot: true\n")

	goTo(t, s, "spec.template.spec.containers.[0].args")
	if !s.Add() {
		t.Fatal(s.Err())
	}
	if err := s.Commit("-v"); err != nil {
		t.Fatal(err)
	}
	wantYAML(t, s, "args:\n", "- -v\n")

	ed := newEditor(t, "apiVersion: apps/v1\nkind: Deployment\nspec:\n  template: oops\n")
	if err := ed.SetScalar(Path{"spec", "template", "metadata", "name"}, fieldOf(t, ed, "spec.template.metadata.name"), "x"); err == nil {
		t.Error("a value under a scalar must fail, not vanish")
	}
}
