package edit

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestFileRoundTrip(t *testing.T) {
	files, _ := filepath.Glob("../../testdata/edit/*.yaml")
	more, _ := filepath.Glob("../../testdata/example/*.yaml")
	files = append(files, more...)
	if len(files) < 6 {
		t.Fatalf("fixtures missing: %v", files)
	}
	for _, name := range files {
		data, err := os.ReadFile(name) //nolint:gosec // test fixture path
		if err != nil {
			t.Fatal(err)
		}
		f, err := ParseFile(name, data)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(f.Bytes(), data) {
			t.Errorf("%s: bytes differ after the round trip", name)
		}
	}
}

func TestParseFile(t *testing.T) {
	tests := []struct {
		name    string
		data    string
		chunks  []chunk
		objects []int
		bom     bool
		crlf    bool
		final   bool
	}{
		{
			name: "single", data: "a: 1\n",
			chunks: []chunk{{"", "a: 1\n"}}, objects: []int{0}, final: true,
		},
		{
			name: "leading separator", data: "---\na: 1\n",
			chunks: []chunk{{"---\n", "a: 1\n"}}, objects: []int{0}, final: true,
		},
		{
			name: "separator comment and end marker", data: "# head\n--- # one\na: 1\n...\n---\nb: 2",
			chunks:  []chunk{{"", "# head\n"}, {"--- # one\n", "a: 1\n"}, {"...\n", ""}, {"---\n", "b: 2"}},
			objects: []int{1, 3},
		},
		{
			name: "crlf and bom", data: "\xef\xbb\xbfa: 1\r\n---\r\nb: 2\r\n",
			chunks: []chunk{{"", "a: 1\r\n"}, {"---\r\n", "b: 2\r\n"}}, objects: []int{0, 1},
			bom: true, crlf: true, final: true,
		},
		{
			name: "not separators", data: "a: |\n  ---\n----\n--- x\n",
			chunks: []chunk{{"", "a: |\n  ---\n----\n"}, {"--- x\n", ""}}, objects: []int{0}, final: true,
		},
		{
			name: "empty and comment-only documents", data: "---\n---\n# only\n---\n%YAML 1.2\n",
			chunks: []chunk{{"---\n", ""}, {"---\n", "# only\n"}, {"---\n", "%YAML 1.2\n"}}, final: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := ParseFile("x.yaml", []byte(tt.data))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(f.chunks, tt.chunks) {
				t.Errorf("chunks = %q, want %q", f.chunks, tt.chunks)
			}
			if got := f.Objects(); !slices.Equal(got, tt.objects) {
				t.Errorf("Objects() = %v, want %v", got, tt.objects)
			}
			if f.BOM != tt.bom || f.CRLF != tt.crlf || f.FinalNewline != tt.final {
				t.Errorf("BOM %v CRLF %v FinalNewline %v", f.BOM, f.CRLF, f.FinalNewline)
			}
			if string(f.Bytes()) != tt.data {
				t.Errorf("Bytes() = %q", f.Bytes())
			}
		})
	}
}

func TestSetBodyKeepsLineEndings(t *testing.T) {
	f, _ := ParseFile("x.yaml", []byte("a: 1\r\n---\r\nb: 2"))
	f.SetBody(0, "a: 3\nc: 4\n")
	f.SetBody(1, "b: 5\n")
	if got := string(f.Bytes()); got != "a: 3\r\nc: 4\r\n---\r\nb: 5" {
		t.Errorf("Bytes() = %q", got)
	}
}
