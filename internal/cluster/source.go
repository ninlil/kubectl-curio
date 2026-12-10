// Package cluster hides Kubernetes access behind a small interface so the
// rest of the program (and its tests) never touch client-go directly.
package cluster

import "context"

// APIResource is one served resource of a group-version as reported by
// discovery. Subresources have a "/" in Name and are filtered by callers.
type APIResource struct {
	Group        string
	Version      string
	Name         string // plural
	SingularName string
	Kind         string
	ShortNames   []string
	Namespaced   bool
}

// APIGroup is an API group with its served versions. The core group has an
// empty Name.
type APIGroup struct {
	Name             string
	PreferredVersion string
	Versions         []string
}

// Discovery is the result of resource discovery.
type Discovery struct {
	Groups    []APIGroup
	Resources []APIResource
}

// GroupFailure reports a group-version whose discovery failed, for example an
// aggregated API that is down (REQ-007).
type GroupFailure struct {
	GroupVersion string `json:"groupVersion"`
	Reason       string
}

// Source provides everything the program reads from a cluster. Discover
// returns partial results together with the failed group-versions; a non-nil
// error means nothing could be discovered.
type Source interface {
	Discover(ctx context.Context) (Discovery, []GroupFailure, error)
	// OpenAPI returns the OpenAPI v3 document of a group-version such as
	// "apps/v1" or, for the core group, "v1".
	OpenAPI(ctx context.Context, groupVersion string) ([]byte, error)
	// Context is the name of the cluster context in use, for display.
	Context() string
}
