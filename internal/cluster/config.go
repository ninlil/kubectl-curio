package cluster

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

// requestTimeout bounds every API call; discovery and OpenAPI requests can
// not be cancelled through a context in client-go.
const requestTimeout = 30 * time.Second

// Config resolves the client config the same way kubectl does: an explicit
// kubeconfig path wins, then $KUBECONFIG (which may be a path list), then
// ~/.kube/config. contextName overrides the current context. It returns the
// config and the name of the context in use; credentials stay inside the
// returned config.
func Config(kubeconfig, contextName string) (*rest.Config, string, error) {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	rules.ExplicitPath = kubeconfig
	return config(rules, contextName)
}

func config(rules *clientcmd.ClientConfigLoadingRules, contextName string) (*rest.Config, string, error) {
	overrides := &clientcmd.ConfigOverrides{CurrentContext: contextName}
	cc := clientcmd.NewNonInteractiveDeferredLoadingClientConfig(rules, overrides)

	raw, err := cc.RawConfig()
	if err != nil {
		return nil, "", fmt.Errorf("loading kubeconfig: %w", err)
	}
	name := contextName
	if name == "" {
		name = raw.CurrentContext
	}

	cfg, err := cc.ClientConfig()
	if err != nil {
		return nil, "", fmt.Errorf("building client config: %w", err)
	}
	cfg.Timeout = requestTimeout
	return cfg, name, nil
}

var unsafeFileChars = regexp.MustCompile(`[^(\w/.)]`)

// cacheDirs returns kubectl's discovery and HTTP cache directories for a
// server, so repeat runs share the cache with kubectl (REQ-006).
func cacheDirs(host string) (discovery, http string) {
	parent := os.Getenv("KUBECACHEDIR")
	if parent == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = os.TempDir()
		}
		parent = filepath.Join(home, ".kube", "cache")
	}
	schemeless := strings.Replace(strings.Replace(host, "https://", "", 1), "http://", "", 1)
	safe := unsafeFileChars.ReplaceAllString(schemeless, "_")
	return filepath.Join(parent, "discovery", safe), filepath.Join(parent, "http")
}
