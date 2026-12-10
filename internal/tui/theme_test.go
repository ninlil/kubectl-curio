package tui

import (
	"bytes"
	"regexp"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/term"
	"github.com/ninlil/kubectl-curio/internal/tree"
)

var csiParams = regexp.MustCompile(`\x1b\[([0-9;:]*)m`)

// colorCodes lists the SGR parameters that set a color (30-37, 40-47, 90-97,
// 100-107, 38 and 48) in s.
func colorCodes(s string) []string {
	var out []string
	for _, m := range csiParams.FindAllStringSubmatch(s, -1) {
		for _, p := range strings.FieldsFunc(m[1], func(r rune) bool { return r == ';' || r == ':' }) {
			switch {
			case p == "38", p == "48":
				out = append(out, p)
			case len(p) == 2 && (p[0] == '3' || p[0] == '4' || p[0] == '9') && p[1] <= '7':
				out = append(out, p)
			case len(p) == 3 && p[:2] == "10" && p[2] <= '7':
				out = append(out, p)
			}
		}
	}
	return out
}

// through renders s the way a program started with NO_COLOR writes it.
func through(profile colorprofile.Profile, s string) string {
	var buf bytes.Buffer
	w := &colorprofile.Writer{Forward: &buf, Profile: profile}
	_, _ = w.Write([]byte(s))
	return buf.String()
}

func TestRolesUseDistinctStylesFromTheTheme(t *testing.T) {
	for _, name := range []string{ThemeANSI, ThemeRichDark, ThemeRichLight} {
		th := NewTheme(name, false, false)
		seen := map[string]tree.Role{}
		for _, r := range []tree.Role{tree.RoleGlyph, tree.RoleRequired, tree.RoleType, tree.RoleNote, tree.RoleCycle} {
			got := th.Row(r, false).Render("x")
			if prev, dup := seen[got]; dup {
				t.Errorf("%s: roles %d and %d render the same: %q", name, prev, r, got)
			}
			seen[got] = r
		}
	}
	// In ansi a name is the plain text color of the terminal.
	if got := NewTheme(ThemeANSI, false, false).Row(tree.RoleName, false).Render("x"); got != "x" {
		t.Errorf("name = %q", got)
	}
}

func TestOnlyTheSixteenAnsiColorsAreUsed(t *testing.T) {
	th := NewTheme(ThemeANSI, false, false)
	styles := []lipgloss.Style{th.Title, th.Dim, th.Error, th.Notice, th.Current, th.Line, th.Pane, th.FocusedPane, th.Overlay}
	for r := range tree.RoleCount {
		styles = append(styles, th.Row(r, false), th.Row(r, true))
	}
	for i, s := range styles {
		out := s.Render("x")
		if strings.Contains(out, "38;5;") || strings.Contains(out, "38;2;") || strings.Contains(out, "48;5;") || strings.Contains(out, "48;2;") {
			t.Errorf("style %d uses 256-color or truecolor values: %q", i, out)
		}
	}
}

func TestRichThemesUseTruecolorAndDiffer(t *testing.T) {
	dark, light := NewTheme(ThemeRichDark, false, false), NewTheme(ThemeRichLight, false, false)
	d, l := dark.Row(tree.RoleType, false).Render("x"), light.Row(tree.RoleType, false).Render("x")
	if !strings.Contains(d, "38;2;") || d == l {
		t.Errorf("rich-dark %q, rich-light %q", d, l)
	}
	if dark.Line.Render(" ") == light.Line.Render(" ") {
		t.Error("the current-row background must suit the terminal background")
	}
	// Unknown names fall back to ansi.
	if NewTheme("nope", false, false).Row(tree.RoleType, false).Render("x") != NewTheme(ThemeANSI, false, false).Row(tree.RoleType, false).Render("x") {
		t.Error("unknown theme is not ansi")
	}
}

func TestCurrentRowHasABackgroundAndReadableDimRoles(t *testing.T) {
	for _, name := range []string{ThemeANSI, ThemeRichDark, ThemeRichLight} {
		th := NewTheme(name, false, false)
		for r := range tree.RoleCount {
			if th.Row(r, true).GetBackground() != th.Line.GetBackground() {
				t.Errorf("%s: role %d has no current-row background", name, r)
			}
		}
		// Dim text would vanish on the background, so it changes color there.
		if th.Row(tree.RoleGlyph, true).GetForeground() == th.Line.GetBackground() {
			t.Errorf("%s: glyphs are invisible on the current row", name)
		}
		if !th.Row(tree.RoleName, true).GetBold() {
			t.Errorf("%s: the current name is not bold", name)
		}
	}
}

func TestNoColorKeepsSelectionAndRequiredMarker(t *testing.T) {
	for _, name := range []string{ThemeANSI, ThemeRichDark} {
		th := NewTheme(name, false, true)
		for _, s := range []string{th.Current.Render("row"), th.Row(tree.RoleName, true).Render("row"), th.Pad(3)} {
			out := through(colorprofile.ASCII, s)
			if len(colorCodes(out)) != 0 {
				t.Errorf("%s: colors survive NO_COLOR: %q", name, out)
			}
			if !strings.Contains(out, ";7") && !strings.Contains(out, "[7") {
				t.Errorf("%s: the current row lost its reverse video: %q", name, out)
			}
		}

		required := through(colorprofile.ASCII, th.Row(tree.RoleRequired, false).Render("*"))
		if len(colorCodes(required)) != 0 || !strings.Contains(required, "*") || !strings.Contains(required, "\x1b[1") {
			t.Errorf("%s: required marker = %q", name, required)
		}
	}

	// The same styles do carry colors on a color terminal.
	if len(colorCodes(through(colorprofile.ANSI, NewTheme(ThemeANSI, false, true).Row(tree.RoleType, false).Render("x")))) == 0 {
		t.Error("type role lost its color on an ANSI terminal")
	}
}

func TestSelectionIsReverseVideoInEveryThemeAndWithoutColors(t *testing.T) {
	for _, name := range []string{ThemeANSI, ThemeRichDark, ThemeRichLight} {
		for _, noColor := range []bool{false, true} {
			th := NewTheme(name, false, noColor)
			if !th.Selection.GetReverse() {
				t.Errorf("%s noColor=%v: the Selection role is not reverse", name, noColor)
			}
			if out := through(colorprofile.ASCII, th.Selection.Render("x")); !hasReverse(out) || len(colorCodes(out)) != 0 {
				t.Errorf("%s noColor=%v: selection without colors = %q", name, noColor, out)
			}
			if th.Selection.Render("x") == th.Current.Render("x") && !noColor {
				t.Errorf("%s: the selection looks like the current row", name)
			}
		}
	}
}

func TestHighlightCutsAtTheSelectedCells(t *testing.T) {
	th := NewTheme(ThemeRichDark, false, false)
	m := Model{theme: th}
	styled := th.Row(tree.RoleType, false).Render("abc") + th.Row(tree.RoleName, false).Render("def")
	sel := clip.Selection{Anchor: clip.Pos{Line: 3, Col: 2}, End: clip.Pos{Line: 3, Col: 3}, Active: true}

	for _, tt := range []struct {
		name, line string
	}{{"a styled tree row", styled}, {"a plain details line", "abcdef"}} {
		out := m.highlight(tt.line, sel, 3, 6)
		if got := ansi.Strip(out); got != "abcdef" {
			t.Errorf("%s: text = %q", tt.name, got)
		}
		start := strings.Index(out, th.Selection.Render("cd"))
		if start < 0 {
			t.Fatalf("%s: the cells c and d are not selected: %q", tt.name, out)
		}
		if got := ansi.Strip(out[:start]); got != "ab" {
			t.Errorf("%s: before the selection = %q", tt.name, got)
		}
		if got := ansi.Strip(out[start+len(th.Selection.Render("cd")):]); got != "ef" {
			t.Errorf("%s: after the selection = %q", tt.name, got)
		}
	}

	if got := m.highlight("abcdef", sel, 2, 6); got != "abcdef" {
		t.Errorf("a line outside the selection changed: %q", got)
	}
}

func TestParseTheme(t *testing.T) {
	for in, want := range map[string]string{"": ThemeAuto, "auto": ThemeAuto, "ansi": ThemeANSI, "rich": ThemeRich, "rich-dark": ThemeRichDark, "rich-light": ThemeRichLight} {
		if got, err := ParseTheme(in); err != nil || got != want {
			t.Errorf("ParseTheme(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := ParseTheme("solarized"); err == nil || !strings.Contains(err.Error(), "unknown theme") {
		t.Errorf("err = %v", err)
	}
}

func TestResolveTheme(t *testing.T) {
	tests := []struct {
		name    string
		profile colorprofile.Profile
		want    string
	}{
		{ThemeAuto, colorprofile.TrueColor, ThemeRich},
		{ThemeAuto, colorprofile.ANSI256, ThemeANSI},
		{ThemeAuto, colorprofile.ANSI, ThemeANSI},
		{ThemeAuto, colorprofile.ASCII, ThemeANSI}, // NO_COLOR
		{ThemeRich, colorprofile.ANSI, ThemeRich},
		{ThemeRichLight, colorprofile.TrueColor, ThemeRichLight},
		{ThemeANSI, colorprofile.TrueColor, ThemeANSI},
	}
	for _, tt := range tests {
		if got := ResolveTheme(tt.name, tt.profile); got != tt.want {
			t.Errorf("ResolveTheme(%s, %v) = %s, want %s", tt.name, tt.profile, got, tt.want)
		}
	}
}

func TestBordersPerRoleAreDistinctInBothModes(t *testing.T) {
	for _, ascii := range []bool{false, true} {
		th := NewTheme(ThemeANSI, ascii, false)
		pane := th.Pane.GetBorderStyle()
		focused := th.FocusedPane.GetBorderStyle()
		overlay := th.Overlay.GetBorderStyle()
		if pane == focused || pane == overlay || focused == overlay {
			t.Errorf("ascii=%v: border roles must differ: %+v %+v %+v", ascii, pane, focused, overlay)
		}
		if ascii {
			for _, b := range []lipgloss.Border{pane, focused, overlay} {
				for _, s := range []string{b.Top, b.Bottom, b.Left, b.Right, b.TopLeft, b.TopRight, b.BottomLeft, b.BottomRight} {
					if len(s) != 1 || s[0] >= 0x80 {
						t.Errorf("non-ASCII border character %q", s)
					}
				}
			}
		}
	}
}

func TestEditorRolesAreDistinctAndKeepTheirMeaningWithoutColor(t *testing.T) {
	for _, name := range []string{ThemeANSI, ThemeRichDark, ThemeRichLight} {
		th := NewTheme(name, false, false)
		seen := map[string]edit.Role{}
		for _, r := range []edit.Role{edit.RoleKey, edit.RoleString, edit.RoleNumber, edit.RoleOther, edit.RolePlaceholder} {
			got := th.EditRow(r, false).Render("x")
			if prev, dup := seen[got]; dup {
				t.Errorf("%s: editor roles %d and %d render the same: %q", name, prev, r, got)
			}
			seen[got] = r
			if cur := th.EditRow(r, true).Render("x"); !strings.Contains(cur, "48") && !strings.Contains(cur, "10") {
				t.Errorf("%s: role %d on the current row has no background: %q", name, r, cur)
			}
		}
		for _, s := range []lipgloss.Style{th.Modified, th.Hidden, th.Fixed, th.Option, th.OptionCurrent} {
			if s.Render("x") == "x" {
				t.Errorf("%s: an editor role renders plain text", name)
			}
		}
		if th.Hidden.Render("x") == th.Fixed.Render("x") || !th.Hidden.GetFaint() {
			t.Errorf("%s: hidden rows must be faint and differ from fixed rows", name)
		}
	}
	for _, r := range []edit.Role{edit.RoleKey, edit.RoleString, edit.RoleNumber} {
		for _, code := range colorCodes(NewTheme(ThemeANSI, false, false).EditRow(r, true).Render("x")) {
			if code == "38" || code == "48" {
				t.Errorf("ansi role %d uses a non-ANSI color", r)
			}
		}
	}
	plain := NewTheme(ThemeANSI, false, true)
	for _, s := range []lipgloss.Style{plain.EditRow(edit.RoleString, true), plain.Muted(true, true), plain.Muted(false, true), plain.OptionCurrent} {
		if got := through(colorprofile.ASCII, s.Render("x")); !strings.Contains(got, "7") {
			t.Errorf("NO_COLOR current row is not reversed: %q", got)
		}
	}
	if got := through(colorprofile.ASCII, plain.Hidden.Render("x")); !strings.Contains(got, "\x1b[2m") {
		t.Errorf("NO_COLOR hidden rows must stay faint: %q", got)
	}
}

// TEST-E5-010: the diff and decoded roles exist in every theme and differ.
func TestDiffAndDecodedRolesExistInEveryTheme(t *testing.T) {
	for _, name := range []string{ThemeANSI, ThemeRichDark, ThemeRichLight} {
		for _, noColor := range []bool{false, true} {
			th := NewTheme(name, false, noColor)
			add, del, dec := th.DiffAdd.Render("x"), th.DiffDel.Render("x"), th.Decoded.Render("x")
			if add == "x" || del == "x" || dec == "x" {
				t.Errorf("%s noColor=%v: a role renders plain text: %q %q %q", name, noColor, add, del, dec)
			}
			if add == del || add == dec || del == dec {
				t.Errorf("%s noColor=%v: roles render the same: %q %q %q", name, noColor, add, del, dec)
			}
		}
	}
}

func TestWarningRoleIsDistinct(t *testing.T) {
	for _, name := range []string{ThemeANSI, ThemeRichDark, ThemeRichLight} {
		th := NewTheme(name, false, false)
		w := th.Warning.Render("!")
		if w == th.Error.Render("!") || w == th.Notice.Render("!") || w == "!" {
			t.Errorf("%s: the warning role is not distinct: %q", name, w)
		}
		if got := through(colorprofile.ASCII, NewTheme(name, false, true).Warning.Render("!")); !strings.Contains(got, "\x1b[1m") {
			t.Errorf("%s: without colors the warning is not bold: %q", name, got)
		}
	}
	for _, g := range []term.Glyphs{term.UnicodeGlyphs, term.ASCIIGlyphs} {
		if lipgloss.Width(g.Error) != 1 || lipgloss.Width(g.Warning) != 1 {
			t.Errorf("problem glyphs %q %q are not one cell", g.Error, g.Warning)
		}
	}
}

func TestProblemTintsKeepTextReadable(t *testing.T) {
	for _, name := range []string{ThemeANSI, ThemeRichDark, ThemeRichLight} {
		th := NewTheme(name, false, false)
		for _, m := range []edit.Mark{edit.MarkWarning, edit.MarkError} {
			if !th.Tinted(m) {
				t.Errorf("%s: mark %v is not tinted", name, m)
			}
			for _, r := range []edit.Role{edit.RoleKey, edit.RoleString, edit.RolePlaceholder} {
				if th.EditRowFor(m, r, false).GetBackground() != th.RowLine(m, false).GetBackground() ||
					th.EditRowFor(m, r, true).GetBackground() != th.RowLine(m, true).GetBackground() {
					t.Errorf("%s: role %d on mark %v does not sit on the tint", name, r, m)
				}
			}
		}
		if th.Tinted(edit.MarkNone) {
			t.Errorf("%s: rows without a problem are tinted", name)
		}
	}
	// 16 colors: the error tint is the red background with one text color,
	// and marker glyphs take that color so they do not vanish on it
	ansiTheme := NewTheme(ThemeANSI, false, false)
	if bg := ansiTheme.RowLine(edit.MarkError, false).GetBackground(); bg != lipgloss.Red {
		t.Errorf("ansi error tint %v", bg)
	}
	if g := ansiTheme.RowGlyph(edit.MarkError, ansiTheme.Error, false); g.GetForeground() == ansiTheme.Error.GetForeground() {
		t.Error("the error glyph is red on red")
	}
	for _, code := range colorCodes(ansiTheme.EditRowFor(edit.MarkError, edit.RoleKey, true).Render("x")) {
		if code == "38" || code == "48" {
			t.Error("the ansi tint uses a non-ANSI color")
		}
	}
}
