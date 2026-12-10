package schema

import (
	"context"
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// explainField is one line of the FIELDS section of `kubectl explain`.
type explainField struct {
	Name, Type string
	Required   bool
}

var (
	explainFieldRE  = regexp.MustCompile(`^  (\S+)\s+<([^>]*)>(?:\s+(-required-))?\s*$`)
	explainHeaderRE = regexp.MustCompile(`^(GROUP|KIND|VERSION):\s+(\S+)\s*$`)
	formatRE        = regexp.MustCompile(`\([a-z0-9-]+\)`)
)

// parseExplain reads the header and the field lines of a recorded
// `kubectl explain` output (the reference for what the tree must show).
func parseExplain(t *testing.T, file string) (header map[string]string, fields []explainField) {
	t.Helper()
	data, err := os.ReadFile("../../testdata/explain/" + file) //nolint:gosec // fixed fixture names
	if err != nil {
		t.Fatal(err)
	}
	header = map[string]string{}
	inFields := false
	for _, line := range strings.Split(string(data), "\n") {
		if m := explainHeaderRE.FindStringSubmatch(line); m != nil && !inFields {
			header[m[1]] = m[2]
		}
		if line == "FIELDS:" {
			inFields = true
			continue
		}
		if !inFields {
			continue
		}
		if m := explainFieldRE.FindStringSubmatch(line); m != nil {
			fields = append(fields, explainField{Name: m[1], Type: m[2], Required: m[3] != ""})
		}
	}
	if len(fields) == 0 {
		t.Fatalf("%s: no fields found", file)
	}
	return header, fields
}

// compact turns the type of a field into the notation of kubectl explain:
// the tree appends the format, `integer(int32)`, explain does not.
func compact(typ string) string { return formatRE.ReplaceAllString(typ, "") }

func TestFieldsMatchKubectlExplain(t *testing.T) {
	tests := []struct {
		file    string
		openapi string
		path    []string
	}{
		{"node.txt", "v1.json", nil},
		{"deployment.spec.template.txt", "apps-v1.json", []string{"spec", "template"}},
		{"pod.spec.containers.txt", "v1.json", []string{"spec", "containers"}},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			header, want := parseExplain(t, tt.file)
			doc, err := FixtureLoader("../../testdata/openapi/"+tt.openapi, 0)(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			root, ok := doc.Lookup(header["GROUP"], header["VERSION"], header["KIND"])
			if !ok {
				t.Fatalf("%v not found", header)
			}
			target := root
			if chain, err := doc.Walk(root, tt.path); err != nil {
				t.Fatal(err)
			} else if len(chain) > 0 {
				target = chain[len(chain)-1]
			}

			var got []explainField
			for _, c := range doc.Children(target) {
				got = append(got, explainField{Name: c.Name, Type: compact(c.Type), Required: c.Required})
			}
			sortFields(got)
			sortFields(want)
			if len(got) != len(want) {
				t.Fatalf("fields = %v\nwant     %v", got, want)
			}
			for i := range want {
				if got[i] != want[i] {
					t.Errorf("field %d = %+v, want %+v", i, got[i], want[i])
				}
			}
		})
	}
}

func sortFields(f []explainField) {
	sort.Slice(f, func(i, j int) bool { return f[i].Name < f[j].Name })
}
