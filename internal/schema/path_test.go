package schema

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestWalk(t *testing.T) {
	doc := loadFixture(t)
	root, _ := doc.Lookup("apps", "v1", "Deployment")

	chain, err := doc.Walk(root, []string{"spec", "template", "spec", "containers"})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(chain); !reflect.DeepEqual(got, []string{"spec", "template", "spec", "containers"}) {
		t.Fatalf("chain = %v", got)
	}
	if last := chain[len(chain)-1]; last.Type != "[]Container" || !last.Expandable() {
		t.Errorf("target = %+v", last)
	}

	// Through the array without an index, and ignoring case.
	chain, err = doc.Walk(root, []string{"Spec", "TEMPLATE", "spec", "containers", "image"})
	if err != nil {
		t.Fatal(err)
	}
	if last := chain[len(chain)-1]; last.Name != "image" || last.Type != "string" {
		t.Errorf("target = %+v", last)
	}

	if chain, err = doc.Walk(root, nil); err != nil || len(chain) != 0 {
		t.Errorf("empty path = %v %v", chain, err)
	}
}

func TestWalkErrors(t *testing.T) {
	doc := loadFixture(t)
	root, _ := doc.Lookup("apps", "v1", "Deployment")

	tests := []struct {
		name    string
		path    []string
		reason  PathReason
		valid   []string
		segment string
		want    string // substring of the message
	}{
		{
			"typo in the middle",
			[]string{"spec", "templat", "spec"},
			NoSuchField,
			[]string{"spec"},
			"templat",
			`field "templat" not found in spec; available: minReadySeconds, paused,`,
		},
		{
			"typo at the top",
			[]string{"sepc"},
			NoSuchField, nil, "sepc",
			`field "sepc" not found in Deployment; available: apiVersion, kind, metadata, spec, status`,
		},
		{
			"typo in metadata is listed alphabetically",
			[]string{"metadata", "nme"},
			NoSuchField,
			[]string{"metadata"},
			"nme",
			`field "nme" not found in metadata; available: annotations, creationTimestamp,`,
		},
		{
			"scalar in the middle",
			[]string{"spec", "replicas", "x"},
			NotAnObject,
			[]string{"spec", "replicas"},
			"x",
			`spec.replicas (integer(int32)) has no fields, so "x" cannot be opened`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := doc.Walk(root, tt.path)
			var pe *PathError
			if !errors.As(err, &pe) {
				t.Fatalf("err = %v", err)
			}
			if pe.Reason != tt.reason || !reflect.DeepEqual(pe.Valid, tt.valid) && len(pe.Valid)+len(tt.valid) > 0 || pe.Segment != tt.segment {
				t.Errorf("error = %+v", pe)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("message = %q, want it to contain %q", err, tt.want)
			}
			if tt.reason == NoSuchField && !sortedStrings(pe.Available) {
				t.Errorf("available fields must be sorted: %v", pe.Available)
			}
		})
	}
}

func sortedStrings(s []string) bool {
	for i := 1; i < len(s); i++ {
		if s[i-1] > s[i] {
			return false
		}
	}
	return true
}

func TestWalkStopsAtRecursiveTypes(t *testing.T) {
	doc, err := FixtureLoader("../../testdata/openapi/apiextensions-v1.json", 0)(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	root, _ := doc.Lookup("apiextensions.k8s.io", "v1", "CustomResourceDefinition")
	base := []string{"spec", "versions", "schema", "openAPIV3Schema", "properties"}

	chain, err := doc.Walk(root, base)
	if err != nil {
		t.Fatal(err)
	}
	props := chain[len(chain)-1]
	if !props.Cycle || props.Type != "map[string]JSONSchemaProps" {
		t.Fatalf("properties = %+v", props)
	}

	_, err = doc.Walk(root, append(append([]string(nil), base...), "anything"))
	var pe *PathError
	if !errors.As(err, &pe) || pe.Reason != Recursive || !reflect.DeepEqual(pe.Valid, base) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(err.Error(), "recursive type") {
		t.Errorf("message = %q", err)
	}
}
