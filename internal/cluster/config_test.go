package cluster

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"k8s.io/client-go/tools/clientcmd"
)

const kubeconfigTmpl = `apiVersion: v1
kind: Config
current-context: %CURRENT%
clusters:
%CLUSTERS%
users:
- name: u
  user:
    token: not-a-real-token
contexts:
%CONTEXTS%
`

func writeKubeconfig(t *testing.T, dir, name, current string, clusters map[string]string, contexts map[string]string) string {
	t.Helper()
	var cl, cx strings.Builder
	for n, server := range clusters {
		cl.WriteString("- name: " + n + "\n  cluster:\n    server: " + server + "\n")
	}
	for n, cluster := range contexts {
		cx.WriteString("- name: " + n + "\n  context:\n    cluster: " + cluster + "\n    user: u\n")
	}
	body := strings.NewReplacer("%CURRENT%", current, "%CLUSTERS%", strings.TrimRight(cl.String(), "\n"),
		"%CONTEXTS%", strings.TrimRight(cx.String(), "\n")).Replace(kubeconfigTmpl)
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func isolate(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("KUBECONFIG", "")
	return home
}

func TestConfigExplicitPathWinsOverEnv(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	explicit := writeKubeconfig(t, dir, "explicit", "one",
		map[string]string{"c1": "https://one.example:6443"}, map[string]string{"one": "c1"})
	other := writeKubeconfig(t, dir, "other", "two",
		map[string]string{"c2": "https://two.example:6443"}, map[string]string{"two": "c2"})
	t.Setenv("KUBECONFIG", other)

	cfg, name, err := Config(explicit, "")
	if err != nil {
		t.Fatal(err)
	}
	if name != "one" || cfg.Host != "https://one.example:6443" {
		t.Errorf("context = %q host = %q", name, cfg.Host)
	}
	if cfg.Timeout != requestTimeout {
		t.Errorf("timeout = %v", cfg.Timeout)
	}
}

func TestConfigEnvPathListAndContextOverride(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	a := writeKubeconfig(t, dir, "a", "one",
		map[string]string{"c1": "https://one.example:6443"}, map[string]string{"one": "c1"})
	b := writeKubeconfig(t, dir, "b", "",
		map[string]string{"c2": "https://two.example:6443"}, map[string]string{"two": "c2"})
	t.Setenv("KUBECONFIG", a+string(os.PathListSeparator)+b)

	cfg, name, err := Config("", "")
	if err != nil || name != "one" || cfg.Host != "https://one.example:6443" {
		t.Fatalf("default = %q %q %v", name, cfg.Host, err)
	}
	cfg, name, err = Config("", "two")
	if err != nil || name != "two" || cfg.Host != "https://two.example:6443" {
		t.Fatalf("override = %q %q %v", name, cfg.Host, err)
	}
}

func TestConfigUsesDefaultKubeconfigFile(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	home := writeKubeconfig(t, dir, "config", "home",
		map[string]string{"c": "https://home.example:6443"}, map[string]string{"home": "c"})

	cfg, name, err := config(&clientcmd.ClientConfigLoadingRules{Precedence: []string{home}}, "")
	if err != nil || name != "home" || cfg.Host != "https://home.example:6443" {
		t.Fatalf("got %q %q %v", name, cfg.Host, err)
	}
}

func TestConfigErrorsAreFriendly(t *testing.T) {
	home := isolate(t)
	dir := t.TempDir()
	good := writeKubeconfig(t, dir, "good", "one",
		map[string]string{"c1": "https://one.example:6443"}, map[string]string{"one": "c1"})

	tests := []struct {
		name       string
		kubeconfig string
		ctx        string
		want       string
	}{
		{"missing explicit file", filepath.Join(home, "nope"), "", "kubeconfig file not found: " + filepath.Join(home, "nope")},
		{"unknown context", good, "nope", `unknown kubeconfig context "nope"`},
		{"no kubeconfig at all", "", "", "no kubeconfig found"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules := &clientcmd.ClientConfigLoadingRules{ExplicitPath: tt.kubeconfig}
			if tt.kubeconfig == "" {
				rules.Precedence = []string{filepath.Join(home, "none")}
			}
			_, _, err := config(rules, tt.ctx)
			if err == nil {
				t.Fatal("expected an error")
			}
			got := Friendly(err).Error()
			if !strings.HasPrefix(got, tt.want) {
				t.Errorf("message = %q, want prefix %q", got, tt.want)
			}
			if strings.Contains(got, "\n") || strings.Contains(got, "not-a-real-token") {
				t.Errorf("message must be one line without credentials: %q", got)
			}
		})
	}
}

func TestCacheDirs(t *testing.T) {
	t.Setenv("KUBECACHEDIR", "/cache")
	disc, http := cacheDirs("https://127.0.0.1:6443")
	if disc != "/cache/discovery/127.0.0.1_6443" || http != "/cache/http" {
		t.Errorf("dirs = %q %q", disc, http)
	}
}
