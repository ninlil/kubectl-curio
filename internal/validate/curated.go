package validate

import (
	"fmt"
	"strconv"
	"strings"

	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// ruleKey names a field by the component of its parent object and its
// name, so a curated rule applies wherever the type is used (never by path).
type ruleKey struct{ Component, Field string }

// curatedRule mirrors one validation of the API server that the OpenAPI
// schema does not describe (spec §4.7).
type curatedRule struct {
	ID       string // the Problem.Rule is "k8s/" + ID
	Upstream string // the validation it mirrors: function and file
	Hint     string // shown in the details pane
	Check    func(c Context, f schema.Field, text string) []Problem
}

// Components and sources of the curated rules.
const (
	core            = "io.k8s.api.core.v1."
	apps            = "io.k8s.api.apps.v1."
	batch           = "io.k8s.api.batch.v1."
	objectMeta      = "io.k8s.apimachinery.pkg.apis.meta.v1.ObjectMeta"
	podSpec         = core + "PodSpec"
	coreValidation  = "k8s.io/kubernetes pkg/apis/core/validation/validation.go"
	appsValidation  = "k8s.io/kubernetes pkg/apis/apps/validation/validation.go"
	batchValidation = "k8s.io/kubernetes pkg/apis/batch/validation/validation.go"
	labelRule       = "a DNS-1123 label: lower case letters, digits and '-', at most 63 characters"
)

// The rules cite the upstream functions as of Kubernetes v1.35.0.
var (
	namespaceRule = curatedRule{
		ID:       "namespace",
		Upstream: "ValidateNamespaceName (NameIsDNSLabel) in ValidateObjectMetaAccessor, k8s.io/apimachinery pkg/api/validation/objectmeta.go",
		Hint:     labelRule,
		Check:    errorWhen(validation.IsDNS1123Label, "namespace"),
	}
	containerNameRule = curatedRule{
		ID:       "container-name",
		Upstream: "validateContainerCommon (ValidateDNS1123Label), " + coreValidation,
		Hint:     labelRule,
		Check:    errorWhen(validation.IsDNS1123Label, "container name"),
	}
	containerPortNameRule = curatedRule{
		ID:       "port-name",
		Upstream: "validateContainerPorts (IsValidPortName), " + coreValidation,
		Hint:     "an IANA service name: at most 15 lower case letters, digits and '-', with a letter",
		Check:    errorWhen(validation.IsValidPortName, "port name"),
	}
	servicePortNameRule = curatedRule{
		ID:       "service-port-name",
		Upstream: "validateServicePort (ValidateDNS1123Label), " + coreValidation,
		Hint:     labelRule,
		Check:    errorWhen(validation.IsDNS1123Label, "port name"),
	}
	portNumberRule = curatedRule{
		ID:       "port-number",
		Upstream: "validateContainerPorts and validateServicePort (IsValidPortNum), " + coreValidation,
		Hint:     "a port number from 1 to 65535",
		Check:    portNumber(false),
	}
	hostPortRule = curatedRule{
		ID:       "host-port",
		Upstream: "validateContainerPorts (IsValidPortNum when not 0), " + coreValidation,
		Hint:     "0 (no host port) or a port number from 1 to 65535",
		Check:    portNumber(true),
	}
	targetPortRule = curatedRule{
		ID:       "target-port",
		Upstream: "ValidatePortNumOrName, " + coreValidation,
		Hint:     "a port number from 1 to 65535 or the name of a container port",
		Check:    targetPort,
	}
	nonNegativeRule = curatedRule{
		ID: "non-negative",
		Upstream: "ValidateNonnegativeField in ValidateDeploymentSpec, ValidateReplicaSetSpec, ValidateStatefulSetSpec, " +
			"ValidateDaemonSetSpec (" + appsValidation + ") and ValidateReplicationControllerSpec (" + coreValidation + ")",
		Hint:  "0 or more",
		Check: nonNegative,
	}
	envNameRule = curatedRule{
		ID:       "env-name",
		Upstream: "ValidateEnv (IsRelaxedEnvVarName, or IsEnvVarName without the RelaxedEnvironmentVariableValidation feature), " + coreValidation,
		Hint:     "printable ASCII without '='; older clusters need letters, digits, '_', '-' and '.', not starting with a digit",
		Check:    envName,
	}
	surgeRule = curatedRule{
		ID:       "int-or-percent",
		Upstream: "ValidateRollingUpdateDeployment (ValidatePositiveIntOrPercent), " + appsValidation,
		Hint:     "an integer of 0 or more, or a percentage such as 25%",
		Check:    intOrPercent(false),
	}
	unavailableRule = curatedRule{
		ID: "int-or-percent",
		Upstream: "ValidatePositiveIntOrPercent and IsNotMoreThan100Percent in ValidateRollingUpdateDeployment, " +
			"ValidateRollingUpdateDaemonSet and validateRollingUpdateStatefulSet, " + appsValidation,
		Hint:  "an integer of 0 or more, or a percentage up to 100%",
		Check: intOrPercent(true),
	}
	objectNameRule = curatedRule{
		ID: "name",
		Upstream: "the name function each kind passes to ValidateObjectMeta (ValidatePodName, ValidateServiceName, " +
			"ValidateStatefulSetName, ...): NameIsDNSSubdomain, NameIsDNSLabel, NameIsDNS1035Label in k8s.io/apimachinery pkg/api/validation/generic.go",
		Hint:  "most kinds need a DNS-1123 subdomain: lower case letters, digits, '-' and '.', at most 253 characters",
		Check: objectName,
	}
)

// curated maps fields to their rule.
var curated = map[ruleKey]curatedRule{
	{objectMeta, "name"}:                                    objectNameRule,
	{objectMeta, "namespace"}:                               namespaceRule,
	{core + "Container", "name"}:                            containerNameRule,
	{core + "EphemeralContainer", "name"}:                   containerNameRule,
	{core + "ContainerPort", "name"}:                        containerPortNameRule,
	{core + "ServicePort", "name"}:                          servicePortNameRule,
	{core + "ContainerPort", "containerPort"}:               portNumberRule,
	{core + "ServicePort", "port"}:                          portNumberRule,
	{core + "ContainerPort", "hostPort"}:                    hostPortRule,
	{core + "ServicePort", "targetPort"}:                    targetPortRule,
	{apps + "DeploymentSpec", "replicas"}:                   nonNegativeRule,
	{apps + "ReplicaSetSpec", "replicas"}:                   nonNegativeRule,
	{apps + "StatefulSetSpec", "replicas"}:                  nonNegativeRule,
	{core + "ReplicationControllerSpec", "replicas"}:        nonNegativeRule,
	{apps + "DeploymentSpec", "minReadySeconds"}:            nonNegativeRule,
	{apps + "ReplicaSetSpec", "minReadySeconds"}:            nonNegativeRule,
	{apps + "StatefulSetSpec", "minReadySeconds"}:           nonNegativeRule,
	{apps + "DaemonSetSpec", "minReadySeconds"}:             nonNegativeRule,
	{core + "ReplicationControllerSpec", "minReadySeconds"}: nonNegativeRule,
	{core + "EnvVar", "name"}:                               envNameRule,
	{apps + "RollingUpdateDeployment", "maxSurge"}:          surgeRule,
	{apps + "RollingUpdateDeployment", "maxUnavailable"}:    unavailableRule,
	// ValidateRollingUpdateDaemonSet limits both fields to 100%
	{apps + "RollingUpdateDaemonSet", "maxSurge"}:                 unavailableRule,
	{apps + "RollingUpdateDaemonSet", "maxUnavailable"}:           unavailableRule,
	{apps + "RollingUpdateStatefulSetStrategy", "maxUnavailable"}: unavailableRule,
}

// uniqueRule is a built-in list whose duplicate keys the API server
// rejects, whatever its list type says.
type uniqueRule struct {
	Keys     []string
	Upstream string
}

// certainUnique are the lists of uniqueRule: containers, init containers
// and volumes by name.
var certainUnique = map[ruleKey]uniqueRule{
	{podSpec, "containers"}:     {[]string{"name"}, "validateContainers (Duplicate name), " + coreValidation},
	{podSpec, "initContainers"}: {[]string{"name"}, "validateInitContainers (Duplicate name), " + coreValidation},
	{podSpec, "volumes"}:        {[]string{"name"}, "ValidateVolumes (Duplicate name), " + coreValidation},
}

// curatedValue is the value rule that runs the curated rule of a field.
func curatedValue(c Context, f schema.Field, text string) []Problem {
	r, ok := curated[ruleKey{f.Owner, f.Name}]
	if !ok {
		return nil
	}
	out := r.Check(c, f, text)
	for i := range out {
		out[i].Rule = "k8s/" + r.ID
	}
	return out
}

// Hint describes the curated rule of a field, "" when it has none.
func Hint(f schema.Field) string { return curated[ruleKey{f.Owner, f.Name}].Hint }

// upstreamMessage shortens an apimachinery message to the part before its
// examples and regular expression.
func upstreamMessage(msgs []string) string {
	m := msgs[0]
	if i := strings.Index(m, " (e.g."); i > 0 {
		m = m[:i]
	}
	return m
}

func problem(sev Severity, format string, args ...any) []Problem {
	return []Problem{{Severity: sev, Message: fmt.Sprintf(format, args...)}}
}

// errorWhen is a rule that fails when check returns messages.
func errorWhen(check func(string) []string, what string) func(Context, schema.Field, string) []Problem {
	return func(_ Context, _ schema.Field, text string) []Problem {
		if msgs := check(text); len(msgs) > 0 {
			return problem(SeverityError, "%q is not a valid %s: %s", text, what, upstreamMessage(msgs))
		}
		return nil
	}
}

func portNumber(zeroOK bool) func(Context, schema.Field, string) []Problem {
	return func(_ Context, _ schema.Field, text string) []Problem {
		v, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil || zeroOK && v == 0 {
			return nil
		}
		if msgs := validation.IsValidPortNum(v); len(msgs) > 0 {
			return problem(SeverityError, "%q is not a valid port number: %s", text, msgs[0])
		}
		return nil
	}
}

func targetPort(c Context, f schema.Field, text string) []Problem {
	if integerText.MatchString(strings.TrimSpace(text)) {
		return portNumber(false)(c, f, text)
	}
	return errorWhen(validation.IsValidPortName, "port name")(c, f, text)
}

func nonNegative(_ Context, _ schema.Field, text string) []Problem {
	if v, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64); err == nil && v < 0 {
		return problem(SeverityError, "%q is below the minimum 0", text)
	}
	return nil
}

func envName(_ Context, _ schema.Field, text string) []Problem {
	if msgs := validation.IsRelaxedEnvVarName(text); len(msgs) > 0 {
		return problem(SeverityError, "%q is not a valid environment variable name: %s", text, upstreamMessage(msgs))
	}
	if msgs := validation.IsEnvVarName(text); len(msgs) > 0 {
		return problem(SeverityWarning, "%q is accepted only by clusters with relaxed environment variable names: %s", text, upstreamMessage(msgs))
	}
	return nil
}

func intOrPercent(max100 bool) func(Context, schema.Field, string) []Problem {
	return func(_ Context, _ schema.Field, text string) []Problem {
		t := strings.TrimSpace(text)
		if integerText.MatchString(t) {
			return nonNegative(Context{}, schema.Field{}, t)
		}
		if msgs := validation.IsValidPercent(t); len(msgs) > 0 {
			return problem(SeverityError, "%q is not an integer or a percentage such as 25%%", text)
		}
		if v, _ := strconv.Atoi(strings.TrimSuffix(t, "%")); max100 && v > 100 {
			return problem(SeverityError, "%q must not be greater than 100%%", text)
		}
		return nil
	}
}
