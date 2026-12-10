package edit

import (
	"bytes"

	"go.yaml.in/yaml/v3"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// SkeletonText is a new object of kind: apiVersion, kind, metadata, spec
// when the schema has one, and every other required object at the root, in
// conventional order. Required scalars and everything inside stay unset,
// so they show up as problems.
func SkeletonText(doc *schema.Document, apiVersion, kind string) (string, error) {
	group, version := SplitAPIVersion(apiVersion)
	root, ok := doc.Lookup(group, version, kind)
	if !ok {
		return "", &BindError{APIVersion: apiVersion, Kind: kind, Reason: "the schema of " + apiVersion + " has no kind " + kind}
	}
	str := func(v string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v} }
	m := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	add := func(k string, v *yaml.Node) { m.Content = append(m.Content, str(k), v) }
	empty := func() *yaml.Node { return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"} }
	if root.NoSchema {
		add("apiVersion", str(apiVersion))
		add("kind", str(kind))
		add("metadata", empty())
	} else {
		for _, c := range doc.ChildrenIn(root, schema.OrderConventional) {
			switch {
			case c.Name == "apiVersion":
				add(c.Name, str(apiVersion))
			case c.Name == "kind":
				add(c.Name, str(kind))
			case c.Name == "metadata", c.Name == "spec" && c.Expandable(),
				c.Required && !c.Array && c.Expandable() && !c.Access.Hidden():
				add(c.Name, empty())
			}
		}
	}
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(m); err != nil {
		return "", err
	}
	_ = enc.Close()
	return b.String(), nil
}

// NewSkeleton is a workspace for a file that does not exist yet, holding
// one skeleton object of kind (SkeletonText). The file is created by the
// first save. Set --relax with Workspace.SetRelax.
func NewSkeleton(path string, doc *schema.Document, apiVersion, kind string) (*Workspace, error) {
	text, err := SkeletonText(doc, apiVersion, kind)
	if err != nil {
		return nil, err
	}
	w, err := ParseWorkspace(path, []byte(text))
	if err != nil {
		return nil, err
	}
	w.file.isNew, w.file.loaded = true, nil
	for _, o := range w.objects {
		blockStyle(o.node) // "metadata: {}" fills in as a block
		if err := o.Bind(doc); err != nil {
			return nil, err
		}
	}
	return w, nil
}

// blockStyle clears the flow style of n and everything below it.
func blockStyle(n *yaml.Node) {
	n.Style &^= yaml.FlowStyle
	for _, c := range n.Content {
		blockStyle(c)
	}
}
