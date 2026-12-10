package edit

import "slices"

// journal is the undo stack of the whole file: every change of an object
// that is not merged into the previous step, and every structure operation
// (add, delete, duplicate, move), in the order they were made. Undo and
// redo follow that order, whichever object a step belongs to. The objects
// keep their own histories, so Session.Undo works alone as well.
type journal struct {
	entries []journalEntry
	pos     int // entries[:pos] are done, the rest can be redone
	limit   int // per object, see historyLimit
	objects int // the number of objects in the file, set by Workspace.place
	note    string
}

type journalEntry struct {
	obj    *Object // a change inside obj, or
	before *layout // a structure operation, with the layout around it
	after  *layout
	label  string
}

// layout is the arrangement of the file's objects: which objects there are,
// in which slots, and the document chunks around them.
type layout struct {
	objects []*Object
	slots   []slot
	chunks  []chunk
	cur     int
}

func (j *journal) push(e journalEntry) {
	j.entries = append(j.entries[:j.pos], e)
	if limit := j.limit * max(j.objects, 1); len(j.entries) > limit {
		j.entries = j.entries[len(j.entries)-limit:]
	}
	j.pos = len(j.entries)
}

// change records a change inside o; a merged step is part of an earlier entry.
func (j *journal) change(o *Object, merged bool) {
	if !merged {
		j.push(journalEntry{obj: o})
	}
}

func (w *Workspace) layout() *layout {
	return &layout{
		objects: slices.Clone(w.objects), slots: slices.Clone(w.slots),
		chunks: slices.Clone(w.file.chunks), cur: w.cur,
	}
}

func (w *Workspace) setLayout(l *layout) {
	w.objects, w.slots = slices.Clone(l.objects), slices.Clone(l.slots)
	w.file.chunks = slices.Clone(l.chunks)
	w.place()
	w.cur = min(l.cur, len(w.objects)-1)
}

// recordStructure runs a structure operation and journals it when it
// worked.
func (w *Workspace) recordStructure(label string, op func() error) error {
	before := w.layout()
	if err := op(); err != nil {
		return err
	}
	w.jr.push(journalEntry{before: before, after: w.layout(), label: label})
	return nil
}

// adopt connects an object to the workspace's journal.
func (w *Workspace) adopt(o *Object) {
	o.jr = w.jr
}

// Undo undoes the last change anywhere in the file, in file time order, and
// returns the object that now holds the cursor of the change. A new element
// that is not kept yet is dropped first, as Session.Undo does. Steps whose
// object history was trimmed away are skipped.
func (w *Workspace) Undo() (*Object, bool) {
	w.jr.note = ""
	if cur := w.Current(); cur.sess != nil && cur.sess.freshElem != nil {
		cur.sess.Undo()
		return cur, true
	}
	j := w.jr
	for j.pos > 0 {
		j.pos--
		e := j.entries[j.pos]
		if e.before != nil {
			w.setLayout(e.before)
			j.note = "undid " + e.label
			return w.Current(), true
		}
		if e.obj.sess != nil && e.obj.sess.Undo() {
			w.selectObject(e.obj)
			return e.obj, true
		}
	}
	return nil, false
}

// Redo applies the last undone change again.
func (w *Workspace) Redo() (*Object, bool) {
	w.jr.note = ""
	j := w.jr
	for j.pos < len(j.entries) {
		e := j.entries[j.pos]
		j.pos++
		if e.before != nil {
			w.setLayout(e.after)
			j.note = "redid " + e.label
			return w.Current(), true
		}
		if e.obj.sess != nil && e.obj.sess.Redo() {
			w.selectObject(e.obj)
			return e.obj, true
		}
	}
	return nil, false
}

// UndoNote says what the last Undo or Redo did when it was a structure
// operation ("undid delete object"), else "".
func (w *Workspace) UndoNote() string { return w.jr.note }

func (w *Workspace) selectObject(o *Object) {
	if i := slices.Index(w.objects, o); i >= 0 {
		w.cur = i
	}
}
