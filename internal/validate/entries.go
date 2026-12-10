package validate

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
	"k8s.io/apimachinery/pkg/api/validate/content"
	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// entryRule checks the keys, and optionally the values, of a map field.
type entryRule struct {
	ID       string // "k8s/" + ID + "-key" or "-value"
	Upstream string
	Hint     string
	Key      func(string) []string
	Value    func(string) []string
}

var (
	labelsRule = entryRule{
		ID:       "label",
		Upstream: "ValidateLabels (IsQualifiedName, IsValidLabelValue), k8s.io/apimachinery pkg/apis/meta/v1/validation/validation.go",
		Hint:     "keys: an optional DNS subdomain prefix and '/', then up to 63 letters, digits, '-', '_' and '.'; values: up to 63 of the same, or empty",
		Key:      content.IsLabelKey,
		Value:    content.IsLabelValue,
	}
	annotationsRule = entryRule{
		ID:       "annotation",
		Upstream: "ValidateAnnotations (IsQualifiedName of the lower-cased key), k8s.io/apimachinery pkg/api/validation/objectmeta.go",
		Hint:     "keys: an optional DNS subdomain prefix and '/', then up to 63 letters, digits, '-', '_' and '.'",
		Key:      func(k string) []string { return content.IsLabelKey(strings.ToLower(k)) },
	}
	dataKeyRule = entryRule{
		ID:       "data",
		Upstream: "ValidateConfigMap and ValidateSecret (IsConfigMapKey), " + coreValidation,
		Hint:     "keys: letters, digits, '-', '_' and '.', at most 253 characters",
		Key:      validation.IsConfigMapKey,
	}
)

// curatedEntries maps map fields to their entry rule.
var curatedEntries = map[ruleKey]entryRule{
	{objectMeta, "labels"}:             labelsRule,
	{objectMeta, "annotations"}:        annotationsRule,
	{core + "ConfigMap", "data"}:       dataKeyRule,
	{core + "ConfigMap", "binaryData"}: dataKeyRule,
	{core + "Secret", "data"}:          dataKeyRule,
	{core + "Secret", "stringData"}:    dataKeyRule,
	// selectors are checked with ValidateLabels too
	{labelSelector, "matchLabels"}:     labelsRule,
	{core + "PodSpec", "nodeSelector"}: labelsRule,
	{core + "ServiceSpec", "selector"}: labelsRule,
}

const labelSelector = "io.k8s.apimachinery.pkg.apis.meta.v1.LabelSelector"

// CheckKey checks a new key of the map field f: it cannot be empty, and
// must pass the curated key rule of the map, if any.
// With c.Relax a curated key problem is no error (see Relax).
func CheckKey(c Context, f schema.Field, key string) error {
	if key == "" {
		return errors.New("a key cannot be empty")
	}
	if c.Relax {
		return nil
	}
	for _, p := range CheckEntry(f, key, "") {
		if strings.HasSuffix(p.Rule, "-key") {
			return errors.New(p.Message)
		}
	}
	return nil
}

// CheckEntry checks one entry of the map field f against its curated rule.
func CheckEntry(f schema.Field, key, value string) []Problem {
	r, ok := curatedEntries[ruleKey{f.Owner, f.Name}]
	if !ok {
		return nil
	}
	var out []Problem
	if msgs := r.Key(key); len(msgs) > 0 {
		out = append(out, Problem{
			Severity: SeverityError, Rule: "k8s/" + r.ID + "-key",
			Message: fmt.Sprintf("%q is not a valid %s key: %s", key, r.ID, upstreamMessage(msgs)),
		})
	}
	if r.Value != nil {
		if msgs := r.Value(value); len(msgs) > 0 {
			out = append(out, Problem{
				Severity: SeverityError, Rule: "k8s/" + r.ID + "-value",
				Message: fmt.Sprintf("%q is not a valid %s value: %s", value, r.ID, upstreamMessage(msgs)),
			})
		}
	}
	return out
}

// EntryHint describes the curated entry rule of a map field, "" when none.
func EntryHint(f schema.Field) string { return curatedEntries[ruleKey{f.Owner, f.Name}].Hint }

// entry checks a map entry against the curated entry rules.
func (w *walker) entry(f schema.Field, p pair, path []string) {
	value := ""
	if v := deref(p.val); v != nil && v.Kind == yaml.ScalarNode {
		value = v.Value
	}
	for _, pr := range CheckEntry(f, p.key.Value, value) {
		pr.Path, pr.Line = with(path, p.key.Value), p.key.Line
		w.out = append(w.out, pr)
	}
}

// object is what an object rule sees of an object: its keys and lines.
type object struct {
	ctx     Context
	present map[string]*yaml.Node
	lines   map[string]int
	path    []string
	line    int
}

// text is the scalar text of key, and whether it is set.
func (o object) text(key string) (string, bool) {
	v := deref(o.present[key])
	if v == nil || isNull(v) || v.Kind != yaml.ScalarNode {
		return "", false
	}
	return v.Value, true
}

func (o object) problem(key string, sev Severity, id, msg string) Problem {
	line := o.lines[key]
	if line == 0 {
		line = o.line
	}
	return Problem{Path: with(o.path, key), Line: line, Severity: sev, Rule: "k8s/" + id, Message: msg}
}

// objectRule checks several keys of one object.
type objectRule struct {
	ID       string
	Upstream string
	Check    func(o object) []Problem
}

// objectRules are keyed by component.
var objectRules = map[string][]objectRule{
	objectMeta: {{
		ID:       "object-name",
		Upstream: "kubectl apply needs metadata.name (generateName works with kubectl create only); ValidateObjectMetaAccessor requires one of them, k8s.io/apimachinery pkg/api/validation/objectmeta.go",
		Check:    rootName,
	}},
	apps + "RollingUpdateDeployment": {{
		ID:       "rolling-update",
		Upstream: "ValidateRollingUpdateDeployment (both zero), " + appsValidation,
		Check:    deploymentZeros,
	}},
	apps + "DeploymentSpec":  {selectorTemplateRule},
	apps + "StatefulSetSpec": {selectorTemplateRule},
	apps + "DaemonSetSpec":   {selectorTemplateRule},
	apps + "ReplicaSetSpec":  {selectorTemplateRule},
	batch + "JobSpec":        {selectorTemplateRule},
	apps + "RollingUpdateDaemonSet": {{
		ID:       "rolling-update",
		Upstream: "ValidateRollingUpdateDaemonSet (exactly one non-zero), " + appsValidation,
		Check:    daemonSetZeros,
	}},
}

// objectRules runs the rules that look at several keys of an object.
func (w *walker) objectRules(f schema.Field, kids map[string]schema.Field, present map[string]*yaml.Node, lines map[string]int, path []string, line int) {
	w.unions(f, kids, present, lines, path, line)
	o := object{ctx: w.ctx, present: present, lines: lines, path: path, line: line}
	for _, r := range objectRules[f.Component] {
		w.out = append(w.out, r.Check(o)...)
	}
}

// rootName warns about an object without a name; nested ObjectMeta (pod
// templates) are left alone.
func rootName(o object) []Problem {
	if len(o.path) != 1 || o.path[0] != "metadata" {
		return nil
	}
	if _, ok := o.text("name"); ok {
		return nil
	}
	if _, ok := o.text("generateName"); ok {
		return nil
	}
	return []Problem{o.problem("name", SeverityWarning, "object-name", "the object has no name; kubectl apply needs metadata.name")}
}

// intOrPercentValue is getIntOrPercentValue of the apps validation: the
// number of an integer or a valid percentage, else 0.
func intOrPercentValue(text string) int {
	t := strings.TrimSpace(text)
	if len(validation.IsValidPercent(t)) == 0 {
		t = strings.TrimSuffix(t, "%")
	}
	v, _ := strconv.Atoi(t)
	return v
}

// value is the int-or-percent value of key, or def when it is unset.
func (o object) value(key string, def int) int {
	if t, ok := o.text(key); ok {
		return intOrPercentValue(t)
	}
	return def
}

// deploymentZeros: the defaults are 25%, so only two set zeros fail.
func deploymentZeros(o object) []Problem {
	if o.value("maxSurge", 25) == 0 && o.value("maxUnavailable", 25) == 0 {
		return []Problem{o.problem("maxUnavailable", SeverityError, "rolling-update", "maxUnavailable may not be 0 when maxSurge is 0")}
	}
	return nil
}

// daemonSetZeros: the defaults are maxUnavailable 1 and maxSurge 0.
func daemonSetZeros(o object) []Problem {
	unavailable, surge := o.value("maxUnavailable", 1) != 0, o.value("maxSurge", 0) != 0
	switch {
	case unavailable && surge:
		return []Problem{o.problem("maxSurge", SeverityError, "rolling-update", "maxSurge may not be set when maxUnavailable is not 0")}
	case !unavailable && !surge:
		return []Problem{o.problem("maxUnavailable", SeverityError, "rolling-update", "maxUnavailable may not be 0 when maxSurge is 0")}
	}
	return nil
}

// selectorTemplateRule: the API server rejects a workload whose selector
// does not match the labels of its pod template, also in a file with one
// object (ValidateDeployment and its siblings). Only matchLabels are
// compared; matchExpressions are not evaluated.
var selectorTemplateRule = objectRule{
	ID:       "selector-template",
	Upstream: "ValidatePodTemplateSpecForReplicaSet and the selector checks of ValidateDeploymentSpec, ValidateStatefulSetSpec and ValidateDaemonSetSpec, " + appsValidation + "; ValidateJobSpec, " + batchValidation,
	Check:    selectorTemplate,
}

// child is the value of key in the mapping n, nil when there is none.
func child(n *yaml.Node, key string) *yaml.Node {
	n = deref(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return deref(n.Content[i+1])
		}
	}
	return nil
}

func selectorTemplate(o object) []Problem {
	match := child(o.present["selector"], "matchLabels")
	labels := child(child(o.present["template"], "metadata"), "labels")
	if match == nil || labels == nil || match.Kind != yaml.MappingNode || labels.Kind != yaml.MappingNode {
		return nil
	}
	have := make(map[string]string)
	for i := 0; i+1 < len(labels.Content); i += 2 {
		if v := deref(labels.Content[i+1]); v != nil && v.Kind == yaml.ScalarNode {
			have[labels.Content[i].Value] = v.Value
		}
	}
	type pair struct{ k, v string }
	var want []pair
	for i := 0; i+1 < len(match.Content); i += 2 {
		if v := deref(match.Content[i+1]); v != nil && v.Kind == yaml.ScalarNode {
			want = append(want, pair{match.Content[i].Value, v.Value})
		}
	}
	sort.Slice(want, func(i, j int) bool { return want[i].k < want[j].k })
	for _, p := range want {
		if got, ok := have[p.k]; !ok || got != p.v {
			where := strings.Join(append(append([]string(nil), o.path...), "template", "metadata", "labels"), ".")
			return []Problem{o.problem("selector", SeverityError, "selector-template",
				fmt.Sprintf("selector does not match the pod template labels: %s=%s is not in %s", p.k, p.v, where))}
		}
	}
	return nil
}
