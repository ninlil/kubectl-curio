package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/cluster"
	"github.com/ninlil/kubectl-curio/internal/schema"
	"github.com/ninlil/kubectl-curio/internal/tui"
)

type result struct {
	code           int
	stdout, stderr string
	cfg            *tui.Config // nil when the program was not started
	out            *os.File    // the file the program draws on, nil for stdout
}

// runApp runs the command with a recorded start function and no terminal.
func runApp(t *testing.T, interactive bool, startErr error, args ...string) result {
	t.Helper()
	return runOn(t, interactive, colorprofile.ANSI, startErr, args...)
}

// runOn runs the command on a terminal with the given colors.
func runOn(t *testing.T, interactive bool, profile colorprofile.Profile, startErr error, args ...string) result {
	t.Helper()
	return runWith(t, testApp(interactive, profile), startErr, args...)
}

// testApp is an app whose stdin and stdout are both terminals, or neither.
func testApp(interactive bool, profile colorprofile.Profile) app {
	return app{
		stdin:            strings.NewReader(""),
		stdinIsTerminal:  func() bool { return interactive },
		stdoutIsTerminal: func() bool { return interactive },
		interactive:      func() bool { return interactive },
		openTTY:          func() (in, out *os.File, err error) { return nil, nil, errors.New("no terminal in tests") },
		profile:          func(*os.File) colorprofile.Profile { return profile },
		connect:          connect,
	}
}

// runWith runs a with recorded output and a recorded start function.
func runWith(t *testing.T, a app, startErr error, args ...string) result {
	t.Helper()
	var out, errOut bytes.Buffer
	var started *tui.Config
	var drawn *os.File
	a.stdout, a.stderr = &out, &errOut
	a.start = func(cfg tui.Config, f *os.File) (string, error) {
		started, drawn = &cfg, f
		return "", startErr
	}
	code := a.run(args)
	return result{code: code, stdout: out.String(), stderr: errOut.String(), cfg: started, out: drawn}
}

// runStdin runs the command with stdin from a pipe holding input.
func runStdin(t *testing.T, input string, args ...string) result {
	t.Helper()
	a := testApp(true, colorprofile.ANSI)
	a.stdin = strings.NewReader(input)
	a.stdinIsTerminal = func() bool { return false }
	return runWith(t, a, nil, args...)
}

func TestHelpDocumentsFlagsAndKeys(t *testing.T) {
	r := runApp(t, true, nil, "--help")
	if r.code != exitOK || r.cfg != nil {
		t.Fatalf("code = %d started = %v", r.code, r.cfg != nil)
	}
	for _, want := range []string{
		"Usage: kubectl-curio", "RESOURCE[.FIELD...]", "--kubeconfig", "--context", "--api-version", "--debug-log", "--order MODE", "--theme NAME", "KUBECTL_CURIO_THEME",
		"--mouse on|off", "KUBECTL_CURIO_MOUSE", "--clipboard MODE", "KUBECTL_CURIO_CLIPBOARD", "m switches the mouse", "drags copy", "a drag selects text and", "Shift-drag",
		"Keys: up/down move", "o changes the field order", "esc goes back", "q quits",
		"--filename FILE, -f FILE", "--print", "Editing: -f FILE", "ctrl+s saves",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("help lacks %q:\n%s", want, r.stdout)
		}
	}
}

func TestBadFlagsAreAUsageError(t *testing.T) {
	r := runApp(t, true, nil, "--nope")
	if r.code != exitUsage || r.cfg != nil || !strings.Contains(r.stderr, "error:") || !strings.Contains(r.stderr, "Usage:") {
		t.Errorf("code = %d stderr = %q", r.code, r.stderr)
	}
	if r = runApp(t, true, nil, "a", "b"); r.code != exitUsage {
		t.Errorf("two resources: code = %d", r.code)
	}
}

func TestArgumentsReachTheProgram(t *testing.T) {
	r := runApp(t, true, nil, "--fixture", "testdata", "--api-version", "apps/v1", "deploy.spec.template")
	if r.code != exitOK || r.cfg == nil {
		t.Fatalf("code = %d stderr = %q", r.code, r.stderr)
	}
	if r.cfg.Resource != "deploy.spec.template" || r.cfg.APIVersion != "apps/v1" {
		t.Errorf("config = %+v", r.cfg)
	}
	if r.cfg.Source.Context() != "fixture" {
		t.Errorf("source = %T", r.cfg.Source)
	}
}

func TestOrderFlag(t *testing.T) {
	r := runApp(t, true, nil, "--fixture", "testdata", "--order", "alpha")
	if r.code != exitOK || r.cfg == nil || r.cfg.Order != schema.OrderAlpha {
		t.Errorf("--order alpha: result = %+v", r)
	}
	r = runApp(t, true, nil, "--fixture", "testdata")
	if r.cfg == nil || r.cfg.Order != schema.OrderConventional {
		t.Errorf("default order: result = %+v", r)
	}
	r = runApp(t, true, nil, "--fixture", "testdata", "--order", "bogus")
	if r.code != exitUsage || r.cfg != nil || !strings.Contains(r.stderr, "unknown order") || !strings.Contains(r.stderr, "Usage:") {
		t.Errorf("--order bogus: code = %d stderr = %q", r.code, r.stderr)
	}
}

func TestThemeFlag(t *testing.T) {
	tests := []struct {
		args    []string
		env     string
		profile colorprofile.Profile
		want    string
		noColor bool
	}{
		{nil, "", colorprofile.TrueColor, tui.ThemeRich, false},
		{nil, "", colorprofile.ANSI256, tui.ThemeANSI, false},
		{nil, "", colorprofile.ASCII, tui.ThemeANSI, true}, // NO_COLOR
		{[]string{"--theme", "ansi"}, "", colorprofile.TrueColor, tui.ThemeANSI, false},
		{[]string{"--theme", "rich"}, "", colorprofile.ANSI, tui.ThemeRich, false},
		{nil, "rich-light", colorprofile.ANSI, tui.ThemeRichLight, false},
		{[]string{"--theme", "ansi"}, "rich-dark", colorprofile.TrueColor, tui.ThemeANSI, false}, // the flag wins
	}
	for _, tt := range tests {
		t.Setenv("KUBECTL_CURIO_THEME", tt.env)
		r := runOn(t, true, tt.profile, nil, append([]string{"--fixture", "testdata"}, tt.args...)...)
		if r.cfg == nil || r.cfg.Theme != tt.want || r.cfg.NoColor != tt.noColor {
			t.Errorf("%v env=%q %v: result = %+v", tt.args, tt.env, tt.profile, r)
		}
	}
	t.Setenv("KUBECTL_CURIO_THEME", "")
	r := runApp(t, true, nil, "--fixture", "testdata", "--theme", "bogus")
	if r.code != exitUsage || r.cfg != nil || !strings.Contains(r.stderr, "unknown theme") || !strings.Contains(r.stderr, "Usage:") {
		t.Errorf("--theme bogus: code = %d stderr = %q", r.code, r.stderr)
	}
}

func TestMouseFlag(t *testing.T) {
	tests := []struct {
		args []string
		env  string
		want bool
	}{
		{nil, "", true},
		{[]string{"--mouse", "on"}, "", true},
		{[]string{"--mouse", "off"}, "", false},
		{nil, "off", false},
		{[]string{"--mouse", "on"}, "off", true}, // the flag wins
	}
	for _, tt := range tests {
		t.Setenv("KUBECTL_CURIO_MOUSE", tt.env)
		r := runApp(t, true, nil, append([]string{"--fixture", "testdata"}, tt.args...)...)
		if r.cfg == nil || r.cfg.Mouse != tt.want {
			t.Errorf("%v env=%q: result = %+v", tt.args, tt.env, r)
		}
	}
	for _, env := range []string{"", "maybe"} {
		args := []string{"--fixture", "testdata"}
		if env == "" {
			args = append(args, "--mouse", "maybe")
		}
		t.Setenv("KUBECTL_CURIO_MOUSE", env)
		r := runApp(t, true, nil, args...)
		if r.code != exitUsage || r.cfg != nil || !strings.Contains(r.stderr, `unknown mouse mode "maybe" (use on or off)`) {
			t.Errorf("env=%q: code = %d stderr = %q", env, r.code, r.stderr)
		}
	}
}

func TestClipboardFlag(t *testing.T) {
	tests := []struct {
		args []string
		env  string
		want clip.Mode
	}{
		{nil, "", clip.ModeAuto},
		{[]string{"--clipboard", "osc52"}, "", clip.ModeOSC52},
		{nil, "native", clip.ModeNative},
		{[]string{"--clipboard", "auto"}, "native", clip.ModeAuto}, // the flag wins
	}
	for _, tt := range tests {
		t.Setenv("KUBECTL_CURIO_CLIPBOARD", tt.env)
		r := runApp(t, true, nil, append([]string{"--fixture", "testdata"}, tt.args...)...)
		if r.cfg == nil || r.cfg.Clipboard != tt.want {
			t.Errorf("%v env=%q: result = %+v", tt.args, tt.env, r)
		}
	}
	t.Setenv("KUBECTL_CURIO_CLIPBOARD", "x11")
	r := runApp(t, true, nil, "--fixture", "testdata")
	if r.code != exitUsage || r.cfg != nil || !strings.Contains(r.stderr, `unknown clipboard mode "x11"`) || !strings.Contains(r.stderr, "Usage:") {
		t.Errorf("bad mode: code = %d stderr = %q", r.code, r.stderr)
	}
}

func TestNoResourceOpensThePicker(t *testing.T) {
	r := runApp(t, true, nil, "--fixture", "testdata")
	if r.code != exitOK || r.cfg == nil || r.cfg.Resource != "" {
		t.Fatalf("result = %+v", r)
	}
}

func TestAsciiFollowsTheLocale(t *testing.T) {
	for env, want := range map[string]bool{"en_US.UTF-8": false, "C": true, "": true} {
		t.Setenv("LC_ALL", env)
		t.Setenv("LC_CTYPE", "")
		t.Setenv("LANG", "")
		r := runApp(t, true, nil, "--fixture", "testdata")
		if r.cfg == nil || r.cfg.ASCII != want {
			t.Errorf("LC_ALL=%q: ASCII = %v, want %v", env, r.cfg != nil && r.cfg.ASCII, want)
		}
	}
}

func TestNonInteractiveUseIsRefusedClearly(t *testing.T) {
	r := runApp(t, false, nil, "--fixture", "testdata", "deploy")
	if r.code != exitError || r.cfg != nil || !strings.Contains(r.stderr, "interactive terminal") {
		t.Errorf("code = %d stderr = %q", r.code, r.stderr)
	}
}

func TestProgramErrorsAreOneLineAndExitNonZero(t *testing.T) {
	r := runApp(t, true, errors.New(`resource "nope" not found`), "--fixture", "testdata", "nope")
	if r.code != exitError || r.stderr != "error: resource \"nope\" not found\n" {
		t.Errorf("code = %d stderr = %q", r.code, r.stderr)
	}
	if r = runApp(t, true, deadlineError(), "--fixture", "testdata"); r.stderr != "error: the cluster did not answer in time\n" {
		t.Errorf("stderr = %q", r.stderr)
	}
}

func TestKubeconfigErrorsAreReadable(t *testing.T) {
	t.Setenv("KUBECONFIG", "")
	missing := filepath.Join(t.TempDir(), "nope")
	r := runApp(t, true, nil, "--kubeconfig", missing)
	if r.code != exitError || r.cfg != nil || r.stderr != "error: kubeconfig file not found: "+missing+"\n" {
		t.Errorf("code = %d stderr = %q", r.code, r.stderr)
	}

	kc := filepath.Join(t.TempDir(), "config")
	body := "apiVersion: v1\nkind: Config\ncurrent-context: one\nclusters:\n- name: c\n  cluster: {server: \"https://x.example\"}\nusers:\n- name: u\n  user: {token: secret-token}\ncontexts:\n- name: one\n  context: {cluster: c, user: u}\n"
	if err := os.WriteFile(kc, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	r = runApp(t, true, nil, "--kubeconfig", kc, "--context", "two")
	if r.code != exitError || !strings.Contains(r.stderr, `unknown kubeconfig context "two"`) || strings.Contains(r.stderr, "secret-token") {
		t.Errorf("code = %d stderr = %q", r.code, r.stderr)
	}

	r = runApp(t, true, nil, "--kubeconfig", kc)
	if r.code != exitOK || r.cfg == nil || r.cfg.Source.Context() != "one" {
		t.Errorf("a valid kubeconfig should start the program: %+v", r)
	}
}

func TestDebugLogReceivesTimings(t *testing.T) {
	log := filepath.Join(t.TempDir(), "debug.log")
	var out, errOut bytes.Buffer
	a := app{
		stdout: &out, stderr: &errOut,
		interactive: func() bool { return true },
		profile:     func(*os.File) colorprofile.Profile { return colorprofile.ANSI },
		connect:     connect,
		// The source is wrapped, so what the program calls lands in the file.
		start: func(cfg tui.Config, _ *os.File) (string, error) {
			_, _, err := cfg.Source.Discover(t.Context())
			return "", err
		},
	}
	if code := a.run([]string{"--fixture", "testdata", "--debug-log", log}); code != exitOK {
		t.Fatalf("code = %d stderr = %q", code, errOut.String())
	}
	data, err := os.ReadFile(log) //nolint:gosec // a temp file of this test
	if err != nil || !strings.Contains(string(data), "discover: ") {
		t.Errorf("log = %q err = %v", data, err)
	}
	if errOut.Len() != 0 || out.Len() != 0 {
		t.Errorf("nothing may be printed: %q %q", out.String(), errOut.String())
	}

	bad := runApp(t, true, nil, "--debug-log", filepath.Join(t.TempDir(), "no", "dir", "x.log"))
	if bad.code != exitError || !strings.Contains(bad.stderr, "opening the debug log") {
		t.Errorf("code = %d stderr = %q", bad.code, bad.stderr)
	}
}

func deadlineError() error { return cluster.Friendly(errDeadline{}) }

type errDeadline struct{}

func (errDeadline) Error() string { return "context deadline exceeded" }

func (errDeadline) Is(target error) bool { return target.Error() == "context deadline exceeded" }

func TestFileFlags(t *testing.T) {
	const deploy = "testdata/edit/deployment-get.yaml"
	r := runApp(t, true, nil, "--fixture", "testdata", "-f", deploy, "spec.template")
	if r.code != exitOK || r.cfg == nil || r.cfg.File == nil {
		t.Fatalf("code = %d stderr = %q", r.code, r.stderr)
	}
	if r.cfg.Resource != "spec.template" || r.cfg.Order != schema.OrderFile || r.cfg.Print {
		t.Errorf("config: resource %q order %v print %v", r.cfg.Resource, r.cfg.Order, r.cfg.Print)
	}
	if got := r.cfg.File.Current().Kind(); got != "Deployment" {
		t.Errorf("file object = %q", got)
	}
	r = runApp(t, true, nil, "--fixture", "testdata", "--filename", deploy, "--order", "alpha", "--print")
	if r.cfg == nil || r.cfg.Order != schema.OrderAlpha || !r.cfg.Print {
		t.Errorf("--order and --print with -f: %+v", r)
	}

	for _, args := range [][]string{
		{"--print"},
		{"-f", deploy, "--api-version", "apps/v1"},
	} {
		if r := runApp(t, true, nil, args...); r.code != exitUsage || r.cfg != nil || !strings.Contains(r.stderr, "Usage:") {
			t.Errorf("%v: code = %d stderr = %q", args, r.code, r.stderr)
		}
	}
	for args, want := range map[string]string{
		"testdata/edit/nope.yaml": "testdata/edit/nope.yaml does not exist; to start a new object name its resource: kubectl curio -f testdata/edit/nope.yaml RESOURCE",
		"testdata/edit":           "reading testdata/edit: ",
	} {
		if r := runApp(t, true, nil, "-f", args); r.code != exitError || r.cfg != nil || !strings.Contains(r.stderr, "error: "+want) {
			t.Errorf("-f %s: code = %d stderr = %q", args, r.code, r.stderr)
		}
	}
}

// TEST-012: a missing file with a resource starts a new object.
func TestNewFileFlags(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "new.yaml")
	r := runApp(t, true, nil, "--fixture", "testdata", "-f", missing, "deploy", "--api-version", "apps/v1", "--print")
	if r.code != exitOK || r.cfg == nil || r.cfg.File != nil || r.cfg.NewFile == nil {
		t.Fatalf("code = %d stderr = %q", r.code, r.stderr)
	}
	if nf := *r.cfg.NewFile; nf.Path != missing || nf.Resource != "deploy" || nf.APIVersion != "apps/v1" || !r.cfg.Print || r.cfg.Order != schema.OrderFile {
		t.Errorf("new file: %+v", nf)
	}
	if _, err := os.Stat(missing); err == nil {
		t.Error("the file is created by the first save, not at start")
	}
	r = runApp(t, true, nil, "--fixture", "testdata", "-f", filepath.Join(dir, "no", "new.yaml"), "deploy")
	if r.code != exitError || r.cfg != nil || !strings.Contains(r.stderr, "error: directory "+filepath.Join(dir, "no")+" does not exist") {
		t.Errorf("missing directory: code = %d stderr = %q", r.code, r.stderr)
	}
	r = runApp(t, false, nil, "--fixture", "testdata", "-f", missing, "deploy", "--check")
	if r.code != exitUsage {
		t.Errorf("--check with a resource: code = %d", r.code)
	}
}

// TEST-024: --relax and KUBECTL_CURIO_RELAX.
func TestRelaxFlag(t *testing.T) {
	const deploy = "testdata/edit/deployment-get.yaml"
	if r := runApp(t, true, nil, "--fixture", "testdata", "-f", deploy, "--relax"); r.cfg == nil || !r.cfg.Relax {
		t.Errorf("--relax: %+v", r)
	}
	if r := runApp(t, true, nil, "--fixture", "testdata", "deploy", "--relax"); r.cfg == nil || !r.cfg.Relax {
		t.Errorf("--relax while browsing: %+v", r)
	}
	t.Setenv("KUBECTL_CURIO_RELAX", "true")
	if r := runApp(t, true, nil, "--fixture", "testdata", "-f", deploy); r.cfg == nil || !r.cfg.Relax {
		t.Errorf("KUBECTL_CURIO_RELAX: %+v", r)
	}
	t.Setenv("KUBECTL_CURIO_RELAX", "false")

	golden, err := os.ReadFile("testdata/edit/deployment-problems.relax.check.txt")
	if err != nil {
		t.Fatal(err)
	}
	r := runApp(t, false, nil, "-f", "testdata/edit/deployment-problems.yaml", "--fixture", "testdata", "--check", "--relax")
	if r.code != exitError || r.stdout != string(golden) {
		t.Errorf("--check --relax: code %d\n%s", r.code, r.stdout)
	}
	dir := t.TempDir()
	only := filepath.Join(dir, "cm.yaml")
	if err := os.WriteFile(only, []byte("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: Bad_Name\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	r = runApp(t, false, nil, "-f", only, "--fixture", "testdata", "--check", "--relax")
	if r.code != exitOK || !strings.HasSuffix(r.stdout, only+": 1 warning (1 relaxed)\n") {
		t.Errorf("only relaxed problems: code %d %q", r.code, r.stdout)
	}
}

func TestPrintedResultGoesToStdout(t *testing.T) {
	var out, errOut bytes.Buffer
	a := app{
		stdout: &out, stderr: &errOut,
		interactive: func() bool { return true },
		profile:     func(*os.File) colorprofile.Profile { return colorprofile.ANSI },
		connect:     connect,
		start:       func(tui.Config, *os.File) (string, error) { return "kind: Deployment\n", nil },
	}
	if code := a.run([]string{"--fixture", "testdata", "-f", "testdata/edit/indent4.yaml", "--print"}); code != exitOK {
		t.Fatalf("code = %d stderr = %q", code, errOut.String())
	}
	if out.String() != "kind: Deployment\n" {
		t.Errorf("stdout = %q", out.String())
	}
}

// TEST-039: --check needs no terminal, prints problems on stdout and exits
// with 0, 1 or 2.
func TestCheckFlag(t *testing.T) {
	golden, err := os.ReadFile("testdata/edit/deployment-problems.check.txt")
	if err != nil {
		t.Fatal(err)
	}
	r := runApp(t, false, nil, "-f", "testdata/edit/deployment-problems.yaml", "--fixture", "testdata", "--check")
	if r.code != exitError || r.stdout != string(golden) || r.stderr != "" || r.cfg != nil {
		t.Errorf("problems: code %d stderr %q started %v\n%s", r.code, r.stderr, r.cfg != nil, r.stdout)
	}

	r = runApp(t, false, nil, "-f", "testdata/edit/deployment-get.yaml", "--fixture", "testdata", "--check", "--theme", "bogus")
	if r.code != exitOK || !strings.HasSuffix(r.stdout, "deployment-get.yaml: 1 warning\n") || r.stderr != "" {
		t.Errorf("warnings only: code %d %q %q", r.code, r.stdout, r.stderr)
	}

	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	clean := write("cm.yaml", "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\n")
	if r = runApp(t, false, nil, "-f", clean, "--fixture", "testdata", "--check"); r.code != exitOK || r.stdout != clean+": no problems\n" {
		t.Errorf("clean: code %d %q", r.code, r.stdout)
	}
	bad := write("bad.yaml", "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\n x: 1\n")
	if r = runApp(t, false, nil, "-f", bad, "--fixture", "testdata", "--check"); r.code != exitError ||
		!strings.HasPrefix(r.stdout, bad+":4: error: did not find expected key\n") || r.stderr != "" {
		t.Errorf("syntax error: code %d %q %q", r.code, r.stdout, r.stderr)
	}

	failures := [][]string{
		{"-f", filepath.Join(dir, "missing.yaml"), "--fixture", "testdata", "--check"},
		{"-f", clean, "--kubeconfig", filepath.Join(dir, "no-kubeconfig"), "--check"},
	}
	for _, args := range failures {
		r = runApp(t, false, nil, args...)
		if r.code != exitError || r.stdout != "" || !strings.HasPrefix(r.stderr, "error: ") {
			t.Errorf("%q: code %d stdout %q stderr %q", args, r.code, r.stdout, r.stderr)
		}
	}

	// a group-version the cluster does not serve is a line of its object, the others are still checked
	several := write("two.yaml", "apiVersion: nope.example/v1\nkind: X\n---\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\n")
	if r = runApp(t, false, nil, "-f", several, "--fixture", "testdata", "--check"); r.code != exitError || r.stderr != "" ||
		!strings.HasPrefix(r.stdout, several+":1: error: schema for nope.example/v1 could not be loaded: ") || !strings.HasSuffix(r.stdout, several+": 1 error\n") {
		t.Errorf("unserved group-version: code %d %q %q", r.code, r.stdout, r.stderr)
	}
	multi := "testdata/edit/multi.yaml"
	if r = runApp(t, false, nil, "-f", multi, "--fixture", "testdata", "--check"); r.code != exitOK || r.stdout != multi+": no problems\n" {
		t.Errorf("multi.yaml: code %d %q %q", r.code, r.stdout, r.stderr)
	}

	usage := [][]string{
		{"--check"},
		{"--check", "-f", clean, "--print"},
		{"--check", "-f", clean, "metadata"},
		{"--check", "-f", clean, "--api-version", "v1"},
	}
	for _, args := range usage {
		if r = runApp(t, false, nil, args...); r.code != exitUsage || !strings.Contains(r.stderr, "Usage:") || r.stdout != "" {
			t.Errorf("%q: code %d stderr %q", args, r.code, r.stderr)
		}
	}
}

func readTestFile(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name) //nolint:gosec // test fixture path
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// REQ-017: -f - reads the object from stdin.
func TestStdinFlags(t *testing.T) {
	deploy := readTestFile(t, "testdata/edit/deployment-get.yaml")
	r := runStdin(t, deploy, "--fixture", "testdata", "-f", "-", "spec.template", "--print")
	if r.code != exitOK || r.cfg == nil || r.cfg.File == nil {
		t.Fatalf("code = %d stderr = %q", r.code, r.stderr)
	}
	if !r.cfg.File.Stdin() || r.cfg.Resource != "spec.template" || r.cfg.Order != schema.OrderFile || !r.cfg.Print {
		t.Errorf("config: stdin %v resource %q order %v print %v", r.cfg.File.Stdin(), r.cfg.Resource, r.cfg.Order, r.cfg.Print)
	}

	tests := []struct {
		name  string
		input string
		tty   bool
		args  []string
		code  int
		want  string
	}{
		{"terminal", "", true, []string{"-f", "-"}, exitError, "error: -f - reads the object from a pipe, for example: kubectl get deploy web -o yaml | kubectl curio -f -\n"},
		{"empty", "", false, []string{"-f", "-"}, exitError, "error: nothing to read on stdin; did the command before the pipe fail?\n"},
		{"whitespace", "\n \n", false, []string{"-f", "-"}, exitError, "error: nothing to read on stdin; did the command before the pipe fail?\n"},
		{"no objects", "# nothing\n", false, []string{"-f", "-"}, exitError, "error: <stdin> has no objects\n"},
		{"syntax", "a: 1\n b: 2\n", false, []string{"-f", "-"}, exitError, "error: <stdin>: yaml: line 2"},
		{"api version", deploy, false, []string{"-f", "-", "--api-version", "apps/v1"}, exitUsage, "error: --api-version cannot be used with -f; the file's apiVersion is used\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := testApp(true, colorprofile.ANSI)
			a.stdin = strings.NewReader(tt.input)
			a.stdinIsTerminal = func() bool { return tt.tty }
			r := runWith(t, a, nil, append([]string{"--fixture", "testdata"}, tt.args...)...)
			if r.code != tt.code || r.cfg != nil || !strings.Contains(r.stderr, tt.want) {
				t.Errorf("code = %d started = %v stderr = %q", r.code, r.cfg != nil, r.stderr)
			}
		})
	}
}

func TestDashFileNeedsDotSlash(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "-"), []byte(readTestFile(t, "testdata/edit/indent4.yaml")), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	r := runApp(t, true, nil, "--fixture", filepath.Join("..", "..", "testdata"), "-f", "./-")
	if r.code != exitOK || r.cfg == nil || r.cfg.File == nil || r.cfg.File.Stdin() || r.cfg.File.Path() != "./-" {
		t.Errorf("code = %d stderr = %q", r.code, r.stderr)
	}
}

func TestHelpMentionsStdin(t *testing.T) {
	r := runApp(t, true, nil, "--help")
	for _, want := range []string{"-f - reads the object from stdin", "./-", "kubectl get deploy web -o yaml | kubectl curio -f -"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}

// REQ-008: --check -f - reads stdin and names it <stdin>.
func TestCheckStdin(t *testing.T) {
	golden := strings.ReplaceAll(readTestFile(t, "testdata/edit/deployment-problems.check.txt"), "testdata/edit/deployment-problems.yaml", "<stdin>")
	r := runStdin(t, readTestFile(t, "testdata/edit/deployment-problems.yaml"), "--fixture", "testdata", "-f", "-", "--check")
	if r.code != exitError || r.stdout != golden || r.stderr != "" || r.cfg != nil {
		t.Errorf("problems: code %d stderr %q\n%s", r.code, r.stderr, r.stdout)
	}
	r = runStdin(t, "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\n", "--fixture", "testdata", "-f", "-", "--check")
	if r.code != exitOK || r.stdout != "<stdin>: no problems\n" {
		t.Errorf("clean: code %d %q", r.code, r.stdout)
	}
	r = runStdin(t, "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: c\n x: 1\n", "--fixture", "testdata", "-f", "-", "--check")
	if r.code != exitError || !strings.HasPrefix(r.stdout, "<stdin>:4: error: did not find expected key\n") || !strings.HasSuffix(r.stdout, "<stdin>: 1 error\n") || r.stderr != "" {
		t.Errorf("syntax error: code %d %q %q", r.code, r.stdout, r.stderr)
	}
	list := strings.ReplaceAll(readTestFile(t, "testdata/edit/list-get.check.txt"), "testdata/edit/list-get.yaml", "<stdin>")
	r = runStdin(t, readTestFile(t, "testdata/edit/list-get.yaml"), "--fixture", "testdata", "-f", "-", "--check")
	if r.stdout != list {
		t.Errorf("list: code %d\n%s", r.code, r.stdout)
	}
	for _, in := range []string{"", " \n"} {
		r = runStdin(t, in, "--fixture", "testdata", "-f", "-", "--check")
		if r.code != exitError || r.stdout != "" || !strings.HasPrefix(r.stderr, "error: nothing to read on stdin") {
			t.Errorf("empty: code %d stdout %q stderr %q", r.code, r.stdout, r.stderr)
		}
	}
	a := testApp(false, colorprofile.ANSI)
	a.stdinIsTerminal = func() bool { return true }
	r = runWith(t, a, nil, "--fixture", "testdata", "-f", "-", "--check")
	if r.code != exitError || r.stdout != "" || !strings.Contains(r.stderr, "reads the object from a pipe") {
		t.Errorf("terminal: code %d stdout %q stderr %q", r.code, r.stdout, r.stderr)
	}
}

// RUL-S3-007: where the program draws and where keys come from.
func TestScreenChoice(t *testing.T) {
	tty, err := os.Create(filepath.Join(t.TempDir(), "tty"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tty.Close() })
	deploy := readTestFile(t, "testdata/edit/deployment-get.yaml")
	const refused = "an interactive terminal is needed; non-interactive output is not available yet"

	tests := []struct {
		name               string
		stdinTTY, stdoutTT bool
		stdin              string
		ttyErr             error
		args               []string
		wantTTY            bool   // draws on the file of openTTY
		wantErr            string // part of stderr, empty: started
	}{
		{"terminal", true, true, "", nil, []string{"-f", "testdata/edit/indent4.yaml"}, false, ""},
		{"stdin pipe to a terminal", false, true, deploy, nil, []string{"-f", "-"}, false, ""},
		{"stdin pipe, stdout redirected, --print", false, false, deploy, nil, []string{"-f", "-", "--print"}, true, ""},
		{"stdin pipe, stdout redirected", false, false, deploy, nil, []string{"-f", "-"}, false, refused},
		{"no terminal available", false, false, deploy, errors.New("no tty"), []string{"-f", "-", "--print"}, false, "an interactive terminal is needed; no terminal is available"},
		{"file, stdout redirected, --print", true, false, "", nil, []string{"-f", "testdata/edit/indent4.yaml", "--print"}, true, ""},
		{"file, stdout redirected", true, false, "", nil, []string{"-f", "testdata/edit/indent4.yaml"}, false, refused},
		{"stdin pipe without -f -", false, true, "", nil, []string{"deploy"}, false, refused},
		{"stdin pipe with a file", false, false, "", nil, []string{"-f", "testdata/edit/indent4.yaml", "--print"}, false, refused},
		{"browsing, stdout redirected", true, false, "", nil, []string{"deploy"}, false, refused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := testApp(false, colorprofile.ANSI)
			a.stdin = strings.NewReader(tt.stdin)
			a.stdinIsTerminal = func() bool { return tt.stdinTTY }
			a.stdoutIsTerminal = func() bool { return tt.stdoutTT }
			a.interactive = func() bool { return tt.stdinTTY && tt.stdoutTT }
			opened := 0
			a.openTTY = func() (in, out *os.File, err error) {
				opened++
				return tty, tty, tt.ttyErr
			}
			r := runWith(t, a, nil, append([]string{"--fixture", "testdata"}, tt.args...)...)
			if tt.wantErr != "" {
				if r.code != exitError || r.cfg != nil || !strings.Contains(r.stderr, tt.wantErr) {
					t.Errorf("code = %d started = %v stderr = %q", r.code, r.cfg != nil, r.stderr)
				}
				return
			}
			if r.code != exitOK || r.cfg == nil {
				t.Fatalf("code = %d stderr = %q", r.code, r.stderr)
			}
			if got := r.out == tty; got != tt.wantTTY || (opened > 0) != tt.wantTTY {
				t.Errorf("drawn on the tty = %v, opened %d times, want %v", got, opened, tt.wantTTY)
			}
		})
	}
}

func TestColorProfileComesFromTheDrawnFile(t *testing.T) {
	var got *os.File
	a := testApp(false, colorprofile.TrueColor)
	a.stdoutIsTerminal = func() bool { return false }
	a.stdinIsTerminal = func() bool { return true }
	tty, _ := os.Create(filepath.Join(t.TempDir(), "tty"))
	t.Cleanup(func() { _ = tty.Close() })
	a.openTTY = func() (in, out *os.File, err error) { return tty, tty, nil }
	a.profile = func(f *os.File) colorprofile.Profile { got = f; return colorprofile.TrueColor }
	r := runWith(t, a, nil, "--fixture", "testdata", "-f", "testdata/edit/indent4.yaml", "--print")
	if r.code != exitOK || got != tty {
		t.Errorf("code = %d, profile of %v, want the tty", r.code, got)
	}
}

// drive runs the model without a terminal: commands run first in, first
// out and their messages go back in, until none is left or the program
// quits. Commands that wait (spinner ticks) run behind the loads.
func drive(t *testing.T, m tea.Model, cmd tea.Cmd) (tea.Model, bool) {
	t.Helper()
	queue := []tea.Cmd{cmd}
	for steps := 0; len(queue) > 0; steps++ {
		if steps > 500 {
			t.Fatal("commands keep producing commands")
		}
		c := queue[0]
		queue = queue[1:]
		if c == nil {
			continue
		}
		switch msg := c().(type) {
		case nil:
		case tea.QuitMsg:
			return m, true
		case tea.BatchMsg:
			queue = append(queue, msg...)
		default:
			var next tea.Cmd
			m, next = m.Update(msg)
			queue = append(queue, next)
		}
	}
	return m, false
}

// TASK-S3-014: the whole path from -f - to the printed text, with the
// program replaced by a model driven through Update.
func TestStdinListEndToEnd(t *testing.T) {
	input := readTestFile(t, "testdata/edit/list-get.yaml")
	a := testApp(true, colorprofile.ANSI)
	a.stdin = strings.NewReader(input)
	a.stdinIsTerminal = func() bool { return false }
	var out, errOut bytes.Buffer
	a.stdout, a.stderr = &out, &errOut
	var screen string
	a.start = func(cfg tui.Config, _ *os.File) (string, error) {
		if cfg.File == nil || cfg.File.Len() != 3 || !cfg.File.Stdin() {
			t.Fatalf("workspace: %+v", cfg.File)
		}
		var m tea.Model = tui.New(cfg)
		m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
		m, _ = drive(t, m, m.Init())
		m, _ = drive(t, m, func() tea.Msg { return tea.KeyPressMsg{Code: '}', Text: "}"} })
		screen = m.View().Content
		m, quit := drive(t, m, func() tea.Msg { return tea.KeyPressMsg{Code: 'q', Text: "q"} })
		if !quit {
			t.Fatal("q did not quit")
		}
		final := m.(tui.Model)
		return final.Result(), final.Err()
	}
	if code := a.run([]string{"--fixture", "testdata", "-f", "-", "--print"}); code != exitOK {
		t.Fatalf("code = %d stderr = %q", code, errOut.String())
	}
	if !strings.Contains(screen, "<stdin>") || !strings.Contains(screen, "2/3") {
		t.Errorf("} did not switch to the second object:\n%s", screen)
	}
	if out.String() != input {
		t.Errorf("printed text differs from the input:\n%s", out.String())
	}
}
