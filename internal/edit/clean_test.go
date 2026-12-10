package edit

import (
	"slices"
	"strings"
	"testing"
)

// boundText opens YAML text with the apps/v1 schema bound.
func boundText(t *testing.T, text string) *Workspace {
	t.Helper()
	w, err := ReadWorkspace(strings.NewReader(text))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Current().Bind(parseDoc(t, schemaFixture)); err != nil {
		t.Fatal(err)
	}
	return w
}

const liveDeployment = `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  uid: 1234
  resourceVersion: "7"
  generation: 2
  creationTimestamp: "2026-12-01T09:00:00Z"
  annotations:
    kubectl.kubernetes.io/last-applied-configuration: '{}'
    deployment.kubernetes.io/revision: "2"
  labels:
    app: web
  managedFields:
  - manager: kubectl
spec:
  replicas: 2
  selector:
    matchLabels:
      app: web
  template:
    metadata:
      creationTimestamp: null
      labels:
        app: web
    spec:
      containers:
      - name: web
        image: nginx
status:
  availableReplicas: 2
`

// TEST-E5-005
func TestCleanDeploymentGet(t *testing.T) {
	path := copyFixture(t, "deployment-get.yaml", 0o600)
	w := openBound(t, path, schemaFixture)
	s := w.Current().Session()
	if s.Editor().HiddenCount() == 0 {
		t.Fatal("the fixture has no hidden fields")
	}
	before := s.Editor().YAML()
	rep, ok := s.Clean()
	if !ok || rep.Count() == 0 {
		t.Fatalf("Clean = %v, %v", rep, ok)
	}
	if n := s.Editor().HiddenCount(); n != 0 {
		t.Errorf("%d hidden fields left", n)
	}
	out := s.Editor().YAML()
	for _, gone := range []string{"managedFields", "resourceVersion", "creationTimestamp", "uid:", "generation", "status:", "deployment.kubernetes.io/revision"} {
		if strings.Contains(out, gone) {
			t.Errorf("%q is still there", gone)
		}
	}
	for _, kept := range []string{"objectset.rio.cattle.io/owner-name: coredns", "k8s-app: kube-dns", "replicas:"} {
		if !strings.Contains(out, kept) {
			t.Errorf("%q was removed", kept)
		}
	}
	if !s.Undo() || s.Editor().YAML() != before {
		t.Error("one undo does not restore the object")
	}
	if !s.Redo() || s.Editor().HiddenCount() != 0 {
		t.Error("redo does not clean again")
	}
	if rep, ok := s.Clean(); ok || rep.Summary() != "nothing to clean" {
		t.Errorf("a second clean: %v %q", ok, rep.Summary())
	}
}

func TestCleanLiveObject(t *testing.T) {
	w := boundText(t, liveDeployment)
	s := w.Current().Session()
	rep, ok := s.Clean()
	if !ok {
		t.Fatal("nothing cleaned")
	}
	want := []string{
		"metadata.uid", "metadata.resourceVersion", "metadata.generation", "metadata.creationTimestamp", "metadata.managedFields",
		"metadata.annotations.kubectl.kubernetes.io/last-applied-configuration", "metadata.annotations.deployment.kubernetes.io/revision",
		"spec.template.metadata.creationTimestamp", "status",
	}
	var got []string
	for _, p := range rep.Removed {
		got = append(got, p.String())
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("removed\n%v\nwant\n%v", got, want)
	}
	if rep.Summary() != "cleaned: removed 9 fields" {
		t.Errorf("Summary = %q", rep.Summary())
	}
	out := s.Editor().YAML()
	for _, gone := range []string{"annotations", "creationTimestamp"} {
		if strings.Contains(out, gone) {
			t.Errorf("%q is still there:\n%s", gone, out)
		}
	}
	for _, kept := range []string{"name: web", "labels:", "app: web", "replicas: 2", "image: nginx"} {
		if !strings.Contains(out, kept) {
			t.Errorf("%q was removed:\n%s", kept, out)
		}
	}
	// the pod template keeps its labels, so its metadata stays
	if !strings.Contains(out, "template:\n    metadata:\n      labels:") {
		t.Errorf("the template metadata was removed:\n%s", out)
	}
}

func TestCleanKeepsUserAnnotationsAndSpec(t *testing.T) {
	w := boundText(t, `apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  annotations:
    team: platform
    deployment.kubernetes.io/revision: "1"
spec:
  replicas: 1
  paused: true
  template:
    metadata:
      creationTimestamp: null
    spec:
      containers:
      - name: web
`)
	s := w.Current().Session()
	if _, ok := s.Clean(); !ok {
		t.Fatal("nothing cleaned")
	}
	out := s.Editor().YAML()
	if !strings.Contains(out, "team: platform") || strings.Contains(out, "revision") {
		t.Errorf("annotations:\n%s", out)
	}
	if strings.Contains(out, "metadata:\n      creationTimestamp") || strings.Contains(out, "template:\n    metadata") {
		t.Errorf("the emptied template metadata is still there:\n%s", out)
	}
	if !strings.Contains(out, "paused: true") {
		t.Errorf("a spec field was removed:\n%s", out)
	}
}

func TestCleanEmptiedAnnotationsGo(t *testing.T) {
	w := boundText(t, "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n  annotations:\n    deployment.kubernetes.io/revision: \"1\"\n")
	s := w.Current().Session()
	if _, ok := s.Clean(); !ok {
		t.Fatal("nothing cleaned")
	}
	if out := s.Editor().YAML(); strings.Contains(out, "annotations") || !strings.Contains(out, "metadata:\n  name: web") {
		t.Errorf("annotations were not removed whole:\n%s", out)
	}
}

func TestCleanNothing(t *testing.T) {
	w := boundText(t, "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\nspec:\n  replicas: 1\n")
	s := w.Current().Session()
	if rep, ok := s.Clean(); ok || rep.Count() != 0 {
		t.Errorf("Clean = %v, %v", rep, ok)
	}
	if w.Dirty() || s.Undo() {
		t.Error("an empty clean recorded a step")
	}
}

func TestCleanAllOnAList(t *testing.T) {
	w := openMulti(t, "list-get.yaml")
	root := w.Bytes()
	objects, fields, skipped := w.CleanPreview()
	if objects == 0 || fields == 0 {
		t.Fatalf("CleanPreview = %d, %d, %d", objects, fields, skipped)
	}
	if string(w.Bytes()) != string(root) {
		t.Fatal("the preview changed the file")
	}
	reports, skip := w.CleanAll()
	if skip != skipped || len(reports) != objects {
		t.Errorf("CleanAll: %d reports, %d skipped; preview %d, %d", len(reports), skip, objects, skipped)
	}
	total := 0
	for _, r := range reports {
		total += r.Count()
	}
	if total != fields {
		t.Errorf("cleaned %d fields, the preview said %d", total, fields)
	}
	out := string(w.Bytes())
	for _, gone := range []string{"uid:", "creationTimestamp", "status:", "generation"} {
		if strings.Contains(out, gone) {
			t.Errorf("%q is still in the List:\n%s", gone, out)
		}
	}
	if !strings.HasPrefix(out, "apiVersion: v1\nitems:\n") || !strings.Contains(out, "kind: List") {
		t.Errorf("the List keys changed:\n%s", out)
	}
	if rs, _ := w.CleanAll(); len(rs) != 0 {
		t.Error("a second CleanAll cleaned again")
	}
	// each object is its own undo step
	for range reports {
		if _, ok := w.Undo(); !ok {
			t.Fatal("not enough undo steps")
		}
	}
	if string(w.Bytes()) != string(root) {
		t.Error("undoing every clean did not restore the file")
	}
}

func TestCleanAllSkipsObjectsWithoutSchema(t *testing.T) {
	w, err := ReadWorkspace(strings.NewReader(liveDeployment + "---\napiVersion: unknown/v1\nkind: Thing\nmetadata:\n  uid: 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Objects()[0].Bind(parseDoc(t, schemaFixture)); err != nil {
		t.Fatal(err)
	}
	objects, _, skipped := w.CleanPreview()
	if objects != 1 || skipped != 1 {
		t.Errorf("CleanPreview objects=%d skipped=%d", objects, skipped)
	}
	if rs, skip := w.CleanAll(); len(rs) != 1 || skip != 1 {
		t.Errorf("CleanAll: %d reports, %d skipped", len(rs), skip)
	}
}

func TestCleanedObjectChecksAndSavesAsIs(t *testing.T) {
	w := boundText(t, liveDeployment)
	s := w.Current().Session()
	if _, ok := s.Clean(); !ok {
		t.Fatal("nothing cleaned")
	}
	for _, p := range s.Problems() {
		if p.Path != nil && strings.Contains(strings.Join(p.Path, "."), "metadata.uid") {
			t.Errorf("a problem on a removed field: %+v", p)
		}
	}
	if _, ok := s.Clean(); ok {
		t.Error("the cleaned object cleans again")
	}
}
