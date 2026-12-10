package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TEST-E5-009: --check against file CRDs, on a cluster that lacks them.
func TestCheckWithCRDsFromTheFile(t *testing.T) {
	gadget := "testdata/crd/gadget-and-instance.yaml"
	r := runApp(t, false, nil, "-f", gadget, "--fixture", "testdata", "--check")
	if r.code != exitOK || r.stdout != gadget+": no problems\n" || r.stderr != "" {
		t.Errorf("a CRD and its instance: code %d stdout %q stderr %q", r.code, r.stdout, r.stderr)
	}

	// an instance with a wrong value reports the constraint of the CRD
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.yaml")
	text := strings.Replace(readTestFile(t, gadget), "size: 3", "size: 30", 1)
	if err := os.WriteFile(bad, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	r = runApp(t, false, nil, "-f", bad, "--fixture", "testdata", "--check")
	if r.code != exitError || !strings.Contains(r.stdout, "spec.size") || !strings.Contains(r.stdout, "10") {
		t.Errorf("a wrong value: code %d\n%s", r.code, r.stdout)
	}

	// the CRD of the file wins over the cluster's Widget, which requires retriesMissing
	widget := "testdata/crd/widget-and-instance.yaml"
	r = runApp(t, false, nil, "-f", widget, "--fixture", "testdata", "--check")
	if r.code != exitError || strings.Contains(r.stdout, "retriesMissing") || !strings.Contains(r.stdout, "spec.count") {
		t.Errorf("the file's Widget: code %d\n%s", r.code, r.stdout)
	}
}

func TestCheckWithCRDsWithoutACluster(t *testing.T) {
	// the instance alone, its CRD in --schema
	dir := t.TempDir()
	instance := filepath.Join(dir, "gadget.yaml")
	if err := os.WriteFile(instance, []byte("apiVersion: acme.example/v1\nkind: Gadget\nmetadata:\n  name: demo\nspec:\n  size: 3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := runApp(t, false, nil, "-f", instance, "--schema", "testdata/crd/gadget-and-instance.yaml", "--kubeconfig", filepath.Join(dir, "none"), "--check")
	if r.code != exitOK || r.stdout != instance+": no problems\n" {
		t.Errorf("without a cluster: code %d stdout %q stderr %q", r.code, r.stdout, r.stderr)
	}
	// without the schema the instance cannot be checked
	r = runApp(t, false, nil, "-f", instance, "--fixture", "testdata", "--check")
	if r.code != exitError || !strings.Contains(r.stdout, "schema for acme.example/v1 could not be loaded") {
		t.Errorf("without the CRD: code %d\n%s", r.code, r.stdout)
	}
}

func TestSchemaFlag(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.yaml")
	r := runApp(t, true, nil, "--fixture", "testdata", "--schema", missing)
	if r.code != exitError || !strings.HasPrefix(r.stderr, "error: --schema "+missing+": ") || r.cfg != nil {
		t.Errorf("a missing file: code %d stderr %q", r.code, r.stderr)
	}
	empty := filepath.Join(dir, "cm.yaml")
	if err := os.WriteFile(empty, []byte("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r = runApp(t, true, nil, "--fixture", "testdata", "--schema", empty); r.code != exitError || !strings.Contains(r.stderr, "no CustomResourceDefinition in the file") {
		t.Errorf("a file without a CRD: code %d stderr %q", r.code, r.stderr)
	}
	old := filepath.Join(dir, "old.yaml")
	if err := os.WriteFile(old, []byte("apiVersion: apiextensions.k8s.io/v1beta1\nkind: CustomResourceDefinition\nmetadata:\n  name: old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r = runApp(t, true, nil, "--fixture", "testdata", "--schema", old); r.code != exitError || !strings.Contains(r.stderr, "--schema "+old+": document 1: CustomResourceDefinition") {
		t.Errorf("an invalid CRD: code %d stderr %q", r.code, r.stderr)
	}

	// the kinds of the files are listed by discovery of the browse screen
	r = runApp(t, true, nil, "--fixture", "testdata", "--schema", "testdata/crd/gadget-and-instance.yaml", "--schema", "testdata/crd/two-versions.yaml", "gadget")
	if r.code != exitOK || r.cfg == nil || r.cfg.Schemas == nil {
		t.Fatalf("code %d stderr %q", r.code, r.stderr)
	}
	d, _, err := r.cfg.Source.Discover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, res := range d.Resources {
		if res.Group == "acme.example" || (res.Group == "example.com" && res.Version == "v2") {
			kinds = append(kinds, res.Kind+"."+res.Version)
		}
	}
	if len(kinds) != 2 {
		t.Errorf("kinds from the files: %v", kinds)
	}

	// without -f and --schema the source is the plain one
	if r = runApp(t, true, nil, "--fixture", "testdata", "deploy"); r.cfg == nil || r.cfg.Schemas != nil {
		t.Errorf("a plain run is decorated: %+v", r.cfg)
	}
}

func TestSchemaNoteOfAnInvalidCRDInTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "mixed.yaml")
	text := readTestFile(t, "testdata/crd/gadget-and-instance.yaml") +
		"---\napiVersion: apiextensions.k8s.io/v1\nkind: CustomResourceDefinition\nmetadata:\n  name: broken\nspec:\n  group: x.y\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	r := runApp(t, true, nil, "--fixture", "testdata", "-f", path)
	if r.code != exitOK || r.cfg == nil || !strings.HasPrefix(r.cfg.SchemaNote, "CRD: ") || !strings.Contains(r.cfg.SchemaNote, `"broken"`) {
		t.Fatalf("code %d cfg %+v", r.code, r.cfg)
	}
	// the valid CRD of the file still works
	if d, _, err := r.cfg.Source.Discover(context.Background()); err != nil || len(d.Groups) == 0 {
		t.Errorf("Discover: %v", err)
	}
	r = runApp(t, false, nil, "--fixture", "testdata", "-f", path, "--check")
	if !strings.HasPrefix(r.stderr, "CRD: ") {
		t.Errorf("--check does not print the note: %q", r.stderr)
	}
}

// TEST-E5-014
func TestBackupFlag(t *testing.T) {
	r := runApp(t, true, nil, "--fixture", "testdata", "--backup")
	if r.code != exitUsage || !strings.Contains(r.stderr, "--backup needs -f FILE") {
		t.Errorf("--backup alone: code %d stderr %q", r.code, r.stderr)
	}
	r = runApp(t, true, nil, "--fixture", "testdata", "--backup", "-f", "testdata/edit/deployment-get.yaml")
	if r.code != exitOK || r.cfg == nil || !r.cfg.Backup {
		t.Errorf("--backup with -f: code %d cfg %+v", r.code, r.cfg)
	}
	r = runApp(t, true, nil, "--fixture", "testdata", "-f", "testdata/edit/deployment-get.yaml")
	if r.cfg == nil || r.cfg.Backup {
		t.Error("the backup is on without the flag")
	}
	r = runApp(t, false, nil, "--fixture", "testdata", "--backup", "-f", "testdata/edit/deployment-get.yaml", "--check")
	if r.code != exitError && r.code != exitOK || r.stderr != "" {
		t.Errorf("--backup with --check is ignored: code %d stderr %q", r.code, r.stderr)
	}
	// the variable only means something with -f
	t.Setenv("KUBECTL_CURIO_BACKUP", "1")
	if r = runApp(t, true, nil, "--fixture", "testdata", "deploy"); r.code != exitOK || r.cfg == nil {
		t.Errorf("the variable without -f: code %d stderr %q", r.code, r.stderr)
	}
	if r = runApp(t, true, nil, "--fixture", "testdata", "-f", "testdata/edit/deployment-get.yaml"); r.cfg == nil || !r.cfg.Backup {
		t.Error("the variable does not switch the backup on")
	}
}

func TestHelpMentionsBackupAndSchema(t *testing.T) {
	r := runApp(t, false, nil, "--help")
	for _, want := range []string{"--backup", "--schema FILE", "KUBECTL_CURIO_BACKUP"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("--help lacks %q:\n%s", want, r.stdout)
		}
	}
}
