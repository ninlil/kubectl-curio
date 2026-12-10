package edit

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"go.yaml.in/yaml/v3"
)

// slot is a place of the file that holds one object: a document or an item
// of a List. Slots are fixed places; an object is the payload of a slot.
// Everything that is not a payload (separators, comment-only documents,
// the List's own keys) stays where it is when objects move.
type slot struct {
	chunk int
	list  *listDoc
	item  int // position among the items of list
}

// place gives every object the position of its slot.
func (w *Workspace) place() {
	w.jr.objects = len(w.objects)
	count := make(map[*listDoc]int)
	for i, o := range w.objects {
		s := &w.slots[i]
		if s.list != nil {
			s.item = count[s.list]
			count[s.list]++
		}
		o.index, o.list, o.item = s.chunk, s.list, s.item
	}
}

// listObjects are the payloads of the slots of l, in order.
func (w *Workspace) listObjects(l *listDoc) []*Object {
	var out []*Object
	for i, o := range w.objects {
		if w.slots[i].list == l {
			out = append(out, o)
		}
	}
	return out
}

// rendered is the file as it would be saved, with what the save must record.
type rendered struct {
	file    *File
	order   []*Object
	lists   map[*listDoc]listSave
	objects map[*Object]savedObject
}

// listSave is a List document as it was written.
type listSave struct {
	node  *yaml.Node
	items []*Object
	body  string // the written text of the document
}

// savedObject is an object as it was written.
type savedObject struct {
	raw    string
	hasRaw bool
	node   *yaml.Node // the changed object's written text parsed again, else nil
	dirty  bool       // the object was changed
}

// render returns a copy of the file with every object written to its slot:
// unchanged objects as their own text, changed ones encoded. A List
// document is re-encoded when any of its items changed or moved, from the
// original nodes of the items that did not change.
func (w *Workspace) render() rendered {
	f := *w.file
	f.chunks = append([]chunk(nil), w.file.chunks...)
	r := rendered{
		file: &f, order: append([]*Object(nil), w.objects...),
		lists: make(map[*listDoc]listSave), objects: make(map[*Object]savedObject),
	}
	for _, l := range w.lists {
		items := w.listObjects(l)
		if !slices.ContainsFunc(items, (*Object).Dirty) && slices.Equal(items, l.written) {
			continue
		}
		node := copyNode(l.node)
		seq := itemsNode(node)
		seq.Content = nil
		for _, o := range items {
			doc := o.payloadDoc()
			rec := savedObject{dirty: o.Dirty()}
			r.objects[o] = rec
			item := copyNode(doc.Content[0])
			if item.HeadComment == "" {
				item.HeadComment = doc.HeadComment
			}
			seq.Content = append(seq.Content, item)
		}
		// The same items in the same order can be patched; added, removed
		// and moved items encode the List again.
		raw := w.file.Body(l.index)
		if text, ok := patchDocument(raw, l.node, node); ok && slices.Equal(items, l.written) {
			f.setRawBody(l.index, text)
		} else {
			f.SetBody(l.index, encodeNode(node, l.indent))
		}
		r.lists[l] = listSave{node: node, items: items, body: f.Body(l.index)}
	}
	for i, o := range w.objects {
		c := w.slots[i].chunk
		if o.list != nil {
			continue
		}
		rec := savedObject{hasRaw: true}
		switch {
		case o.Dirty():
			rec.dirty = true
			if text, ok := o.patchedText(); ok {
				f.setRawBody(c, text)
			} else {
				f.SetBody(c, o.ed.YAML())
			}
		case o.hasRaw:
			f.setRawBody(c, o.raw)
		default:
			f.SetBody(c, encodeNode(o.node, o.indent))
		}
		rec.raw = f.chunks[c].Body
		r.objects[o] = rec
	}
	return r
}

// payloadDoc is a copy of the object's document as it is now.
func (o *Object) payloadDoc() *yaml.Node {
	if o.Dirty() {
		return copyNode(&o.ed.doc)
	}
	return copyNode(o.node)
}

// Bytes are the file's bytes as they would be saved.
func (w *Workspace) Bytes() []byte { return w.render().file.Bytes() }

// finishSave records what a save wrote.
func (w *Workspace) finishSave(r rendered) {
	for l, ls := range r.lists {
		l.node, l.written = ls.node, ls.items
		parsed := parseDocument(ls.body)
		if parsed == nil {
			continue
		}
		l.node = parsed
		// the positions of the next patch are those of the written text
		if items := (&listDoc{node: parsed}).items(); len(items) == len(ls.items) {
			for i, o := range ls.items {
				if rec := r.objects[o]; rec.dirty {
					rec.node = &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{copyNode(items[i])}}
					r.objects[o] = rec
				}
			}
		}
	}
	for o, rec := range r.objects {
		o.raw, o.hasRaw = rec.raw, rec.hasRaw
		switch {
		case rec.node != nil:
			o.node = rec.node
		case rec.dirty && rec.hasRaw:
			// the positions of the next patch are those of the written text
			if n := parseDocument(rec.raw); n != nil {
				o.node = n
			} else {
				o.raw, o.hasRaw = "", false
				o.node = o.payloadDoc()
			}
		case rec.dirty:
			o.node = o.payloadDoc()
		}
	}
	w.saved = r.order
}

// parseDocument parses the text of one document, nil when it is not YAML.
func parseDocument(text string) *yaml.Node {
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(text), &n); err != nil || n.Kind != yaml.DocumentNode {
		return nil
	}
	return &n
}

var (
	errLastObject = errors.New("a file needs at least one object")
	errNoObject   = errors.New("no such object")
)

// insertSlot adds a slot after slot i. After a List item it is an item of
// the same List, else a new document follows the slot's document.
func (w *Workspace) insertSlot(i int) slot {
	s := w.slots[i]
	if s.list != nil {
		return slot{chunk: s.chunk, list: s.list}
	}
	for j := range w.slots {
		if w.slots[j].chunk > s.chunk {
			w.slots[j].chunk++
		}
	}
	w.file.chunks = slices.Insert(w.file.chunks, s.chunk+1, chunk{Sep: w.file.sepLine()})
	return slot{chunk: s.chunk + 1}
}

func (w *Workspace) insertObject(after int, o *Object) *Object {
	at := after + 1
	s := w.insertSlot(after)
	w.objects = slices.Insert(w.objects, at, o)
	w.slots = slices.Insert(w.slots, at, s)
	w.place()
	switch {
	case o.State() != StateInvalid:
		w.cur = at
	case at <= w.cur:
		w.cur++ // a copy that cannot be opened is not shown
	}
	return o
}

// Add inserts a new object, given as the YAML text of a mapping, after
// object after: as an item of the same List, else as a new document. The
// new object is unbound and becomes the current one.
func (w *Workspace) Add(text string, after int) (*Object, error) {
	if after < 0 || after >= len(w.objects) {
		return nil, errNoObject
	}
	var n yaml.Node
	if err := yaml.Unmarshal([]byte(text), &n); err != nil {
		return nil, fmt.Errorf("the new object is not valid YAML: %w", err)
	}
	if n.Kind != yaml.DocumentNode || len(n.Content) != 1 || n.Content[0].Kind != yaml.MappingNode {
		return nil, errors.New("a new object must be a YAML mapping")
	}
	blockStyle(&n)
	var o *Object
	err := w.recordStructure("add object", func() error {
		o = w.insertObject(after, w.newPayload(&n, w.objects[after]))
		return nil
	})
	return o, err
}

func (w *Workspace) newPayload(doc *yaml.Node, like *Object) *Object {
	o := classify(&Object{file: w.file, node: doc, indent: like.indent, relax: w.relax})
	w.adopt(o)
	return o
}

// Duplicate inserts a copy of object i after it, in the same container. A
// string metadata.name gets "-copy", "-copy2", ... until no object of the
// same kind and namespace has it. Nothing else is cleaned.
func (w *Workspace) Duplicate(i int) (*Object, error) {
	if i < 0 || i >= len(w.objects) {
		return nil, errNoObject
	}
	src := w.objects[i]
	doc := src.payloadDoc()
	if root := doc.Content[0]; root.Kind == yaml.MappingNode {
		w.uniqueName(root, src)
	}
	dup := w.newPayload(doc, src)
	dup.reason = src.reason
	err := w.recordStructure("duplicate object", func() error {
		w.insertObject(i, dup)
		return nil
	})
	return dup, err
}

func (w *Workspace) uniqueName(root *yaml.Node, src *Object) {
	v := mapGet(mapGet(root, "metadata"), "name")
	if v == nil || v.Kind != yaml.ScalarNode || v.ShortTag() != "!!str" {
		return
	}
	taken := make(map[string]bool)
	for _, o := range w.objects {
		if o.Kind() == src.Kind() && o.Namespace() == src.Namespace() {
			taken[o.Name()] = true
		}
	}
	base := v.Value
	for n := 1; ; n++ {
		cand := base + "-copy"
		if n > 1 {
			cand += strconv.Itoa(n)
		}
		if !taken[cand] {
			v.Value = cand
			return
		}
	}
}

// Delete removes object i. The last object cannot be removed.
func (w *Workspace) Delete(i int) error {
	return w.recordStructure("delete object", func() error { return w.deleteObject(i) })
}

func (w *Workspace) deleteObject(i int) error {
	switch {
	case i < 0 || i >= len(w.objects):
		return errNoObject
	case len(w.objects) == 1:
		return errLastObject
	}
	if s := w.slots[i]; s.list == nil {
		for j := range w.slots {
			if w.slots[j].chunk > s.chunk {
				w.slots[j].chunk--
			}
		}
		w.file.chunks = slices.Delete(w.file.chunks, s.chunk, s.chunk+1)
	}
	w.objects = slices.Delete(w.objects, i, i+1)
	w.slots = slices.Delete(w.slots, i, i+1)
	w.place()
	switch {
	case i < w.cur:
		w.cur--
	case i == w.cur:
		w.cur = min(i, len(w.objects)-1)
		if w.objects[w.cur].State() == StateInvalid {
			w.cur = w.FirstOpenable()
		}
	}
	return nil
}

// Move swaps object i with its neighbour d (-1 or 1): the objects change
// slots, everything else stays where it is. It returns the new position.
func (w *Workspace) Move(i, d int) (int, error) {
	j := i + d
	if err := w.recordStructure("move object", func() error { return w.moveObject(i, d) }); err != nil {
		return i, err
	}
	return j, nil
}

func (w *Workspace) moveObject(i, d int) error {
	j := i + d
	switch {
	case i < 0 || i >= len(w.objects):
		return errNoObject
	case d != -1 && d != 1:
		return fmt.Errorf("cannot move an object by %d", d)
	case j < 0:
		return errors.New("already the first object")
	case j >= len(w.objects):
		return errors.New("already the last object")
	}
	w.objects[i], w.objects[j] = w.objects[j], w.objects[i]
	w.place()
	switch w.cur {
	case i:
		w.cur = j
	case j:
		w.cur = i
	}
	return nil
}
