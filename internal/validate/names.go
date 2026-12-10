package validate

import (
	"slices"

	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

type kindKey struct{ group, kind string }

type nameCheck struct {
	check func(string) []string
	what  string
}

var (
	subdomain = nameCheck{validation.IsDNS1123Subdomain, "a DNS-1123 subdomain"}
	label     = nameCheck{validation.IsDNS1123Label, "a DNS-1123 label"}
)

// kindNames are the kinds whose name rule is known: ValidatePodName,
// ValidateConfigMapName, ValidateSecretName, ValidateServiceAccountName,
// ValidatePersistentVolumeName (for claims) and ValidateNamespaceName in
// pkg/apis/core/validation; ValidateDeploymentName, ValidateReplicaSetName,
// ValidateDaemonSetName and ValidateStatefulSetName in pkg/apis/apps/
// validation; ValidateJob (NameIsDNSSubdomain) in pkg/apis/batch/validation.
var kindNames = map[kindKey]nameCheck{
	{"", "Pod"}:                   subdomain,
	{"", "ConfigMap"}:             subdomain,
	{"", "Secret"}:                subdomain,
	{"", "ServiceAccount"}:        subdomain,
	{"", "PersistentVolumeClaim"}: subdomain,
	{"", "Namespace"}:             label,
	{"apps", "Deployment"}:        subdomain,
	{"apps", "ReplicaSet"}:        subdomain,
	{"apps", "DaemonSet"}:         subdomain,
	{"apps", "StatefulSet"}:       label,
	{"batch", "Job"}:              subdomain,
}

// objectName checks metadata.name of the object itself (never of a
// template). Known kinds get errors; a Service needs a DNS-1035 label, or
// only a DNS-1123 label on clusters with RelaxedServiceNameValidation
// (KEP-5311), so the difference is a warning. Other kinds, custom
// resources and checks without a place get the subdomain check as a
// warning: some kinds, such as RBAC roles, allow other names.
func objectName(c Context, _ schema.Field, text string) []Problem {
	switch {
	case c.Path == nil:
	case !slices.Equal(c.Path, []string{"metadata", "name"}):
		return nil
	case c.RootGroup == "" && c.RootKind == "Service":
		if msgs := validation.IsDNS1123Label(text); len(msgs) > 0 {
			return problem(SeverityError, "%q is not a valid Service name: %s", text, upstreamMessage(msgs))
		}
		if msgs := validation.IsDNS1035Label(text); len(msgs) > 0 {
			return problem(SeverityWarning, "%q is accepted only by clusters with relaxed Service names: %s", text, upstreamMessage(msgs))
		}
		return nil
	default:
		if n, ok := kindNames[kindKey{c.RootGroup, c.RootKind}]; ok {
			if msgs := n.check(text); len(msgs) > 0 {
				return problem(SeverityError, "%q is not a valid %s name: %s", text, c.RootKind, upstreamMessage(msgs))
			}
			return nil
		}
	}
	if msgs := validation.IsDNS1123Subdomain(text); len(msgs) > 0 {
		return problem(SeverityWarning, "%q is not %s, which most kinds need: %s", text, subdomain.what, upstreamMessage(msgs))
	}
	return nil
}
