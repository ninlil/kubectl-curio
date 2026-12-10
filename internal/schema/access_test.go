package schema

import (
	"reflect"
	"testing"
)

func TestAccess(t *testing.T) {
	core := loadDoc(t, "v1.json")
	apps := loadDoc(t, "apps-v1.json")
	helm := loadDoc(t, "crd-helm-cattle-io-v1.json")
	widget := loadDoc(t, "crd-constraints.json")
	tests := []struct {
		doc  *Document
		gvk  string
		path string
		want Access
	}{
		{apps, "apps/v1/Deployment", "status", AccessStatus},
		{apps, "apps/v1/Deployment", "apiVersion", AccessFixed},
		{apps, "apps/v1/Deployment", "kind", AccessFixed},
		{apps, "apps/v1/Deployment", "spec.replicas", AccessSettable},
		{apps, "apps/v1/Deployment", "metadata.name", AccessSettable},
		{apps, "apps/v1/Deployment", "metadata.labels", AccessSettable},
		{apps, "apps/v1/Deployment", "metadata.uid", AccessSystem},
		{apps, "apps/v1/Deployment", "metadata.resourceVersion", AccessSystem},
		{apps, "apps/v1/Deployment", "metadata.managedFields", AccessSystem},
		{apps, "apps/v1/Deployment", "metadata.creationTimestamp", AccessSystem},
		{apps, "apps/v1/Deployment", "metadata.selfLink", AccessSystem},
		{apps, "apps/v1/Deployment", "spec.template.spec.containers.volumeMounts.readOnly", AccessSettable},
		{core, "/v1/Pod", "status", AccessStatus},
		{core, "/v1/Pod", "spec.serviceAccount", AccessDeprecated},
		{core, "/v1/Pod", "spec.volumes.awsElasticBlockStore", AccessDeprecated},
		{core, "/v1/Pod", "spec.volumes.persistentVolumeClaim.readOnly", AccessSettable},
		{core, "/v1/Service", "spec.loadBalancerIP", AccessDeprecated},
		{core, "/v1/Pod", "status.conditions.status", AccessSettable},
		{helm, "helm.cattle.io/v1/HelmChart", "status", AccessStatus},
		{widget, "example.com/v1/Widget", "status", AccessStatus},
	}
	for _, tt := range tests {
		t.Run(tt.gvk+"."+tt.path, func(t *testing.T) {
			if got := fieldAt(t, tt.doc, tt.gvk, tt.path).Access; got != tt.want {
				t.Errorf("Access = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDescriptionClasses(t *testing.T) {
	tests := []struct {
		desc               string
		readOnly, deprecat bool
	}{
		{"Populated by the system. Read-only. More info: x", true, false},
		{"Some text.\n\nPopulated by the system.", true, false},
		{"A value. Read-only.", true, false},
		{"This field is read-only and set by kubelet.", false, false},
		{"readOnly Will force the ReadOnly setting in VolumeMounts.", false, false},
		{"Deprecated: use x instead.", false, true},
		{"Old alias. Deprecated. Use y.", false, true},
		{"Uses the deprecated API.", false, false},
		{"DeprecatedServiceAccount is a deprecated alias.", false, false},
	}
	for _, tt := range tests {
		if got := readOnlyDescription(tt.desc); got != tt.readOnly {
			t.Errorf("readOnlyDescription(%q) = %v", tt.desc, got)
		}
		if got := deprecation(tt.desc) != ""; got != tt.deprecat {
			t.Errorf("deprecation(%q) = %v", tt.desc, got)
		}
	}
}

func TestFacts(t *testing.T) {
	widget := loadDoc(t, "crd-constraints.json")
	apps := loadDoc(t, "apps-v1.json")
	tests := []struct {
		doc       *Document
		gvk, path string
		want      []string
	}{
		{widget, "example.com/v1/Widget", "spec.count", []string{"limits: >= 1, <= 10", "format: int32", "default: 3 (from the schema)"}},
		{widget, "example.com/v1/Widget", "spec.ports", []string{"limits: items >= 1", "items: >= 1, <= 65535"}},
		{widget, "example.com/v1/Widget", "spec.limit", nil},
		{widget, "example.com/v1/Widget", "spec.when", []string{"format: date-time"}},
		{widget, "example.com/v1/Widget", "spec", []string{"rule: self.count <= 5 || self.mode == 'B'", "rule: !has(self.ratio) || self.ratio < 100"}},
		{widget, "example.com/v1/Widget", "spec.size", []string{"rule: self == oldSelf", "immutable after creation"}},
		{apps, "apps/v1/Deployment", "kind", []string{"access: fixed (identifies the schema)"}},
		{apps, "apps/v1/Deployment", "status", []string{"access: status field (written by controllers)"}},
		{apps, "apps/v1/Deployment", "metadata.uid", []string{"access: system field (set by the API server)"}},
		{apps, "apps/v1/Deployment", "metadata.selfLink", []string{"access: system field (set by the API server)"}},
	}
	for _, tt := range tests {
		if got := fieldAt(t, tt.doc, tt.gvk, tt.path).Facts(); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s Facts() = %q, want %q", tt.path, got, tt.want)
		}
	}
}

func TestFactsRuleLimit(t *testing.T) {
	f := Field{Limits: Constraints{CEL: []string{"a", "b", "c", "d", "e", "f", "self ==  oldSelf"}}}
	want := []string{"rule: a", "rule: b", "rule: c", "rule: d", "rule: e", "+2 more", "immutable after creation"}
	if got := f.Facts(); !reflect.DeepEqual(got, want) {
		t.Errorf("Facts() = %q, want %q", got, want)
	}
}
