package validate

import (
	"strings"
	"testing"
)

const valid = Severity(-1) // the value is valid

// valueCase is one value of a curated value rule.
type valueCase struct {
	file, gvk, path string
	ctx             Context
	text            string
	sev             Severity
}

var (
	podName     = Context{RootKind: "Pod", Path: []string{"metadata", "name"}}
	nsName      = Context{RootKind: "Namespace", Path: []string{"metadata", "name"}}
	serviceName = Context{RootKind: "Service", Path: []string{"metadata", "name"}}
	stsName     = Context{RootKind: "StatefulSet", RootGroup: "apps", Path: []string{"metadata", "name"}}
	deployName  = Context{RootKind: "Deployment", RootGroup: "apps", Path: []string{"metadata", "name"}}
	roleName    = Context{RootKind: "Role", RootGroup: "rbac.authorization.k8s.io", Path: []string{"metadata", "name"}}
	widgetName  = Context{RootKind: "Widget", RootGroup: "example.com", Path: []string{"metadata", "name"}}
	template    = Context{RootKind: "Deployment", RootGroup: "apps", Path: []string{"spec", "template", "metadata", "name"}}
)

const (
	pod  = "/v1/Pod"
	svc  = "/v1/Service"
	rc   = "/v1/ReplicationController"
	dep  = "apps/v1/Deployment"
	rs   = "apps/v1/ReplicaSet"
	sts  = "apps/v1/StatefulSet"
	ds   = "apps/v1/DaemonSet"
	wgvk = "example.com/v1/Widget"
)

var curatedCases = []valueCase{
	// TEST-014 metadata.name by kind
	{coreFile, pod, "metadata.name", podName, "web.v1", valid},
	{coreFile, pod, "metadata.name", podName, "Web_1", SeverityError},
	{coreFile, pod, "metadata.name", nsName, "team-a", valid},
	{coreFile, pod, "metadata.name", nsName, "team.a", SeverityError},
	{coreFile, pod, "metadata.name", serviceName, "web", valid},
	{coreFile, pod, "metadata.name", serviceName, "1web", SeverityWarning},
	{coreFile, pod, "metadata.name", serviceName, "web.v1", SeverityError},
	{appsFile, dep, "metadata.name", stsName, "db.v1", SeverityError},
	{appsFile, dep, "metadata.name", deployName, "web.v1", valid},
	{appsFile, dep, "metadata.name", deployName, "Web", SeverityError},
	{appsFile, dep, "metadata.name", roleName, "system:controller", SeverityWarning},
	{crdFile, wgvk, "metadata.name", widgetName, "Web_1", SeverityWarning},
	{appsFile, dep, "metadata.name", Context{}, "Web_1", SeverityWarning},
	{appsFile, dep, "metadata.name", template, "Web_1", valid},
	// TEST-015 metadata.namespace
	{coreFile, pod, "metadata.namespace", Context{}, "team-a", valid},
	{coreFile, pod, "metadata.namespace", Context{}, "Team_A", SeverityError},
	// TEST-018 container names
	{coreFile, pod, "spec.containers.name", Context{}, "web", valid},
	{coreFile, pod, "spec.containers.name", Context{}, "Web_1", SeverityError},
	{coreFile, pod, "spec.initContainers.name", Context{}, "init.1", SeverityError},
	{coreFile, pod, "spec.ephemeralContainers.name", Context{}, "debug", valid},
	{coreFile, pod, "spec.ephemeralContainers.name", Context{}, "Debug", SeverityError},
	// TEST-019 port names
	{coreFile, pod, "spec.containers.ports.name", Context{}, "http", valid},
	{coreFile, pod, "spec.containers.ports.name", Context{}, "http-port-name-too-long", SeverityError},
	{coreFile, pod, "spec.containers.ports.name", Context{}, "8080", SeverityError},
	{coreFile, svc, "spec.ports.name", Context{}, "http-web-server-port", valid},
	{coreFile, svc, "spec.ports.name", Context{}, "Http", SeverityError},
	// TEST-020 port numbers
	{coreFile, pod, "spec.containers.ports.containerPort", Context{}, "80", valid},
	{coreFile, pod, "spec.containers.ports.containerPort", Context{}, "70000", SeverityError},
	{coreFile, pod, "spec.containers.ports.containerPort", Context{}, "0", SeverityError},
	{coreFile, pod, "spec.containers.ports.hostPort", Context{}, "0", valid},
	{coreFile, pod, "spec.containers.ports.hostPort", Context{}, "65536", SeverityError},
	{coreFile, svc, "spec.ports.port", Context{}, "443", valid},
	{coreFile, svc, "spec.ports.port", Context{}, "0", SeverityError},
	{coreFile, svc, "spec.ports.targetPort", Context{}, "8080", valid},
	{coreFile, svc, "spec.ports.targetPort", Context{}, "http", valid},
	{coreFile, svc, "spec.ports.targetPort", Context{}, "70000", SeverityError},
	{coreFile, svc, "spec.ports.targetPort", Context{}, "Bad_Name", SeverityError},
	// TEST-021 replicas and minReadySeconds
	{appsFile, dep, "spec.replicas", Context{}, "0", valid},
	{appsFile, dep, "spec.replicas", Context{}, "-1", SeverityError},
	{appsFile, rs, "spec.replicas", Context{}, "-1", SeverityError},
	{appsFile, sts, "spec.replicas", Context{}, "-1", SeverityError},
	{coreFile, rc, "spec.replicas", Context{}, "-1", SeverityError},
	{appsFile, dep, "spec.minReadySeconds", Context{}, "5", valid},
	{appsFile, dep, "spec.minReadySeconds", Context{}, "-1", SeverityError},
	{appsFile, rs, "spec.minReadySeconds", Context{}, "-1", SeverityError},
	{appsFile, sts, "spec.minReadySeconds", Context{}, "-1", SeverityError},
	{appsFile, ds, "spec.minReadySeconds", Context{}, "-1", SeverityError},
	{coreFile, rc, "spec.minReadySeconds", Context{}, "-1", SeverityError},
	// TEST-022 env var names
	{coreFile, pod, "spec.containers.env.name", Context{}, "MY_VAR.x-1", valid},
	{coreFile, pod, "spec.containers.env.name", Context{}, "1LEADING", SeverityWarning},
	{coreFile, pod, "spec.containers.env.name", Context{}, "A=B", SeverityError},
	// TEST-023 maxSurge and maxUnavailable
	{appsFile, dep, "spec.strategy.rollingUpdate.maxSurge", Context{}, "25%", valid},
	{appsFile, dep, "spec.strategy.rollingUpdate.maxSurge", Context{}, "150%", valid},
	{appsFile, dep, "spec.strategy.rollingUpdate.maxSurge", Context{}, "3", valid},
	{appsFile, dep, "spec.strategy.rollingUpdate.maxSurge", Context{}, "x", SeverityError},
	{appsFile, dep, "spec.strategy.rollingUpdate.maxSurge", Context{}, "-1", SeverityError},
	{appsFile, dep, "spec.strategy.rollingUpdate.maxUnavailable", Context{}, "100%", valid},
	{appsFile, dep, "spec.strategy.rollingUpdate.maxUnavailable", Context{}, "150%", SeverityError},
	{appsFile, ds, "spec.updateStrategy.rollingUpdate.maxSurge", Context{}, "101%", SeverityError},
	{appsFile, ds, "spec.updateStrategy.rollingUpdate.maxUnavailable", Context{}, "10%", valid},
	{appsFile, ds, "spec.updateStrategy.rollingUpdate.maxUnavailable", Context{}, "5.5%", SeverityError},
	{appsFile, sts, "spec.updateStrategy.rollingUpdate.maxUnavailable", Context{}, "101%", SeverityError},
}

// entryCase is one key and value of a curated map entry rule.
type entryCase struct {
	file, gvk, path string
	key, value      string
	rule            string // "" when valid
}

// TEST-016, TEST-017 and TEST-024
var entryCases = []entryCase{
	{coreFile, pod, "metadata.labels", "app.kubernetes.io/name", "web", ""},
	{coreFile, pod, "metadata.labels", "bad key!", "web", "k8s/label-key"},
	{coreFile, pod, "metadata.labels", "app", "-web", "k8s/label-value"},
	{coreFile, pod, "metadata.labels", "app", "", ""},
	{coreFile, pod, "metadata.annotations", "Example.com/Note", "any text at all!", ""},
	{coreFile, pod, "metadata.annotations", "-bad", "x", "k8s/annotation-key"},
	{coreFile, "/v1/ConfigMap", "data", "app.properties", "x", ""},
	{coreFile, "/v1/ConfigMap", "data", "a b", "x", "k8s/data-key"},
	{coreFile, "/v1/ConfigMap", "binaryData", "..", "eA==", "k8s/data-key"},
	{coreFile, "/v1/Secret", "data", "tls.crt", "eA==", ""},
	{coreFile, "/v1/Secret", "data", "a/b", "eA==", "k8s/data-key"},
	{coreFile, "/v1/Secret", "stringData", "a:b", "x", "k8s/data-key"},
	{appsFile, dep, "spec.selector.matchLabels", "app", "web", ""},
	{appsFile, dep, "spec.selector.matchLabels", "bad key!", "web", "k8s/label-key"},
	{appsFile, dep, "spec.selector.matchLabels", "app", "web!", "k8s/label-value"},
	{coreFile, pod, "spec.nodeSelector", "kubernetes.io/os", "linux", ""},
	{coreFile, pod, "spec.nodeSelector", "a b", "linux", "k8s/label-key"},
	{coreFile, pod, "spec.nodeSelector", "kubernetes.io/os", "linux os", "k8s/label-value"},
	{coreFile, "/v1/Service", "spec.selector", "app", "web", ""},
	{coreFile, "/v1/Service", "spec.selector", "/app", "web", "k8s/label-key"},
	{coreFile, "/v1/Service", "spec.selector", "app", "-web", "k8s/label-value"},
}

// docCase is a document that triggers an object-level curated rule.
type docCase struct {
	component, id string // the table entry it covers
	file, text    string
	want          []want
	clean         []string
}

const podSpecText = "apiVersion: v1\nkind: Pod\nmetadata:\n  name: p\nspec:\n"

var docCases = []docCase{
	{objectMeta, "object-name", coreFile, "apiVersion: v1\nkind: Pod\nmetadata:\n  labels: {a: b}\n", []want{
		{"k8s/object-name", "metadata.name", SeverityWarning, 3},
	}, nil},
	{objectMeta, "object-name", coreFile, "apiVersion: v1\nkind: Pod\nmetadata:\n  generateName: p-\n", nil, []string{"metadata"}},
	{objectMeta, "object-name", coreFile, "apiVersion: v1\nkind: Pod\n", []want{
		{"k8s/object-name", "metadata.name", SeverityWarning, 1},
	}, nil},
	{
		apps + "RollingUpdateDeployment", "rolling-update", appsFile,
		"apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: d\nspec:\n  strategy:\n    rollingUpdate:\n      maxSurge: 0%\n      maxUnavailable: 0\n",
		[]want{
			{"k8s/rolling-update", "spec.strategy.rollingUpdate.maxUnavailable", SeverityError, 9},
		},
		nil,
	},
	{
		apps + "RollingUpdateDeployment", "rolling-update", appsFile,
		"apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: d\nspec:\n  strategy:\n    rollingUpdate:\n      maxUnavailable: 0\n", nil,
		[]string{"spec.strategy"},
	},
	{
		apps + "RollingUpdateDaemonSet", "rolling-update", appsFile,
		"apiVersion: apps/v1\nkind: DaemonSet\nmetadata:\n  name: d\nspec:\n  updateStrategy:\n    rollingUpdate:\n      maxSurge: 1\n",
		[]want{
			{"k8s/rolling-update", "spec.updateStrategy.rollingUpdate.maxSurge", SeverityError, 8},
		},
		nil,
	},
	{
		apps + "RollingUpdateDaemonSet", "rolling-update", appsFile,
		"apiVersion: apps/v1\nkind: DaemonSet\nmetadata:\n  name: d\nspec:\n  updateStrategy:\n    rollingUpdate:\n      maxUnavailable: 0\n",
		[]want{
			{"k8s/rolling-update", "spec.updateStrategy.rollingUpdate.maxUnavailable", SeverityError, 8},
		},
		nil,
	},
	{
		apps + "RollingUpdateDaemonSet", "rolling-update", appsFile,
		"apiVersion: apps/v1\nkind: DaemonSet\nmetadata:\n  name: d\nspec:\n  updateStrategy:\n    rollingUpdate:\n      maxSurge: 1\n      maxUnavailable: 0\n", nil,
		[]string{"spec.updateStrategy"},
	},
	{apps + "DeploymentSpec", "selector-template", appsFile, selectorText("Deployment", "app: web", "app: other"), []want{
		{"k8s/selector-template", "spec.selector", SeverityError, 6},
	}, nil},
	{apps + "StatefulSetSpec", "selector-template", appsFile, selectorText("StatefulSet", "app: web", "app: other"), []want{
		{"k8s/selector-template", "spec.selector", SeverityError, 6},
	}, nil},
	{apps + "DaemonSetSpec", "selector-template", appsFile, selectorText("DaemonSet", "app: web", "app: other"), []want{
		{"k8s/selector-template", "spec.selector", SeverityError, 6},
	}, nil},
	{apps + "ReplicaSetSpec", "selector-template", appsFile, selectorText("ReplicaSet", "app: web", "app: other"), []want{
		{"k8s/selector-template", "spec.selector", SeverityError, 6},
	}, nil},
	{batch + "JobSpec", "selector-template", batchFile, selectorText("Job", "app: web", "app: other"), []want{
		{"k8s/selector-template", "spec.selector", SeverityError, 7},
	}, nil},
	// a pair of several that is missing, and the same key with another value
	{apps + "DeploymentSpec", "selector-template", appsFile, selectorText("Deployment", "app: web\n      tier: fe", "app: web"), []want{
		{"k8s/selector-template", "spec.selector", SeverityError, 6},
	}, nil},
	{apps + "DeploymentSpec", "selector-template", appsFile, selectorText("Deployment", "app: web", "app: web\n        tier: fe"), nil, []string{"spec.selector"}},
	// matchExpressions are not evaluated, and absent selectors or labels are left to the required rules
	{
		apps + "DeploymentSpec", "selector-template", appsFile,
		"apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: d\nspec:\n  selector:\n    matchExpressions:\n    - {key: app, operator: Exists}\n  template:\n    metadata:\n      labels:\n        app: x\n", nil,
		[]string{"spec.selector"},
	},
	{
		apps + "DeploymentSpec", "selector-template", appsFile,
		"apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: d\nspec:\n  selector:\n    matchLabels:\n      app: web\n", nil,
		[]string{"spec.selector"},
	},
	{podSpec, "containers", coreFile, podSpecText + "  containers:\n  - name: a\n  - name: a\n", []want{
		{"list-map", "spec.containers.[1]", SeverityError, 8},
	}, nil},
	{podSpec, "initContainers", coreFile, podSpecText + "  containers:\n  - name: a\n  initContainers:\n  - name: i\n  - name: i\n", []want{
		{"list-map", "spec.initContainers.[1]", SeverityError, 10},
	}, nil},
	{podSpec, "volumes", coreFile, podSpecText + "  containers:\n  - name: a\n  volumes:\n  - name: v\n  - name: v\n", []want{
		{"list-map", "spec.volumes.[1]", SeverityError, 10},
	}, nil},
}

func curatedProblems(ps []Problem) []Problem {
	var out []Problem
	for _, p := range ps {
		if strings.HasPrefix(p.Rule, "k8s/") {
			out = append(out, p)
		}
	}
	return out
}

func TestCuratedValues(t *testing.T) {
	for _, tt := range curatedCases {
		f := field(t, tt.file, tt.gvk, tt.path)
		ps := curatedProblems(CheckIn(tt.ctx, f, tt.text))
		switch {
		case tt.sev == valid && len(ps) > 0:
			t.Errorf("%s %s %q: unexpected%s", tt.gvk, tt.path, tt.text, dump(ps))
		case tt.sev != valid && (len(ps) != 1 || ps[0].Severity != tt.sev):
			t.Errorf("%s %s %q: want one %s, got%s", tt.gvk, tt.path, tt.text, tt.sev, dump(ps))
		}
	}
}

func TestCuratedEntries(t *testing.T) {
	for _, tt := range entryCases {
		f := field(t, tt.file, tt.gvk, tt.path)
		ps := CheckEntry(f, tt.key, tt.value)
		switch {
		case tt.rule == "" && len(ps) > 0:
			t.Errorf("%s %q=%q: unexpected%s", tt.path, tt.key, tt.value, dump(ps))
		case tt.rule != "" && (len(ps) != 1 || ps[0].Rule != tt.rule || ps[0].Severity != SeverityError):
			t.Errorf("%s %q=%q: want %s, got%s", tt.path, tt.key, tt.value, tt.rule, dump(ps))
		}
	}
	// the walker reports entries at the key's path and line
	ps := checkText(t, coreFile, "apiVersion: v1\nkind: Secret\nmetadata:\n  name: s\ndata:\n  ok: eA==\n  a b: '!!'\n")
	expect(t, ps,
		want{"k8s/data-key", "data.a b", SeverityError, 7},
		want{"value", "data.a b", SeverityError, 7}, // E1's byte format: not base64
	)
}

func TestCuratedObjects(t *testing.T) {
	for _, tt := range docCases {
		ps := checkText(t, tt.file, tt.text)
		expect(t, ps, tt.want...)
		none(t, ps, tt.clean...)
	}
}

func TestJobSelectorTemplate(t *testing.T) {
	mismatch := selectorText("Job", "app: web", "app: other")
	tests := []struct {
		name, text string
		mismatch   bool
	}{
		{"matching", selectorText("Job", "app: web", "app: web\n        tier: fe"), false},
		{"different value", mismatch, true},
		{"generated selector", strings.Replace(mismatch, "manualSelector: true", "manualSelector: false", 1), true},
		{"partial match", selectorText("Job", "app: web\n      tier: fe", "app: web"), true},
		{"missing key", selectorText("Job", "app: web", "tier: fe"), true},
		{"matchExpressions only", strings.Replace(mismatch, "    matchLabels:\n      app: web", "    matchExpressions:\n    - {key: app, operator: Exists}", 1), false},
		{"absent selector", strings.Replace(mismatch, "  selector:\n    matchLabels:\n      app: web\n", "", 1), false},
		{"absent labels", strings.Replace(mismatch, "    metadata:\n      labels:\n        app: other\n", "", 1), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ps := checkText(t, batchFile, tt.text)
			problems := find(ps, "k8s/selector-template", "spec.selector")
			if !tt.mismatch {
				if len(problems) != 0 {
					t.Errorf("unexpected selector problems:%s", dump(problems))
				}
				return
			}
			expect(t, ps, want{"k8s/selector-template", "spec.selector", SeverityError, 7})
			relaxed := Relax(ps)
			expect(t, relaxed, want{"k8s/selector-template", "spec.selector", SeverityWarning, 7})
			if got := find(relaxed, "k8s/selector-template", "spec.selector"); len(got) != 1 || !got[0].Relaxed {
				t.Error("relaxed selector problem was not marked relaxed")
			}
		})
	}
}

// TestCuratedByComponent: a rule is keyed by type and field, so it fires
// on every path that uses the type (TEST-025).
func TestCuratedByComponent(t *testing.T) {
	const ports = "    ports:\n    - containerPort: 70000\n"
	ps := checkText(t, coreFile, podSpecText+"  containers:\n  - name: a\n"+ports+"  initContainers:\n  - name: i\n"+ports)
	expect(t, ps,
		want{"k8s/port-number", "spec.containers.[0].ports.[0].containerPort", SeverityError, 9},
		want{"k8s/port-number", "spec.initContainers.[0].ports.[0].containerPort", SeverityError, 13},
	)
	ps = checkText(t, appsFile, "apiVersion: apps/v1\nkind: DaemonSet\nmetadata:\n  name: d\nspec:\n  template:\n    metadata:\n      name: Not_Checked\n      labels: {'bad key!': x}\n    spec:\n      containers:\n      - name: a\n        ports:\n        - containerPort: 70000\n")
	expect(t, ps,
		want{"k8s/port-number", "spec.template.spec.containers.[0].ports.[0].containerPort", SeverityError, 14},
		want{"k8s/label-key", "spec.template.metadata.labels.bad key!", SeverityError, 9},
	)
	none(t, ps, "spec.template.metadata.name")
}

// TestCuratedAtCommit: the value rules also run when a value is committed
// (TEST-026).
func TestCuratedAtCommit(t *testing.T) {
	f := field(t, coreFile, pod, "spec.containers.ports.containerPort")
	if err := CheckValue(f, "70000"); err == nil || !strings.Contains(err.Error(), "not a valid port number") {
		t.Errorf("CheckValue = %v", err)
	}
	env := field(t, coreFile, pod, "spec.containers.env.name")
	if err := CheckValue(env, "1LEADING"); err != nil {
		t.Errorf("a warning blocks the commit: %v", err)
	}
	if ps := Check(env, "1LEADING"); len(ps) != 1 || ps[0].Rule != "k8s/env-name" || ps[0].Severity != SeverityWarning {
		t.Errorf("Check = %s", dump(ps))
	}
	if h := Hint(f); h == "" {
		t.Error("no hint for containerPort")
	}
	if h := EntryHint(field(t, coreFile, pod, "metadata.labels")); h == "" {
		t.Error("no hint for labels")
	}
}

// TestCuratedGuard fails when a table entry has no upstream reference or
// no test case (RUL-004).
func TestCuratedGuard(t *testing.T) {
	covered := make(map[ruleKey]bool)
	for _, c := range curatedCases {
		f := field(t, c.file, c.gvk, c.path)
		covered[ruleKey{f.Owner, f.Name}] = true
	}
	for k, r := range curated {
		if r.Upstream == "" || r.ID == "" || r.Hint == "" || r.Check == nil {
			t.Errorf("curated %v: incomplete entry", k)
		}
		if !covered[k] {
			t.Errorf("curated %v: no case in curatedCases", k)
		}
	}

	covered = make(map[ruleKey]bool)
	for _, c := range entryCases {
		f := field(t, c.file, c.gvk, c.path)
		covered[ruleKey{f.Owner, f.Name}] = true
	}
	for k, r := range curatedEntries {
		if r.Upstream == "" || r.ID == "" || r.Key == nil {
			t.Errorf("entry %v: incomplete entry", k)
		}
		if !covered[k] {
			t.Errorf("entry %v: no case in entryCases", k)
		}
	}

	docs := make(map[ruleKey]bool)
	for _, c := range docCases {
		docs[ruleKey{c.component, c.id}] = true
	}
	for comp, rules := range objectRules {
		for _, r := range rules {
			if r.Upstream == "" || r.ID == "" || r.Check == nil {
				t.Errorf("object rule %s %s: incomplete entry", comp, r.ID)
			}
			if !docs[ruleKey{comp, r.ID}] {
				t.Errorf("object rule %s %s: no case in docCases", comp, r.ID)
			}
		}
	}
	for k, r := range certainUnique {
		if r.Upstream == "" || len(r.Keys) == 0 {
			t.Errorf("unique list %v: incomplete entry", k)
		}
		if !docs[ruleKey{k.Component, k.Field}] {
			t.Errorf("unique list %v: no case in docCases", k)
		}
	}
}

// selectorText is a workload whose selector has the matchLabels sel and
// whose pod template has the labels tmpl, both as YAML at the right indent.
func selectorText(kind, sel, tmpl string) string {
	apiVersion, manual := "apps/v1", ""
	if kind == "Job" {
		apiVersion, manual = "batch/v1", "  manualSelector: true\n"
	}
	return "apiVersion: " + apiVersion + "\nkind: " + kind + "\nmetadata:\n  name: d\nspec:\n" + manual + "  selector:\n    matchLabels:\n      " + sel +
		"\n  template:\n    metadata:\n      labels:\n        " + tmpl + "\n"
}
