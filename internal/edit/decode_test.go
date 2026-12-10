package edit

import (
	"strings"
	"testing"
)

func TestDecodeBase64(t *testing.T) {
	tests := []struct {
		in      string
		ok      bool
		summary string
		binary  bool
		size    int
	}{
		{"aGVsbG8=", true, `"hello"`, false, 5},
		{"aGVsbG8", false, "", false, 0},    // the value check wants padding
		{"aGVs\nbG8=", false, "", false, 0}, // and one line
		{"bGluZSBvbmUKbGluZSB0d28KbGluZSB0aHJlZQo=", true, `"line one" (+2 lines)`, false, 29},
		{"AAEC/w==", true, "(binary, 4 bytes)", true, 4},
		{"/w==", true, "(binary, 1 byte)", true, 1},
		{"", true, `""`, false, 0},
		{"!!not base64!!", false, "", false, 0},
		{"aGVsbG8===", false, "", false, 0},
	}
	for _, tt := range tests {
		d, ok := DecodeBase64(tt.in)
		if ok != tt.ok {
			t.Errorf("DecodeBase64(%q) ok = %v", tt.in, ok)
			continue
		}
		if !ok {
			continue
		}
		if d.Summary() != tt.summary || d.Binary != tt.binary || d.Size != tt.size {
			t.Errorf("DecodeBase64(%q) = %q binary=%v size=%d, want %q %v %d", tt.in, d.Summary(), d.Binary, d.Size, tt.summary, tt.binary, tt.size)
		}
	}
}

func TestDecodedSummaryCutsAndFullKeepsLines(t *testing.T) {
	d := Decoded{Text: strings.Repeat("é", 100), Lines: 1}
	if got := []rune(d.Summary()); len(got) != 62 || got[len(got)-2] != '…' {
		t.Errorf("summary %q has %d runes", d.Summary(), len(got))
	}
	var b strings.Builder
	for i := range 30 {
		b.WriteString("l")
		b.WriteString(strings.Repeat("x", i%3))
		b.WriteString("\n")
	}
	full := Decoded{Text: b.String(), Lines: 30}.Full()
	if got := strings.Count(full, "\n"); got != 20 || !strings.HasSuffix(full, "… +10 lines") {
		t.Errorf("full has %d line breaks, ends %q", got, full[max(len(full)-20, 0):])
	}
	if got := (Decoded{Binary: true, Size: 4}).Full(); got != "(binary, 4 bytes)" {
		t.Errorf("binary full = %q", got)
	}
	if got := (Decoded{Text: "a\nb\n", Lines: 2}).Full(); got != "a\nb" {
		t.Errorf("short full = %q", got)
	}
}

// TEST-E5-007
func TestDecodedRows(t *testing.T) {
	w, err := ReadWorkspace(strings.NewReader(readFixture(t, "secret.yaml")))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Current().Bind(parseDoc(t, coreSchema)); err != nil {
		t.Fatal(err)
	}
	s := w.Current().Session()
	yaml := s.Editor().YAML()
	goTo(t, s, "data")
	for _, r := range s.Rows() {
		if r.Decoded != "" || r.DecodedFull != "" {
			t.Fatalf("decoded text with the view off: %+v", r)
		}
	}

	s.SetDecode(true)
	if !s.Decode() {
		t.Fatal("Decode is off")
	}
	got := map[string]string{}
	for _, r := range s.Rows() {
		if r.Decoded != "" {
			got[r.Path.String()] = r.Decoded
		}
	}
	long := got["data.long"]
	delete(got, "data.long")
	want := map[string]string{
		"data.empty":    `""`,
		"data.multi":    `"line one" (+2 lines)`,
		"data.greeting": `"hello"`,
		"data.blob":     "(binary, 4 bytes)",
	}
	if len(got) != len(want) {
		t.Errorf("decoded rows %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s decoded as %q, want %q", k, got[k], v)
		}
	}
	if !strings.HasSuffix(long, `…"`) {
		t.Errorf("a long value is cut: %q", long)
	}
	// invalid base64, other maps and the plain fields show nothing
	for _, r := range s.Rows() {
		switch r.Path.String() {
		case "data.invalid", "stringData.note", "type", "metadata.name":
			if r.Decoded != "" {
				t.Errorf("%s was decoded: %q", r.Path, r.Decoded)
			}
		case "data.multi":
			if r.DecodedFull != "line one\nline two\nline three" || r.Value != "bGluZSBvbmUKbGluZSB0d28KbGluZSB0aHJlZQo=" {
				t.Errorf("details %q, value %q", r.DecodedFull, r.Value)
			}
		}
	}
	if s.Editor().YAML() != yaml || w.Dirty() {
		t.Error("the decoded view changed the document")
	}
	s.SetDecode(false)
	for _, r := range s.Rows() {
		if r.Decoded != "" {
			t.Fatalf("decoded text after switching off: %+v", r)
		}
	}
}

func TestDecodedBinaryDataOfAConfigMap(t *testing.T) {
	w, err := ReadWorkspace(strings.NewReader("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: x\ndata:\n  a: aGVsbG8=\nbinaryData:\n  b: AAEC/w==\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Current().Bind(parseDoc(t, coreSchema)); err != nil {
		t.Fatal(err)
	}
	s := w.Current().Session()
	s.SetDecode(true)
	goTo(t, s, "data")
	goTo(t, s, "binaryData")
	for _, r := range s.Rows() {
		switch r.Path.String() {
		case "data.a":
			if r.Decoded != "" {
				t.Errorf("a data string is not base64: %q", r.Decoded)
			}
		case "binaryData.b":
			if r.Decoded != "(binary, 4 bytes)" {
				t.Errorf("binaryData: %q", r.Decoded)
			}
		}
	}
}
