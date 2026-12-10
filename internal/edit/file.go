package edit

import (
	"bytes"
	"io/fs"
	"strings"

	"go.yaml.in/yaml/v3"
)

var utf8BOM = []byte("\xef\xbb\xbf")

// chunk is one document of a file: the separator line that opens it (empty
// for text before the first separator) and the text up to the next one.
type chunk struct {
	Sep  string
	Body string
}

// File is a YAML file split into documents, keeping the exact bytes of each
// so unchanged documents are written back as they were.
type File struct {
	Path         string
	BOM          bool
	CRLF         bool // the first line ends with \r\n
	FinalNewline bool
	Mode         fs.FileMode

	loaded []byte
	chunks []chunk
	isNew  bool // not on disk yet: created by the first save
	noFile bool // read from stdin: there is no path to read or write
}

// ParseFile splits data at lines that start with "---" or "..." followed by
// the end of the line, a space or a tab.
func ParseFile(path string, data []byte) (*File, error) {
	f := &File{Path: path, loaded: append([]byte(nil), data...), Mode: 0o644}
	text := data
	if bytes.HasPrefix(text, utf8BOM) {
		f.BOM, text = true, text[len(utf8BOM):]
	}
	if i := bytes.IndexByte(text, '\n'); i > 0 && text[i-1] == '\r' {
		f.CRLF = true
	}
	f.FinalNewline = len(text) == 0 || text[len(text)-1] == '\n'

	cur := &chunk{}
	started := false
	for _, line := range splitKeepEnds(string(text)) {
		if isSeparator(line) {
			if started || cur.Body != "" {
				f.chunks = append(f.chunks, *cur)
			}
			cur, started = &chunk{Sep: line}, true
			continue
		}
		cur.Body += line
	}
	if started || cur.Body != "" {
		f.chunks = append(f.chunks, *cur)
	}
	return f, nil
}

// splitKeepEnds splits s into lines that keep their line endings.
func splitKeepEnds(s string) []string {
	var out []string
	for s != "" {
		i := strings.IndexByte(s, '\n')
		if i < 0 {
			return append(out, s)
		}
		out = append(out, s[:i+1])
		s = s[i+1:]
	}
	return out
}

func isSeparator(line string) bool {
	if !strings.HasPrefix(line, "---") && !strings.HasPrefix(line, "...") {
		return false
	}
	rest := line[3:]
	return rest == "" || rest[0] == '\n' || rest[0] == '\r' || rest[0] == ' ' || rest[0] == '\t'
}

// Bytes joins the documents again; without changes it equals the bytes read.
func (f *File) Bytes() []byte {
	var b bytes.Buffer
	if f.BOM {
		b.Write(utf8BOM)
	}
	for _, c := range f.chunks {
		b.WriteString(c.Sep)
		b.WriteString(c.Body)
	}
	return b.Bytes()
}

// Body returns the text of document i.
func (f *File) Body(i int) string { return f.chunks[i].Body }

// Objects lists the documents that have content: not empty, not only
// comments or directives.
func (f *File) Objects() []int {
	var out []int
	for i, c := range f.chunks {
		if hasContent(c.Body) {
			out = append(out, i)
		}
	}
	return out
}

func hasContent(body string) bool {
	blank := true
	for _, l := range strings.Split(body, "\n") {
		t := strings.TrimSpace(l)
		if t != "" && !strings.HasPrefix(t, "#") && !strings.HasPrefix(t, "%") {
			blank = false
			break
		}
	}
	if blank {
		return false
	}
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(body), &n); err != nil {
		return true // let the caller report the parse error
	}
	return len(n.Content) > 0
}

// SetBody replaces the text of document i, given with \n line endings, in
// the file's line-ending style.
func (f *File) SetBody(i int, text string) {
	if f.CRLF {
		text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	}
	if i == len(f.chunks)-1 && !f.FinalNewline {
		text = strings.TrimSuffix(strings.TrimSuffix(text, "\n"), "\r")
	}
	f.chunks[i].Body = text
}

// setRawBody replaces the text of document i with text that already has
// the file's line endings, adding or dropping the last line ending as the
// document's place needs.
func (f *File) setRawBody(i int, text string) {
	switch {
	case i == len(f.chunks)-1 && !f.FinalNewline:
		text = strings.TrimSuffix(strings.TrimSuffix(text, "\n"), "\r")
	case text != "" && !strings.HasSuffix(text, "\n"):
		if f.CRLF {
			text += "\r"
		}
		text += "\n"
	}
	f.chunks[i].Body = text
}

// sepLine is the separator line of a document that is added.
func (f *File) sepLine() string {
	if f.CRLF {
		return "---\r\n"
	}
	return "---\n"
}
