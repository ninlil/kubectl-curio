package edit

import (
	"bytes"

	"go.yaml.in/yaml/v3"
)

// listDoc is a parsed v1 List document, the shape kubectl get writes for
// several objects. Its items are objects edited in place; the List's own
// keys are never edited.
type listDoc struct {
	file   *File
	index  int        // chunk of the file
	node   *yaml.Node // the document, as loaded
	indent int        // mapping indent detected in the raw text

	written []*Object // the items as last loaded or saved, in order
}

// newListDoc returns the List in n, nil when n is not a v1 List. A List
// without items has none.
func newListDoc(f *File, index int, n *yaml.Node) *listDoc {
	if n.Kind != yaml.DocumentNode || len(n.Content) != 1 || n.Content[0].Kind != yaml.MappingNode {
		return nil
	}
	root := n.Content[0]
	if scalarAt(root, "apiVersion") != "v1" || scalarAt(root, "kind") != "List" {
		return nil
	}
	if items := mapGet(root, "items"); items != nil && items.Kind != yaml.SequenceNode && !isNull(items) {
		return nil
	}
	return &listDoc{file: f, index: index, node: n, indent: detectIndent(f.Body(index))}
}

func (l *listDoc) items() []*yaml.Node {
	if items := mapGet(l.node.Content[0], "items"); items != nil && items.Kind == yaml.SequenceNode {
		return items.Content
	}
	return nil
}

// objects makes one Object of every item. An item gets its own deep copy,
// so editing it leaves the List document as loaded.
func (l *listDoc) objects() []*Object {
	var out []*Object
	for i, item := range l.items() {
		o := classify(&Object{
			file: l.file, index: l.index, indent: l.indent, list: l, item: i,
			node: &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{copyNode(item)}},
		})
		if r := o.root(); r != nil && o.reason == "" && r.Kind == yaml.MappingNode && scalarAt(r, "kind") == "List" {
			o.reason = "a nested List is not supported"
		}
		out = append(out, o)
	}
	l.written = append([]*Object(nil), out...)
	return out
}

// encodeNode returns n as YAML with the given mapping indentation.
func encodeNode(n *yaml.Node, indent int) string {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(indent)
	if err := enc.Encode(n); err != nil {
		return "# error: " + err.Error() + "\n"
	}
	_ = enc.Close()
	return b.String()
}

// itemsNode returns the sequence of the List's items in n, a copy of the
// List document, making it when the List had none.
func itemsNode(n *yaml.Node) *yaml.Node {
	root := n.Content[0]
	items := mapGet(root, "items")
	if items == nil {
		items = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "items"}, items)
	}
	if items.Kind != yaml.SequenceNode {
		*items = yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	}
	return items
}
