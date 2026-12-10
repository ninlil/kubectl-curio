package tui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"

	"github.com/ninlil/kubectl-curio/internal/edit"
)

// editKeyMap holds the keys of the edit screen (CTR-07): its own bindings,
// not shared with the browse screen's keyMap. Only keys of built phases are
// bound, and the help lists only bound keys.
type editKeyMap struct {
	Up, Down, PageUp, PageDown, Top, Bottom    key.Binding
	Collapse, Expand, Parent, Enter, Space     key.Binding
	ExpandAll, Next, Prev                      key.Binding
	Inc, Dec, True, False, Add, Delete         key.Binding
	YAML, Details, ScrollUp, ScrollDown        key.Binding
	Undo, Redo, Save, Reload                   key.Binding
	Hidden, Order, Normalize, Mouse, Copy      key.Binding
	View, Types, Unset                         key.Binding
	Diff, RevertField                          key.Binding
	NormalizeAll                               key.Binding
	Problems, NextProblem, PrevProblem         key.Binding
	MoveUp, MoveDown, External                 key.Binding
	PasteAfter, PasteBefore                    key.Binding
	Find, FindNext, FindPrev, Palette          key.Binding
	NextObject, PrevObject                     key.Binding
	Help, Back, Quit                           key.Binding
	Commit, Revert, CommitMove, NextEdit, Stop key.Binding // edit mode, for the help
	Move, Edit, Step                           key.Binding // browse help line
}

func newEditKeyMap(ascii bool) editKeyMap {
	up, down, left, right := "↑", "↓", "←", "→"
	if ascii {
		up, down, left, right = "up", "down", "left", "right"
	}
	b := func(keys []string, k, desc string) key.Binding {
		return key.NewBinding(key.WithKeys(keys...), key.WithHelp(k, desc))
	}
	return editKeyMap{
		Up:           b([]string{"up", "k"}, up+"/k", "up"),
		Down:         b([]string{"down", "j"}, down+"/j", "down"),
		PageUp:       b([]string{"pgup", "ctrl+u"}, "pgup", "page up"),
		PageDown:     b([]string{"pgdown", "ctrl+d"}, "pgdn", "page down"),
		Top:          b([]string{"home", "g"}, "g", "top"),
		Bottom:       b([]string{"end", "G"}, "G", "bottom"),
		Collapse:     b([]string{"left", "h"}, left+"/h", "collapse or parent"),
		Expand:       b([]string{"right", "l"}, right+"/l", "expand"),
		Parent:       b([]string{"backspace"}, "backspace", "parent"),
		Enter:        b([]string{"enter"}, "enter", "edit, toggle, pick"),
		Space:        b([]string{"space"}, "space", "toggle or next value"),
		ExpandAll:    b([]string{"*"}, "*", "expand all below"),
		Next:         b([]string{"tab"}, "tab", "next editable"),
		Prev:         b([]string{"shift+tab"}, "shift+tab", "previous editable"),
		Inc:          b([]string{"+", "="}, "+", "step up, set true"),
		Dec:          b([]string{"-"}, "-", "step down, set false"),
		True:         b([]string{"t"}, "t", "set true"),
		False:        b([]string{"f"}, "f", "set false"),
		Add:          b([]string{"a"}, "a", "add"),
		Delete:       b([]string{"x", "delete"}, "x", "delete"),
		YAML:         b([]string{"Y"}, "Y", "YAML view"),
		Details:      b([]string{"i", "d"}, "i", "details"),
		ScrollUp:     b([]string{"["}, "[", "scroll details up"),
		ScrollDown:   b([]string{"]"}, "]", "scroll details down"),
		Undo:         b([]string{"u", "ctrl+z"}, "u", "undo"),
		Redo:         b([]string{"U", "ctrl+y"}, "U", "redo"),
		Save:         b([]string{"ctrl+s"}, "^s", "save"),
		Reload:       b([]string{"ctrl+r"}, "^r", "reload"),
		Hidden:       b([]string{"."}, ".", "show hidden"),
		View:         b([]string{"v"}, "v", "view options"),
		Diff:         b([]string{"D"}, "D", "diff against the file"),
		RevertField:  b([]string{"r"}, "r", "revert the field"),
		Types:        b([]string{"T"}, "T", "hide types"),
		Unset:        b([]string{"z"}, "z", "hide unset"),
		Order:        b([]string{"o"}, "o", "order: file"),
		Normalize:    b([]string{"ctrl+o"}, "^o", "normalize order"),
		NormalizeAll: b([]string{"ctrl+shift+o"}, "^shift+o", "normalize all objects"),
		Mouse:        b([]string{"m"}, "m", "mouse: on"),
		Copy:         b([]string{"y"}, "y", "copy"),
		Problems:     b([]string{"!"}, "!", "problems"),
		NextProblem:  b([]string{"f8"}, "F8", "next problem"),
		PrevProblem:  b([]string{"shift+f8"}, "shift+F8", "previous problem"),
		MoveUp:       b([]string{"alt+up"}, "alt+"+up, "move element up"),
		MoveDown:     b([]string{"alt+down"}, "alt+"+down, "move element down"),
		External:     b([]string{"e"}, "e", "edit in $EDITOR"),
		PasteAfter:   b([]string{"p"}, "p", "paste after"),
		PasteBefore:  b([]string{"P"}, "P", "paste before"),
		Find:         b([]string{"/"}, "/", "find"),
		FindNext:     b([]string{"n"}, "n", "next match"),
		FindPrev:     b([]string{"N"}, "N", "previous match"),
		Palette:      b([]string{":", "ctrl+p"}, ":/^p", "commands"),
		NextObject:   b([]string{"}"}, "}", "next object"),
		PrevObject:   b([]string{"{"}, "{", "previous object"),
		Help:         b([]string{"?", "f1"}, "?", "help"),
		Back:         b([]string{"esc"}, "esc", "clear find"),
		Quit:         b([]string{"q", "ctrl+x"}, "q/^x", "quit"),
		Commit:       b([]string{"enter"}, "enter", "commit"),
		Revert:       b([]string{"esc"}, "esc", "revert"),
		CommitMove:   b([]string{"up", "down"}, up+"/"+down, "commit and move"),
		NextEdit:     b([]string{"tab"}, "tab", "next"),
		Stop:         b([]string{"ctrl+s"}, "^s", "save"),
		Move:         b([]string{"up", "down"}, up+"/"+down, "move"),
		Edit:         b([]string{"enter"}, "enter", "edit"),
		Step:         b([]string{"+", "-"}, "+/-", "step"),
	}
}

func (k *editKeyMap) setOrder(o string) { k.Order.SetHelp("o", "order: "+o) }
func (k *editKeyMap) setMouse(on bool)  { k.Mouse.SetHelp("m", "mouse: "+onOff(on)) }
func (k *editKeyMap) setHidden(on bool) {
	if on {
		k.Hidden.SetHelp(".", "hide hidden")
	} else {
		k.Hidden.SetHelp(".", "show hidden")
	}
}

// setTypes shows what the T key does next, like the browse screen's.
func (k *editKeyMap) setTypes(hidden bool) {
	if hidden {
		k.Types.SetHelp("T", "show types")
	} else {
		k.Types.SetHelp("T", "hide types")
	}
}

// setUnset shows what the z key does next.
func (k *editKeyMap) setUnset(hidden bool) {
	if hidden {
		k.Unset.SetHelp("z", "show unset")
	} else {
		k.Unset.SetHelp("z", "hide unset")
	}
}

// browseHelp is the help line in browse mode.
func (k editKeyMap) browseHelp() []key.Binding {
	return []key.Binding{k.Move, k.Edit, k.Step, k.Add, k.Delete, k.Undo, k.Save, k.Palette, k.Help, k.Quit}
}

// editHelp is the help line in edit mode.
func (k editKeyMap) editHelp() []key.Binding {
	return []key.Binding{k.Commit, k.Revert, k.CommitMove, k.NextEdit, k.Stop}
}

// fullHelp is the help overlay of the edit screen.
func (k editKeyMap) fullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down, k.PageUp, k.PageDown, k.Top, k.Bottom, k.Collapse, k.Expand, k.Parent, k.ExpandAll},
		{k.Enter, k.Space, k.Next, k.Prev, k.Inc, k.Dec, k.True, k.False, k.Add, k.Delete, k.MoveUp, k.MoveDown, k.External},
		{k.Undo, k.Redo, k.RevertField, k.Save, k.Reload, k.YAML, k.Diff, k.Details, k.ScrollUp, k.ScrollDown, k.Problems, k.NextProblem, k.PrevProblem},
		{k.Copy, k.PasteAfter, k.PasteBefore, k.Find, k.FindNext, k.FindPrev, k.Palette},
		{k.NextObject, k.PrevObject, k.NormalizeAll},
		{k.Types, k.Unset, k.Hidden, k.View, k.Order, k.Normalize, k.Mouse, k.Help, k.Back, k.Quit},
	}
}

// editKey routes a key of the edit screen: the open overlay first, then
// edit mode, then browse mode. ctrl+c never gets here; it quits at once.
func (m Model) editKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if !m.ed.editing {
		m.ed.status, m.ed.statusErr = "", false
	}
	switch m.ed.overlay {
	case editOverlayNone:
	case editOverlayHelp, editOverlayDetails:
		return m.editOverlayKey(msg), nil
	case editOverlayCopy:
		return m.editCopyKey(msg)
	case editOverlayPicker:
		return m.enumPickerKey(msg)
	case editOverlayYAML:
		return m.yamlKey(msg), nil
	case editOverlayDiff:
		return m.diffKey(msg), nil
	case editOverlayConfirm:
		return m.confirmKey(msg)
	case editOverlayProblems:
		return m.problemsKey(msg)
	case editOverlayCommand:
		return m.cmdKey(msg)
	case editOverlayObjects:
		return m.objectsKey(msg)
	case editOverlayKind:
		return m.kindKey(msg)
	case editOverlayView:
		return m.viewKey(msg)
	}
	if m.ed.find.open {
		return m.findKey(msg)
	}
	if m.ed.editing {
		return m.editModeKey(msg)
	}
	return m.browseKey(msg)
}

// editModeKey handles a key in edit mode: the few keys that leave the input,
// and every other key, printable command keys included, as typed text.
// Invalid text never leaves the input.
func (m Model) editModeKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	s := m.ed.s
	text := m.ed.input.Value()
	keep := func() (tea.Model, tea.Cmd) {
		m.ed.failed, m.ed.inputErr = true, s.Err()
		return m, nil
	}
	if s.Stage() == edit.StageKey {
		if mm, ok := m.keyStepKey(msg.String()); ok {
			return mm, nil
		}
		var cmd tea.Cmd
		m.ed.input, cmd = m.ed.input.Update(msg)
		if m.ed.failed {
			m.ed.inputErr = m.checkInput()
		}
		return m, cmd
	}
	switch msg.String() {
	case "enter":
		if s.Commit(text) != nil {
			return keep()
		}
		m.stopEdit()
	case "esc":
		s.Cancel()
		m.stopEdit()
	case "up", "down":
		if s.Leave(text) != nil {
			return keep()
		}
		m.stopEdit()
		s.Move(map[string]int{"up": -1, "down": 1}[msg.String()])
	case "tab", "shift+tab":
		if s.Leave(text) != nil {
			return keep()
		}
		m.stopEdit()
		d := 1
		if msg.String() == "shift+tab" {
			d = -1
		}
		if s.NextEditable(d) && s.CanEdit() {
			m.syncEdit()
			m.startEdit()
		}
	case "ctrl+s":
		if s.Leave(text) != nil {
			return keep()
		}
		m.stopEdit()
		m.syncEdit()
		return m.saveFlow(afterNone)
	default:
		var cmd tea.Cmd
		m.ed.input, cmd = m.ed.input.Update(msg)
		if m.ed.failed {
			m.ed.inputErr = m.checkInput()
		}
		return m, cmd
	}
	m.syncEdit()
	return m, nil
}

// checkInput is the problem of the text in the input, as a commit would
// see it.
func (m Model) checkInput() string {
	s, text := m.ed.s, m.ed.input.Value()
	r := s.Row()
	if k := edit.KindOf(r.Field); text == "" && s.Active() && (k == edit.ScalarString || k == edit.ScalarIntOrString) {
		return "" // committing nothing leaves the field unset
	}
	if err := s.CheckInput(text); err != nil {
		return err.Error()
	}
	return ""
}

// enter acts on the selected row: picks an enum, toggles a boolean, edits
// a text value, or toggles a container.
func (m *Model) enter() {
	s := m.ed.s
	r := s.Row()
	switch {
	case r.Editable && len(r.Field.Enum) > 0:
		m.openPicker()
	case r.Editable && edit.KindOf(r.Field) == edit.ScalarBoolean:
		s.ToggleBool()
	case s.CanEdit():
		m.startEdit()
	case r.Kind == edit.RowArray && !r.Set && edit.KindOf(r.Field) != edit.ScalarOther && r.Field.Base != "object":
		if s.Add() { // an unset list of scalars gets its first element
			m.syncEdit()
			m.startEdit()
		}
	case r.Expandable:
		s.Toggle()
	case r.Kind == edit.RowScalar || r.Kind == edit.RowElement || r.Kind == edit.RowEntry:
		m.ed.status, m.ed.statusErr = "read-only", true
	}
}
