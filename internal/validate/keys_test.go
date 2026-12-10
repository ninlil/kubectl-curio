package validate

import "testing"

func TestCheckKey(t *testing.T) {
	tests := []struct {
		file, gvk, path, key string
		want                 string
	}{
		{coreFile, pod, "metadata.labels", "app.kubernetes.io/name", ""},
		{coreFile, pod, "metadata.labels", "", "a key cannot be empty"},
		{coreFile, pod, "metadata.labels", "bad key!", `"bad key!" is not a valid label key: `},
		{coreFile, pod, "metadata.annotations", "Example.com/Note", ""},
		{coreFile, "/v1/ConfigMap", "data", "app.properties", ""},
		{coreFile, "/v1/ConfigMap", "data", "a b", `"a b" is not a valid data key: `},
		{coreFile, pod, "spec.containers.resources.limits", "any key at all", ""},
		{coreFile, pod, "spec.containers.resources.limits", "", "a key cannot be empty"},
		{appsFile, dep, "spec.selector.matchLabels", "-x", `"-x" is not a valid label key: `},
	}
	for _, tt := range tests {
		f := field(t, tt.file, tt.gvk, tt.path)
		err := CheckKey(Context{}, f, tt.key)
		switch {
		case tt.want == "" && err != nil:
			t.Errorf("%s %q: %v", tt.path, tt.key, err)
		case tt.want != "" && (err == nil || len(err.Error()) < len(tt.want) || err.Error()[:len(tt.want)] != tt.want):
			t.Errorf("%s %q: got %v, want %q…", tt.path, tt.key, err, tt.want)
		}
	}
}
