package validate

import (
	"time"

	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// Components of scalar types with their own syntax.
const (
	QuantityComponent  = "io.k8s.apimachinery.pkg.api.resource.Quantity"
	TimeComponent      = "io.k8s.apimachinery.pkg.apis.meta.v1.Time"
	MicroTimeComponent = "io.k8s.apimachinery.pkg.apis.meta.v1.MicroTime"
)

// typedFormats marks the components whose check replaces the generic format
// check.
var typedFormats = map[string]bool{TimeComponent: true, MicroTimeComponent: true}

func typedRule(_ Context, f schema.Field, text string) []Problem {
	if text == "" {
		return nil
	}
	switch f.ScalarComponent {
	case QuantityComponent:
		if _, err := resource.ParseQuantity(text); err != nil {
			return errorf("%q is not a valid quantity", text)
		}
	case TimeComponent, MicroTimeComponent:
		if _, err := time.Parse(time.RFC3339Nano, text); err != nil {
			return errorf("%q is not an RFC 3339 time", text)
		}
	}
	return nil
}
