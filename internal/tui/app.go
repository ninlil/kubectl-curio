package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/ninlil/kubectl-curio/internal/catalog"
	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/cluster"
	"github.com/ninlil/kubectl-curio/internal/crd"
	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/term"
)

// Config is what the program needs to start.
type Config struct {
	Source     cluster.Source
	Resource   string       // name[.field.path] from the command line; empty opens the picker
	APIVersion string       // --api-version
	ASCII      bool         // use ASCII borders and symbols
	Order      schema.Order // --order; OrderFile means conventional while browsing
	Theme      string       // from ResolveTheme; empty means ansi, rich asks the terminal for its background
	NoColor    bool         // the terminal shows no colors (NO_COLOR)
	Mouse      bool         // capture the mouse at start (--mouse)
	Clipboard  clip.Mode    // --clipboard

	// File is the opened file of the editor (-f); then Resource is a field
	// path in its object and no discovery runs.
	File *edit.Workspace
	// NewFile starts the editor on a new object for a file that does not
	// exist yet (-f FILE RESOURCE); discovery resolves the resource first.
	NewFile *NewFile
	// Print keeps the edited YAML for Result when the editor quits with q.
	Print bool
	// Relax reports the curated Kubernetes rules as warnings (--relax).
	Relax bool
	// Backup keeps the previous bytes of the file as FILE~ on the first save
	// to a path (--backup).
	Backup bool
	// Schemas is Source when it adds the CRDs of files (--schema, the CRDs of
	// the edited file); a reload gives it the CRDs of the reloaded file.
	Schemas *crd.Source
	// SchemaNote is what was wrong with the CRDs of the edited file when it
	// was opened, shown on the status line.
	SchemaNote string
}

// NewFile is a file to create with a skeleton of a resource.
type NewFile struct {
	Path       string
	Resource   string // name[.field.path], as on the command line
	APIVersion string // --api-version
}

type state int

const (
	stateLoading state = iota // discovering the cluster
	statePicker
	stateTree
	stateEdit   // the file editor
	stateFailed // an error ends the program; see Model.Err
)

// Model is the root model of the application.
type Model struct {
	cfg    Config
	ctx    context.Context
	cancel context.CancelFunc

	glyphs   term.Glyphs
	theme    Theme
	keys     keyMap
	editKeys editKeyMap
	help     help.Model
	spinner  spinner.Model

	width, height int

	state    state
	opening  bool // a document is being fetched for a resource
	catalog  *catalog.Catalog
	failures []cluster.GroupFailure
	docs     map[string]*schema.Document
	order    schema.Order // field order of the tree, kept across resources
	err      error
	notice   string

	// flash is a short message about the last action (copied text, the
	// mouse toggle); the next key press or click clears it.
	flash    string
	flashErr bool
	mouse    bool // mouse capture is on
	drag     dragState
	targets  clip.Targets // where copied text goes

	// askBackground is set while a rich theme waits for the terminal
	// background color; held is a discovery that arrived in the meantime.
	askBackground bool
	held          *discoveredMsg
	heldDoc       *editDocMsg

	picker picker
	tv     treeScreen
	ed     editScreen

	// view are the view settings (T, z); they belong to the program, not
	// to a screen, so they outlive switching objects and resources.
	view   viewSettings
	result string // printed after the program ends; see Result

	// register is the editor's copy for paste (yy, p, P); it never reads
	// the system clipboard.
	register edit.Register
}

// spinnerTick starts the spinner animation. Tests replace it, because a tick
// command sleeps before it delivers its message.
var spinnerTick = func(s spinner.Model) tea.Cmd { return s.Tick }

// New creates the model; the program starts by discovering the cluster.
func New(cfg Config) Model {
	glyphs := term.UnicodeGlyphs
	if cfg.ASCII {
		glyphs = term.ASCIIGlyphs
	}
	themeName, askBackground := cfg.Theme, cfg.Theme == ThemeRich
	if askBackground {
		themeName = ThemeRichDark // until the terminal says otherwise
	}
	theme := NewTheme(themeName, cfg.ASCII, cfg.NoColor)

	h := help.New()
	h.Styles = theme.Help
	h.ShortSeparator = " • "
	if cfg.ASCII {
		h.ShortSeparator = " | "
	}
	h.Ellipsis = glyphs.Ellipsis

	order := cfg.Order
	if order == schema.OrderFile {
		order = schema.OrderConventional
	}
	keys := newKeyMap(cfg.ASCII)
	keys.setOrder(order)
	keys.setMouse(cfg.Mouse)
	editKeys := newEditKeyMap(cfg.ASCII)
	editKeys.setMouse(cfg.Mouse)

	ctx, cancel := context.WithCancel(context.Background())
	return Model{
		cfg: cfg, ctx: ctx, cancel: cancel,
		glyphs: glyphs, theme: theme, keys: keys, editKeys: editKeys, help: h,
		spinner: spinner.New(),
		docs:    make(map[string]*schema.Document),
		order:   order,
		mouse:   cfg.Mouse,
		targets: clip.Plan(cfg.Clipboard, clipEnv()),

		askBackground: askBackground,
	}
}

// Err is the error that ended the program, if any. It is meant to be printed
// after the terminal is restored.
func (m Model) Err() error { return m.err }

// Result is the edited YAML to print after the program ends: set when the
// editor quits with q and Config.Print is on.
func (m Model) Result() string { return m.result }

// Init starts the discovery, or with a file the loading of its schema, and
// the spinner, and asks the terminal for its background color when a rich
// theme has to be picked.
func (m Model) Init() tea.Cmd {
	load := discoverCmd(m.ctx, m.cfg.Source)
	if m.cfg.File != nil {
		load = loadEditDocCmd(m.ctx, m.cfg.Source, m.cfg.File.Current().APIVersion())
	}
	cmds := []tea.Cmd{spinnerTick(m.spinner), load}
	if m.askBackground {
		cmds = append(cmds, tea.RequestBackgroundColor)
	}
	return tea.Batch(cmds...)
}

func (m Model) busy() bool { return m.state == stateLoading || m.opening }

// Update handles messages.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.clearSelection() // the text is laid out again
		m.relayout()
		return m, nil
	case spinner.TickMsg:
		if !m.busy() {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case externalDoneMsg:
		return m.onExternalDone(msg)
	case editDocMsg:
		if m.askBackground {
			m.heldDoc = &msg
			return m, backgroundWait()
		}
		return m.onEditDoc(msg)
	case objDocMsg:
		return m.onObjDoc(msg)
	case newObjDocMsg:
		return m.onNewObjDoc(msg)
	case discoveredMsg:
		if m.askBackground {
			m.held = &msg
			return m, backgroundWait()
		}
		return m.onDiscovered(msg)
	case tea.BackgroundColorMsg:
		if m.askBackground && !msg.IsDark() {
			m.theme = NewTheme(ThemeRichLight, m.cfg.ASCII, m.cfg.NoColor)
			m.help.Styles = m.theme.Help
		}
		return m.backgroundKnown()
	case backgroundTimeoutMsg:
		return m.backgroundKnown()
	case docLoadedMsg:
		return m.onDocLoaded(msg)
	case tea.KeyPressMsg:
		return m.onKey(msg)
	case tea.MouseMsg:
		return m.onMouse(msg)
	case wheelTickMsg:
		return m.onWheelTick(msg)
	case autoTickMsg:
		return m.onAutoTick(msg)
	case diskCheckedMsg:
		return m.onDiskChecked(msg)
	case savedMsg:
		return m.onSaved(msg)
	case reloadedMsg:
		return m.onReloaded(msg)
	case clipboardErrMsg:
		m.flash, m.flashErr = "copy failed: "+msg.err.Error(), true
		return m, nil
	}
	return m.forward(msg)
}

// backgroundKnown ends the wait for the background color: the reply came, or
// it is too late. Later replies do not change the theme, so the screen never
// changes colors after loading.
func (m Model) backgroundKnown() (tea.Model, tea.Cmd) {
	if !m.askBackground {
		return m, nil
	}
	m.askBackground = false
	if held := m.held; held != nil {
		m.held = nil
		return m.onDiscovered(*held)
	}
	if held := m.heldDoc; held != nil {
		m.heldDoc = nil
		return m.onEditDoc(*held)
	}
	return m, nil
}

func (m Model) onDiscovered(msg discoveredMsg) (tea.Model, tea.Cmd) {
	if m.state == stateEdit {
		return m.onKindDiscovered(msg) // the resource list for a new object
	}
	if msg.err != nil {
		return m.fail(cluster.Friendly(msg.err))
	}
	m.catalog = catalog.New(msg.discovery)
	m.failures = msg.failures
	m.picker = newPicker(m.catalog.Preferred(), m.theme)
	m.relayout()

	if nf := m.cfg.NewFile; nf != nil {
		res, err := m.catalog.Resolve(nf.Resource, nf.APIVersion)
		if err != nil {
			return m.fail(err)
		}
		return m, loadNewDocCmd(m.ctx, m.cfg.Source, res)
	}
	if m.cfg.Resource == "" {
		m.state = statePicker
		return m, m.picker.focus()
	}
	res, err := m.catalog.Resolve(m.cfg.Resource, m.cfg.APIVersion)
	if err != nil {
		return m.fail(err)
	}
	return m.open(openRequest{entry: res.Entry, path: res.FieldPath, alternatives: res.Alternatives, fromArgs: true})
}

// open shows a resource, fetching its OpenAPI document first when needed.
func (m Model) open(req openRequest) (tea.Model, tea.Cmd) {
	if doc, ok := m.docs[req.entry.GroupVersion()]; ok {
		return m.finishOpen(req, doc)
	}
	m.opening = true
	m.notice = ""
	return m, tea.Batch(spinnerTick(m.spinner), loadDocCmd(m.ctx, m.cfg.Source, req))
}

func (m Model) onDocLoaded(msg docLoadedMsg) (tea.Model, tea.Cmd) {
	m.opening = false
	if msg.err != nil {
		return m.openFailed(msg.req, cluster.Friendly(msg.err))
	}
	m.docs[msg.req.entry.GroupVersion()] = msg.doc
	return m.finishOpen(msg.req, msg.doc)
}

func (m Model) finishOpen(req openRequest, doc *schema.Document) (tea.Model, tea.Cmd) {
	e := req.entry
	root, ok := doc.Lookup(e.Group, e.Version, e.Kind)
	if !ok {
		return m.openFailed(req, fmt.Errorf("the cluster publishes no schema for %s", e.QualifiedName()))
	}
	return m.showTree(req, doc, root)
}

// openFailed ends the program when the resource came from the command line,
// otherwise it shows the reason on the picker.
func (m Model) openFailed(req openRequest, err error) (tea.Model, tea.Cmd) {
	if req.fromArgs {
		return m.fail(err)
	}
	m.notice = err.Error()
	return m, nil
}

// fail records the error that ends the program.
func (m Model) fail(err error) (tea.Model, tea.Cmd) {
	m.err = err
	m.state = stateFailed
	m.opening = false
	m.cancel()
	return m, tea.Quit
}

func (m Model) quit() (tea.Model, tea.Cmd) {
	m.cancel()
	return m, tea.Quit
}

func (m Model) onKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	m.flash, m.flashErr = "", false
	had := m.hasSelection()
	m.clearSelection()
	if had && key.Matches(msg, m.keys.Back) {
		return m, nil // esc only clears the highlight
	}
	switch {
	case msg.String() == "ctrl+c":
		return m.quit()
	case m.busy():
		if key.Matches(msg, m.keys.Quit) {
			return m.quit()
		}
		return m, nil
	case m.state == statePicker:
		return m.pickerKey(msg)
	case m.state == stateTree:
		return m.treeKey(msg)
	case m.state == stateEdit:
		return m.editKey(msg)
	}
	return m, nil
}

// forward hands other messages (cursor blinks and the like) to the focused
// input.
func (m Model) forward(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.state == statePicker && !m.busy() {
		return m.pickerForward(msg)
	}
	if m.state == stateEdit && m.ed.editing {
		var cmd tea.Cmd
		m.ed.input, cmd = m.ed.input.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m *Model) relayout() {
	m.help.SetWidth(m.width)
	m.relayoutPicker()
	m.relayoutTree()
	m.relayoutEdit()
}

// failureNotice summarizes the API groups whose discovery failed.
func (m Model) failureNotice() string {
	switch n := len(m.failures); n {
	case 0:
		return ""
	case 1:
		return "1 API group unavailable"
	default:
		return fmt.Sprintf("%d API groups unavailable", n)
	}
}

// View renders the screen.
func (m Model) View() tea.View {
	v := tea.NewView(m.render())
	v.AltScreen = true
	if m.mouse {
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

func (m Model) render() string {
	w, h := m.width, m.height
	if w == 0 {
		return ""
	}
	center := func(s string) string {
		return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, lipgloss.NewStyle().MaxWidth(w).Render(s))
	}
	switch {
	case term.LayoutFor(w, h) == term.TooSmall:
		return center(fmt.Sprintf("terminal too small (need %dx%d)", term.MinWidth, term.MinHeight))
	case m.state == stateFailed:
		return center(m.theme.Error.Render(m.err.Error()))
	case m.busy():
		return center(m.spinner.View() + " loading" + m.glyphs.Ellipsis)
	case m.state == statePicker:
		return m.pickerView()
	case m.state == stateTree:
		return m.treeView()
	case m.state == stateEdit:
		return m.editView()
	}
	return strings.Repeat("\n", h-1)
}
