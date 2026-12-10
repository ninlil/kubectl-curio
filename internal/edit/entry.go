package edit

import (
	"errors"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/validate"
)

// fieldAt returns the schema field of the value at p: object fields,
// array elements and map values. It changes nothing.
func (e *Editor) fieldAt(p Path) (schema.Field, bool) {
	f := e.rootField
	for _, seg := range p {
		switch i, idx := isIndex(seg); {
		case idx && f.Array:
			f = elementField(f, i)
		case idx:
			return schema.Field{}, false
		case f.Map:
			v, ok := e.schema.MapValue(f)
			if !ok {
				return schema.Field{}, false
			}
			v.Name = seg
			f = v
		default:
			c, ok := e.fieldNamed(f, seg)
			if !ok {
				return schema.Field{}, false
			}
			f = c
		}
	}
	return f, true
}

// mapOf returns the map field that holds the entry at p.
func (e *Editor) mapOf(p Path) (schema.Field, bool) {
	if len(p) == 0 {
		return schema.Field{}, false
	}
	f, ok := e.fieldAt(p[:len(p)-1])
	if !ok || !f.Map {
		return schema.Field{}, false
	}
	return f, true
}

// entryValueErr checks the value of the map entry at p against the curated
// entry rule of its map.
func (e *Editor) entryValueErr(p Path, text string) error {
	mf, ok := e.mapOf(p)
	if !ok {
		return nil
	}
	for _, pr := range e.relaxed(validate.CheckEntry(mf, p[len(p)-1], text)) {
		if strings.HasSuffix(pr.Rule, "-value") && pr.Severity == validate.SeverityError {
			return errors.New(pr.Message)
		}
	}
	return nil
}

// checkKey checks a new key of the map f at mapPath.
func (e *Editor) checkKey(mapPath Path, f schema.Field, key string) error {
	if err := validate.CheckKey(e.Context(mapPath), f, key); err != nil {
		return err
	}
	if mapGet(e.node(mapPath), key) != nil {
		return fmt.Errorf("key %q already exists", key)
	}
	return nil
}

// AddEntry appends key with an empty value to the map f at mapPath,
// creating the map when unset, and returns the entry's path.
func (e *Editor) AddEntry(mapPath Path, f schema.Field, key string) (Path, error) {
	if err := e.checkKey(mapPath, f, key); err != nil {
		return nil, err
	}
	if len(mapPath) == 0 {
		return nil, errors.New("the object is not a map")
	}
	m, _, _, err := e.ensure(mapPath)
	if err != nil {
		return nil, err
	}
	if m.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s is not a map in the file", mapPath.Display())
	}
	e.touch()
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str"})
	e.expanded[mapPath.String()] = true
	return mapPath.Key(key), nil
}

// RenameEntry changes the key of the entry at p of the map f in place:
// its position, value and comments stay.
func (e *Editor) RenameEntry(p Path, f schema.Field, key string) error {
	if len(p) == 0 {
		return errors.New("nothing to rename")
	}
	old := p[len(p)-1]
	if key == old {
		return nil
	}
	mapPath := p[:len(p)-1]
	if err := e.checkKey(mapPath, f, key); err != nil {
		return err
	}
	m := e.node(mapPath)
	if m == nil || m.Kind != yaml.MappingNode {
		return fmt.Errorf("%s is not a map in the file", mapPath.Display())
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if k := m.Content[i]; k.Value == old {
			e.touch()
			k.Value, k.Style, k.Tag = key, 0, "!!str"
			e.moveExpanded(p, mapPath.Key(key))
			return nil
		}
	}
	return fmt.Errorf("no key %q", old)
}

// moveExpanded moves the expansion state of the subtree at from to to.
func (e *Editor) moveExpanded(from, to Path) {
	prefix := from.String()
	moved := make(map[string]bool)
	for k, v := range e.expanded {
		if k == prefix || strings.HasPrefix(k, prefix+".") {
			moved[to.String()+k[len(prefix):]] = v
			delete(e.expanded, k)
		}
	}
	for k, v := range moved {
		e.expanded[k] = v
	}
}

// Stage is the step of a two-step map entry input.
type Stage int

// The stages of adding or renaming a map entry.
const (
	StageNone  Stage = iota
	StageKey         // typing the key
	StageValue       // typing the value of a new entry
)

// entryState is the two-step input of a map entry.
type entryState struct {
	stage   Stage
	rename  bool
	mapPath Path
	mapF    schema.Field
	key     string // the current key of a rename
}

// Stage is the step of the map entry input, StageNone when none.
func (s *Session) Stage() Stage { return s.entry.stage }

// EntryMap is the path of the map whose entry is being added or renamed.
func (s *Session) EntryMap() Path { return s.entry.mapPath }

// Renaming reports that the key step renames an entry.
func (s *Session) Renaming() bool { return s.entry.rename }

// startKey begins the key step for the map at mapPath.
func (s *Session) startKey(mapPath Path, f schema.Field, rename bool, key string) bool {
	if _, ok := s.ed.schema.MapValue(f); !ok {
		s.err = "cannot add entries to " + f.Name
		return false
	}
	s.clearMessages()
	s.entry = entryState{stage: StageKey, rename: rename, mapPath: mapPath, mapF: f, key: key}
	s.active = true
	if !rename && s.ed.node(mapPath) != nil {
		s.ed.SetExpanded(mapPath, true) // the new entry goes below the others
		s.refresh(s.here())
	}
	return true
}

// addEntry starts adding an entry to the map at or above the selected row.
func (s *Session) addEntry(r Row) bool {
	mapPath, f := r.Path, r.Field
	if r.Kind == RowEntry {
		mf, ok := s.ed.mapOf(r.Path)
		if !ok {
			return false
		}
		mapPath, f = r.Path[:len(r.Path)-1], mf
	}
	if r.Locked || r.Access == schema.AccessFixed {
		s.err = r.Name + " is read-only"
		return false
	}
	if v, ok := s.ed.schema.MapValue(f); ok && KindOf(v) == ScalarOther {
		s.err = "the values of " + f.Name + " are not text; edit the map with e"
		return false
	}
	return s.startKey(mapPath, f, false, "")
}

// BeginRename starts renaming the key of the selected map entry.
func (s *Session) BeginRename() bool {
	r := s.Row()
	if r.Kind != RowEntry {
		s.clearMessages()
		s.err = "only map entries can be renamed"
		return false
	}
	if r.Locked {
		s.clearMessages()
		s.err = r.Name + " is read-only"
		return false
	}
	mf, ok := s.ed.mapOf(r.Path)
	if !ok {
		return false
	}
	return s.startKey(r.Path[:len(r.Path)-1], mf, true, r.Name)
}

// CommitKey checks the key typed at the key step. For an add it inserts
// the entry and moves on to the value step; a rename is applied.
func (s *Session) CommitKey(text string) error {
	st := s.entry
	if st.stage != StageKey {
		return errors.New("no key is being entered")
	}
	if st.rename {
		if text == st.key {
			s.endEntry()
			return nil
		}
		p := st.mapPath.Key(st.key)
		if err := s.ed.RenameEntry(p, st.mapF, text); err != nil {
			s.err = err.Error()
			return err
		}
		np := st.mapPath.Key(text)
		s.endEntry()
		s.refresh(np.String())
		s.changedAt(np, "")
		s.warnNotice()
		return nil
	}
	np, err := s.ed.AddEntry(st.mapPath, st.mapF, text)
	if err != nil {
		s.err = err.Error()
		return err
	}
	s.clearMessages()
	s.ed.expandTo(np)
	s.refresh(np.String())
	s.entry.stage = StageValue
	s.active, s.fresh = true, true
	s.warnNotice() // a relaxed key problem
	return nil
}

// CheckKey is the error CommitKey would give for text.
func (s *Session) CheckKey(text string) error {
	st := s.entry
	if st.rename && text == st.key {
		return nil
	}
	return s.ed.checkKey(st.mapPath, st.mapF, text)
}

func (s *Session) endEntry() {
	s.entry = entryState{}
	s.active, s.fresh = false, false
	s.clearMessages()
}

// cancelEntry drops the entry input: nothing at the key step, the new entry
// (and a map it created) at the value step.
func (s *Session) cancelEntry() {
	if s.entry.stage == StageValue {
		mapPath := s.entry.mapPath
		s.ed.restore(s.hist.Current())
		s.entry = entryState{}
		s.active, s.fresh = false, false
		s.selectPath(mapPath)
	}
	s.endEntry()
}
