// Package tui is the Bubble Tea v2 application: resource picker, schema tree,
// details and help. Logic lives in the UI-free packages; this package maps
// keys to them and renders the result.
package tui

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/tree"
)

// Theme names accepted by --theme.
const (
	ThemeAuto      = "auto"       // rich on truecolor terminals, else ansi
	ThemeANSI      = "ansi"       // the 16 ANSI colors (REQ-013)
	ThemeRich      = "rich"       // rich-dark or rich-light, by the terminal background
	ThemeRichDark  = "rich-dark"  // truecolor, for dark backgrounds
	ThemeRichLight = "rich-light" // truecolor, for light backgrounds
)

// ParseTheme checks a --theme value; empty means auto.
func ParseTheme(name string) (string, error) {
	switch name {
	case "":
		return ThemeAuto, nil
	case ThemeAuto, ThemeANSI, ThemeRich, ThemeRichDark, ThemeRichLight:
		return name, nil
	}
	return "", fmt.Errorf("unknown theme %q (use auto, ansi, rich, rich-dark or rich-light)", name)
}

// ResolveTheme resolves auto: rich only when the color profile detected from
// the environment and terminfo is truecolor, so NO_COLOR and 16/256-color
// terminals keep ansi. The result is ansi, rich-dark, rich-light, or rich,
// which the program turns into rich-dark or rich-light by asking the terminal
// for its background color.
func ResolveTheme(name string, profile colorprofile.Profile) string {
	if name == ThemeAuto {
		if profile != colorprofile.TrueColor {
			return ThemeANSI
		}
		return ThemeRich
	}
	return name
}

// tint is the background of editor rows with a problem: line for other
// rows, current for the current row. A text color replaces the role colors
// where they would not show on the background (16 colors).
type tint struct {
	line, current, text color.Color
}

// palette lists the colors of one theme; NewTheme turns it into styles. line
// is the background of the current row, and lineDim replaces the dim colors
// on it so they stay readable.
type palette struct {
	glyph, name, required, typ, note, cycle color.Color // tree roles
	key, str, num, other, placeholder       color.Color // editor value roles
	title, dim, err, notice, border, cursor color.Color
	modified, warn                          color.Color
	prompt, match, matchText                color.Color // key and find prompts, find hits
	errTint, warnTint                       tint
	line, lineDim                           color.Color
}

var palettes = map[string]palette{
	// 16 ANSI colors only (REQ-013): the terminal palette decides the shades.
	ThemeANSI: {
		glyph: lipgloss.BrightBlack, name: lipgloss.NoColor{}, required: lipgloss.Red, typ: lipgloss.Green,
		note: lipgloss.Yellow, cycle: lipgloss.Magenta,
		key: lipgloss.Red, str: lipgloss.Green, num: lipgloss.BrightBlue, other: lipgloss.Magenta,
		placeholder: lipgloss.BrightBlack,
		title:       lipgloss.Cyan, dim: lipgloss.BrightBlack, err: lipgloss.Red, notice: lipgloss.Yellow,
		border: lipgloss.White, cursor: lipgloss.White, modified: lipgloss.Yellow,
		warn:   lipgloss.Yellow,
		prompt: lipgloss.Cyan, match: lipgloss.Yellow, matchText: lipgloss.Black,
		// 16 colors have no subtle shade: a full background, with the text
		// in one contrasting color
		errTint:  tint{line: lipgloss.Red, current: lipgloss.BrightRed, text: lipgloss.BrightWhite},
		warnTint: tint{line: lipgloss.Yellow, current: lipgloss.BrightYellow, text: lipgloss.Black},
		line:     lipgloss.BrightBlack, lineDim: lipgloss.White,
	},
	// Fixed RGB values (REQ-014); lipgloss downsamples them on terminals with
	// fewer colors.
	ThemeRichDark: {
		glyph: lipgloss.Color("#5c6370"), name: lipgloss.Color("#f92672"), required: lipgloss.Color("#ffb86c"),
		typ: lipgloss.Color("#2de2c1"), note: lipgloss.Color("#e5c07b"), cycle: lipgloss.Color("#bd93f9"),
		key: lipgloss.Color("#f92672"), str: lipgloss.Color("#2de2c1"), num: lipgloss.Color("#7cc4ff"),
		other: lipgloss.Color("#bd93f9"), placeholder: lipgloss.Color("#6c7086"),
		title: lipgloss.Color("#7cc4ff"), dim: lipgloss.Color("#6c7086"), err: lipgloss.Color("#ff5555"),
		notice: lipgloss.Color("#e5c07b"), border: lipgloss.Color("#6c7086"), cursor: lipgloss.Color("#f5f5f5"),
		modified: lipgloss.Color("#ffb86c"), warn: lipgloss.Color("#ffaf00"),
		prompt: lipgloss.Color("#7cc4ff"), match: lipgloss.Color("#6b5a1e"), matchText: lipgloss.Color("#f5f5f5"),
		errTint:  tint{line: lipgloss.Color("#3d1a20"), current: lipgloss.Color("#5e2430")},
		warnTint: tint{line: lipgloss.Color("#382d12"), current: lipgloss.Color("#594719")},
		line:     lipgloss.Color("#1f2b40"), lineDim: lipgloss.Color("#8a96ad"),
	},
	ThemeRichLight: {
		glyph: lipgloss.Color("#9ca0b0"), name: lipgloss.Color("#c4245b"), required: lipgloss.Color("#d75f00"),
		typ: lipgloss.Color("#00897b"), note: lipgloss.Color("#8a6d00"), cycle: lipgloss.Color("#8839ef"),
		key: lipgloss.Color("#c4245b"), str: lipgloss.Color("#00796b"), num: lipgloss.Color("#1e66f5"),
		other: lipgloss.Color("#8839ef"), placeholder: lipgloss.Color("#7c7f93"),
		title: lipgloss.Color("#1e66f5"), dim: lipgloss.Color("#7c7f93"), err: lipgloss.Color("#d20f39"),
		notice: lipgloss.Color("#8a6d00"), border: lipgloss.Color("#9ca0b0"), cursor: lipgloss.Color("#4c4f69"),
		modified: lipgloss.Color("#d75f00"), warn: lipgloss.Color("#a15c00"),
		prompt: lipgloss.Color("#1e66f5"), match: lipgloss.Color("#f9e2a0"), matchText: lipgloss.Color("#4c4f69"),
		errTint:  tint{line: lipgloss.Color("#fde4e6"), current: lipgloss.Color("#f6c3ca")},
		warnTint: tint{line: lipgloss.Color("#fdf1d4"), current: lipgloss.Color("#f3dc9c")},
		line:     lipgloss.Color("#dce3f0"), lineDim: lipgloss.Color("#5c5f77"),
	},
}

// Theme is the single place where styles are defined (REQ-013, REQ-014).
// Components ask for a role and never create colors. Information is never
// carried by color alone: the name on the current row is bold (reverse video
// without colors), required fields carry a bold marker.
type Theme struct {
	Title  lipgloss.Style // header: what is shown
	Dim    lipgloss.Style // secondary text
	Error  lipgloss.Style
	Notice lipgloss.Style // transient messages
	// Warning marks problems that are probably wrong; the "!" glyph and the
	// word "warning:" carry the meaning without colors.
	Warning lipgloss.Style
	// Current is a selected row of plain text, padded to full width by the
	// caller; tree rows use Row(role, true) and Pad instead.
	Current lipgloss.Style
	// Line is the background of the current row, for padding.
	Line lipgloss.Style
	// Selection is the text selected with the mouse. Reverse video needs no
	// color, so it also shows without colors and differs from the current row.
	Selection lipgloss.Style

	// Border roles. A style difference means something: a single line is a
	// pane, a heavy line the focused pane, a double line a modal overlay.
	Pane        lipgloss.Style
	FocusedPane lipgloss.Style
	Overlay     lipgloss.Style

	Input textinput.Styles
	Help  help.Styles

	// Editor roles (CTR-06). Modified is the changed-value marker; Hidden
	// and Fixed draw rows that cannot be edited. The marker glyphs carry the
	// meaning without colors.
	Modified lipgloss.Style
	Hidden   lipgloss.Style
	Fixed    lipgloss.Style
	// DiffAdd and DiffDel draw the added and removed lines of the diff
	// overlay; the + and - at the start of the line carry the meaning without
	// colors. Decoded draws the decoded text of base64 values after the
	// value, dim and italic.
	DiffAdd lipgloss.Style
	DiffDel lipgloss.Style
	Decoded lipgloss.Style
	// Option and OptionCurrent are the entries of the enum picker.
	Option        lipgloss.Style
	OptionCurrent lipgloss.Style
	// Prompt is the label of the key step and the find prompt; Match marks
	// find hits (bold and underlined, so it shows without colors too).
	Prompt lipgloss.Style
	Match  lipgloss.Style

	rows, current [tree.RoleCount]lipgloss.Style
	edits         [3]*rowTheme // editor row styles by edit.Mark of the row itself
	cursor        color.Color
}

// rowTheme holds the editor row styles of one tint: without a problem, or
// with a warning or an error.
type rowTheme struct {
	roles, current                             [edit.RoleCount]lipgloss.Style
	hidden, hiddenCurrent, fixed, fixedCurrent lipgloss.Style
	line, lineCurrent                          lipgloss.Style  // backgrounds
	glyph                                      *lipgloss.Style // replaces marker colors, when set
	tinted                                     bool
}

func (t Theme) edit(m edit.Mark) *rowTheme {
	if m < 0 || int(m) >= len(t.edits) {
		m = edit.MarkNone
	}
	return t.edits[m]
}

// EditRow returns the style of a piece of an editor row without a
// problem, on the current row or not.
func (t Theme) EditRow(r edit.Role, current bool) lipgloss.Style {
	return t.EditRowFor(edit.MarkNone, r, current)
}

// EditRowFor returns the style of a piece of an editor row whose own
// problem is m: tinted red for errors and amber for warnings.
func (t Theme) EditRowFor(m edit.Mark, r edit.Role, current bool) lipgloss.Style {
	if current {
		return t.edit(m).current[r]
	}
	return t.edit(m).roles[r]
}

// Muted is the style of a whole row that cannot be edited: hidden (or
// deprecated) rows, else fixed ones.
func (t Theme) Muted(hidden, current bool) lipgloss.Style {
	return t.MutedFor(edit.MarkNone, hidden, current)
}

// MutedFor is Muted on a row whose own problem is m.
func (t Theme) MutedFor(m edit.Mark, hidden, current bool) lipgloss.Style {
	rt := t.edit(m)
	switch {
	case hidden && current:
		return rt.hiddenCurrent
	case hidden:
		return rt.hidden
	case current:
		return rt.fixedCurrent
	}
	return rt.fixed
}

// Tinted reports that rows whose own problem is m have a background.
func (t Theme) Tinted(m edit.Mark) bool { return t.edit(m).tinted }

// RowLine is the background of an editor row whose own problem is m.
func (t Theme) RowLine(m edit.Mark, current bool) lipgloss.Style {
	if current {
		return t.edit(m).lineCurrent
	}
	return t.edit(m).line
}

// RowPad fills n columns with the background of an editor row.
func (t Theme) RowPad(m edit.Mark, current bool, n int) string {
	if n <= 0 {
		return ""
	}
	return t.RowLine(m, current).Render(strings.Repeat(" ", n))
}

// RowGlyph is the style of a marker glyph styled st on an editor row whose
// own problem is m: on the row's background, in the tint's text color
// where the glyph's own color would not show.
func (t Theme) RowGlyph(m edit.Mark, st lipgloss.Style, current bool) lipgloss.Style {
	if g := t.edit(m).glyph; g != nil {
		st = *g
	}
	return st.Inherit(t.RowLine(m, current))
}

// EditInput styles the text input like the value it edits, underlined on
// the current row.
func (t Theme) EditInput(r edit.Role) textinput.Styles { return t.EditInputFor(edit.MarkNone, r) }

// EditInputFor is EditInput on a row whose own problem is m.
func (t Theme) EditInputFor(m edit.Mark, r edit.Role) textinput.Styles {
	rt := t.edit(m)
	text := rt.current[r].Underline(true)
	state := textinput.StyleState{Text: text, Placeholder: rt.current[edit.RolePlaceholder], Suggestion: text, Prompt: text}
	return textinput.Styles{
		Focused: state,
		Blurred: state,
		Cursor:  textinput.CursorStyle{Color: t.cursor, Shape: tea.CursorBlock, Blink: false},
	}
}

// Row returns the style of a piece of a tree row, on the current row or not.
func (t Theme) Row(r tree.Role, current bool) lipgloss.Style {
	if current {
		return t.current[r]
	}
	return t.rows[r]
}

// Pad fills n columns with the current-row background.
func (t Theme) Pad(n int) string {
	if n <= 0 {
		return ""
	}
	return t.Line.Render(strings.Repeat(" ", n))
}

// editRowThemes builds the editor row styles without a problem and with
// the warning and error tints. Without colors there are no tints: the
// marker glyphs and the status line carry the meaning.
func editRowThemes(p palette, t Theme, noColor bool) [3]*rowTheme {
	fg := func(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
	editColors := [edit.RoleCount][2]color.Color{
		edit.RoleGlyph:       {p.glyph, p.lineDim},
		edit.RoleKey:         {p.key, p.key},
		edit.RolePunct:       {lipgloss.NoColor{}, lipgloss.NoColor{}},
		edit.RoleString:      {p.str, p.str},
		edit.RoleNumber:      {p.num, p.num},
		edit.RoleOther:       {p.other, p.other},
		edit.RolePlaceholder: {p.placeholder, p.lineDim},
		edit.RoleType:        {p.placeholder, p.lineDim},
		edit.RoleNote:        {p.placeholder, p.lineDim},
		edit.RoleDecoded:     {p.dim, p.lineDim},
	}
	dimRole := map[edit.Role]bool{edit.RoleGlyph: true, edit.RolePlaceholder: true, edit.RoleType: true, edit.RoleNote: true, edit.RoleDecoded: true}

	none := &rowTheme{
		hidden: t.Hidden, fixed: t.Fixed,
		hiddenCurrent: fg(p.lineDim).Faint(true).Background(p.line),
		fixedCurrent:  fg(p.lineDim).Background(p.line),
		lineCurrent:   t.Line,
	}
	for r, c := range editColors {
		none.roles[r] = fg(c[0])
		none.current[r] = fg(c[1]).Background(p.line)
	}
	none.current[edit.RoleKey] = none.current[edit.RoleKey].Bold(true)
	none.roles[edit.RoleDecoded] = none.roles[edit.RoleDecoded].Italic(true)
	none.current[edit.RoleDecoded] = none.current[edit.RoleDecoded].Italic(true)
	if noColor {
		for r := range none.current {
			none.current[r] = none.roles[r].Reverse(true)
		}
		none.current[edit.RoleKey] = none.current[edit.RoleKey].Bold(true)
		none.hiddenCurrent = t.Hidden.Reverse(true)
		none.fixedCurrent = t.Fixed.Reverse(true)
		return [3]*rowTheme{none, none, none}
	}

	tinted := func(tn tint) *rowTheme {
		rt := &rowTheme{
			line:        lipgloss.NewStyle().Background(tn.line),
			lineCurrent: lipgloss.NewStyle().Background(tn.current),
			tinted:      true,
		}
		for r, c := range editColors {
			col := c[1] // the colors that stay readable on a background
			if tn.text != nil {
				col = tn.text
			}
			st := fg(col)
			if tn.text != nil && dimRole[edit.Role(r)] {
				st = st.Faint(true)
			}
			rt.roles[r] = st.Background(tn.line)
			rt.current[r] = st.Background(tn.current)
		}
		rt.current[edit.RoleKey] = rt.current[edit.RoleKey].Bold(true)
		rt.roles[edit.RoleDecoded] = rt.roles[edit.RoleDecoded].Italic(true)
		rt.current[edit.RoleDecoded] = rt.current[edit.RoleDecoded].Italic(true)
		muted := fg(p.lineDim)
		if tn.text != nil {
			muted = fg(tn.text)
			g := lipgloss.NewStyle().Foreground(tn.text).Bold(true)
			rt.glyph = &g
		}
		rt.hidden, rt.hiddenCurrent = muted.Faint(true).Background(tn.line), muted.Faint(true).Background(tn.current)
		rt.fixed, rt.fixedCurrent = muted.Background(tn.line), muted.Background(tn.current)
		return rt
	}
	return [3]*rowTheme{none, tinted(p.warnTint), tinted(p.errTint)}
}

// borders keeps the roles distinguishable in ASCII too: "#" for the heavy
// focused pane and "=" for the double overlay.
func borders(ascii bool) (pane, focused, overlay lipgloss.Border) {
	if ascii {
		return lipgloss.ASCIIBorder(),
			lipgloss.Border{
				Top: "#", Bottom: "#", Left: "#", Right: "#",
				TopLeft: "#", TopRight: "#", BottomLeft: "#", BottomRight: "#",
			},
			lipgloss.Border{
				Top: "=", Bottom: "=", Left: "|", Right: "|",
				TopLeft: "+", TopRight: "+", BottomLeft: "+", BottomRight: "+",
			}
	}
	return lipgloss.NormalBorder(), lipgloss.ThickBorder(), lipgloss.DoubleBorder()
}

// NewTheme builds the named palette (unknown names give ansi); ascii selects
// the ASCII borders. noColor is set when the terminal shows no colors
// (NO_COLOR): the current row is then shown in reverse video, because its
// background would be lost.
func NewTheme(name string, ascii, noColor bool) Theme {
	p, ok := palettes[name]
	if !ok {
		p = palettes[ThemeANSI]
	}
	fg := func(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
	plain := lipgloss.NewStyle()
	dim := fg(p.dim)
	bold := lipgloss.NewStyle().Bold(true)

	pane, focused, overlay := borders(ascii)
	box := func(b lipgloss.Border) lipgloss.Style {
		return lipgloss.NewStyle().Border(b).BorderForeground(p.border)
	}

	t := Theme{
		Title:       bold.Foreground(p.title),
		Dim:         dim,
		Error:       bold.Foreground(p.err),
		Notice:      fg(p.notice),
		Warning:     bold.Foreground(p.warn),
		Current:     bold.Background(p.line),
		Line:        lipgloss.NewStyle().Background(p.line),
		Selection:   lipgloss.NewStyle().Reverse(true),
		Pane:        box(pane),
		FocusedPane: box(focused),
		Overlay:     box(overlay),
	}

	// Normal and current-row colors per role; dim roles get lineDim on the
	// current row, or they vanish on its background.
	colors := [tree.RoleCount][2]color.Color{
		tree.RoleGlyph:    {p.glyph, p.lineDim},
		tree.RoleName:     {p.name, p.name},
		tree.RoleRequired: {p.required, p.required},
		tree.RoleType:     {p.typ, p.typ},
		tree.RoleNote:     {p.note, p.note},
		tree.RoleCycle:    {p.cycle, p.cycle},
		tree.RoleEllipsis: {p.dim, p.lineDim},
	}
	for r, c := range colors {
		t.rows[r] = fg(c[0])
		t.current[r] = fg(c[1]).Background(p.line)
	}
	t.rows[tree.RoleRequired] = t.rows[tree.RoleRequired].Bold(true)
	t.current[tree.RoleRequired] = t.current[tree.RoleRequired].Bold(true)
	t.current[tree.RoleName] = t.current[tree.RoleName].Bold(true)

	t.Modified = bold.Foreground(p.modified)
	t.DiffAdd, t.DiffDel = fg(p.str), fg(p.err)
	t.Decoded = dim.Italic(true)
	if noColor {
		t.DiffAdd, t.DiffDel = bold, plain.Faint(true)
	}
	t.Prompt = bold.Foreground(p.prompt)
	t.Match = bold.Underline(true).Foreground(p.matchText).Background(p.match)
	if noColor {
		t.Prompt, t.Match = bold, bold.Underline(true)
	}
	t.Hidden = dim.Faint(true)
	t.Fixed = dim
	t.cursor = p.cursor

	if noColor {
		t.Current = bold.Reverse(true)
		t.Line = plain.Reverse(true)
		for r := range t.current {
			t.current[r] = t.rows[r].Reverse(true)
		}
		t.current[tree.RoleName] = t.current[tree.RoleName].Bold(true)
	}
	t.edits = editRowThemes(p, t, noColor)
	t.Option = t.edits[edit.MarkNone].roles[edit.RoleString]
	t.OptionCurrent = t.edits[edit.MarkNone].current[edit.RoleString].Bold(true)
	if noColor {
		t.OptionCurrent = t.Option.Bold(true).Reverse(true)
	}

	state := textinput.StyleState{Text: plain, Placeholder: dim, Suggestion: dim, Prompt: bold}
	t.Input = textinput.Styles{
		Focused: state,
		Blurred: state,
		Cursor:  textinput.CursorStyle{Color: p.cursor, Shape: tea.CursorBlock, Blink: false}, // no blink timers
	}

	t.Help = help.Styles{
		Ellipsis:       dim,
		ShortKey:       bold,
		ShortDesc:      plain,
		ShortSeparator: dim,
		FullKey:        bold,
		FullDesc:       plain,
		FullSeparator:  dim,
	}
	return t
}
