package edit

import (
	"errors"
	"path/filepath"
	"regexp"
	"strings"
)

// ErrNoEditor is returned by ExternalEditor when no editor is found.
var ErrNoEditor = errors.New("no editor found; set $EDITOR")

// ExternalEditor is the command line of the user's editor: $VISUAL, then
// $EDITOR, then vi or nano (notepad on Windows) when they are installed.
func ExternalEditor(getenv func(string) string, lookPath func(string) (string, error), goos string) ([]string, error) {
	for _, v := range []string{"VISUAL", "EDITOR"} {
		if argv := SplitCommand(getenv(v)); len(argv) > 0 {
			return argv, nil
		}
	}
	fallback := []string{"vi", "nano"}
	if goos == "windows" {
		fallback = []string{"notepad"}
	}
	for _, name := range fallback {
		if _, err := lookPath(name); err == nil {
			return []string{name}, nil
		}
	}
	return nil, ErrNoEditor
}

// SplitCommand splits a command line at spaces; single and double quotes
// group words. No shell is involved, so nothing else is special.
func SplitCommand(s string) []string {
	var out []string
	var cur strings.Builder
	inWord := false
	var quote rune
	for _, r := range s {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			cur.WriteRune(r)
		case r == '\'' || r == '"':
			quote, inWord = r, true
		case r == ' ' || r == '\t' || r == '\n':
			if inWord {
				out = append(out, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(r)
			inWord = true
		}
	}
	if inWord {
		out = append(out, cur.String())
	}
	return out
}

var extension = regexp.MustCompile(`^\.[A-Za-z0-9]{1,10}$`)

// TempSuffix is the file name suffix of the temporary file for a row: the
// extension of its name (an entry such as nginx.conf), else .txt for
// strings and .yaml for subtrees, so the editor picks a syntax.
func TempSuffix(name string, scalar bool) string {
	if ext := filepath.Ext(name); extension.MatchString(ext) {
		return ext
	}
	if scalar {
		return ".txt"
	}
	return ".yaml"
}
