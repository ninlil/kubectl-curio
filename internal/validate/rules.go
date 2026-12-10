package validate

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// IntOrString is the format the schema package gives int-or-string fields.
const IntOrString = "int-or-string"

var integerText = regexp.MustCompile(`^[+-]?[0-9]+$`)

// isText reports a value checked as a string: strings, and int-or-string
// values that are not integers.
func isText(f schema.Field, text string) bool {
	switch {
	case f.Format == IntOrString:
		return !integerText.MatchString(strings.TrimSpace(text))
	case f.Base == "string":
		return true
	}
	return false
}

// IntBits returns the size and name of the integer type of f.
func IntBits(f schema.Field) (int, string) {
	if f.Format == "int32" || f.Format == IntOrString {
		return 32, "int32"
	}
	return 64, "int64"
}

// ParseInt parses an integer value of f with the editor's wording.
func ParseInt(f schema.Field, text string) (int64, error) {
	bits, name := IntBits(f)
	v, err := strconv.ParseInt(strings.TrimSpace(text), 10, bits)
	switch {
	case errors.Is(err, strconv.ErrRange):
		return 0, fmt.Errorf("%q is out of range for %s", text, name)
	case err != nil:
		return 0, fmt.Errorf("%q is not an integer (%s)", text, name)
	}
	return v, nil
}

// ParseNumber parses a finite number.
func ParseNumber(text string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, fmt.Errorf("%q is not a number", text)
	}
	return v, nil
}

// ParseBool reads a YAML boolean: true and false in the spellings of YAML
// 1.2 (true, True, TRUE), and with yaml11 set the YAML 1.1 forms that
// kubectl still reads as booleans (yes, no, on, off, y, n).
func ParseBool(text string) (v, ok, yaml11 bool) {
	switch text {
	case "true", "True", "TRUE":
		return true, true, false
	case "false", "False", "FALSE":
		return false, true, false
	case "y", "Y", "yes", "Yes", "YES", "on", "On", "ON":
		return true, true, true
	case "n", "N", "no", "No", "NO", "off", "Off", "OFF":
		return false, true, true
	}
	return false, false, false
}

// typeRule checks the value type by Base and Format.
func typeRule(_ Context, f schema.Field, text string) []Problem {
	var err error
	switch {
	case f.Format == IntOrString:
		if integerText.MatchString(strings.TrimSpace(text)) {
			_, err = ParseInt(f, text)
		}
	case f.Base == "integer":
		_, err = ParseInt(f, text)
	case f.Base == "number":
		_, err = ParseNumber(text)
	case f.Base == "boolean":
		v, ok, yaml11 := ParseBool(text)
		switch {
		case !ok:
			err = fmt.Errorf("%q is not a boolean (true or false)", text)
		case yaml11:
			return []Problem{{Severity: SeverityWarning, Message: fmt.Sprintf("%q is a boolean only in YAML 1.1; write %t", text, v), Rule: "type"}}
		}
	}
	if err != nil {
		return []Problem{{Severity: SeverityError, Message: err.Error(), Rule: "type"}}
	}
	return nil
}

func enumRule(_ Context, f schema.Field, text string) []Problem {
	if len(f.Enum) == 0 || (text == "" && isText(f, text)) || slices.Contains(f.Enum, text) {
		return nil
	}
	return errorf("%q is not one of: %s", text, strings.Join(f.Enum, ", "))
}

// number returns the numeric value of text when f is checked as a number.
func number(f schema.Field, text string) (float64, bool) {
	switch {
	case f.Base == "integer", f.Base == "number",
		f.Format == IntOrString && integerText.MatchString(strings.TrimSpace(text)):
		v, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
		return v, err == nil
	}
	return 0, false
}

func limitsRule(_ Context, f schema.Field, text string) []Problem {
	c := f.Limits
	if v, ok := number(f, text); ok {
		return numberLimits(c, v, text)
	}
	if !isText(f, text) {
		return nil
	}
	n := int64(utf8.RuneCountInString(text))
	switch {
	case c.MinLength != nil && n < *c.MinLength:
		return errorf("%q must be at least %d characters", text, *c.MinLength)
	case text == "":
		return nil
	case c.MaxLength != nil && n > *c.MaxLength:
		return errorf("%q must be at most %d characters", text, *c.MaxLength)
	}
	return patternRule(c.Pattern, text)
}

func numberLimits(c schema.Constraints, v float64, text string) []Problem {
	num := schema.FormatNumber
	switch {
	case c.Minimum != nil && c.ExclusiveMinimum && v <= *c.Minimum:
		return errorf("%q must be greater than %s", text, num(*c.Minimum))
	case c.Minimum != nil && v < *c.Minimum:
		return errorf("%q is below the minimum %s", text, num(*c.Minimum))
	case c.Maximum != nil && c.ExclusiveMaximum && v >= *c.Maximum:
		return errorf("%q must be less than %s", text, num(*c.Maximum))
	case c.Maximum != nil && v > *c.Maximum:
		return errorf("%q is above the maximum %s", text, num(*c.Maximum))
	case c.MultipleOf != nil && *c.MultipleOf > 0 && !multipleOf(v, *c.MultipleOf):
		return errorf("%q is not a multiple of %s", text, num(*c.MultipleOf))
	}
	return nil
}

func multipleOf(v, m float64) bool {
	r := v / m
	return math.Abs(r-math.Round(r)) < 1e-9
}
