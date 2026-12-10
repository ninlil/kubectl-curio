package tui

import (
	"fmt"
	"sort"
	"strconv"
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

// switchBlocked says why the object cannot change now, "" when it can.
// Switching is a browse-mode action, so no text is pending (RUL-006).
func (m Model) switchBlocked() string {
	switch {
	case m.ed.editing, m.ed.s.Stage() != edit.StageNone:
		return "finish the edit before switching objects"
	case m.ed.pick != nil || m.ed.ext != nil:
		return "finish the current input before switching objects"
	}
	return ""
}

func (m *Model) editNotice(text string) { m.ed.status, m.ed.statusErr = text, false }

func (m *Model) editProblem(text string) { m.ed.status, m.ed.statusErr = text, true }

// gotoObject makes object i the one on the screen. An object that cannot be
// opened, or has no schema yet, stays where it is and says why.
func (m *Model) gotoObject(i int) {
	if why := m.switchBlocked(); why != "" {
		m.editProblem(why)
		return
	}
	objs := m.ed.ws.Objects()
	if i < 0 || i >= len(objs) {
		return
	}
	o := objs[i]
	switch o.State() {
	case edit.StateInvalid:
		m.editProblem(o.Identity() + " cannot be opened: " + o.Reason())
		return
	case edit.StateUnbound:
		m.editNotice(o.Identity() + ": the schema is still loading")
		return
	}
	if o == m.ed.obj {
		return
	}
	if err := m.ed.ws.SetCurrent(i); err != nil {
		m.editProblem(err.Error())
		return
	}
	m.setObject(o)
	m.clearSelection()
	m.ed.extFailed = nil
	m.ed.status, m.ed.statusErr = "", false
}

// switchObject goes to the next (d = 1) or previous object without
// wrapping, skipping the ones that cannot be opened.
func (m *Model) switchObject(d int) {
	objs := m.ed.ws.Objects()
	if len(objs) == 1 {
		m.editNotice("the file has one object")
		return
	}
	for i := m.ed.ws.Index() + d; i >= 0 && i < len(objs); i += d {
		if objs[i].State() != edit.StateInvalid {
			m.gotoObject(i)
			return
		}
	}
	if d > 0 {
		m.editNotice("last object")
	} else {
		m.editNotice("first object")
	}
}

// objectsOverlay is the table of the file's objects with a filter (RUL-007).
type objectsOverlay struct {
	input    textinput.Model
	shown    []int // indexes of the objects that match the filter, best first
	cur, top int
	note     string // what the last action could not do, in the line below the rows
}

// objectsChrome is the height of the box around the rows: border, filter,
// column titles, highlighted-object line and two shortcut lines.
const objectsChrome = 7

// objectsRect is the screen rectangle of the objects box (CTR-02).
func (m Model) objectsRect() clip.Rect {
	w := min(110, m.width-4)
	h := min(max(len(m.ed.objects.shown), 1)+objectsChrome, m.height-2)
	return centeredBox(m.width, m.height, w, h)
}

func (m Model) objectsListH() int { return max(m.objectsRect().H-objectsChrome, 1) }

func (m *Model) layoutObjects() {
	r := m.objectsRect()
	m.ed.objects.input.SetWidth(max(r.W-2-lipgloss.Width(m.ed.objects.input.Prompt)-1, 1))
}

// openObjects opens the objects list with the highlight on object keep.
func (m *Model) openObjects(keep int) tea.Cmd {
	m.clearSelection()
	in := textinput.New()
	in.Prompt = "filter: "
	st := m.theme.EditInputFor(edit.MarkNone, edit.RoleString)
	st.Focused.Text, st.Blurred.Text = lipgloss.NewStyle(), lipgloss.NewStyle()
	st.Focused.Prompt, st.Blurred.Prompt = m.theme.Prompt, m.theme.Prompt
	in.SetStyles(st)
	m.ed.objects = objectsOverlay{input: in}
	m.filterObjects(keep)
	m.ed.overlay = editOverlayObjects
	m.layoutObjects()
	return m.ed.objects.input.Focus()
}

// filterObjects lists the objects that match the filter, by kind, name and
// namespace (REQ-009), and puts the highlight on object keep when it is
// still listed, else on the first.
func (m *Model) filterObjects(keep int) {
	o := &m.ed.objects
	q := strings.TrimSpace(o.input.Value())
	type hit struct{ i, score int }
	var hits []hit
	for i, obj := range m.ed.ws.Objects() {
		score, ok := catalog.MatchText(q, obj.Kind(), obj.Name(), obj.Namespace(), obj.Kind()+" "+obj.Name(), obj.Namespace()+"/"+obj.Name())
		if ok {
			hits = append(hits, hit{i, score})
		}
	}
	sort.SliceStable(hits, func(a, b int) bool { return hits[a].score < hits[b].score })
	o.shown = o.shown[:0]
	o.cur, o.top = 0, 0
	for j, h := range hits {
		o.shown = append(o.shown, h.i)
		if h.i == keep {
			o.cur = j
		}
	}
	o.top = term.ScrollTop(0, o.cur, m.objectsListH(), len(o.shown))
}

func (o *objectsOverlay) move(d, h int) {
	if len(o.shown) == 0 {
		return
	}
	o.cur = max(0, min(o.cur+d, len(o.shown)-1))
	o.top = term.ScrollTop(o.top, o.cur, h, len(o.shown))
}

// highlighted is the position in the file of the highlighted object, -1
// when the filter shows none.
func (m Model) highlighted() int {
	o := m.ed.objects
	if o.cur < 0 || o.cur >= len(o.shown) {
		return -1
	}
	return o.shown[o.cur]
}

// objectsKey handles a key of the objects list: typing filters, so the
// actions are control chords.
func (m Model) objectsKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	o := &m.ed.objects
	h := m.objectsListH()
	o.note = ""
	switch msg.String() {
	case "ctrl+n":
		after := max(m.highlighted(), 0)
		m.closeEditOverlay()
		return m, m.startNewObject(after)
	case "ctrl+d":
		if i := m.highlighted(); i >= 0 {
			m.ed.confirmBack = true
			m.askDelete(i)
			if m.ed.overlay != editOverlayConfirm { // refused: the reason goes below the rows
				m.ed.confirmBack = false
				o.note, m.ed.status = m.ed.status, ""
			}
		}
		return m, nil
	case "alt+up", "alt+down":
		return m.moveHighlighted(map[string]int{"alt+up": -1, "alt+down": 1}[msg.String()])
	case "esc":
		if o.input.Value() != "" {
			o.input.SetValue("")
			m.filterObjects(m.highlighted())
			return m, nil
		}
		m.closeEditOverlay()
		return m, nil
	case "enter":
		i := m.highlighted()
		m.closeEditOverlay()
		if i >= 0 {
			m.gotoObject(i)
			m.syncEdit()
		}
		return m, nil
	case "up":
		o.move(-1, h)
		return m, nil
	case "down":
		o.move(1, h)
		return m, nil
	case "pgup":
		o.move(-max(h-1, 1), h)
		return m, nil
	case "pgdown":
		o.move(max(h-1, 1), h)
		return m, nil
	}
	var cmd tea.Cmd
	before := o.input.Value()
	o.input, cmd = o.input.Update(msg)
	if o.input.Value() != before {
		m.filterObjects(m.highlighted())
	}
	m.layoutObjects()
	return m, cmd
}

// objectState is the state column of an object: a word or glyphs, never
// color alone, and the role that colors it.
func (m Model) objectState(o *edit.Object) (string, lipgloss.Style) {
	switch o.State() {
	case edit.StateInvalid:
		return o.Reason(), m.theme.Error
	case edit.StateUnbound:
		return "?", m.theme.Dim
	}
	var parts []string
	if o.Dirty() {
		parts = append(parts, m.glyphs.Modified)
	}
	c := o.Counts()
	if c.Errors > 0 {
		parts = append(parts, fmt.Sprintf("%s%d", m.glyphs.Error, c.Errors))
	}
	if c.Warnings > 0 {
		parts = append(parts, fmt.Sprintf("%s%d", m.glyphs.Warning, c.Warnings))
	}
	st := lipgloss.NewStyle()
	switch {
	case c.Errors > 0:
		st = m.theme.Error
	case c.Warnings > 0:
		st = m.theme.Warning
	case o.Dirty():
		st = m.theme.Modified
	}
	return strings.Join(parts, " "), st
}

// objectColumns are the widths of the columns the box has room for: the
// version goes first, then the namespace, then the name and kind shrink.
type objectColumns struct {
	num, state, kind, name, ns, version int
}

func (m Model) objectColumns(innerW int) objectColumns {
	objs := m.ed.ws.Objects()
	c := objectColumns{num: len(strconv.Itoa(len(objs)))}
	for _, i := range m.ed.objects.shown {
		o := objs[i]
		st, _ := m.objectState(o)
		c.state = max(c.state, ansi.StringWidth(st))
		c.kind = max(c.kind, ansi.StringWidth(o.Kind()))
		c.name = max(c.name, ansi.StringWidth(o.Name()))
		c.ns = max(c.ns, ansi.StringWidth(o.Namespace()))
		c.version = max(c.version, ansi.StringWidth(o.APIVersion()))
	}
	c.state = min(max(c.state, 5), 24)
	c.kind, c.name, c.ns, c.version = min(max(c.kind, 4), 24), min(max(c.name, 4), 40), min(max(c.ns, 9), 24), min(max(c.version, 7), 24)
	width := func() int {
		w := c.num + 2 + c.state + 2 + c.kind + 2 + c.name
		if c.ns > 0 {
			w += 2 + c.ns
		}
		if c.version > 0 {
			w += 2 + c.version
		}
		return w
	}
	// narrow boxes keep the first four columns, as the 60 column layout does
	if innerW < 64 || width() > innerW {
		c.version = 0
	}
	if innerW < 56 || width() > innerW {
		c.ns = 0
	}
	if over := width() - innerW; over > 0 {
		cut := min(over, c.name-4)
		c.name -= cut
		over -= cut
		c.kind -= min(over, c.kind-4)
	}
	return c
}

// objectsView draws the box: the filter, the column titles, one line per
// object, the full reason of the highlighted one and shortcut hints.
func (m Model) objectsView() string {
	r := m.objectsRect()
	o := m.ed.objects
	innerW, h := r.W-2, m.objectsListH()
	top := term.ScrollTop(o.top, o.cur, h, len(o.shown))
	cols := m.objectColumns(innerW)
	cell := func(s string, w int) string { return padRight(ansi.Truncate(s, w, m.glyphs.Ellipsis), w) }

	// stateCell is the state column, already padded and styled
	line := func(num, stateCell, kind, name, ns, version string) string {
		parts := []string{padRight(num, cols.num), stateCell, cell(kind, cols.kind), cell(name, cols.name)}
		if cols.ns > 0 {
			parts = append(parts, cell(ns, cols.ns))
		}
		if cols.version > 0 {
			parts = append(parts, cell(version, cols.version))
		}
		return strings.Join(parts, "  ")
	}
	lines := []string{o.input.View(), m.theme.Dim.Render(ansi.Truncate(line("#", cell("state", cols.state), "kind", "name", "namespace", "version"), innerW, ""))}
	if len(o.shown) == 0 {
		lines = append(lines, m.theme.Dim.Render("no object matches"))
	}
	objs := m.ed.ws.Objects()
	for j := top; j < len(o.shown) && j < top+h; j++ {
		i := o.shown[j]
		obj := objs[i]
		state, st := m.objectState(obj)
		num := strconv.Itoa(i + 1)
		if j == o.cur {
			text := ansi.Truncate(line(num, cell(state, cols.state), obj.Kind(), obj.Name(), obj.Namespace(), obj.APIVersion()), innerW, m.glyphs.Ellipsis)
			lines = append(lines, m.theme.Current.Render(text)+m.theme.Pad(innerW-lipgloss.Width(text)))
			continue
		}
		text := line(num, st.Render(cell(state, cols.state)), obj.Kind(), obj.Name(), obj.Namespace(), obj.APIVersion())
		lines = append(lines, ansi.Truncate(text, innerW, m.glyphs.Ellipsis))
	}
	body := fit(strings.Join(lines, "\n"), innerW, r.H-5)
	hint := ""
	if i := m.highlighted(); i >= 0 {
		obj := objs[i]
		hint = obj.Identity() + " (" + obj.APIVersion() + ")"
		if obj.State() == edit.StateInvalid {
			hint = obj.Reason()
		}
	}
	if o.note != "" {
		hint = o.note
	}
	hint = ansi.Truncate(hint, innerW, m.glyphs.Ellipsis)
	shortcuts := []string{
		"enter open  esc clear/close  up/down pgup/pgdn select",
		"ctrl+n new  ctrl+d delete  alt+up/down move",
	}
	footer := []string{hint}
	for _, line := range shortcuts {
		footer = append(footer, ansi.Truncate(line, innerW, m.glyphs.Ellipsis))
	}
	box := m.theme.Overlay.Width(r.W).Height(r.H).Render(body + "\n" + m.theme.Dim.Render(strings.Join(footer, "\n")))
	return m.belowHeader(box, r)
}

// objectsClick highlights the object under the pointer; a click outside
// the box closes it (Q17: enter opens, a click never does).
func (m *Model) objectsClick(x, y int) {
	r := m.objectsRect()
	if !r.Contains(x, y) {
		m.closeEditOverlay()
		return
	}
	o := &m.ed.objects
	h := m.objectsListH()
	top := term.ScrollTop(o.top, o.cur, h, len(o.shown))
	if i := top + y - r.Y - 3; i >= top && i < len(o.shown) && i < top+h {
		o.cur, o.top = i, top
	}
}

// moveHighlighted swaps the highlighted object with its neighbour; the
// highlight follows it.
func (m Model) moveHighlighted(d int) (tea.Model, tea.Cmd) {
	i := m.highlighted()
	if i < 0 {
		return m, nil
	}
	if _, err := m.ed.ws.Move(i, d); err != nil {
		m.ed.objects.note = err.Error()
		return m, nil
	}
	m.showCurrent()
	m.filterObjects(i + d)
	return m, nil
}

// showCurrent puts the workspace's current object on the screen. An object
// whose schema is not loaded cannot be shown, so the nearest one that is
// takes its place.
func (m *Model) showCurrent() {
	ws := m.ed.ws
	objs := ws.Objects()
	if !objs[ws.Index()].Bound() {
		for d := 1; d < len(objs); d++ {
			for _, i := range []int{ws.Index() + d, ws.Index() - d} {
				if i >= 0 && i < len(objs) && objs[i].Bound() && ws.SetCurrent(i) == nil {
					d = len(objs)
					break
				}
			}
		}
	}
	if cur := ws.Current(); cur.Bound() {
		m.setObject(cur)
	}
	m.clearSelection()
	m.ed.extFailed = nil
	m.syncEdit()
}

// afterJournal shows the object an undo or redo ended in.
func (m *Model) afterJournal() {
	m.showCurrent()
	m.ed.status, m.ed.statusErr = m.ed.ws.UndoNote(), false
}

// dupObject inserts a copy of object i after it; the copy opens when its
// schema is loaded.
func (m *Model) dupObject(i int) {
	if why := m.switchBlocked(); why != "" {
		m.editProblem(why)
		return
	}
	o, err := m.ed.ws.Duplicate(i)
	if err != nil {
		m.editProblem(err.Error())
		return
	}
	if doc, ok := m.docs[o.APIVersion()]; ok && o.State() == edit.StateUnbound {
		_ = m.bindObject(o, doc)
	}
	m.showCurrent()
	m.editNotice("duplicated " + o.Identity())
}

// moveObject swaps object i with its neighbour d.
func (m *Model) moveObject(i, d int) {
	if why := m.switchBlocked(); why != "" {
		m.editProblem(why)
		return
	}
	if _, err := m.ed.ws.Move(i, d); err != nil {
		m.editNotice(err.Error())
		return
	}
	m.showCurrent()
}

// askDelete asks before object i is removed from the file.
func (m *Model) askDelete(i int) {
	objs := m.ed.ws.Objects()
	switch {
	case i < 0 || i >= len(objs):
		return
	case len(objs) == 1:
		m.editProblem("a file needs at least one object")
		m.ed.confirmBack = false
		return
	}
	if why := m.switchBlocked(); why != "" {
		m.editProblem(why)
		return
	}
	others := 0
	for j, o := range objs {
		if j != i && o.Bound() {
			others++
		}
	}
	if others == 0 {
		m.editProblem("wait until another object has its schema before deleting this one")
		return
	}
	m.ed.pendingDelete = objs[i]
	m.openConfirm(&confirm{
		text: "Delete " + objs[i].Identity() + "?",
		choices: []confirmChoice{
			{"y", "delete", confirmDeleteObject},
			{"esc", "cancel", confirmStay},
		},
	})
}

// deleteObject removes the object a confirmation was about.
func (m *Model) deleteObject(o *edit.Object) {
	for i, x := range m.ed.ws.Objects() {
		if x != o {
			continue
		}
		if err := m.ed.ws.Delete(i); err != nil {
			m.editProblem(err.Error())
			return
		}
		m.showCurrent()
		m.editNotice("deleted " + o.Identity())
		return
	}
}

// askCleanAll asks before cleaning every editable object for apply. It
// captures the objects first, like askNormalizeAll, and names how many
// objects and fields the clean touches.
func (m *Model) askCleanAll() {
	if m.ed.ws.Len() == 1 {
		m.ed.s.Clean()
		return
	}
	var objects []*edit.Object
	fields := 0
	for _, o := range m.ed.ws.Objects() {
		if !o.Bound() {
			continue
		}
		if n := o.Session().Editor().CleanCount(); n > 0 {
			objects = append(objects, o)
			fields += n
		}
	}
	if len(objects) == 0 {
		m.ed.status = "nothing to clean"
		return
	}
	m.ed.pendingClean = objects
	text := "Clean " + plural(len(objects), "object") + " (" + plural(fields, "field") + ")?"
	if skipped := m.ed.ws.Len() - len(m.boundObjects()); skipped > 0 {
		text += " " + plural(skipped, "object") + " without a usable schema will be skipped."
	}
	m.openConfirm(&confirm{
		text: text,
		choices: []confirmChoice{
			{"y", "clean", confirmCleanAll},
			{"esc", "cancel", confirmStay},
		},
	})
}

// boundObjects are the objects that have a schema.
func (m Model) boundObjects() []*edit.Object {
	var out []*edit.Object
	for _, o := range m.ed.ws.Objects() {
		if o.Bound() {
			out = append(out, o)
		}
	}
	return out
}

// askNormalizeAll captures the editable objects before asking, so schemas
// loaded while the dialog is open do not change the confirmed scope.
func (m *Model) askNormalizeAll() {
	if m.ed.ws.Len() == 1 {
		m.ed.s.Normalize()
		return
	}
	var objects []*edit.Object
	for _, o := range m.ed.ws.Objects() {
		if o.Bound() {
			objects = append(objects, o)
		}
	}
	m.ed.pendingNormalize = objects
	text := "Normalize all " + plural(len(objects), "editable object") + "?"
	if skipped := m.ed.ws.Len() - len(objects); skipped > 0 {
		text += " " + plural(skipped, "object") + " without a usable schema will be skipped."
	}
	m.openConfirm(&confirm{
		text: text,
		choices: []confirmChoice{
			{"y", "normalize", confirmNormalizeAll},
			{"esc", "cancel", confirmStay},
		},
	})
}
