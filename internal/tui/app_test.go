package tui

import (
	"bytes"
	"context"
	"errors"
	"image/color"
	"strings"
	"testing"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/ninlil/kubectl-curio/internal/catalog"
	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/cluster"
	"github.com/ninlil/kubectl-curio/internal/crd"
	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/schema"
)

const testdata = "../../testdata"

func TestMain(m *testing.M) {
	spinnerTick = func(spinner.Model) tea.Cmd { return nil }
	wheelTick = func(seq int) tea.Cmd { return func() tea.Msg { return wheelTickMsg{seq} } }
	autoTick = func(seq int) tea.Cmd { return func() tea.Msg { return autoTickMsg{seq} } }
	nativeWrite = func(string) error { return nil } // never the real clipboard
	clipEnv = func() clip.Env { return clip.Env{} }
	cluster.RedirectClientErrors(discard{})
	m.Run()
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }

var special = map[string]tea.KeyPressMsg{
	"up":    {Code: tea.KeyUp},
	"down":  {Code: tea.KeyDown},
	"left":  {Code: tea.KeyLeft},
	"right": {Code: tea.KeyRight},
	"enter": {Code: tea.KeyEnter},
	"esc":   {Code: tea.KeyEscape},
	"bs":    {Code: tea.KeyBackspace},
	"home":  {Code: tea.KeyHome},
	"end":   {Code: tea.KeyEnd},
	"pgup":  {Code: tea.KeyPgUp},
	"pgdn":  {Code: tea.KeyPgDown},
	"space": {Code: tea.KeySpace, Text: " "},
	"c-c":   {Code: 'c', Mod: tea.ModCtrl},
	"tab":   {Code: tea.KeyTab},
	"s-tab": {Code: tea.KeyTab, Mod: tea.ModShift},
	"c-s":   {Code: 's', Mod: tea.ModCtrl},
	"c-r":   {Code: 'r', Mod: tea.ModCtrl},
	"c-z":   {Code: 'z', Mod: tea.ModCtrl},
	"c-y":   {Code: 'y', Mod: tea.ModCtrl},
	"c-o":   {Code: 'o', Mod: tea.ModCtrl},
	"c-s-o": {Code: 'o', Mod: tea.ModCtrl | tea.ModShift},
	"c-u":   {Code: 'u', Mod: tea.ModCtrl},
	"c-d":   {Code: 'd', Mod: tea.ModCtrl},
	"c-x":   {Code: 'x', Mod: tea.ModCtrl},
	"f1":    {Code: tea.KeyF1},
	"f8":    {Code: tea.KeyF8},
	"s-f8":  {Code: tea.KeyF8, Mod: tea.ModShift},
	"del":   {Code: tea.KeyDelete},
	"a-up":  {Code: tea.KeyUp, Mod: tea.ModAlt},
	"a-dn":  {Code: tea.KeyDown, Mod: tea.ModAlt},
	"c-p":   {Code: 'p', Mod: tea.ModCtrl},
	"c-n":   {Code: 'n', Mod: tea.ModCtrl},
}

// keys turns "ab<enter>" into key presses: plain characters are typed,
// <name> is a special key.
func keys(t testing.TB, spec string) []tea.Msg {
	t.Helper()
	var out []tea.Msg
	for i := 0; i < len(spec); {
		if spec[i] == '<' {
			end := strings.IndexByte(spec[i:], '>')
			if end < 0 {
				t.Fatalf("bad key in %q at %d", spec, i)
			}
			k, ok := special[spec[i+1:i+end]]
			if !ok {
				t.Fatalf("unknown key %q in %q", spec[i+1:i+end], spec)
			}
			out = append(out, k)
			i += end + 1
			continue
		}
		out = append(out, tea.KeyPressMsg{Code: rune(spec[i]), Text: string(spec[i])})
		i++
	}
	return out
}

// driver feeds messages to the model like the program would, without a
// terminal, goroutines or timers.
type driver struct {
	t      *testing.T
	m      tea.Model
	cmd    tea.Cmd
	quit   bool
	w, h   int
	source cluster.Source
}

type options struct {
	resource   string
	apiVersion string
	ascii      bool
	order      schema.Order
	theme      string
	source     cluster.Source
	noMouse    bool        // start with mouse capture off
	file       string      // open this file in the editor (-f)
	newFile    string      // start a new object of resource in this missing file
	relax      bool        // --relax
	print      bool        // --print
	stdin      string      // a file of testdata/edit read as if piped to -f -
	noColor    bool        // NO_COLOR
	schemas    *crd.Source // CRD schemas of files, also the source
	schemaNote string
	backup     bool // --backup
}

func newDriver(t *testing.T, w, h int, o options) *driver {
	t.Helper()
	if o.source == nil {
		o.source = cluster.NewFixture(testdata)
	}
	d := &driver{t: t, w: w, h: h, source: o.source}
	cfg := Config{Source: o.source, Resource: o.resource, APIVersion: o.apiVersion, ASCII: o.ascii, Order: o.order, Theme: o.theme, Mouse: !o.noMouse, Print: o.print, Relax: o.relax, NoColor: o.noColor, Schemas: o.schemas, SchemaNote: o.schemaNote, Backup: o.backup}
	if o.file != "" {
		ws, err := edit.Open(o.file)
		if err != nil {
			t.Fatal(err)
		}
		cfg.File = ws
	}
	if o.stdin != "" {
		ws, err := edit.ReadWorkspace(bytes.NewReader(readEdit(t, o.stdin)))
		if err != nil {
			t.Fatal(err)
		}
		cfg.File = ws
	}
	if o.newFile != "" {
		cfg.NewFile = &NewFile{Path: o.newFile, Resource: o.resource, APIVersion: o.apiVersion}
	}
	d.m = New(cfg)
	d.send(tea.WindowSizeMsg{Width: w, Height: h})
	return d
}

func (d *driver) model() Model { return d.m.(Model) }

func (d *driver) send(msg tea.Msg) {
	d.t.Helper()
	d.m, d.cmd = d.m.Update(msg)
}

func (d *driver) press(spec string) {
	d.t.Helper()
	for _, k := range keys(d.t, spec) {
		d.send(k)
	}
}

// run executes the pending command and delivers its message, as the program
// does, until no command is left. Batches run in order.
func (d *driver) run() {
	d.t.Helper()
	for steps := 0; d.cmd != nil; steps++ {
		if steps > 20 {
			d.t.Fatal("commands keep producing commands")
		}
		cmd := d.cmd
		d.cmd = nil
		d.deliver(cmd())
	}
}

func (d *driver) deliver(msg tea.Msg) {
	d.t.Helper()
	switch msg := msg.(type) {
	case nil:
	case tea.QuitMsg:
		d.quit = true
	case tea.BatchMsg:
		for _, c := range msg {
			if c != nil {
				d.deliver(c())
			}
		}
	default:
		d.send(msg)
	}
}

// start runs Init and everything it triggers.
func (d *driver) start() {
	d.t.Helper()
	d.cmd = d.m.Init()
	d.run()
}

// Mouse DSL (CTR-12): zero-based screen cells, left button unless stated.

func (d *driver) down(x, y int) {
	d.t.Helper()
	d.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// move is a motion with the left button held.
func (d *driver) move(x, y int) {
	d.t.Helper()
	d.send(tea.MouseMotionMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (d *driver) release(x, y int) {
	d.t.Helper()
	d.send(tea.MouseReleaseMsg{X: x, Y: y, Button: tea.MouseLeft})
}

func (d *driver) click(x, y int) {
	d.t.Helper()
	d.down(x, y)
	d.release(x, y)
}

func (d *driver) drag(x1, y1, x2, y2 int) {
	d.t.Helper()
	d.down(x1, y1)
	d.move(x2, y2)
	d.release(x2, y2)
}

type wheelDir tea.MouseButton

const (
	wheelUp    = wheelDir(tea.MouseWheelUp)
	wheelDown  = wheelDir(tea.MouseWheelDown)
	wheelLeft  = wheelDir(tea.MouseWheelLeft)
	wheelRight = wheelDir(tea.MouseWheelRight)
)

func (d *driver) wheel(x, y int, dir wheelDir) {
	d.t.Helper()
	d.send(tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseButton(dir)})
}

// wantCursor asserts the dotted path of the selected tree row.
func (d *driver) wantCursor(path string) {
	d.t.Helper()
	if got := selectedPath(d); got != path {
		d.t.Errorf("cursor on %q, want %q", got, path)
	}
}

func (d *driver) screen() string {
	return ansi.Strip(d.m.View().Content)
}

// at is the character in cell x, y of the screen.
func (d *driver) at(x, y int) string {
	ls := strings.Split(d.screen(), "\n")
	if y < 0 || y >= len(ls) {
		return ""
	}
	return ansi.Cut(ls[y], x, x+1)
}

func TestLoadingShowsASpinnerLine(t *testing.T) {
	d := newDriver(t, 80, 24, options{})
	if got := d.screen(); !strings.Contains(got, "loading") {
		t.Fatalf("screen = %q", got)
	}
	if d.model().state != stateLoading || d.cmd != nil {
		t.Errorf("state = %v", d.model().state)
	}
}

func TestDiscoveryWithoutArgumentOpensThePicker(t *testing.T) {
	d := newDriver(t, 80, 24, options{})
	d.start()
	m := d.model()
	if m.state != statePicker || m.catalog == nil || m.opening {
		t.Fatalf("state = %v", m.state)
	}
	if len(m.failures) != 1 || m.failures[0].GroupVersion != "metrics.k8s.io/v1beta1" {
		t.Errorf("failures = %+v", m.failures)
	}
	if got := m.failureNotice(); got != "1 API group unavailable" {
		t.Errorf("notice = %q", got)
	}
}

func TestResourceArgumentOpensTheTree(t *testing.T) {
	d := newDriver(t, 100, 30, options{resource: "deploy.spec.template"})
	d.start()
	m := d.model()
	if m.state != stateTree || m.err != nil || m.opening {
		t.Fatalf("state = %v err = %v", m.state, m.err)
	}
	if m.tv.req.entry.QualifiedName() != "deployments.apps" {
		t.Errorf("entry = %+v", m.tv.req.entry)
	}
	if got := m.tv.t.Selected().Path; len(got) != 2 || got[1] != "template" {
		t.Errorf("selected = %v", got)
	}
	if _, cached := m.docs["apps/v1"]; !cached {
		t.Error("the OpenAPI document should be kept for later")
	}
}

func TestResolutionErrorsEndTheProgram(t *testing.T) {
	tests := []struct {
		name string
		o    options
		is   func(error) bool
		want string
	}{
		{
			"unknown resource",
			options{resource: "depl"},
			func(err error) bool { var nf *catalog.NotFoundError; return errors.As(err, &nf) }, "did you mean",
		},
		{
			"bad api version",
			options{resource: "deploy", apiVersion: "v2"},
			func(err error) bool { var nf *catalog.NotFoundError; return errors.As(err, &nf) }, "not served in API version",
		},
		{
			"bad field path",
			options{resource: "deploy.spec.templat"},
			func(err error) bool { return err != nil && strings.Contains(err.Error(), "available:") }, "templat",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := newDriver(t, 80, 24, tt.o)
			d.start()
			m := d.model()
			if m.state != stateFailed || !tt.is(m.Err()) || !strings.Contains(m.Err().Error(), tt.want) {
				t.Fatalf("state = %v err = %v", m.state, m.Err())
			}
			if !d.quit {
				t.Error("the program should quit")
			}
		})
	}
}

type failingSource struct {
	cluster.Source
	err error
}

func (f failingSource) Discover(context.Context) (cluster.Discovery, []cluster.GroupFailure, error) {
	return cluster.Discovery{}, nil, f.err
}

func TestDiscoveryFailureIsReadable(t *testing.T) {
	d := newDriver(t, 80, 24, options{source: failingSource{Source: cluster.NewFixture(testdata), err: context.DeadlineExceeded}})
	d.start()
	m := d.model()
	if m.state != stateFailed || m.Err() == nil || m.Err().Error() != "the cluster did not answer in time" || !d.quit {
		t.Fatalf("state = %v err = %v quit = %v", m.state, m.Err(), d.quit)
	}
	if got := d.screen(); !strings.Contains(got, "the cluster did not answer in time") {
		t.Errorf("screen = %q", got)
	}
}

func TestQuitKeysWhileLoadingCancelTheContext(t *testing.T) {
	for _, spec := range []string{"q", "<c-c>"} {
		t.Run(spec, func(t *testing.T) {
			d := newDriver(t, 80, 24, options{})
			d.press(spec)
			d.run()
			if !d.quit {
				t.Fatal("expected tea.Quit")
			}
			if d.model().ctx.Err() == nil {
				t.Error("pending requests should be cancelled")
			}
		})
	}
	d := newDriver(t, 80, 24, options{})
	d.press("x") // other keys do nothing while loading
	if d.cmd != nil {
		t.Error("unexpected command")
	}
}

func TestTooSmallTerminal(t *testing.T) {
	d := newDriver(t, 59, 10, options{})
	if got := d.screen(); !strings.Contains(got, "terminal too small (need 60x10)") {
		t.Errorf("screen = %q", got)
	}
	d.send(tea.WindowSizeMsg{Width: 60, Height: 10})
	if got := d.screen(); strings.Contains(got, "too small") || !strings.Contains(got, "loading") {
		t.Errorf("recovered screen = %q", got)
	}
}

func sizeMsg(w, h int) tea.Msg { return tea.WindowSizeMsg{Width: w, Height: h} }

func TestRichThemeFollowsTheTerminalBackground(t *testing.T) {
	saved := backgroundWait
	t.Cleanup(func() { backgroundWait = saved })
	backgroundWait = func() tea.Cmd { return nil } // the test delivers the timeout
	light := tea.BackgroundColorMsg{Color: color.White}
	bg := func(name string) color.Color { return NewTheme(name, false, false).Line.GetBackground() }

	t.Run("reply before discovery", func(t *testing.T) {
		d := newDriver(t, 80, 24, options{theme: ThemeRich})
		d.send(light)
		d.start()
		if m := d.model(); m.state != statePicker || m.theme.Line.GetBackground() != bg(ThemeRichLight) {
			t.Errorf("state = %v, want the picker in rich-light", m.state)
		}
	})
	t.Run("discovery waits for the reply", func(t *testing.T) {
		d := newDriver(t, 80, 24, options{theme: ThemeRich})
		d.start()
		if m := d.model(); m.state != stateLoading || m.theme.Line.GetBackground() != bg(ThemeRichDark) {
			t.Fatalf("state = %v, want loading in rich-dark", m.state)
		}
		d.send(light)
		if m := d.model(); m.state != statePicker || m.theme.Line.GetBackground() != bg(ThemeRichLight) {
			t.Errorf("state = %v, want the picker in rich-light", m.state)
		}
	})
	t.Run("no reply keeps dark and late replies are ignored", func(t *testing.T) {
		d := newDriver(t, 80, 24, options{theme: ThemeRich})
		d.start()
		d.send(backgroundTimeoutMsg{})
		d.send(light)
		if m := d.model(); m.state != statePicker || m.theme.Line.GetBackground() != bg(ThemeRichDark) {
			t.Errorf("state = %v, want the picker in rich-dark", m.state)
		}
	})
}

func TestMouseCaptureFollowsTheConfigAndTheMKey(t *testing.T) {
	on := treeDriver(t, 100, 30, options{resource: "deploy"})
	if got := on.m.View().MouseMode; got != tea.MouseModeCellMotion {
		t.Errorf("mouse on: MouseMode = %v", got)
	}
	off := treeDriver(t, 100, 30, options{resource: "deploy", noMouse: true})
	if got := off.m.View().MouseMode; got != tea.MouseModeNone {
		t.Errorf("mouse off: MouseMode = %v", got)
	}
	off.press("m")
	if got := off.m.View().MouseMode; got != tea.MouseModeCellMotion || !off.model().mouse {
		t.Errorf("after m: MouseMode = %v", got)
	}
	if got := lines(off)[0]; !strings.Contains(got, "mouse capture on") {
		t.Errorf("header = %q", got)
	}
	off.press("m")
	if got := off.m.View().MouseMode; got != tea.MouseModeNone {
		t.Errorf("after m m: MouseMode = %v", got)
	}
}

func TestFlashFitsTheSmallestSizeAndTheNextKeyClearsIt(t *testing.T) {
	d := treeDriver(t, 60, 10, options{resource: "deploy"})
	d.press("m")
	if got := lines(d)[0]; !strings.Contains(got, "mouse capture off") {
		t.Errorf("header = %q", got)
	}
	checkFits(t, d, 60, 10)
	d.press("<down>")
	if got := lines(d)[0]; strings.Contains(got, "mouse capture") || d.model().flash != "" {
		t.Errorf("the next key should clear the flash: %q", got)
	}

	m := d.model()
	m.flash, m.flashErr = "copy failed", true
	d.m = m
	if got := lines(d)[0]; !strings.Contains(got, "error: copy failed") {
		t.Errorf("header = %q", got)
	}
}

func TestMouseKeyIsInTheHelpOverlay(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	d.press("?")
	if !strings.Contains(d.screen(), "mouse: on") {
		t.Errorf("help lacks the m key:\n%s", d.screen())
	}
	d.press("<esc>m?")
	if !strings.Contains(d.screen(), "mouse: off") {
		t.Errorf("help should follow the toggle:\n%s", d.screen())
	}
}
