package edit

import (
	"encoding/base64"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
	"k8s.io/kube-openapi/pkg/validation/strfmt"
)

// Limits of the decoded view.
const (
	decodedSummaryRunes = 60 // runes of the first line in a row
	decodedFullLines    = 20 // lines of the details pane
)

// Decoded is a base64 value as the decoded view shows it.
type Decoded struct {
	Text   string // the decoded text, "" for binary
	Lines  int    // lines of Text
	Binary bool   // not UTF-8 text
	Size   int    // decoded bytes
}

// DecodeBase64 decodes the text of a field with format byte, in the forms
// the value check accepts: standard base64 with padding, in one line. It
// reports false for any other text.
func DecodeBase64(text string) (Decoded, bool) {
	if text != "" && !strfmt.Default.Validates("byte", text) {
		return Decoded{}, false
	}
	data, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return Decoded{}, false
	}
	d := Decoded{Size: len(data)}
	if !utf8.Valid(data) || strings.ContainsFunc(string(data), isBadControl) {
		d.Binary = true
		return d, true
	}
	d.Text = string(data)
	d.Lines = max(strings.Count(d.Text, "\n")+1, 1)
	if strings.HasSuffix(d.Text, "\n") {
		d.Lines--
	}
	return d, true
}

// isBadControl reports a control character other than a line break or tab.
func isBadControl(r rune) bool {
	return r < 0x20 && r != '\n' && r != '\t' && r != '\r' || r == 0x7f
}

// Summary is the decoded value in one line for a row: the first line in
// quotes, cut to fit, and how many more lines there are; binary data as its
// size.
func (d Decoded) Summary() string {
	if d.Binary {
		return "(binary, " + plural(d.Size, "byte", "bytes") + ")"
	}
	first, _, _ := strings.Cut(d.Text, "\n")
	first = strings.TrimSuffix(first, "\r")
	if r := []rune(first); len(r) > decodedSummaryRunes {
		first = string(r[:decodedSummaryRunes-1]) + "…"
	}
	s := strconv.Quote(first)
	if d.Lines > 1 {
		s += " (+" + plural(d.Lines-1, "line", "lines") + ")"
	}
	return s
}

// Full is the decoded text for the details pane, cut to decodedFullLines.
func (d Decoded) Full() string {
	if d.Binary {
		return d.Summary()
	}
	lines := strings.Split(strings.TrimSuffix(d.Text, "\n"), "\n")
	if len(lines) <= decodedFullLines {
		return strings.TrimSuffix(d.Text, "\n")
	}
	more := len(lines) - decodedFullLines
	return strings.Join(lines[:decodedFullLines], "\n") + "\n… +" + plural(more, "line", "lines")
}

// SetDecode shows the decoded text of base64 values in the rows. It is a
// view setting: it never changes the document.
func (e *Editor) SetDecode(v bool) { e.decode = v }

// Decode reports whether decoded values are shown.
func (e *Editor) Decode() bool { return e.decode }

// markDecoded fills the decoded fields of the set scalar rows whose field
// has format byte.
func (e *Editor) markDecoded(rows []Row) {
	for i := range rows {
		r := &rows[i]
		if !r.Set || r.Field.Format != "byte" || (r.Kind != RowScalar && r.Kind != RowEntry && r.Kind != RowElement) {
			continue
		}
		n := e.node(r.Path)
		if n == nil || n.Kind != yaml.ScalarNode {
			continue
		}
		if d, ok := DecodeBase64(n.Value); ok {
			r.Decoded, r.DecodedFull = d.Summary(), d.Full()
		}
	}
}

// SetDecode shows or hides the decoded values, keeping the selection.
func (s *Session) SetDecode(v bool) {
	if v == s.ed.decode {
		return
	}
	s.drop()
	p := s.Row().Path
	s.ed.SetDecode(v)
	s.selectPath(p)
}

// Decode reports whether decoded values are shown.
func (s *Session) Decode() bool { return s.ed.Decode() }
