package edit

import (
	"errors"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/validate"
)

// ErrNotSteppable is returned for values that have no next or previous
// value, such as free text, quantities and times.
var ErrNotSteppable = errors.New("this value cannot be stepped")

var percentText = regexp.MustCompile(`^[0-9]+%$`)

// StepValue returns the value n steps from cur (empty when unset): integers
// and numbers ±n within their limits, enums to the next or previous value
// with wrapping, booleans true for n > 0 and false for n < 0, int-or-string
// percentages within 0..100.
// An unset value steps to its start value. notice is set when a limit kept
// the value from moving further.
func StepValue(f schema.Field, cur string, n int) (next, notice string, err error) {
	if len(f.Enum) > 0 {
		return stepEnum(f.Enum, cur, n), "", nil
	}
	switch KindOf(f) {
	case ScalarBoolean:
		return strconv.FormatBool(n > 0), "", nil
	case ScalarInteger:
		return stepInt(f, cur, n)
	case ScalarNumber:
		return stepNumber(f, cur, n)
	case ScalarIntOrString:
		t := strings.TrimSpace(cur)
		switch {
		case cur == "" && f.Default != "":
			return f.Default, "", nil
		case cur == "":
			return "0", "", nil
		case percentText.MatchString(t):
			v, _ := strconv.Atoi(strings.TrimSuffix(t, "%"))
			next, notice := clampStep(int64(v), int64(n), 0, 100)
			if notice != "" {
				notice = "at " + strconv.FormatInt(next, 10) + "%"
			}
			return strconv.FormatInt(next, 10) + "%", notice, nil
		case validateInteger(t):
			return stepInt(f, cur, n)
		}
	}
	return "", "", ErrNotSteppable
}

func validateInteger(t string) bool {
	_, err := strconv.ParseInt(t, 10, 64)
	return err == nil || errors.Is(err, strconv.ErrRange)
}

func stepEnum(values []string, cur string, n int) string {
	i := slices.Index(values, cur)
	switch {
	case i < 0 && n >= 0:
		return values[0]
	case i < 0:
		return values[len(values)-1]
	}
	l := len(values)
	return values[((i+n)%l+l)%l]
}

// intBounds is the type range of f intersected with its limits.
func intBounds(f schema.Field) (lo, hi int64) {
	if bits, _ := validate.IntBits(f); bits == 32 {
		lo, hi = math.MinInt32, math.MaxInt32
	} else {
		lo, hi = math.MinInt64, math.MaxInt64
	}
	if m := f.Limits.Minimum; m != nil && *m > float64(lo) {
		v := int64(math.Ceil(*m))
		if f.Limits.ExclusiveMinimum && float64(v) == *m {
			v++
		}
		lo = v
	}
	if m := f.Limits.Maximum; m != nil && *m < float64(hi) {
		v := int64(math.Floor(*m))
		if f.Limits.ExclusiveMaximum && float64(v) == *m {
			v--
		}
		hi = v
	}
	return lo, hi
}

func stepInt(f schema.Field, cur string, n int) (string, string, error) {
	lo, hi := intBounds(f)
	if cur == "" {
		start := int64(0)
		if v, err := strconv.ParseInt(f.Default, 10, 64); err == nil {
			start = v
		} else if f.Limits.Minimum != nil {
			start = lo
		}
		return strconv.FormatInt(min(max(start, lo), hi), 10), "", nil
	}
	v, err := validate.ParseInt(f, cur)
	if err != nil {
		return "", "", err
	}
	next, notice := clampStep(v, int64(n), lo, hi)
	return strconv.FormatInt(next, 10), notice, nil
}

// clampStep adds d to v within lo..hi, saturating instead of overflowing.
func clampStep(v, d, lo, hi int64) (int64, string) {
	next := v + d
	switch {
	case d > 0 && (next < v || next > hi):
		return max(v, hi), "at the maximum " + strconv.FormatInt(hi, 10)
	case d < 0 && (next > v || next < lo):
		return min(v, lo), "at the minimum " + strconv.FormatInt(lo, 10)
	}
	return next, ""
}

func stepNumber(f schema.Field, cur string, n int) (string, string, error) {
	lim := f.Limits
	if cur == "" {
		switch {
		case f.Default != "":
			return f.Default, "", nil
		case lim.Minimum != nil && lim.ExclusiveMinimum:
			return schema.FormatNumber(*lim.Minimum + 1), "", nil
		case lim.Minimum != nil:
			return schema.FormatNumber(*lim.Minimum), "", nil
		}
		return "0", "", nil
	}
	v, err := validate.ParseNumber(cur)
	if err != nil {
		return "", "", err
	}
	next := v + float64(n)
	switch {
	case n > 0 && lim.Maximum != nil && (next > *lim.Maximum || lim.ExclusiveMaximum && next >= *lim.Maximum):
		return cur, "at the maximum " + schema.FormatNumber(*lim.Maximum), nil
	case n < 0 && lim.Minimum != nil && (next < *lim.Minimum || lim.ExclusiveMinimum && next <= *lim.Minimum):
		return cur, "at the minimum " + schema.FormatNumber(*lim.Minimum), nil
	}
	return schema.FormatNumber(next), "", nil
}
