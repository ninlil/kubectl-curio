package tui

import (
	"charm.land/bubbles/v2/key"

	"github.com/ninlil/kubectl-curio/internal/schema"
)

type keyMap struct {
	Up, Down, PageUp, PageDown, Top, Bottom key.Binding
	Expand, Collapse, Toggle, ExpandAll     key.Binding
	Parent                                  key.Binding
	Details, ScrollUp, ScrollDown, Order    key.Binding
	Copy, Mouse                             key.Binding
	Types, View, NewObject                  key.Binding
	Find, FindNext, FindPrev                key.Binding
	FindSteps                               key.Binding // n and N as one help entry
	PageSteps                               key.Binding // pgup and pgdn as one help entry
	Open, Back, Help, Quit                  key.Binding
}

// newKeyMap builds the bindings; the help text uses words instead of arrow
// symbols in ASCII mode.
func newKeyMap(ascii bool) keyMap {
	up, down, left, right := "↑", "↓", "←", "→"
	if ascii {
		up, down, left, right = "up", "down", "left", "right"
	}
	return keyMap{
		Up:         key.NewBinding(key.WithKeys("up", "k"), key.WithHelp(up+"/k", "up")),
		Down:       key.NewBinding(key.WithKeys("down", "j"), key.WithHelp(down+"/j", "down")),
		PageUp:     key.NewBinding(key.WithKeys("pgup", "ctrl+u"), key.WithHelp("pgup", "page up")),
		PageDown:   key.NewBinding(key.WithKeys("pgdown", "ctrl+d"), key.WithHelp("pgdn", "page down")),
		Top:        key.NewBinding(key.WithKeys("home", "g"), key.WithHelp("g", "top")),
		Bottom:     key.NewBinding(key.WithKeys("end", "G"), key.WithHelp("G", "bottom")),
		Expand:     key.NewBinding(key.WithKeys("right", "l"), key.WithHelp(right+"/l", "expand")),
		Collapse:   key.NewBinding(key.WithKeys("left", "h"), key.WithHelp(left+"/h", "collapse or parent")),
		Toggle:     key.NewBinding(key.WithKeys("enter", "space"), key.WithHelp("enter", "toggle")),
		ExpandAll:  key.NewBinding(key.WithKeys("*"), key.WithHelp("*", "expand all below")),
		Parent:     key.NewBinding(key.WithKeys("p", "backspace"), key.WithHelp("p", "jump to parent")),
		Details:    key.NewBinding(key.WithKeys("i"), key.WithHelp("i", "details")),
		ScrollUp:   key.NewBinding(key.WithKeys("["), key.WithHelp("[", "scroll details up")),
		ScrollDown: key.NewBinding(key.WithKeys("]"), key.WithHelp("]", "scroll details down")),
		Order:      key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "order: conventional")),
		Copy:       key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy")),
		Mouse:      key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "mouse: on")),
		Types:      key.NewBinding(key.WithKeys("T"), key.WithHelp("T", "hide types")),
		View:       key.NewBinding(key.WithKeys("v"), key.WithHelp("v", "view options")),
		NewObject:  key.NewBinding(key.WithKeys("ctrl+n"), key.WithHelp("^n", "new object")),
		Find:       key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "find")),
		FindNext:   key.NewBinding(key.WithKeys("n"), key.WithHelp("n", "next match")),
		FindPrev:   key.NewBinding(key.WithKeys("N"), key.WithHelp("N", "previous match")),
		FindSteps:  key.NewBinding(key.WithKeys("n", "N"), key.WithHelp("n/N", "next/prev match")),
		PageSteps:  key.NewBinding(key.WithKeys("pgup", "pgdown"), key.WithHelp("pgup", "page up/down")),
		Open:       key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open")),
		Back:       key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "back")),
		Help:       key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Quit:       key.NewBinding(key.WithKeys("q", "ctrl+c"), key.WithHelp("q", "quit")),
	}
}

// setOrder shows the current field order as the help text of the o key.
func (k *keyMap) setOrder(o schema.Order) { k.Order.SetHelp("o", "order: "+o.String()) }

// setMouse shows whether mouse capture is on as the help text of the m key.
func (k *keyMap) setMouse(on bool) { k.Mouse.SetHelp("m", "mouse: "+onOff(on)) }

// setTypes shows what the T key does next: hide the type labels or show
// them again.
func (k *keyMap) setTypes(hidden bool) {
	if hidden {
		k.Types.SetHelp("T", "show types")
	} else {
		k.Types.SetHelp("T", "hide types")
	}
}

// setBack shows what esc does: clear an active find, else go back.
func (k *keyMap) setBack(finding bool) {
	if finding {
		k.Back.SetHelp("esc", "clear find")
	} else {
		k.Back.SetHelp("esc", "back")
	}
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// ShortHelp is the one-line help of the tree screen. Only the full layout
// shows it, and that layout always shows the details, so i is left out.
func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Down, k.Expand, k.Collapse, k.ExpandAll, k.Find, k.Order, k.Back, k.Help, k.Quit}
}

// FullHelp is the help overlay of the tree screen.
func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Up, k.Down, k.PageSteps, k.Top, k.Bottom, k.View, k.NewObject},
		{k.Expand, k.Collapse, k.Toggle, k.ExpandAll, k.Parent, k.Find, k.FindSteps},
		{k.Details, k.Copy, k.ScrollUp, k.ScrollDown, k.Order, k.Mouse, k.Types},
		{k.Back, k.Help, k.Quit},
	}
}
