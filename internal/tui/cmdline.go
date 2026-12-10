package tui

import (
	"fmt"
	"sort"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/catalog"
	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/term"
)

// action is an entry of the command palette: an editAct with its name,
// keys and help. Keys and the palette run the same doAct (RUL-009).
type action struct {
	id      editAct
	name    string
	help    string
	keys    []string
	enabled func(s *edit.Session) bool // nil: always
}

// actionText names the actions; rare ones have command words as keys.
var actionText = []struct {
	id         editAct
	name, help string
	words      []string
}{
	{actSave, "save", "write the file", []string{":w"}},
	{actSaveAs, "save as", "write the object to another file", []string{":w FILE"}},
	{actQuit, "quit", "quit, asking when there are unsaved changes", []string{":q"}},
	{actReload, "reload", "read the file again", []string{":reload"}},
	{actUndo, "undo", "undo the last change", nil},
	{actRedo, "redo", "redo the last undone change", nil},
	{actAdd, "add", "add a list element or a map entry", nil},
	{actDelete, "delete", "delete the value", nil},
	{actDuplicate, "duplicate element", "insert a copy of the list element after it", []string{":dup"}},
	{actRename, "rename key", "change the key of a map entry", []string{":rename"}},
	{actMoveUp, "move element up", "swap the list element with the one above", []string{":up"}},
	{actMoveDown, "move element down", "swap the list element with the one below", []string{":down"}},
	{actInsertDefault, "insert default", "set the unset value to its default", []string{":default"}},
	{actExternal, "edit in $EDITOR", "edit a text, or a subtree as YAML, in your editor", nil},
	{actEnter, "edit value", "edit, toggle or pick the value; open or close a row", nil},
	{actSpace, "toggle", "toggle a boolean or a row, or step a choice", nil},
	{actInc, "step up", "step a number or choice up; set a boolean true", nil},
	{actDec, "step down", "step a number or choice down; set a boolean false", nil},
	{actTrue, "set true", "set the boolean true", nil},
	{actFalse, "set false", "set the boolean false", nil},
	{actCopy, "copy", "copy the value, the path or the description", nil},
	{actPasteAfter, "paste after", "paste the copied value here, or after the element", nil},
	{actPasteBefore, "paste before", "paste the copied value here, or before the element", nil},
	{actFind, "find", "find keys and values", nil},
	{actFindNext, "next match", "go to the next match of the find", nil},
	{actFindPrev, "previous match", "go to the previous match of the find", nil},
	{actBack, "clear find", "clear the find and its highlight", nil},
	{actProblems, "problems", "list the problems of the object", nil},
	{actNextProblem, "next problem", "go to the next error or warning", nil},
	{actPrevProblem, "previous problem", "go to the previous error or warning", nil},
	{actYAML, "YAML view", "show the object as YAML with the changed lines", nil},
	{actDetails, "details", "show the details of the field", nil},
	{actScrollUp, "scroll details up", "", nil},
	{actScrollDown, "scroll details down", "", nil},
	{actHidden, "show hidden fields", "show or hide status and system fields", nil},
	{actUnset, "unset fields", "show or hide fields the object does not have", nil},
	{actTypes, "type labels", "show or hide the datatype text of the rows", nil},
	{actDiff, "diff", "show what a save changes in the file, as a diff", []string{":diff"}},
	{actRevert, "revert field", "put the row back to its value in the file", []string{":revert"}},
	{actClean, "clean for apply", "remove status, system fields and last-applied annotations from the object", []string{":clean"}},
	{actCleanAll, "clean all objects", "clean every editable object for apply, asking first", []string{":cleanall"}},
	{actDecode, "decoded values", "show or hide the decoded text of base64 values", []string{":decode"}},
	{actView, "view options", "show the view dialog with the toggles of what the tree shows", nil},
	{actOrder, "field order", "cycle the field order: file, conventional, alpha", nil},
	{actNormalize, "normalize order", "rewrite the keys in conventional order", nil},
	{actNormalizeAll, "normalize all objects", "rewrite every editable object's keys in conventional order, asking first", nil},
	{actNextObject, "next object", "switch to the next object of the file", []string{":n"}},
	{actPrevObject, "previous object", "switch to the previous object of the file", []string{":p"}},
	{actObjects, "objects", "list the objects of the file", []string{":o"}},
	{actNewObject, "new object", "add an object of a kind after this one", []string{":newobj"}},
	{actDupObject, "duplicate object", "insert a copy of the object after it", []string{":dupobj"}},
	{actDelObject, "delete object", "remove the object from the file", []string{":delobj"}},
	{actObjUp, "move object up", "swap the object with the one before it", []string{":objup"}},
	{actObjDown, "move object down", "swap the object with the one after it", []string{":objdown"}},
	{actMouse, "mouse", "switch mouse capture on or off", nil},
	{actHelp, "help", "show the keys", nil},
	{actPalette, "commands", "this list", nil},
	{actUp, "up", "select the row above", nil},
	{actDown, "down", "select the row below", nil},
	{actPageUp, "page up", "", nil},
	{actPageDown, "page down", "", nil},
	{actTop, "top", "select the first row", nil},
	{actBottom, "bottom", "select the last row", nil},
	{actCollapse, "collapse", "close the row, or go to its parent", nil},
	{actExpand, "expand", "open the row", nil},
	{actParent, "parent", "select the parent row", nil},
	{actExpandAll, "expand all below", "open every set row below", nil},
	{actNext, "next editable", "select the next value that can be edited", nil},
	{actPrev, "previous editable", "select the previous value that can be edited", nil},
}

func isElement(s *edit.Session) bool { return s.Row().Kind == edit.RowElement }

// actionEnabled says where an action is available, for the dim entries.
var actionEnabled = map[editAct]func(s *edit.Session) bool{
	actDuplicate:     isElement,
	actMoveUp:        isElement,
	actMoveDown:      isElement,
	actRename:        func(s *edit.Session) bool { return s.Row().Kind == edit.RowEntry },
	actInsertDefault: func(s *edit.Session) bool { return s.CanInsertDefault() },
}

// editActions is the palette: every action, its keys from k.
func editActions(k editKeyMap) []action {
	out := make([]action, 0, len(actionText))
	for _, t := range actionText {
		a := action{id: t.id, name: t.name, help: t.help, enabled: actionEnabled[t.id]}
		if b := k.binding(t.id); b != nil {
			a.keys = append(a.keys, b.Help().Key)
		}
		a.keys = append(a.keys, t.words...)
		out = append(out, a)
	}
	return out
}

// cmdLine is the command line and palette overlay.
type cmdLine struct {
	input    textinput.Model
	actions  []action
	shown    []int // indices of actions matching the input, best first
	cur      int
	top      int
	saveAs   bool      // the input asks for a file name
	then     afterSave // what a successful save as does afterwards
	hint     string    // a line under the file name input
	selected bool      // navigation or a click explicitly chose a palette action
}

// cmdListH is the most list rows the box shows.
const cmdListH = 12

func (c *cmdLine) filter() {
	q := strings.TrimPrefix(strings.TrimSpace(c.input.Value()), ":")
	type hit struct{ i, score int }
	var hits []hit
	lq := strings.ToLower(q)
	for i, a := range c.actions {
		// names and keys match like the resource picker; the help text
		// only by substring, after them
		if s, ok := catalog.MatchText(q, append([]string{a.name}, a.keys...)...); ok {
			hits = append(hits, hit{i, s})
		} else if strings.Contains(strings.ToLower(a.help), lq) {
			hits = append(hits, hit{i, 3})
		}
	}
	sort.SliceStable(hits, func(a, b int) bool { return hits[a].score < hits[b].score })
	c.shown = c.shown[:0]
	for _, h := range hits {
		c.shown = append(c.shown, h.i)
	}
	c.cur, c.top = 0, 0
	c.selected = false
}

func (c *cmdLine) move(d, h int) {
	if len(c.shown) == 0 {
		return
	}
	c.cur = max(0, min(c.cur+d, len(c.shown)-1))
	c.selected = true
	c.top = term.ScrollTop(c.top, c.cur, h, len(c.shown))
}

// openPalette opens the command line.
func (m *Model) openPalette() tea.Cmd {
	m.clearSelection()
	in := textinput.New()
	in.Prompt = ":"
	st := m.theme.EditInputFor(edit.MarkNone, edit.RoleString)
	st.Focused.Text, st.Blurred.Text = lipgloss.NewStyle(), lipgloss.NewStyle()
	st.Focused.Prompt, st.Blurred.Prompt = m.theme.Prompt, m.theme.Prompt
	in.SetStyles(st)
	m.ed.cmd = cmdLine{input: in, actions: editActions(m.editKeys)}
	m.ed.cmd.filter()
	m.ed.overlay = editOverlayCommand
	m.layoutCmd()
	return m.ed.cmd.input.Focus()
}

// promptSaveAs opens the command line asking for a file name; then runs
// after the save as succeeded. hint is shown under the input.
func (m *Model) promptSaveAs(then afterSave, hint string) tea.Cmd {
	cmd := m.openPalette()
	m.ed.cmd.saveAs, m.ed.cmd.then, m.ed.cmd.hint = true, then, hint
	m.ed.cmd.input.Prompt = "save as: "
	m.layoutCmd()
	return cmd
}

// cmdRect is the screen rectangle of the command box.
func (m Model) cmdRect() clip.Rect {
	w := min(80, m.width-4)
	rows := min(len(m.ed.cmd.shown), cmdListH)
	if m.ed.cmd.saveAs {
		rows = 0
	}
	h := min(max(rows, 1)+3, m.height-2)
	return centeredBox(m.width, m.height, w, h)
}

func (m Model) cmdListLines() int { return max(m.cmdRect().H-3, 1) }

func (m *Model) layoutCmd() {
	r := m.cmdRect()
	m.ed.cmd.input.SetWidth(max(r.W-2-lipgloss.Width(m.ed.cmd.input.Prompt)-1, 1))
}

// cmdKey handles a key while the command line is open.
func (m Model) cmdKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c := &m.ed.cmd
	h := m.cmdListLines()
	switch msg.String() {
	case "esc":
		if c.input.Value() != "" && !c.saveAs {
			c.input.SetValue("")
			c.filter()
			return m, nil
		}
		m.closeEditOverlay()
		return m, nil
	case "enter":
		return m.runCmdLine()
	case "up", "ctrl+p":
		c.move(-1, h)
		return m, nil
	case "down", "ctrl+n":
		c.move(1, h)
		return m, nil
	case "pgup":
		c.move(-max(h-1, 1), h)
		return m, nil
	case "pgdown":
		c.move(max(h-1, 1), h)
		return m, nil
	}
	var cmd tea.Cmd
	before := c.input.Value()
	c.input, cmd = c.input.Update(msg)
	if c.input.Value() != before && !c.saveAs {
		c.filter()
	}
	m.layoutCmd()
	return m, cmd
}

// runCmdLine runs an explicitly selected action, otherwise a direct command
// or object jump, then the filter's first action. The box closes first.
func (m Model) runCmdLine() (tea.Model, tea.Cmd) {
	c := m.ed.cmd
	text := strings.TrimSpace(c.input.Value())
	m.closeEditOverlay()
	if c.saveAs {
		if text == "" {
			return m, nil
		}
		return m.saveAsFlow(text, c.then)
	}
	inv, ok, err := edit.ParseCommandIn(text, m.ed.ws.Len())
	if c.selected {
		ok, err = false, nil
	}
	if ok && inv.ID == edit.CmdJump {
		if i, found := m.ed.ws.Find(inv.Arg); found {
			m.gotoObject(i)
			m.syncEdit()
			return m, nil
		}
		ok = false // no object by that name: the filter's highlighted action runs
	}
	switch {
	case err != nil && len(c.shown) == 0:
		m.ed.status, m.ed.statusErr = err.Error(), true
		return m, nil
	case err != nil: // "rename key": the words of an entry, not an argument
	case ok:
		return m.runCommand(inv)
	case len(c.shown) == 0:
		if text == "" {
			return m, nil
		}
		m.ed.status, m.ed.statusErr = fmt.Sprintf("unknown command %q; type to filter the list", text), true
		return m, nil
	}
	a := c.actions[c.shown[c.cur]]
	if a.enabled != nil && !a.enabled(m.ed.s) {
		m.ed.status, m.ed.statusErr = a.name+" is not available here", true
		return m, nil
	}
	return m.doAct(a.id)
}

// runCommand runs a direct command.
func (m Model) runCommand(inv edit.Invocation) (tea.Model, tea.Cmd) {
	switch inv.ID {
	case edit.CmdWrite:
		if m.ed.ws.Stdin() {
			m.ed.status, m.ed.statusErr = edit.ErrNoFile.Error(), true
			return m, nil
		}
		return m.saveFlow(afterNone)
	case edit.CmdWriteAs:
		return m.saveAsFlow(inv.Arg, afterNone)
	case edit.CmdQuit:
		return m.quitFlow()
	case edit.CmdWriteQuit:
		return m.saveFlow(afterQuit)
	case edit.CmdForceQuit:
		return m.quit()
	case edit.CmdReload:
		return m.reloadFlow()
	case edit.CmdInsertDefault:
		return m.doAct(actInsertDefault)
	case edit.CmdDuplicate:
		return m.doAct(actDuplicate)
	case edit.CmdRenameKey:
		return m.doAct(actRename)
	case edit.CmdMoveUp:
		return m.doAct(actMoveUp)
	case edit.CmdMoveDown:
		return m.doAct(actMoveDown)
	case edit.CmdNextObject:
		return m.doAct(actNextObject)
	case edit.CmdPrevObject:
		return m.doAct(actPrevObject)
	case edit.CmdObjects:
		return m.doAct(actObjects)
	case edit.CmdNewObject:
		return m.doAct(actNewObject)
	case edit.CmdDupObject:
		return m.doAct(actDupObject)
	case edit.CmdDelObject:
		return m.doAct(actDelObject)
	case edit.CmdMoveObjUp:
		return m.doAct(actObjUp)
	case edit.CmdMoveObjDown:
		return m.doAct(actObjDown)
	case edit.CmdDiff:
		return m.doAct(actDiff)
	case edit.CmdClean:
		return m.doAct(actClean)
	case edit.CmdCleanAll:
		return m.doAct(actCleanAll)
	case edit.CmdRevert:
		return m.doAct(actRevert)
	case edit.CmdDecode:
		return m.doAct(actDecode)
	}
	return m, nil
}

// cmdClick highlights the entry under the pointer; a click outside the box
// closes it (Q17: enter runs, a click never does).
func (m *Model) cmdClick(x, y int) {
	r := m.cmdRect()
	if !r.Contains(x, y) {
		m.closeEditOverlay()
		return
	}
	c := &m.ed.cmd
	if c.saveAs {
		return
	}
	h := m.cmdListLines()
	top := term.ScrollTop(c.top, c.cur, h, len(c.shown))
	if i := top + y - r.Y - 2; i >= top && i < len(c.shown) && i < top+h {
		c.cur, c.top = i, top
		c.selected = true
	}
}

// cmdView draws the command box: the input, then the matching actions as
// "name  keys  help".
func (m Model) cmdView() string {
	r := m.cmdRect()
	c := m.ed.cmd
	innerW := r.W - 2
	lines := []string{c.input.View()}
	if c.saveAs && c.hint != "" {
		lines = append(lines, m.theme.Dim.Render(ansi.Truncate(c.hint, innerW, m.glyphs.Ellipsis)))
	}
	if !c.saveAs {
		h := m.cmdListLines()
		top := term.ScrollTop(c.top, c.cur, h, len(c.shown))
		nameW, keyW := 0, 0
		for _, i := range c.shown {
			nameW = max(nameW, ansi.StringWidth(c.actions[i].name))
			keyW = max(keyW, ansi.StringWidth(strings.Join(c.actions[i].keys, " ")))
		}
		nameW, keyW = min(nameW, 20), min(keyW, 14)
		if len(c.shown) == 0 {
			lines = append(lines, m.theme.Dim.Render("no command matches; enter runs a command such as :w"))
		}
		for j := top; j < len(c.shown) && j < top+h; j++ {
			a := c.actions[c.shown[j]]
			text := padRight(ansi.Truncate(a.name, nameW, m.glyphs.Ellipsis), nameW) + "  " +
				padRight(ansi.Truncate(strings.Join(a.keys, " "), keyW, m.glyphs.Ellipsis), keyW) + "  " + a.help
			text = ansi.Truncate(text, innerW, m.glyphs.Ellipsis)
			disabled := a.enabled != nil && !a.enabled(m.ed.s)
			switch {
			case j == c.cur:
				st := m.theme.Current
				if disabled {
					st = st.Faint(true)
				}
				lines = append(lines, st.Render(text)+m.theme.Pad(innerW-lipgloss.Width(text)))
			case disabled:
				lines = append(lines, m.theme.Dim.Faint(true).Render(text))
			default:
				lines = append(lines, text)
			}
		}
	}
	box := m.theme.Overlay.Width(r.W).Height(r.H).Render(fit(strings.Join(lines, "\n"), innerW, r.H-2))
	return m.belowHeader(box, r)
}
