package catalog

import "testing"

func TestMatchesAPIVersion(t *testing.T) {
	apps := Entry{Group: "apps", Version: "v1"}
	core := Entry{Group: "", Version: "v1"}
	crd := Entry{Group: "helm.cattle.io", Version: "v1beta1"}

	tests := []struct {
		name string
		e    Entry
		in   string
		want bool
	}{
		{"group/version", apps, "apps/v1", true},
		{"group/version other version", apps, "apps/v2", false},
		{"group/version other group", apps, "batch/v1", false},
		{"bare version", apps, "v1", true},
		{"bare version core", core, "v1", true},
		{"bare version mismatch", apps, "v2", false},
		{"bare group", apps, "apps", true},
		{"bare group is not the core", core, "apps", false},
		{"group.version", apps, "apps.v1", true},
		{"version.group", apps, "v1.apps", true},
		{"dotted group", crd, "helm.cattle.io", true},
		{"dotted group.version", crd, "helm.cattle.io.v1beta1", true},
		{"dotted version.group", crd, "v1beta1.helm.cattle.io", true},
		{"case", apps, "Apps/V1", true},
		{"spaces", apps, " apps/v1 ", true},
		{"empty never matches a group", core, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.e.MatchesAPIVersion(tt.in); got != tt.want {
				t.Errorf("%+v.MatchesAPIVersion(%q) = %v, want %v", tt.e, tt.in, got, tt.want)
			}
		})
	}
}
