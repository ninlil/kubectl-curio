package tui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/ninlil/kubectl-curio/internal/edit"
)

// editAct is one browse-mode action of the edit screen. Keys and the
// command palette both run actions through doAct, so they cannot drift.
type editAct int

const (
	actNone editAct = iota
	actUp
	actDown
	actPageUp
	actPageDown
	actTop
	actBottom
	actCollapse
	actExpand
	actParent
	actExpandAll
	actNext
	actPrev
	actEnter
	actSpace
	actInc
	actDec
	actTrue
	actFalse
	actAdd
	actDelete
	actMoveUp
	actMoveDown
	actExternal
	actUndo
	actRedo
	actSave
	actReload
	actHidden
	actTypes
	actUnset
	actOrder
	actNormalize
	actNormalizeAll
	actYAML
	actDetails
	actScrollUp
	actScrollDown
	actCopy
	actPasteAfter
	actPasteBefore
	actFind
	actFindNext
	actFindPrev
	actPalette
	actProblems
	actNextProblem
	actPrevProblem
	actMouse
	actNextObject
	actPrevObject
	actHelp
	actBack
	actQuit
	actView
	actDiff
	actRevert
	// actions without a key, run from the command palette
	actSaveAs
	actInsertDefault
	actDuplicate
	actRename
	actObjects
	actNewObject
	actDupObject
	actDelObject
	actObjUp
	actObjDown
	actClean
	actCleanAll
	actDecode
)

// actKey pairs an action with the binding that runs it.
type actKey struct {
	act  editAct
	bind func(k *editKeyMap) *key.Binding
}

// actKeys are the keyed actions in the order keys are matched.
var actKeys = []actKey{
	{actQuit, func(k *editKeyMap) *key.Binding { return &k.Quit }},
	{actHelp, func(k *editKeyMap) *key.Binding { return &k.Help }},
	{actDetails, func(k *editKeyMap) *key.Binding { return &k.Details }},
	{actCopy, func(k *editKeyMap) *key.Binding { return &k.Copy }},
	{actYAML, func(k *editKeyMap) *key.Binding { return &k.YAML }},
	{actProblems, func(k *editKeyMap) *key.Binding { return &k.Problems }},
	{actNextProblem, func(k *editKeyMap) *key.Binding { return &k.NextProblem }},
	{actPrevProblem, func(k *editKeyMap) *key.Binding { return &k.PrevProblem }},
	{actScrollDown, func(k *editKeyMap) *key.Binding { return &k.ScrollDown }},
	{actScrollUp, func(k *editKeyMap) *key.Binding { return &k.ScrollUp }},
	{actSave, func(k *editKeyMap) *key.Binding { return &k.Save }},
	{actReload, func(k *editKeyMap) *key.Binding { return &k.Reload }},
	{actMouse, func(k *editKeyMap) *key.Binding { return &k.Mouse }},
	{actNextObject, func(k *editKeyMap) *key.Binding { return &k.NextObject }},
	{actPrevObject, func(k *editKeyMap) *key.Binding { return &k.PrevObject }},
	{actOrder, func(k *editKeyMap) *key.Binding { return &k.Order }},
	{actNormalize, func(k *editKeyMap) *key.Binding { return &k.Normalize }},
	{actNormalizeAll, func(k *editKeyMap) *key.Binding { return &k.NormalizeAll }},
	{actHidden, func(k *editKeyMap) *key.Binding { return &k.Hidden }},
	{actView, func(k *editKeyMap) *key.Binding { return &k.View }},
	{actDiff, func(k *editKeyMap) *key.Binding { return &k.Diff }},
	{actRevert, func(k *editKeyMap) *key.Binding { return &k.RevertField }},
	{actTypes, func(k *editKeyMap) *key.Binding { return &k.Types }},
	{actUnset, func(k *editKeyMap) *key.Binding { return &k.Unset }},
	{actUndo, func(k *editKeyMap) *key.Binding { return &k.Undo }},
	{actRedo, func(k *editKeyMap) *key.Binding { return &k.Redo }},
	{actMoveUp, func(k *editKeyMap) *key.Binding { return &k.MoveUp }},
	{actMoveDown, func(k *editKeyMap) *key.Binding { return &k.MoveDown }},
	{actUp, func(k *editKeyMap) *key.Binding { return &k.Up }},
	{actDown, func(k *editKeyMap) *key.Binding { return &k.Down }},
	{actPageUp, func(k *editKeyMap) *key.Binding { return &k.PageUp }},
	{actPageDown, func(k *editKeyMap) *key.Binding { return &k.PageDown }},
	{actTop, func(k *editKeyMap) *key.Binding { return &k.Top }},
	{actBottom, func(k *editKeyMap) *key.Binding { return &k.Bottom }},
	{actCollapse, func(k *editKeyMap) *key.Binding { return &k.Collapse }},
	{actExpand, func(k *editKeyMap) *key.Binding { return &k.Expand }},
	{actParent, func(k *editKeyMap) *key.Binding { return &k.Parent }},
	{actExpandAll, func(k *editKeyMap) *key.Binding { return &k.ExpandAll }},
	{actNext, func(k *editKeyMap) *key.Binding { return &k.Next }},
	{actPrev, func(k *editKeyMap) *key.Binding { return &k.Prev }},
	{actEnter, func(k *editKeyMap) *key.Binding { return &k.Enter }},
	{actSpace, func(k *editKeyMap) *key.Binding { return &k.Space }},
	{actInc, func(k *editKeyMap) *key.Binding { return &k.Inc }},
	{actDec, func(k *editKeyMap) *key.Binding { return &k.Dec }},
	{actTrue, func(k *editKeyMap) *key.Binding { return &k.True }},
	{actFalse, func(k *editKeyMap) *key.Binding { return &k.False }},
	{actAdd, func(k *editKeyMap) *key.Binding { return &k.Add }},
	{actDelete, func(k *editKeyMap) *key.Binding { return &k.Delete }},
	{actExternal, func(k *editKeyMap) *key.Binding { return &k.External }},
	{actPasteAfter, func(k *editKeyMap) *key.Binding { return &k.PasteAfter }},
	{actPasteBefore, func(k *editKeyMap) *key.Binding { return &k.PasteBefore }},
	{actFind, func(k *editKeyMap) *key.Binding { return &k.Find }},
	{actFindNext, func(k *editKeyMap) *key.Binding { return &k.FindNext }},
	{actFindPrev, func(k *editKeyMap) *key.Binding { return &k.FindPrev }},
	{actPalette, func(k *editKeyMap) *key.Binding { return &k.Palette }},
	{actBack, func(k *editKeyMap) *key.Binding { return &k.Back }},
}

// match returns the action of a key in browse mode.
func (k editKeyMap) match(msg tea.KeyPressMsg) (editAct, bool) {
	for _, a := range actKeys {
		if key.Matches(msg, *a.bind(&k)) {
			return a.act, true
		}
	}
	return actNone, false
}

// binding is the key binding of a keyed action, nil for the others.
func (k *editKeyMap) binding(a editAct) *key.Binding {
	for _, ak := range actKeys {
		if ak.act == a {
			return ak.bind(k)
		}
	}
	return nil
}

// browseKey handles a key in browse mode, where every key is a command.
func (m Model) browseKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	a, ok := m.editKeys.match(msg)
	if !ok {
		return m, nil
	}
	return m.doAct(a)
}

// doAct runs a browse-mode action.
func (m Model) doAct(a editAct) (tea.Model, tea.Cmd) {
	s := m.ed.s
	r := s.Row()
	if a != actExternal {
		m.ed.extFailed = nil
	}
	switch a {
	case actQuit:
		return m.quitFlow()
	case actHelp:
		m.ed.overlay, m.ed.helpTop = editOverlayHelp, 0
	case actDetails:
		m.openEditDetails()
	case actCopy:
		m.openEditCopy()
	case actYAML:
		m.openYAML()
	case actProblems:
		m.openProblems()
	case actNextProblem, actPrevProblem:
		d := 1
		if a == actPrevProblem {
			d = -1
		}
		if !s.NextProblem(d) {
			m.ed.status = "no problems"
		}
		m.pullView()
	case actScrollDown:
		m.ed.detail.scroll(1)
	case actScrollUp:
		m.ed.detail.scroll(-1)
	case actSave:
		return m.saveFlow(afterNone)
	case actReload:
		return m.reloadFlow()
	case actNextObject:
		m.switchObject(1)
	case actPrevObject:
		m.switchObject(-1)
	case actMouse:
		m.mouse = !m.mouse
		m.keys.setMouse(m.mouse)
		m.editKeys.setMouse(m.mouse)
		m.flash = "mouse capture " + onOff(m.mouse)
	case actOrder:
		s.CycleOrder()
		m.editKeys.setOrder(s.Order().String())
	case actNormalize:
		s.Normalize()
	case actNormalizeAll:
		m.askNormalizeAll()
	case actHidden:
		m.toggleHidden()
	case actView:
		m.openView()
	case actDiff:
		m.openDiff()
	case actRevert:
		s.Revert()
	case actClean:
		s.Clean()
	case actCleanAll:
		m.askCleanAll()
	case actDecode:
		m.toggleDecode()
	case actTypes:
		m.toggleTypes()
	case actUnset:
		m.toggleUnset()
	case actUndo:
		if _, ok := m.ed.ws.Undo(); !ok {
			m.ed.status = "nothing to undo"
		} else {
			m.afterJournal()
		}
	case actRedo:
		if _, ok := m.ed.ws.Redo(); !ok {
			m.ed.status = "nothing to redo"
		} else {
			m.afterJournal()
		}
	case actUp:
		s.Move(-1)
	case actDown:
		s.Move(1)
	case actPageUp:
		s.Move(-max(1, m.geometry().treeH-1))
	case actPageDown:
		s.Move(max(1, m.geometry().treeH-1))
	case actTop:
		s.MoveTo(0)
	case actBottom:
		s.MoveTo(len(s.Rows()) - 1)
	case actCollapse:
		s.Collapse()
	case actExpand:
		if r.Expanded {
			s.Move(1) // into the children of an open node
		} else {
			s.Expand()
		}
	case actParent:
		s.Parent()
	case actExpandAll:
		s.ExpandBelow()
	case actNext:
		s.NextEditable(1)
	case actPrev:
		s.NextEditable(-1)
	case actEnter:
		if r.Lines > 1 && r.Editable {
			return m.external() // multi-line strings go to the editor
		}
		m.enter()
	case actSpace:
		switch {
		case r.Expandable:
			s.Toggle()
		case r.Editable && edit.KindOf(r.Field) == edit.ScalarBoolean:
			s.ToggleBool()
		case r.Editable && len(r.Field.Enum) > 0:
			s.Step(1)
		}
	case actInc:
		s.Step(1)
	case actDec:
		s.Step(-1)
	case actTrue:
		s.SetBool(true)
	case actFalse:
		s.SetBool(false)
	case actAdd:
		m.add()
	case actDelete:
		if !s.Delete() {
			m.ed.status, m.ed.statusErr = "this row cannot be deleted", true
		}
	case actMoveUp, actMoveDown:
		m.moveElement(a)
	case actExternal:
		return m.external()
	case actPasteAfter, actPasteBefore:
		m.paste(a == actPasteBefore)
	case actFind:
		m.openFind()
	case actFindNext, actFindPrev:
		m.findNext(a == actFindPrev)
	case actPalette:
		return m, m.openPalette()
	case actBack:
		m.clearFind()
	case actSaveAs:
		return m, m.promptSaveAs(afterNone, "")
	case actInsertDefault:
		if !s.InsertDefault() && s.Err() == "" {
			m.ed.status, m.ed.statusErr = "no default to insert here", true
		}
	case actDuplicate:
		s.Duplicate()
	case actObjects:
		return m, m.openObjects(m.ed.ws.Index())
	case actNewObject:
		return m, m.startNewObject(m.ed.ws.Index())
	case actDupObject:
		m.dupObject(m.ed.ws.Index())
	case actDelObject:
		m.askDelete(m.ed.ws.Index())
	case actObjUp:
		m.moveObject(m.ed.ws.Index(), -1)
	case actObjDown:
		m.moveObject(m.ed.ws.Index(), 1)
	case actRename:
		if s.BeginRename() {
			m.syncEdit()
			m.startKeyStep()
		}
	}
	m.syncEdit()
	return m, nil
}
