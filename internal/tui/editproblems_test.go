package tui

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/term"
)

const problemsFile = "deployment-problems.yaml"

// rowLine is the screen line of the row at path, which must be visible.
func rowLine(t *testing.T, d *driver, path string) string {
	t.Helper()
	_, y := d.rowAt(rowIndex(d, path), 0)
	return lines(d)[y]
}

// rawRowLine is the styled screen line of the row at path.
func rawRowLine(t *testing.T, d *driver, path string) string {
	t.Helper()
	_, y := d.rowAt(rowIndex(d, path), 0)
	return strings.Split(d.m.View().Content, "\n")[y]
}

// markerCells is the marker column of a row line, without the pane border.
func markerCells(d *driver, line string) string {
	x := d.model().geometry().treeRect.X
	return ansi.Strip(ansi.Cut(line, x, x+markerWidth))
}

// TEST-033: the three-cell marker column, collapsed parents and counters.
func TestProblemMarkersAndCounters(t *testing.T) {
	for _, s := range editSizes {
		d := editDriver(t, s.w, s.h, options{file: problemsFile})
		g := d.model().glyphs
		editGoTo(t, d, "metadata.name")
		if got := markerCells(d, rowLine(t, d, "metadata.name")); got != g.Error+"  " {
			t.Errorf("%dx%d: name marker %q", s.w, s.h, got)
		}
		editGoTo(t, d, "metadata")
		d.press("<left>") // collapse: the worst problem inside shows
		if got := markerCells(d, rowLine(t, d, "metadata")); got != g.Error+"  " {
			t.Errorf("%dx%d: collapsed metadata marker %q", s.w, s.h, got)
		}
		editGoTo(t, d, "spec.template.spec.containers.env.name")
		if got := markerCells(d, rowLine(t, d, "spec.template.spec.containers.[0].env.[0].name")); got != g.Warning+"  " {
			t.Errorf("%dx%d: env name marker %q", s.w, s.h, got)
		}
		d.press("<enter><end>X<enter>") // a changed value with a warning keeps both marks
		if got := markerCells(d, rowLine(t, d, "spec.template.spec.containers.[0].env.[0].name")); got != g.Warning+g.Modified+" " {
			t.Errorf("%dx%d: changed env name marker %q", s.w, s.h, got)
		}
		checkFits(t, d, s.w, s.h)
		head := lines(d)[0]
		if !strings.Contains(head, g.Error+"17") || !strings.Contains(head, g.Warning+"1") {
			t.Errorf("%dx%d: header counters missing: %q", s.w, s.h, head)
		}
	}
}

func TestCountersAreNeverTruncated(t *testing.T) {
	dir := filepath.Join(t.TempDir(), strings.Repeat("a-very-long-directory-name/", 4))
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(testdata + "/edit/" + problemsFile)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "deployment-problems.yaml")
	if err := os.WriteFile(path, data, 0o600); err != nil { //nolint:gosec // temporary test file
		t.Fatal(err)
	}
	d := editDriver(t, 60, 10, options{file: path})
	g := d.model().glyphs
	head := lines(d)[0]
	if !strings.Contains(head, g.Error+"17 "+g.Warning+"1") || !strings.HasPrefix(head, "curio  "+g.Ellipsis) {
		t.Errorf("header %q", head)
	}
	checkFits(t, d, 60, 10)
	editGoTo(t, d, "spec.minReadySeconds")
	d.press("+") // a change adds [+] and still fits
	if head := lines(d)[0]; !strings.Contains(head, "[+]") || !strings.Contains(head, g.Error+"16") {
		t.Errorf("dirty header %q", head)
	}
}

// TEST-033: roles by color, and the glyphs and words without colors.
func TestProblemColorsAndPlainForms(t *testing.T) {
	d := editDriver(t, 120, 40, options{file: problemsFile, theme: ThemeANSI})
	th, g := d.model().theme, d.model().glyphs
	editGoTo(t, d, "spec.template.spec.containers.env.name")
	screen := d.m.View().Content
	for name, want := range map[string]string{
		"error marker":   th.Error.Render(g.Error),
		"warning marker": th.Warning.Render(g.Warning),
		"error counter":  th.Error.Render(g.Error + "17"),
		"status":         th.Warning.Render("warning: "),
	} {
		if !strings.Contains(screen, strings.TrimSuffix(want, "\x1b[m")) {
			t.Errorf("screen lacks the %s %q", name, want)
		}
	}

	var buf bytes.Buffer
	w := &colorprofile.Writer{Forward: &buf, Profile: colorprofile.ASCII}
	_, _ = w.Write([]byte(screen))
	for _, want := range []string{g.Error, g.Warning, "warning: "} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("without colors %q is lost", want)
		}
	}

	a := editDriver(t, 120, 40, options{file: problemsFile, ascii: true})
	editGoTo(t, a, "metadata.name")
	if got := markerCells(a, rowLine(t, a, "metadata.name")); got != "x  " {
		t.Errorf("ascii error marker %q", got)
	}
	if head := lines(a)[0]; !strings.Contains(head, "x17 !1") {
		t.Errorf("ascii counters %q", head)
	}
}

// TEST-034: the status line shows the row's first problem in every layout,
// after an action's message.
func TestStatusLineShowsTheRowProblem(t *testing.T) {
	for _, s := range editSizes {
		d := editDriver(t, s.w, s.h, options{file: problemsFile})
		statusY := s.h - 1
		if term.LayoutFor(s.w, s.h) == term.Full {
			statusY = s.h - 2
		}
		editGoTo(t, d, "metadata.namespace")
		if got := lines(d)[statusY]; !strings.HasPrefix(got, `error: "Team_A" is not a valid namespace`) {
			t.Errorf("%dx%d: status %q", s.w, s.h, got)
		}
		editGoTo(t, d, "spec.template.spec.containers.env.name")
		if got := lines(d)[statusY]; !strings.HasPrefix(got, `warning: "1LEADING_DIGIT"`) {
			t.Errorf("%dx%d: status %q", s.w, s.h, got)
		}
		editGoTo(t, d, "spec.strategy.type")
		want := ""
		if term.LayoutFor(s.w, s.h) != term.Full {
			want = "? help"
		}
		if got := strings.TrimSpace(lines(d)[statusY]); got != want {
			t.Errorf("%dx%d: status without a problem %q, want %q", s.w, s.h, got, want)
		}
		editGoTo(t, d, "metadata.name")
		d.press("u") // an action's message wins over the row's problem
		if got := lines(d)[statusY]; !strings.HasPrefix(got, "nothing to undo") {
			t.Errorf("%dx%d: status %q", s.w, s.h, got)
		}
	}
}

// TEST-034: the details list the facts and problems of the row.
func TestDetailsShowProblems(t *testing.T) {
	d := editDriver(t, 120, 40, options{file: problemsFile})
	editGoTo(t, d, "spec.template.spec.containers.ports.containerPort")
	screen := d.screen()
	for _, want := range []string{"kubernetes: a port number from 1 to 65535", `error: "70000" is not a valid`} {
		if !strings.Contains(screen, want) {
			t.Errorf("details lack %q:\n%s", want, screen)
		}
	}
	m := d.model()
	m.ed.s.Select(edit.Path{"spec", "replica"})
	m.syncEdit()
	d.m = m
	d.press("i")
	if !strings.Contains(d.screen(), "replica: unknown field") || !strings.Contains(d.screen(), `did you mean "replicas"?`) {
		t.Errorf("details overlay of an unknown row:\n%s", d.screen())
	}
}

// TEST-035: the problems overlay.
func TestProblemsOverlayKeys(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: problemsFile})
	items := d.model().ed.s.ProblemList()
	d.press("!")
	m := d.model()
	if m.ed.overlay != editOverlayProblems || !strings.Contains(d.screen(), "problems (18)") {
		t.Fatalf("! does not open the list:\n%s", d.screen())
	}
	steps := []struct {
		keys string
		cur  int
	}{
		{"<down>", 1},
		{"j", 2},
		{"k", 1},
		{"G", len(items) - 1},
		{"g", 0},
		{"<end>", len(items) - 1},
		{"<home>", 0},
		{"<pgdn>", min(m.problemsListH()-1, len(items)-1)},
		{"<pgup>", 0},
		{"<c-d>", min(m.problemsListH()-1, len(items)-1)},
		{"<c-u>", 0},
	}
	for _, st := range steps {
		d.press(st.keys)
		if got := d.model().ed.problems.cur; got != st.cur {
			t.Errorf("after %s: cur %d, want %d", st.keys, got, st.cur)
		}
	}
	if d.press("<esc>"); d.model().ed.overlay != editOverlayNone {
		t.Error("esc does not close")
	}
	if d.press("!!"); d.model().ed.overlay != editOverlayNone {
		t.Error("! does not close")
	}

	// enter jumps to the problem and expands its parents
	editGoTo(t, d, "spec")
	d.press("<left>!")
	i := 0
	for i < len(items) && items[i].Path.String() != "spec.template.spec.containers.[0].ports.[0].containerPort" {
		i++
	}
	for range i {
		d.press("<down>")
	}
	d.press("<enter>")
	if m := d.model(); m.ed.overlay != editOverlayNone || m.ed.s.Row().Path.String() != items[i].Path.String() {
		t.Errorf("enter: overlay %v at %q", m.ed.overlay, m.ed.s.Row().Path)
	}
	checkFits(t, d, 100, 30)

	// resize while open
	d.press("!<down><down>")
	for _, s := range [][2]int{{60, 10}, {59, 10}, {60, 10}, {120, 40}} {
		d.send(sizeMsg(s[0], s[1]))
		checkFits(t, d, s[0], s[1])
	}
	if m := d.model(); m.ed.overlay != editOverlayProblems || m.ed.problems.cur != 2 {
		t.Errorf("resize: overlay %v cur %d", m.ed.overlay, m.ed.problems.cur)
	}
}

// TEST-035: F8 and shift+F8 walk the problems and wrap with a notice.
func TestNextProblemKeys(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: problemsFile})
	d.press("<home><f8>")
	if got := d.model().ed.s.Row().Path.String(); got != "metadata.name" {
		t.Errorf("F8 from the top: %q", got)
	}
	d.press("<f8>")
	if got := d.model().ed.s.Row().Path.String(); got != "metadata.namespace" {
		t.Errorf("F8 again: %q", got)
	}
	d.press("<s-f8><s-f8>")
	if got := d.model().ed.s.Row().Path.String(); got == "metadata.name" || !strings.Contains(d.screen(), "from the bottom") {
		t.Errorf("shift+F8 does not wrap: %q", got)
	}

	clean := filepath.Join(t.TempDir(), "cm.yaml")
	if err := os.WriteFile(clean, []byte("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\ndata:\n  a: b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := editDriver(t, 100, 30, options{file: clean})
	c.press("<f8>")
	if !strings.Contains(c.screen(), "no problems") {
		t.Errorf("F8 without problems:\n%s", c.screen())
	}
	c.press("!")
	if !strings.Contains(c.screen(), "problems (0)") || !strings.Contains(c.screen(), "no problems") {
		t.Errorf("empty list:\n%s", c.screen())
	}
	c.press("<enter>")
	if c.model().ed.overlay != editOverlayProblems {
		t.Error("enter on the empty list closes it")
	}
}

// TEST-036: the wheel moves the highlight, a click only highlights, a click
// outside closes.
func TestProblemsOverlayMouse(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: problemsFile})
	before := d.model().ed.s.Row().Path.String()
	d.press("!")
	r := d.model().problemsRect()
	d.wheel(r.X+5, r.Y+3, wheelDown)
	d.wheel(r.X+5, r.Y+3, wheelDown)
	if got := d.model().ed.problems.cur; got != 2 {
		t.Errorf("wheel: cur %d, want 2", got)
	}
	d.click(r.X+5, r.Y+2+4) // the fifth item
	m := d.model()
	if m.ed.overlay != editOverlayProblems || m.ed.problems.cur != 4 || m.ed.s.Row().Path.String() != before {
		t.Errorf("click: overlay %v cur %d at %q", m.ed.overlay, m.ed.problems.cur, m.ed.s.Row().Path)
	}
	d.drag(r.X+5, r.Y+3, r.X+20, r.Y+5)
	if d.model().ed.overlay != editOverlayProblems {
		t.Error("a drag closed the list")
	}
	d.click(r.X-1, r.Y)
	if d.model().ed.overlay != editOverlayNone {
		t.Error("a click outside does not close the list")
	}
}

// TEST-037: the problems list in a real program.
func TestProgramJumpsToAProblem(t *testing.T) {
	path := tempCopy(t, problemsFile)
	ws, err := edit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	tm := program(t, Config{File: ws, Order: schema.OrderFile})
	teatest.WaitFor(t, tm.Output(), containsText("kind: Deployment"), teatest.WithDuration(5*time.Second))
	tm.Type("!")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyDown})
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))
	m, ok := tm.FinalModel(t).(Model)
	if !ok || m.Err() != nil {
		t.Fatalf("final model %T err %v", tm.FinalModel(t), m.Err())
	}
	if got := m.ed.s.Row().Path.String(); got != m.ed.s.ProblemList()[1].Path.String() {
		t.Errorf("cursor on %q, want the second problem %q", got, m.ed.s.ProblemList()[1].Path)
	}
}

// Rows with their own error or warning are tinted across the full width;
// the current one in a stronger shade; collapsed parents are not tinted.
func TestProblemRowsAreTinted(t *testing.T) {
	for _, name := range []string{ThemeANSI, ThemeRichDark, ThemeRichLight} {
		d := editDriver(t, 80, 24, options{file: problemsFile, theme: name})
		th := d.model().theme
		editGoTo(t, d, "metadata.labels")
		d.press("<left>") // collapsed, with an error inside
		editGoTo(t, d, "metadata.namespace")
		errLine, errCur := th.RowLine(edit.MarkError, false).Render(" "), th.RowLine(edit.MarkError, true).Render(" ")
		if errLine == errCur || errLine == " " || errLine == th.Pad(1) {
			t.Fatalf("%s: error tints not distinct: %q %q", name, errLine, errCur)
		}
		for path, want := range map[string]string{
			"metadata.name":      errLine,
			"metadata.namespace": errCur,
		} {
			l := rawRowLine(t, d, path)
			bg := strings.TrimSuffix(want, " \x1b[m") // the escape that opens the tint
			i := strings.LastIndex(l, bg)
			if i < 0 || strings.Trim(l[i+len(bg):], " ") != "\x1b[m" || ansi.StringWidth(l) != 80 {
				t.Errorf("%s: %s not tinted to the full width: %q", name, path, l)
			}
		}
		if l := rawRowLine(t, d, "metadata.labels"); strings.Contains(l, strings.TrimSuffix(errLine, "\x1b[m")) {
			t.Errorf("%s: a collapsed parent is tinted: %q", name, l)
		}
		editGoTo(t, d, "spec.template.spec.containers.env.name")
		warnCur := th.RowLine(edit.MarkWarning, true).Render(" ")
		if l := rawRowLine(t, d, "spec.template.spec.containers.[0].env.[0].name"); !strings.Contains(l, strings.TrimSuffix(warnCur, "\x1b[m")) || warnCur == errCur {
			t.Errorf("%s: warning row not tinted amber: %q", name, l)
		}
		d.press("<down><down>") // env[1].name: an error, not current
		if l := rawRowLine(t, d, "spec.template.spec.containers.[0].env.[0].name"); !strings.Contains(l, strings.TrimSuffix(th.RowLine(edit.MarkWarning, false).Render(" "), "\x1b[m")) {
			t.Errorf("%s: warning row off the cursor: %q", name, l)
		}
		checkFits(t, d, 80, 24)
	}

	// without colors there is no tint, the glyph and the reversed cursor remain
	plain := NewTheme(ThemeANSI, false, true)
	if plain.Tinted(edit.MarkError) || plain.RowLine(edit.MarkError, false).Render(" ") != " " {
		t.Error("NO_COLOR rows are tinted")
	}
	if got := through(colorprofile.ASCII, plain.EditRowFor(edit.MarkError, edit.RoleKey, true).Render("x")); !strings.Contains(got, "7") {
		t.Errorf("NO_COLOR current error row is not reversed: %q", got)
	}
}
