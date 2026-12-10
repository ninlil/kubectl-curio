package validate

import (
	"reflect"
	"testing"
)

// TEST-024: --relax turns curated errors into warnings, nothing else.
func TestRelax(t *testing.T) {
	in := []Problem{
		{Path: []string{"b"}, Severity: SeverityError, Rule: "k8s/label-key", Line: 2},
		{Path: []string{"a"}, Severity: SeverityError, Rule: "required", Line: 1},
		{Path: []string{"c"}, Severity: SeverityWarning, Rule: "k8s/object-name", Line: 3},
		{Path: []string{"d"}, Severity: SeverityInfo, Rule: "cel", Line: 4},
		{Path: []string{"b"}, Severity: SeverityError, Rule: "list-map", Line: 2},
	}
	want := []Problem{
		{Path: []string{"a"}, Severity: SeverityError, Rule: "required", Line: 1},
		{Path: []string{"b"}, Severity: SeverityError, Rule: "list-map", Line: 2},
		{Path: []string{"b"}, Severity: SeverityWarning, Rule: "k8s/label-key", Line: 2, Relaxed: true},
		{Path: []string{"c"}, Severity: SeverityWarning, Rule: "k8s/object-name", Line: 3},
		{Path: []string{"d"}, Severity: SeverityInfo, Rule: "cel", Line: 4},
	}
	got := Relax(in)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Relax:\n%+v\nwant\n%+v", got, want)
	}
	if in[0].Severity != SeverityError {
		t.Error("Relax copies")
	}
	if c := Count(got); c.Errors != 2 || c.Warnings != 2 || c.Infos != 1 || c.Relaxed != 1 {
		t.Errorf("Count = %+v", c)
	}

	name := field(t, coreFile, pod, "metadata.name")
	relaxed := podName
	relaxed.Relax = true
	if CheckValueIn(podName, name, "Web_1") == nil || CheckValueIn(relaxed, name, "Web_1") != nil {
		t.Error("a relaxed curated value is no error")
	}
	if ps := CheckIn(relaxed, name, "Web_1"); len(ps) != 1 || ps[0].Severity != SeverityWarning || !ps[0].Relaxed {
		t.Errorf("CheckIn relaxed: %+v", ps)
	}
	if CheckValueIn(relaxed, field(t, coreFile, pod, "spec.containers.ports.containerPort"), "x") == nil {
		t.Error("type errors stay errors")
	}
	labels := field(t, coreFile, pod, "metadata.labels")
	if CheckKey(Context{}, labels, "bad key!") == nil || CheckKey(Context{Relax: true}, labels, "bad key!") != nil {
		t.Error("CheckKey with Relax")
	}
	if CheckKey(Context{Relax: true}, labels, "") == nil {
		t.Error("an empty key is never valid")
	}
}
