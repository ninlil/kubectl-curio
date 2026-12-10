package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func TestRunVersion(t *testing.T) {
	old := version
	version = "1.2.3"
	t.Cleanup(func() { version = old })

	tests := []struct {
		name string
		args []string
	}{
		{name: "version flag", args: []string{"--version"}},
		{name: "help shows version", args: []string{"--help"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			a := app{stdout: &out, stderr: &errOut}
			if code := a.run(tt.args); code != exitOK {
				t.Fatalf("exit code %d, stderr %q", code, errOut.String())
			}
			if !slices.Contains(strings.Split(out.String(), "\n"), "kubectl-curio 1.2.3") {
				t.Errorf("no line %q in output:\n%s", "kubectl-curio 1.2.3", out.String())
			}
		})
	}
}
