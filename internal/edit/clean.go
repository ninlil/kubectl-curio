package edit

import (
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

// cleanAnnotations are the annotations a live object carries that
// kubectl apply must not take over; add more here.
var cleanAnnotations = []string{
	"kubectl.kubernetes.io/last-applied-configuration",
	"deployment.kubernetes.io/revision",
}

// CleanReport says what cleaning an object for apply removed.
type CleanReport struct {
	Removed []Path
}

// Count is the number of fields removed.
func (r CleanReport) Count() int { return len(r.Removed) }

// Summary is the message of the clean.
func (r CleanReport) Summary() string {
	if r.Count() == 0 {
		return "nothing to clean"
	}
	return "cleaned: removed " + plural(r.Count(), "field", "fields")
}

// CleanForApply removes what the cluster added to a live object and apply
// does not want (RUL-005): the root status and the fields the API server
// writes, in the root and in every ObjectMeta, the annotations of
// cleanAnnotations, and the annotations and pod template metadata a clean
// emptied. The root metadata stays.
func (e *Editor) CleanForApply() CleanReport {
	var rep CleanReport
	e.touch()
	e.clean(e.rootField, e.root, nil, true, &rep)
	return rep
}

// CleanCount is the number of fields CleanForApply would remove; it changes
// nothing.
func (e *Editor) CleanCount() int {
	var rep CleanReport
	e.clean(e.rootField, e.root, nil, false, &rep)
	return rep.Count()
}

// clean walks the mapping n of field f. With apply false it only counts.
func (e *Editor) clean(f schema.Field, n *yaml.Node, p Path, apply bool, rep *CleanReport) {
	if n == nil || n.Kind != yaml.MappingNode || f.Map {
		return
	}
	root := len(p) == 0
	meta := f.Component == schema.ObjectMetaComponent
	for _, c := range e.schema.Children(f) {
		cn := mapGet(n, c.Name)
		cp := p.Key(c.Name)
		switch {
		case cn == nil:
		case (root || meta) && c.Access.Hidden():
			rep.Removed = append(rep.Removed, cp)
			if apply {
				dropKey(n, c.Name)
			}
		case c.Array && c.Base == "object" && cn.Kind == yaml.SequenceNode:
			for i, item := range cn.Content {
				e.clean(elementField(c, i), item, cp.Index(i), apply, rep)
			}
		case !c.Array:
			before := rep.Count()
			e.clean(c, cn, cp, apply, rep)
			// a pod template's metadata that the clean emptied goes too
			if apply && !root && c.Component == schema.ObjectMetaComponent && rep.Count() > before && len(cn.Content) == 0 {
				dropKey(n, c.Name)
			}
		}
	}
	if meta {
		e.cleanAnnotations(n, p, apply, rep)
	}
}

// cleanAnnotations removes the annotations of cleanAnnotations from the
// metadata mapping n, and annotations that are empty after that.
func (e *Editor) cleanAnnotations(n *yaml.Node, p Path, apply bool, rep *CleanReport) {
	an := mapGet(n, "annotations")
	if an == nil || an.Kind != yaml.MappingNode {
		return
	}
	removed := 0
	for _, name := range cleanAnnotations {
		if mapGet(an, name) == nil {
			continue
		}
		removed++
		rep.Removed = append(rep.Removed, p.Key("annotations").Key(name))
		if apply {
			dropKey(an, name)
		}
	}
	if apply && removed > 0 && len(an.Content) == 0 {
		dropKey(n, "annotations")
	}
}

// dropKey removes key and its value from the mapping n.
func dropKey(n *yaml.Node, key string) {
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			n.Content = slices.Delete(n.Content, i, i+2)
			return
		}
	}
}

// Clean removes what apply does not want from the object (RUL-005) as one
// undo step, and says what it did in the notice. It reports false, and
// records nothing, when there was nothing to remove.
func (s *Session) Clean() (CleanReport, bool) {
	if s.fresh || s.active || s.entry.stage != StageNone {
		s.Cancel()
	}
	at := s.Row().Path
	rep := s.ed.CleanForApply()
	s.clearMessages()
	s.notice = rep.Summary()
	if rep.Count() == 0 {
		return rep, false
	}
	s.selectPath(at)
	s.changedAt(s.Row().Path, "clean")
	return rep, true
}

// CleanAll cleans every bound object, each as its own undo step. It returns
// the reports of the objects that changed and the number of objects without
// a usable schema, which are skipped.
func (w *Workspace) CleanAll() (reports []CleanReport, skipped int) {
	for _, o := range w.objects {
		if !o.Bound() {
			skipped++
			continue
		}
		if rep, ok := o.sess.Clean(); ok {
			reports = append(reports, rep)
		}
	}
	return reports, skipped
}

// CleanPreview counts what CleanAll would do: the objects it changes, the
// fields it removes and the objects it skips.
func (w *Workspace) CleanPreview() (objects, fields, skipped int) {
	for _, o := range w.objects {
		if !o.Bound() {
			skipped++
			continue
		}
		if n := o.ed.CleanCount(); n > 0 {
			objects++
			fields += n
		}
	}
	return objects, fields, skipped
}
