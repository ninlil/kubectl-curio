package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

// secretDriver opens testdata/edit/secret.yaml with the data entries shown.
func secretDriver(t *testing.T, w, h int, o options) *driver {
	t.Helper()
	o.file = "secret.yaml"
	d := editDriver(t, w, h, o)
	openEntry(t, d, "data", "data.multi")
	return d
}

// openEntry expands a map and selects one of its entries, which GoTo
// cannot reach.
func openEntry(t *testing.T, d *driver, mapPath, entry string) {
	t.Helper()
	editGoTo(t, d, mapPath)
	d.press("<right>")
	m := d.model()
	for i, r := range m.ed.s.Rows() {
		if r.Path.String() == entry {
			m.ed.s.MoveTo(i)
			m.syncEdit()
			d.m = m
			return
		}
	}
	t.Fatalf("no row %s", entry)
}

// TEST-E5-012
func TestDecodedViewIsOffByDefaultAndShowsTheText(t *testing.T) {
	d := secretDriver(t, 200, 40, options{})
	s := d.screen()
	if strings.Contains(s, "→") || strings.Contains(s, `"hello"`) {
		t.Fatalf("the decoded text is on screen by default:\n%s", s)
	}
	d.press(":decode<enter>")
	s = d.screen()
	for _, want := range []string{`→ "hello"`, `→ "line one" (+2 lines)`, "→ (binary, 4 bytes)", "decoded view on"} {
		if !strings.Contains(s, want) {
			t.Errorf("the decoded view lacks %q:\n%s", want, s)
		}
	}
	if !strings.Contains(s, "aGVsbG8=") {
		t.Error("the base64 text is gone")
	}
	d.press(":decode<enter>")
	if strings.Contains(d.screen(), "→") || !strings.Contains(d.screen(), "decoded view off") {
		t.Errorf("the second :decode does not switch off:\n%s", d.screen())
	}
}

func TestDecodedViewDetailsAndAscii(t *testing.T) {
	d := secretDriver(t, 200, 40, options{ascii: true})
	d.press(":decode<enter>")
	if !strings.Contains(d.screen(), `-> "hello"`) {
		t.Errorf("the ASCII arrow:\n%s", d.screen())
	}
	d.press("i")
	s := d.screen()
	if !strings.Contains(s, "Decoded:") || !strings.Contains(s, "line two") || !strings.Contains(s, "line three") {
		t.Errorf("the details lack the decoded text:\n%s", s)
	}
}

func TestDecodedViewFollowsTheUserAcrossObjectsAndReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "two.yaml")
	text := strings.Join([]string{
		"apiVersion: v1\nkind: Secret\nmetadata:\n  name: a\ndata:\n  x: aGVsbG8=\n",
		"apiVersion: v1\nkind: Secret\nmetadata:\n  name: b\ndata:\n  y: d29ybGQ=\n",
	}, "---\n")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	d := editDriver(t, 100, 30, options{file: path})
	d.run()
	d.press(":decode<enter>")
	d.press("}")
	d.run()
	if !d.model().ed.s.Decode() {
		t.Error("the second object does not decode")
	}
	openEntry(t, d, "data", "data.y")
	if !strings.Contains(d.screen(), `→ "world"`) {
		t.Errorf("the second object shows no decoded text:\n%s", d.screen())
	}
	d.press("<c-r>")
	d.run()
	if !d.model().ed.s.Decode() || !d.model().view.decode {
		t.Error("the setting is lost on reload")
	}
}

func TestDecodedViewRowOfTheDialog(t *testing.T) {
	d := secretDriver(t, 100, 30, options{})
	d.press("v")
	if s := d.screen(); !strings.Contains(s, "Decode base64") || !strings.Contains(s, "off") {
		t.Fatalf("the dialog has no decode row:\n%s", s)
	}
	d.press("b")
	if !d.model().view.decode || !d.model().ed.s.Decode() {
		t.Error("b does not toggle the decoded view in the dialog")
	}
	if !strings.Contains(d.screen(), `→ ""`) {
		t.Errorf("the rows behind the dialog do not change:\n%s", d.screen())
	}
	d.press("<esc>")
	// the smallest screen has no room for the row; :decode still works
	small := secretDriver(t, 60, 10, options{})
	small.press("v")
	if strings.Contains(small.screen(), "Decode base64") {
		t.Errorf("the dialog row leaves too few tree rows at 60x10:\n%s", small.screen())
	}
	small.press("<esc>:decode<enter>")
	if !small.model().view.decode {
		t.Error(":decode does not work at 60x10")
	}
}

func TestDecodedViewDoesNotChangeWhatIsCopiedOrSaved(t *testing.T) {
	copies := recordCopies(t)
	d := secretDriver(t, 200, 40, options{})
	d.press(":decode<enter>")
	d.press("y")
	d.press("v")
	if len(*copies) != 1 || (*copies)[0].text != "bGluZSBvbmUKbGluZSB0d28KbGluZSB0aHJlZQo=" {
		t.Errorf("y v copied %v", *copies)
	}
	d.press("Y")
	if strings.Contains(d.screen(), "→") {
		t.Errorf("the YAML view holds the decoded text:\n%s", d.screen())
	}
	d.press("<esc>")
	if d.model().ed.ws.Dirty() {
		t.Error("the decoded view made the file dirty")
	}
}

func TestDecodedViewTruncatesAtTheSmallestSize(t *testing.T) {
	d := secretDriver(t, 60, 10, options{})
	d.press(":decode<enter>")
	for i, l := range d.lines() {
		if w := len([]rune(l)); w > 62 {
			t.Errorf("line %d is %d wide: %q", i, w, l)
		}
	}
	d.send(tea.WindowSizeMsg{Width: 60, Height: 10})
	if !strings.Contains(d.screen(), "decoded view on") && d.model().ed.status == "" {
		t.Logf("status line: %q", d.model().ed.status)
	}
}
