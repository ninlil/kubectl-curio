package tui

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/schema"
)

// newObjectPrompt asks for the file of a new object of the resource the tree
// shows (S2). Nothing is written until the first save in the editor.
type newObjectPrompt struct {
	input textinput.Model
	err   string // why the last enter was refused
}

// newObjectBoxWidth is the width of the prompt box, cut to the screen.
const newObjectBoxWidth = 60

// openNewObject opens the prompt over the tree.
func (m *Model) openNewObject() tea.Cmd {
	in := textinput.New()
	in.Prompt = "file: "
	in.Placeholder = strings.ToLower(m.tv.req.entry.Kind) + ".yaml"
	st := m.theme.EditInputFor(edit.MarkNone, edit.RoleString)
	st.Focused.Prompt, st.Blurred.Prompt = m.theme.Prompt, m.theme.Prompt
	in.SetStyles(st)
	m.clearSelection()
	m.tv.newObj = newObjectPrompt{input: in}
	m.tv.overlay = overlayNewObject
	m.layoutNewObject()
	return m.tv.newObj.input.Focus()
}

// layoutNewObject sizes the input to the box.
func (m *Model) layoutNewObject() {
	m.tv.newObj.input.SetWidth(max(m.newObjectRect().W-4-len(m.tv.newObj.input.Prompt), 1))
}

// newObjectRect is the screen rectangle of the prompt box.
func (m Model) newObjectRect() clip.Rect {
	return centeredBox(m.width, m.height, min(newObjectBoxWidth, m.width), 5)
}

// newObjectKey handles a key at the prompt: enter creates the object, esc
// closes the prompt, every other key is text.
func (m Model) newObjectKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := &m.tv.newObj
	switch msg.String() {
	case "esc":
		m.closeOverlay()
		return m, nil
	case "enter":
		path := strings.TrimSpace(p.input.Value())
		if err := checkNewObjectPath(path); err != nil {
			p.err = err.Error()
			return m, nil
		}
		return m.createObject(path)
	}
	p.err = ""
	var cmd tea.Cmd
	p.input, cmd = p.input.Update(msg)
	return m, cmd
}

// checkNewObjectPath refuses a file that cannot be the new object's: a
// name that is empty, JSON, in a directory that does not exist, a directory
// or a file that exists.
func checkNewObjectPath(path string) error {
	if path == "" {
		return errors.New("enter a file name")
	}
	if strings.EqualFold(filepath.Ext(path), ".json") {
		return edit.ErrJSON
	}
	st, err := os.Stat(path)
	switch {
	case err == nil && st.IsDir():
		return fmt.Errorf("%s is a directory", path)
	case err == nil:
		return fmt.Errorf("%s exists; open it with -f", path)
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("reading %s: %w", path, err)
	}
	if dir := filepath.Dir(path); !isDirectory(dir) {
		return fmt.Errorf("directory %s does not exist", dir)
	}
	return nil
}

func isDirectory(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// createObject starts the editor on a new object of the open resource. The
// program is the editor from here on (DEV-E5-007).
func (m Model) createObject(path string) (tea.Model, tea.Cmd) {
	e := m.tv.req.entry
	doc, ok := m.docs[e.GroupVersion()]
	if !ok {
		m.tv.newObj.err = "the schema of " + e.GroupVersion() + " is not loaded"
		return m, nil
	}
	ws, err := edit.NewSkeleton(path, doc, e.GroupVersion(), e.Kind)
	if err != nil {
		m.tv.newObj.err = err.Error()
		return m, nil
	}
	m.cfg.File = ws
	m.cfg.Order = schema.OrderFile
	m.tv.overlay = overlayNone
	return m.showEdit(doc, nil)
}

// newObjectView draws the prompt box: the title, the input and the reason
// the last enter was refused, or the keys.
func (m Model) newObjectView() string {
	r := m.newObjectRect()
	innerW := r.W - 4
	p := m.tv.newObj
	last := m.theme.Dim.Render(ansi.Truncate("enter creates, esc cancels", innerW, m.glyphs.Ellipsis))
	if p.err != "" {
		last = m.theme.Error.Render(ansi.Truncate("error: "+p.err, innerW, m.glyphs.Ellipsis))
	}
	title := m.theme.Title.Render(ansi.Truncate("new object: "+m.tv.req.entry.Kind, innerW, m.glyphs.Ellipsis))
	content := strings.Join([]string{title, ansi.Truncate(p.input.View(), innerW, ""), last}, "\n")
	return m.theme.Overlay.Width(r.W).Height(r.H).Padding(0, 1).Render(content)
}
