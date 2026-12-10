package validate

import (
	"regexp"
	"sync"

	"k8s.io/kube-openapi/pkg/validation/strfmt"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// notFormats are formats that describe the type, checked by typeRule.
var notFormats = map[string]bool{
	"int32": true, "int64": true, "float": true, "double": true, IntOrString: true,
}

// formatRule checks a string format through the strfmt registry the API
// server uses; unknown formats are not checked.
func formatRule(_ Context, f schema.Field, text string) []Problem {
	if text == "" || !isText(f, text) || f.Format == "" || notFormats[f.Format] || typedFormats[f.ScalarComponent] {
		return nil
	}
	if !strfmt.Default.ContainsName(f.Format) || strfmt.Default.Validates(f.Format, text) {
		return nil
	}
	return errorf("%q is not a valid %s", text, f.Format)
}

// patterns caches compiled patterns; a nil value marks a pattern RE2 cannot
// compile.
var patterns sync.Map

func compile(pattern string) *regexp.Regexp {
	if re, ok := patterns.Load(pattern); ok {
		return re.(*regexp.Regexp)
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		re = nil
	}
	patterns.Store(pattern, re)
	return re
}

func patternRule(pattern, text string) []Problem {
	if pattern == "" {
		return nil
	}
	re := compile(pattern)
	switch {
	case re == nil:
		return []Problem{{Severity: SeverityWarning, Message: "pattern not checked: it uses syntax Go does not support", Rule: "pattern"}}
	case !re.MatchString(text):
		return errorf("%q does not match the pattern %s", text, pattern)
	}
	return nil
}
