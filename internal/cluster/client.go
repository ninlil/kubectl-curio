package cluster

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/discovery"
	"k8s.io/client-go/discovery/cached/disk"
	"k8s.io/client-go/openapi"
	"k8s.io/client-go/rest"
)

// discoveryTTL matches kubectl's discovery cache lifetime.
const discoveryTTL = 6 * time.Hour

// Client is the Source backed by a real cluster. It is read-only: it only
// issues GET requests for discovery and OpenAPI documents.
type Client struct {
	contextName string
	disc        discovery.CachedDiscoveryInterface

	mu    sync.Mutex
	paths map[string]openapi.GroupVersion
}

var _ Source = (*Client)(nil)

// New connects like kubectl: see Config for how the kubeconfig is resolved.
func New(kubeconfig, contextName string) (*Client, error) {
	cfg, name, err := Config(kubeconfig, contextName)
	if err != nil {
		return nil, err
	}
	return newClient(cfg, name)
}

func newClient(cfg *rest.Config, contextName string) (*Client, error) {
	discDir, httpDir := cacheDirs(cfg.Host)
	disc, err := disk.NewCachedDiscoveryClientForConfig(cfg, discDir, httpDir, discoveryTTL)
	if err != nil {
		return nil, fmt.Errorf("creating discovery client: %w", err)
	}
	return &Client{contextName: contextName, disc: disc}, nil
}

// Context returns the name of the kubeconfig context in use.
func (c *Client) Context() string { return c.contextName }

// Discover lists the groups and resources of the cluster. Group-versions that
// fail (an aggregated API that is down, forbidden access) are returned as
// failures and do not fail the call.
func (c *Client) Discover(ctx context.Context) (Discovery, []GroupFailure, error) {
	type result struct {
		groups    []*metav1.APIGroup
		resources []*metav1.APIResourceList
	}
	res, err := call(ctx, func() (result, error) {
		g, r, err := c.disc.ServerGroupsAndResources()
		return result{g, r}, err
	})

	var failures []GroupFailure
	if err != nil {
		var failed *discovery.ErrGroupDiscoveryFailed
		if !errors.As(err, &failed) {
			return Discovery{}, nil, fmt.Errorf("discovering resources: %w", err)
		}
		for gv, gerr := range failed.Groups {
			failures = append(failures, GroupFailure{GroupVersion: gv.String(), Reason: gerr.Error()})
		}
	}
	return convertDiscovery(res.groups, res.resources), failures, nil
}

func convertDiscovery(groups []*metav1.APIGroup, lists []*metav1.APIResourceList) Discovery {
	var d Discovery
	for _, g := range groups {
		ag := APIGroup{Name: g.Name, PreferredVersion: g.PreferredVersion.Version}
		for _, v := range g.Versions {
			ag.Versions = append(ag.Versions, v.Version)
		}
		d.Groups = append(d.Groups, ag)
	}
	for _, l := range lists {
		group, version := splitGroupVersion(l.GroupVersion)
		for _, r := range l.APIResources {
			d.Resources = append(d.Resources, APIResource{
				Group:        group,
				Version:      version,
				Name:         r.Name,
				SingularName: r.SingularName,
				Kind:         r.Kind,
				ShortNames:   r.ShortNames,
				Namespaced:   r.Namespaced,
			})
		}
	}
	return d
}

func splitGroupVersion(gv string) (group, version string) {
	if group, version, ok := strings.Cut(gv, "/"); ok {
		return group, version
	}
	return "", gv
}

// OpenAPI fetches the OpenAPI v3 document of one group-version.
func (c *Client) OpenAPI(ctx context.Context, groupVersion string) ([]byte, error) {
	paths, err := c.openAPIPaths(ctx)
	if err != nil {
		return nil, err
	}
	key := "apis/" + groupVersion
	if !strings.Contains(groupVersion, "/") {
		key = "api/" + groupVersion
	}
	gv, ok := paths[key]
	if !ok {
		return nil, &notServedError{fmt.Sprintf("no OpenAPI v3 document for %q", groupVersion)}
	}
	data, err := call(ctx, func() ([]byte, error) { return gv.Schema("application/json") })
	if err != nil {
		return nil, fmt.Errorf("fetching OpenAPI document of %q: %w", groupVersion, err)
	}
	return data, nil
}

func (c *Client) openAPIPaths(ctx context.Context) (map[string]openapi.GroupVersion, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.paths != nil {
		return c.paths, nil
	}
	paths, err := call(ctx, func() (map[string]openapi.GroupVersion, error) {
		return c.disc.OpenAPIV3().Paths()
	})
	if err != nil {
		return nil, fmt.Errorf("listing OpenAPI v3 documents: %w", err)
	}
	c.paths = paths
	return paths, nil
}

// call runs f and returns early when ctx ends. client-go discovery calls take
// no context, so the goroutine finishes on its own after the request timeout.
func call[T any](ctx context.Context, f func() (T, error)) (T, error) {
	type result struct {
		v   T
		err error
	}
	ch := make(chan result, 1)
	go func() {
		v, err := f()
		ch <- result{v, err}
	}()
	select {
	case r := <-ch:
		return r.v, r.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}
