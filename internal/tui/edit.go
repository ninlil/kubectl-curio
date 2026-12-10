package tui

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/ninlil/kubectl-curio/internal/cluster"
	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/term"
)

// markerWidth is the width of the editor's marker column: the problem
// glyph, the modified or read-only glyph, and a space.
const markerWidth = 3

// editOverlay is a modal box over the edit screen.
type editOverlay int

const (
	editOverlayNone editOverlay = iota
	editOverlayHelp
	editOverlayDetails
	editOverlayCopy
	editOverlayPicker
	editOverlayYAML
	editOverlayConfirm
	editOverlayProblems
	editOverlayCommand
	editOverlayObjects
	editOverlayKind
	editOverlayView // the view dialog; layered over the screen, not a replacement
	editOverlayDiff
)

// editScreen is the file editor: the object of a file as a schema tree, in
// browse mode (keys are commands) or edit mode (keys go to the input).
type editScreen struct {
	ws  *edit.Workspace
	obj *edit.Object
	s   *edit.Session
	doc *schema.Document

	input    textinput.Model
	editing  bool   // edit mode: the input holds the selected value
	failed   bool   // a commit failed; the text is checked on every key
	inputErr string // problem of the input text in edit mode

	top      int
	views    map[*edit.Object]int // the scroll position of each object
	wheelSeq int
	helpTop  int // first line of the help overlay

	overlay  editOverlay
	pick     *enumPicker
	yaml     yamlView
	diff     diffView
	confirm  *confirm
	copy     copyMenu
	detail   detailView
	problems problemsOverlay
	cmd      cmdLine
	objects  objectsOverlay
	kind     kindPicker
	find     findPrompt
	saveAs   string // target of a save as, until it is written or cancelled

	discovering      bool           // the resource list is being read for a new object
	newAfter         int            // the object that new object follows
	pendingDelete    *edit.Object   // the object a delete confirmation is about
	pendingNormalize []*edit.Object // the objects a normalize confirmation is about
	pendingClean     []*edit.Object // the objects a clean confirmation is about
	confirmBack      bool           // the objects list reopens after the confirmation

	status    string // result of the last screen action, such as a save
	statusErr bool

	ext       *extEdit   // the row in the external editor
	extFailed *extFailed // text from the editor that could not be set
}

// onEditDoc binds the file's object to the loaded schema and opens the
// edit screen; any error ends the program.
func (m Model) onEditDoc(msg editDocMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil {
		return m.fail(cluster.Friendly(msg.err))
	}
	m.docs[msg.apiVersion] = msg.doc
	if res := msg.newFile; res != nil {
		ws, err := edit.NewSkeleton(m.cfg.NewFile.Path, msg.doc, res.Entry.GroupVersion(), res.Entry.Kind)
		if err != nil {
			return m.fail(fmt.Errorf("%s: %w", m.cfg.NewFile.Path, err))
		}
		ws.SetRelax(m.cfg.Relax)
		m.cfg.File = ws
		return m.showEdit(msg.doc, res.FieldPath)
	}
	var path []string
	if m.cfg.Resource != "" {
		path = strings.Split(m.cfg.Resource, ".")
	}
	return m.showEdit(msg.doc, path)
}

// showEdit opens the edit screen on cfg.File at the field path; a new file
// starts on metadata.name. The first object has its schema; the other
// group-versions of the file are loaded in the background.
func (m Model) showEdit(doc *schema.Document, path []string) (tea.Model, tea.Cmd) {
	ws := m.cfg.File
	ws.SetRelax(m.cfg.Relax)
	obj := ws.Current()
	if !obj.Bound() {
		if err := m.bindObject(obj, doc); err != nil {
			return m.fail(fmt.Errorf("%s: %w", ws.SourceName(), err))
		}
	}
	s := obj.Session()
	s.SetOrder(m.cfg.Order)
	switch {
	case len(path) > 0:
		if err := s.GoTo(path); err != nil {
			return m.fail(err)
		}
	case ws.New():
		s.Select(edit.Path{"metadata", "name"})
	}
	in := textinput.New()
	in.Prompt = ""
	m.ed = editScreen{ws: ws, views: make(map[*edit.Object]int), input: in, detail: newDetailView()}
	if m.cfg.SchemaNote != "" {
		m.ed.status, m.ed.statusErr = m.cfg.SchemaNote, true
	}
	m.view.hideUnset = s.HideUnset() // a field path that needs unset fields turned them on
	m.setObject(obj)
	m.state = stateEdit
	m.clearSelection()
	m.bindLoaded()
	m.relayoutEdit()
	return m, m.loadMissingDocs()
}

// bindObject binds o to doc and gives its session the field order of the
// screen.
func (m *Model) bindObject(o *edit.Object, doc *schema.Document) error {
	if err := o.Bind(doc); err != nil {
		return err
	}
	o.Session().SetOrder(m.cfg.Order)
	m.applyView(o.Session())
	return nil
}

// bindLoaded binds every object waiting for a schema that is loaded; one
// that cannot be bound becomes not openable, with the reason.
func (m *Model) bindLoaded() {
	for _, o := range m.ed.ws.Objects() {
		if doc, ok := m.docs[o.APIVersion()]; ok && o.State() == edit.StateUnbound {
			_ = m.bindObject(o, doc) // a failure is the object's reason
		}
	}
}

// loadMissingDocs loads the document of every apiVersion of the file that
// is not loaded yet, one request each.
func (m Model) loadMissingDocs() tea.Cmd {
	seen := make(map[string]bool)
	var cmds []tea.Cmd
	for _, o := range m.ed.ws.Objects() {
		av := o.APIVersion()
		if o.State() != edit.StateUnbound || av == "" || seen[av] {
			continue
		}
		if _, ok := m.docs[av]; ok {
			continue
		}
		seen[av] = true
		cmds = append(cmds, loadObjDocCmd(m.ctx, m.cfg.Source, av))
	}
	return tea.Batch(cmds...)
}

// onObjDoc takes a document loaded in the background and binds the objects
// that waited for it; a failed load makes those objects not openable and
// says so once.
func (m Model) onObjDoc(msg objDocMsg) (tea.Model, tea.Cmd) {
	if m.state != stateEdit {
		return m, nil
	}
	if msg.err != nil {
		reason := fmt.Sprintf("schema for %s could not be loaded: %s", msg.apiVersion, cluster.Friendly(msg.err))
		for _, o := range m.ed.ws.Objects() {
			if o.APIVersion() == msg.apiVersion && o.State() == edit.StateUnbound {
				o.SetInvalid(reason)
			}
		}
		m.ed.status, m.ed.statusErr = reason, true
		return m, nil
	}
	m.docs[msg.apiVersion] = msg.doc
	m.bindLoaded()
	return m, nil
}

// setObject makes o the object on the screen, keeping the scroll position
// of the one it replaces.
func (m *Model) setObject(o *edit.Object) {
	if m.ed.obj != nil {
		m.ed.views[m.ed.obj] = m.ed.top
	}
	m.ed.obj, m.ed.s = o, o.Session()
	m.ed.doc = m.docs[o.APIVersion()]
	m.ed.top = m.ed.views[o]
	m.editKeys.setOrder(m.ed.s.Order().String())
	m.applyView(m.ed.s)
	m.editKeys.setHidden(m.ed.s.ShowHidden())
	m.editKeys.setUnset(m.view.hideUnset)
	if m.width > 0 {
		m.syncEdit()
		m.syncEditDetail(true)
	}
}

// rebind binds the object of fresh, the file read again, and takes it
// over, keeping the selected path when it still exists. On error nothing
// changes.
func (m *Model) rebind(fresh *edit.Workspace) error {
	keep := m.ed.s.Row().Path
	order := m.ed.s.Order()
	fresh.SetRelax(m.cfg.Relax)
	fresh.SelectLike(m.ed.ws)
	obj := fresh.Current()
	doc, ok := m.docs[obj.APIVersion()]
	if !ok {
		return fmt.Errorf("the schema of %s is not loaded", obj.APIVersion())
	}
	if err := m.bindObject(obj, doc); err != nil {
		return err
	}
	m.ed.ws.Replace(fresh)
	m.ed.views = make(map[*edit.Object]int)
	m.ed.obj = nil
	m.setObject(m.ed.ws.Current())
	m.bindLoaded()
	for _, o := range m.ed.ws.Objects() {
		if o.Bound() {
			o.Session().SetOrder(order)
		}
	}
	m.ed.s.Select(keep)
	m.ed.editing, m.ed.failed, m.ed.inputErr = false, false, ""
	m.editKeys.setOrder(order.String())
	m.syncEdit()
	m.syncEditDetail(true)
	return nil
}

func (m *Model) relayoutEdit() {
	if m.ed.s == nil {
		return
	}
	m.syncEdit()
	m.syncEditDetail(true)
	if m.ed.editing {
		m.layoutInput()
	}
	if m.ed.pick != nil {
		m.ed.pick.resize(m.pickerSize())
	}
	if m.ed.overlay == editOverlayYAML {
		m.ed.yaml.resize(m.geometry())
	}
	if m.ed.overlay == editOverlayDiff {
		m.ed.diff.resize(m.geometry())
	}
	if m.ed.overlay == editOverlayCommand {
		m.layoutCmd()
	}
	if m.ed.overlay == editOverlayKind {
		m.layoutKind()
	}
	if m.ed.overlay == editOverlayObjects {
		m.layoutObjects()
		m.ed.objects.top = term.ScrollTop(m.ed.objects.top, m.ed.objects.cur, m.objectsListH(), len(m.ed.objects.shown))
	}
}

// syncEdit keeps the cursor row inside the visible window and the details
// in step with the selection.
func (m *Model) syncEdit() {
	m.syncEditTop()
	m.syncEditDetail(false)
}

func (m *Model) syncEditTop() {
	g := m.geometry()
	cursor, n := m.ed.s.Cursor(), len(m.ed.s.Rows())
	if at, _, ok := m.keyStepRow(); ok {
		cursor, n = at, n+1
	}
	m.ed.top = term.ScrollTop(m.ed.top, cursor, g.treeH, n)
}

// syncEditDetail fills the details for the selected row, wrapped to the
// pane or overlay that shows them.
func (m *Model) syncEditDetail(force bool) {
	g := m.geometry()
	w, h := g.detailW, g.detailH
	if m.ed.overlay == editOverlayDetails {
		w, h = g.overlayW-2, g.overlayH-3
	}
	w, h = max(w, 1), max(h, 1)
	src := editDetail(m.ed.s)
	if src != m.ed.detail.src && (m.drag.pane == paneDetails || m.drag.pane == paneOverlay) {
		m.clearSelection()
	}
	if force {
		m.ed.detail.lines = nil
	}
	m.ed.detail.set(src, w, h)
}

// editDetail is the details text of the selected row: the field's details
// with the editor facts and the row's problems below the type line.
func editDetail(s *edit.Session) string {
	r := s.Row()
	d := r.Field.Detail()
	switch r.Kind {
	case edit.RowEntry:
		d = r.Name + ": " + r.Value
	case edit.RowUnknown:
		d = r.Name + ": unknown field"
	}
	if facts := s.DetailFacts(); len(facts) > 0 {
		head, rest, found := strings.Cut(d, "\n\n")
		d = head + "\n" + strings.Join(facts, "\n")
		if found {
			d += "\n\n" + rest
		}
	}
	if r.DecodedFull != "" {
		d += "\n\nDecoded:\n" + r.DecodedFull
	}
	return d
}

// startEdit opens edit mode on the selected text row: an unset field is
// activated and starts empty.
func (m *Model) startEdit() {
	s := m.ed.s
	if !s.CanEdit() {
		return
	}
	if !s.Row().Set && !s.Active() {
		s.Activate()
	}
	m.ed.editing, m.ed.failed, m.ed.inputErr = true, false, ""
	m.ed.input.SetStyles(m.theme.EditInputFor(s.Row().OwnMark, s.Row().ValueRole()))
	m.ed.input.SetValue(s.Text())
	m.ed.input.CursorEnd()
	m.ed.input.Focus()
	m.layoutInput()
}

// stopEdit returns to browse mode.
func (m *Model) stopEdit() {
	m.ed.editing, m.ed.failed, m.ed.inputErr = false, false, ""
	m.ed.input.Blur()
}

// layoutInput sizes the input to the space after the row's prefix.
func (m *Model) layoutInput() {
	g := m.geometry()
	prefix := m.ed.s.Row().Prefix(m.glyphs)
	if m.ed.s.Stage() == edit.StageKey {
		_, depth, add := m.keyStepRow()
		if !add {
			depth = m.ed.s.Row().Depth
		}
		prefix = spaces(2*depth+2) + keyPrompt
	}
	m.ed.input.SetWidth(max(g.treeW-markerWidth-lipgloss.Width(prefix)-1, 1))
}

// quitFlow quits, asking first when there are unsaved changes (RUL-009).
func (m Model) quitFlow() (tea.Model, tea.Cmd) {
	if m.ed.ws.QuitState() == edit.QuitUnsaved {
		saveLabel := "save and quit"
		if m.ed.ws.Stdin() {
			saveLabel = "save as"
		}
		m.openConfirm(&confirm{
			text: m.ed.ws.SourceName() + " has unsaved changes.",
			choices: []confirmChoice{
				{"y", saveLabel, confirmSaveQuit},
				{"n", "quit without saving", confirmQuit},
				{"esc", "stay", confirmStay},
			},
		})
		return m, nil
	}
	return m.finishQuit()
}

// finishQuit ends the program; with --print the YAML is kept for Result.
func (m Model) finishQuit() (tea.Model, tea.Cmd) {
	if m.cfg.Print {
		m.result = string(m.ed.ws.Bytes())
	}
	return m.quit()
}

// saveFlow starts a save: it checks the file on disk first, then asks the
// questions of RUL-008 when needed. An object from stdin has no file, so it
// asks for a file name instead.
func (m Model) saveFlow(then afterSave) (tea.Model, tea.Cmd) {
	m.ed.saveAs = ""
	if m.ed.ws.Stdin() {
		return m, m.promptSaveAs(then, edit.StdinName+" has no file: enter a file name")
	}
	return m, diskCheckCmd(m.ed.ws.DiskCheck(), m.ed.ws.ErrorCount(), m.ed.ws.ErrorSummary(), then)
}

// saveAsFlow saves the object to another file (:w FILE): an existing
// target is overwritten only after asking; then the file is the new one.
func (m Model) saveAsFlow(path string, then afterSave) (tea.Model, tea.Cmd) {
	m.ed.saveAs = path
	return m, diskCheckCmd(m.ed.ws.DiskCheckAt(path), m.ed.ws.ErrorCount(), m.ed.ws.ErrorSummary(), then)
}

func (m Model) onDiskChecked(msg diskCheckedMsg) (tea.Model, tea.Cmd) {
	switch {
	case m.state != stateEdit:
		return m, nil
	case msg.err != nil:
		m.ed.saveAs = ""
		m.ed.status, m.ed.statusErr = msg.err.Error(), true
		return m, nil
	case msg.changed:
		m.askChangedOnDisk(msg.then)
		return m, nil
	case msg.errors > 0:
		m.openConfirm(&confirm{
			text: msg.summary + "; save anyway?",
			choices: []confirmChoice{
				{"y", "save anyway", confirmSaveAnyway},
				{"esc", "cancel", confirmStay},
			},
			then: msg.then,
		})
		return m, nil
	}
	return m.startSave(edit.SaveOptions{}, msg.then)
}

func (m *Model) askChangedOnDisk(then afterSave) {
	if m.ed.saveAs != "" {
		m.openConfirm(&confirm{
			text: m.ed.saveAs + " exists.",
			choices: []confirmChoice{
				{"o", "overwrite", confirmOverwrite},
				{"esc", "cancel", confirmStay},
			},
			then: then,
		})
		return
	}
	m.openConfirm(&confirm{
		text: m.ed.ws.Path() + " changed on disk since it was read.",
		choices: []confirmChoice{
			{"o", "overwrite", confirmOverwrite},
			{"r", "reload", confirmReload},
			{"esc", "cancel", confirmStay},
		},
		then: then,
	})
}

func (m Model) startSave(opt edit.SaveOptions, then afterSave) (tea.Model, tea.Cmd) {
	for _, o := range m.ed.ws.Objects() {
		if o.Bound() && o.Session().Order() != schema.OrderFile {
			m.openConfirm(&confirm{
				text: "Save with existing file key order or each object's displayed order? File-mode objects and objects without a schema keep their key order.",
				choices: []confirmChoice{
					{"f", "file order", confirmSaveFileOrder},
					{"d", "display order", confirmSaveDisplayOrder},
					{"esc", "cancel", confirmStay},
				},
				then: then, saveOpt: opt,
			})
			return m, nil
		}
	}
	return m.prepareSave(opt, then)
}

func (m Model) prepareSave(opt edit.SaveOptions, then afterSave) (tea.Model, tea.Cmd) {
	opt.Backup = m.cfg.Backup
	prepare := m.ed.ws.PrepareSave
	if path := m.ed.saveAs; path != "" {
		prepare = func(opt edit.SaveOptions) (*edit.SaveJob, error) { return m.ed.ws.PrepareSaveAs(path, opt) }
	}
	job, err := prepare(opt)
	if err != nil {
		m.ed.saveAs = ""
		m.ed.status, m.ed.statusErr = err.Error(), true
		return m, nil
	}
	return m, saveCmd(job, then)
}

func (m Model) onSaved(msg savedMsg) (tea.Model, tea.Cmd) {
	switch {
	case m.state != stateEdit:
		return m, nil
	case errors.Is(msg.err, edit.ErrChangedOnDisk):
		m.askChangedOnDisk(msg.then)
		return m, nil
	case msg.err != nil:
		m.ed.saveAs = ""
		m.ed.status, m.ed.statusErr = msg.err.Error(), true
		return m, nil
	}
	m.ed.saveAs = ""
	m.ed.ws.FinishSave(msg.job)
	m.ed.status, m.ed.statusErr = "saved "+m.ed.ws.SourceName(), false
	if bp := msg.job.BackupPath(); bp != "" {
		m.ed.status += ", backup " + bp
	}
	if msg.then == afterQuit {
		return m.quitFlow() // asks again when something changed during the save
	}
	return m, nil
}

// reloadFlow reads the file again, asking first when there are unsaved
// changes.
func (m Model) reloadFlow() (tea.Model, tea.Cmd) {
	if m.ed.ws.Stdin() {
		m.ed.status, m.ed.statusErr = edit.ErrNoFileReload.Error(), true
		return m, nil
	}
	if m.ed.ws.Dirty() && (!m.ed.ws.New() || m.ed.s.Dirty()) {
		m.openConfirm(&confirm{
			text: "Drop the unsaved changes and read " + m.ed.ws.Path() + " again?",
			choices: []confirmChoice{
				{"y", "reload", confirmReload},
				{"esc", "cancel", confirmStay},
			},
		})
		return m, nil
	}
	return m, reloadCmd(m.ctx, m.ed.ws.Path(), m.cfg.Schemas, m.cfg.Source)
}

func (m Model) onReloaded(msg reloadedMsg) (tea.Model, tea.Cmd) {
	if m.state != stateEdit {
		return m, nil
	}
	if msg.err == nil {
		for _, gv := range msg.changed {
			delete(m.docs, gv)
		}
		maps.Copy(m.docs, msg.docs)
		if len(msg.changed) > 0 {
			m.catalog = nil // the kinds of the file's CRDs changed: discover again
		}
		msg.err = m.rebind(msg.ws)
	}
	var load tea.Cmd
	if msg.err == nil {
		load = m.loadMissingDocs()
	}
	if msg.err != nil && m.ed.ws.New() && errors.Is(msg.err, fs.ErrNotExist) {
		m.ed.status, m.ed.statusErr = "reload: "+m.ed.ws.Path()+" does not exist yet", true
		return m, nil
	}
	if msg.err != nil {
		m.ed.status, m.ed.statusErr = "reload: "+msg.err.Error(), true
		return m, nil
	}
	m.ed.status, m.ed.statusErr = "reloaded "+m.ed.ws.Path(), false
	if msg.note != "" {
		m.ed.status, m.ed.statusErr = m.ed.status+"; "+msg.note, true
	}
	return m, load
}

// runConfirm does what the chosen answer of a confirmation says.
func (m Model) runConfirm(a confirmAction, then afterSave, opt edit.SaveOptions) (tea.Model, tea.Cmd) {
	switch a {
	case confirmStay:
		m.ed.saveAs = ""
		m.ed.pendingNormalize, m.ed.pendingClean = nil, nil
	case confirmSaveFileOrder:
		return m.prepareSave(opt, then)
	case confirmSaveDisplayOrder:
		for _, o := range m.ed.ws.Objects() {
			if o.Bound() {
				o.Session().NormalizeDisplayed()
			}
		}
		m.syncEdit()
		return m.prepareSave(opt, then)
	case confirmNormalizeAll:
		for _, o := range m.ed.pendingNormalize {
			o.Session().Normalize()
		}
		m.ed.status = "normalized " + plural(len(m.ed.pendingNormalize), "object")
		m.ed.pendingNormalize = nil
		m.syncEdit()
	case confirmCleanAll:
		fields := 0
		for _, o := range m.ed.pendingClean {
			if rep, ok := o.Session().Clean(); ok {
				fields += rep.Count()
			}
		}
		m.ed.status = "cleaned " + plural(len(m.ed.pendingClean), "object") + ", removed " + plural(fields, "field")
		m.ed.pendingClean = nil
		m.syncEdit()
	case confirmDeleteObject:
		m.deleteObject(m.ed.pendingDelete)
		m.ed.pendingDelete = nil
	case confirmSaveQuit:
		return m.saveFlow(afterQuit)
	case confirmQuit:
		return m.finishQuit()
	case confirmSaveAnyway:
		return m.startSave(edit.SaveOptions{}, then)
	case confirmOverwrite:
		return m.startSave(edit.SaveOptions{Overwrite: true}, then)
	case confirmReload:
		return m, reloadCmd(m.ctx, m.ed.ws.Path(), m.cfg.Schemas, m.cfg.Source)
	}
	return m, nil
}
