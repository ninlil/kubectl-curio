// Command kubectl-curio is a kubectl plugin for exploring how Kubernetes
// resources are constructed: an interactive tree of the resource schemas the
// cluster publishes, including CRDs.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/alexflint/go-arg"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/term"

	"github.com/ninlil/kubectl-curio/internal/clip"
	"github.com/ninlil/kubectl-curio/internal/cluster"
	"github.com/ninlil/kubectl-curio/internal/crd"
	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/schema"
	iterm "github.com/ninlil/kubectl-curio/internal/term"
	"github.com/ninlil/kubectl-curio/internal/tui"
)

// Exit codes.
const (
	exitOK    = 0
	exitError = 1 // the program ran and failed, for example an unknown resource
	exitUsage = 2 // bad command line
)

type settings struct {
	Resource   string   `arg:"positional" placeholder:"RESOURCE[.FIELD...]" help:"resource to open, optionally followed by a field path, like deploy.spec.template; without it a list of resources is shown. With -f: a field path in the file's object, like spec.template"`
	File       string   `arg:"-f,--filename" placeholder:"FILE" help:"edit the objects in the YAML file FILE; changes are saved to the file, never to the cluster. A FILE that does not exist starts a new object of RESOURCE, created by the first save. -f - reads the object from stdin, for example kubectl get deploy web -o yaml | kubectl curio -f -; use ./- for a file named -"`
	Print      bool     `arg:"--print" help:"with -f: print the edited YAML on exit with q"`
	Check      bool     `arg:"--check" help:"with -f: check the file's objects without a terminal, print their problems and exit with status 1 on errors"`
	Schema     []string `arg:"--schema,separate" placeholder:"FILE" help:"read the CustomResourceDefinitions in the YAML file FILE and use their schemas, also for kinds the cluster does not have; can be repeated. A CRD in the file given to -f is used the same way"`
	Backup     bool     `arg:"--backup,env:KUBECTL_CURIO_BACKUP" help:"with -f: keep the file's previous bytes as FILE~ before the first save to a path in a session"`
	Relax      bool     `arg:"--relax,env:KUBECTL_CURIO_RELAX" help:"report the curated Kubernetes rules (names, ports, labels, …) as warnings, not errors; schema errors stay errors"`
	Kubeconfig string   `arg:"--kubeconfig" help:"path to the kubeconfig file (default: $KUBECONFIG, then ~/.kube/config)"`
	Context    string   `arg:"--context" help:"kubeconfig context to use (default: the current context)"`
	APIVersion string   `arg:"--api-version" placeholder:"VERSION" help:"API version to open: group/version like kubectl explain, or just a version or a group"`
	DebugLog   string   `arg:"--debug-log" placeholder:"FILE" help:"append timings and errors of the cluster requests to FILE"`
	Order      string   `arg:"--order" placeholder:"MODE" help:"field order: conventional (default when browsing), alpha (like kubectl explain) or file (default with -f; browsing uses conventional)"`
	Theme      string   `arg:"--theme,env:KUBECTL_CURIO_THEME" placeholder:"NAME" help:"colors: auto (default; rich on truecolor terminals, else ansi), ansi (16 colors), rich (by the terminal background), rich-dark or rich-light"`
	Mouse      string   `arg:"--mouse,env:KUBECTL_CURIO_MOUSE" placeholder:"on|off" help:"mouse capture: on (default; the wheel scrolls, clicks select, drags copy) or off (the terminal selects text); m switches it"`
	Clipboard  string   `arg:"--clipboard,env:KUBECTL_CURIO_CLIPBOARD" placeholder:"MODE" help:"where copied text goes: auto (default; OSC 52, plus the native clipboard on a local desktop), osc52 (through the terminal) or native (xclip, xsel, wl-copy, or the macOS and Windows clipboard)"`
	Fixture    string   `arg:"--fixture" placeholder:"DIR" help:"development: read recorded cluster data from the testdata directory DIR instead of a cluster"`
}

// version is set at build time by goreleaser:
// -ldflags "-X main.version={{.Version}}".
var version string

// buildVersion returns the release version, else the module version that
// go install records (v1.2.3, or a pseudo-version), else "dev".
func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return "dev"
}

// Version makes go-arg show the version above --help and accept --version.
func (settings) Version() string {
	return "kubectl-curio " + buildVersion()
}

func (settings) Description() string {
	return "Explore how Kubernetes resources are constructed.\n\n" +
		"Opens the OpenAPI schema of a resource, built-in or custom, as a tree that expands as you go."
}

func (settings) Epilogue() string {
	return "Keys: up/down move, right expands, left collapses or goes to the parent, enter toggles,\n" +
		"* expands everything below, p jumps to the parent, i shows details, o changes the field order,\n" +
		"m switches the mouse on or off, ? shows help, esc goes back to the list of resources, q quits.\n\n" +
		"Mouse: the wheel scrolls, a click selects (on the expander it toggles), a drag selects text and\n" +
		"copies it. Shift-drag selects text with the terminal while the mouse is on.\n\n" +
		"Editing: -f FILE opens the objects of a YAML file ({ and } switch). enter edits a value (enter commits, esc reverts),\n" +
		"+/- step numbers and choices (on booleans: set true/false), x deletes, u undoes, ctrl+s saves, . shows hidden fields, q quits\n" +
		"(asking when there are unsaved changes), ctrl+c quits at once without saving. Problems are marked\n" +
		"x (error) and ! (warning); ! lists them, F8 and shift+F8 go to the next and previous one.\n" +
		"D shows the diff of what a save changes, r puts the highlighted field back to its value in the file, and the\n" +
		":clean and :cleanall commands remove status and server fields for kubectl apply; :decode shows base64 values decoded.\n" +
		"ctrl+n on the schema browser starts a new object of that resource in a file you name.\n\n" +
		"Piping: kubectl get deploy web -o yaml | kubectl curio -f - edits the object read from stdin; ctrl+s or :w FILE\n" +
		"saves it as a file, and --print writes the result to stdout when you quit with q.\n\n" +
		"Schemas: a CustomResourceDefinition in the edited file, or in a file named by --schema FILE (repeatable),\n" +
		"gives its kinds a schema, also when the cluster does not have the CRD. --backup keeps the file's previous\n" +
		"bytes as FILE~ on the first save.\n\n" +
		"Checking: -f FILE --check prints one line per problem (FILE:LINE: severity: FIELD.PATH: message)\n" +
		"and a summary, and exits with 0 (no errors), 1 (errors, or the check could not run) or 2 (bad command line)."
}

// app holds what the command needs from its environment, so tests can swap it.
type app struct {
	stdin            io.Reader
	stdout, stderr   io.Writer
	stdinIsTerminal  func() bool
	stdoutIsTerminal func() bool
	interactive      func() bool                             // stdin and stdout are terminals
	openTTY          func() (in, out *os.File, err error)    // the terminal itself, for when stdout is redirected
	profile          func(out *os.File) colorprofile.Profile // colors of the terminal drawn on (nil: stdout), from the environment and terminfo
	connect          func(settings) (cluster.Source, error)
	start            func(cfg tui.Config, out *os.File) (string, error) // out is nil for stdout; returns the text to print, see --print
}

func newApp() app {
	return app{
		stdin:           os.Stdin,
		stdout:          os.Stdout,
		stderr:          os.Stderr,
		stdinIsTerminal: func() bool { return term.IsTerminal(os.Stdin.Fd()) },
		interactive: func() bool {
			return term.IsTerminal(os.Stdin.Fd()) && term.IsTerminal(os.Stdout.Fd())
		},
		stdoutIsTerminal: func() bool { return term.IsTerminal(os.Stdout.Fd()) },
		openTTY:          tea.OpenTTY,
		profile: func(out *os.File) colorprofile.Profile {
			if out == nil {
				out = os.Stdout
			}
			return colorprofile.Detect(out, os.Environ())
		},
		connect: connect,
		start:   runProgram,
	}
}

func main() { os.Exit(newApp().run(os.Args[1:])) }

func (a app) run(args []string) int {
	var s settings
	p, err := arg.NewParser(arg.Config{Program: "kubectl-curio"}, &s)
	if err != nil {
		return a.fail(exitError, err)
	}
	switch err := p.Parse(args); {
	case errors.Is(err, arg.ErrHelp):
		p.WriteHelp(a.stdout)
		return exitOK
	case errors.Is(err, arg.ErrVersion):
		_, _ = fmt.Fprintln(a.stdout, s.Version())
		return exitOK
	case err != nil:
		p.WriteUsage(a.stderr)
		return a.fail(exitUsage, err)
	}
	if s.Check {
		if err := checkCheckFlags(s); err != nil {
			p.WriteUsage(a.stderr)
			return a.fail(exitUsage, err)
		}
		return a.check(s)
	}
	order, err := schema.ParseOrder(s.Order)
	if err != nil {
		p.WriteUsage(a.stderr)
		return a.fail(exitUsage, err)
	}
	theme, err := tui.ParseTheme(s.Theme)
	if err != nil {
		p.WriteUsage(a.stderr)
		return a.fail(exitUsage, err)
	}
	mouse, err := parseMouse(s.Mouse)
	if err != nil {
		p.WriteUsage(a.stderr)
		return a.fail(exitUsage, err)
	}
	clipboard, err := clip.ParseMode(s.Clipboard)
	if err != nil {
		p.WriteUsage(a.stderr)
		return a.fail(exitUsage, err)
	}
	exists := s.fromStdin()
	if !exists {
		if exists, err = fileExists(s.File); err != nil {
			return a.fail(exitError, err)
		}
	}
	if err := checkFileFlags(s, exists, backupOnCommandLine(args)); err != nil {
		p.WriteUsage(a.stderr)
		return a.fail(exitUsage, err)
	}
	var ws *edit.Workspace
	var newFile *tui.NewFile
	switch {
	case s.File == "":
	case exists:
		if ws, err = a.openInput(s); err != nil {
			return a.fail(exitError, err)
		}
	case s.Resource == "":
		return a.fail(exitError, fmt.Errorf("%s does not exist; to start a new object name its resource: kubectl curio -f %s RESOURCE", s.File, s.File))
	default:
		if dir := filepath.Dir(s.File); !isDir(dir) {
			return a.fail(exitError, fmt.Errorf("directory %s does not exist", dir))
		}
		newFile = &tui.NewFile{Path: s.File, Resource: s.Resource, APIVersion: s.APIVersion}
	}
	if s.File != "" && s.Order == "" {
		order = schema.OrderFile
	}

	schemaCRDs, err := readSchemaFiles(s.Schema)
	if err != nil {
		return a.fail(exitError, err)
	}
	fileCRDs, crdErr := readFileCRDs(ws)

	out, closeScreen, err := a.screen(s)
	if err != nil {
		return a.fail(exitError, err)
	}
	defer closeScreen()

	logw := io.Discard
	if s.DebugLog != "" {
		f, err := os.OpenFile(s.DebugLog, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return a.fail(exitError, fmt.Errorf("opening the debug log: %w", err))
		}
		defer f.Close() //nolint:errcheck // nothing useful to do when closing a log fails
		logw = f
	}
	cluster.RedirectClientErrors(logw)

	src, err := a.connect(s)
	switch {
	case err != nil && len(schemaCRDs)+len(fileCRDs) == 0:
		return a.fail(exitError, cluster.Friendly(err))
	case err != nil:
		src = crd.Unavailable(cluster.Friendly(err)) // the CRDs of the files are all there is
	}
	if s.DebugLog != "" {
		src = cluster.Logged(src, logw)
	}
	var schemas *crd.Source
	var schemaNote string
	if s.File != "" || len(schemaCRDs) > 0 {
		schemas = crd.NewSource(src, schemaCRDs)
		schemas.SetFile(fileCRDs)
		src, schemaNote = schemas, crd.Note(crdErr, schemas.Warnings())
	}

	profile := a.profile(out)
	cfg := tui.Config{
		Source: src, Resource: s.Resource, APIVersion: s.APIVersion, ASCII: !iterm.UTF8(), Order: order,
		Theme:     tui.ResolveTheme(theme, profile),
		NoColor:   profile < colorprofile.ANSI,
		Mouse:     mouse,
		Clipboard: clipboard,
		File:      ws,
		NewFile:   newFile,
		Print:     s.Print,
		Relax:     s.Relax,
		Backup:    s.Backup,
		Schemas:   schemas, SchemaNote: schemaNote,
	}
	text, err := a.start(cfg, out)
	if err != nil {
		return a.fail(exitError, cluster.Friendly(err))
	}
	if text != "" {
		_, _ = io.WriteString(a.stdout, text)
	}
	return exitOK
}

// stdinFile is the -f value that means stdin; ./- is a file named -.
const stdinFile = "-"

func (s settings) fromStdin() bool { return s.File == stdinFile }

// openInput opens the file of -f, or reads stdin to the end for -f -.
func (a app) openInput(s settings) (*edit.Workspace, error) {
	if !s.fromStdin() {
		return edit.Open(s.File)
	}
	if a.stdinIsTerminal() {
		return nil, errors.New("-f - reads the object from a pipe, for example: kubectl get deploy web -o yaml | kubectl curio -f -")
	}
	return edit.ReadWorkspace(a.stdin)
}

// screen decides where the program draws. With a terminal on stdin and
// stdout, or -f - and a terminal on stdout, it draws on stdout (nil; for
// -f - Bubble Tea opens the terminal for keys itself). With --print and
// a redirected stdout it draws on the terminal, so stdout carries only the
// result. The returned func closes what screen opened.
func (a app) screen(s settings) (out *os.File, closeFn func(), err error) {
	noop := func() {}
	switch {
	case a.interactive(), s.fromStdin() && a.stdoutIsTerminal():
		return nil, noop, nil
	case s.Print && s.File != "" && !a.stdoutIsTerminal() && (s.fromStdin() || a.stdinIsTerminal()):
		in, tty, err := a.openTTY()
		if err != nil {
			return nil, noop, errors.New("an interactive terminal is needed; no terminal is available")
		}
		return tty, func() {
			_ = tty.Close()
			if in != tty {
				_ = in.Close()
			}
		}, nil
	}
	return nil, noop, errors.New("an interactive terminal is needed; non-interactive output is not available yet")
}

// checkFileFlags refuses flags that need -f, or that cannot go with it.
// exists says whether the file of -f exists: for a new file --api-version
// picks the resource.
func checkFileFlags(s settings, exists, backupGiven bool) error {
	switch {
	case s.Print && s.File == "":
		return errors.New("--print needs -f FILE")
	case s.Backup && backupGiven && s.File == "":
		return errors.New("--backup needs -f FILE")
	case s.APIVersion != "" && s.File != "" && exists:
		return errors.New("--api-version cannot be used with -f; the file's apiVersion is used")
	}
	return nil
}

// backupOnCommandLine reports --backup among the arguments. The environment
// variable KUBECTL_CURIO_BACKUP only means something with -f: browsing with
// it set is not an error.
func backupOnCommandLine(args []string) bool {
	return slices.ContainsFunc(args, func(a string) bool { return a == "--backup" || strings.HasPrefix(a, "--backup=") })
}

// fileExists reports whether path exists; "" does not.
func fileExists(path string) (bool, error) {
	if path == "" {
		return false, nil
	}
	_, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("reading %s: %w", path, err)
	}
	return true, nil
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// checkCheckFlags refuses flags that cannot go with --check.
func checkCheckFlags(s settings) error {
	switch {
	case s.File == "":
		return errors.New("--check needs -f FILE")
	case s.Print:
		return errors.New("--check cannot be used with --print")
	case s.Resource != "":
		return errors.New("--check checks the whole file; leave out the field path")
	case s.APIVersion != "":
		return errors.New("--api-version cannot be used with -f; the file's apiVersion is used")
	}
	return nil
}

// check prints the problems of the file's objects (--check): no terminal is
// needed, and the cluster is only read for its OpenAPI documents.
// Problems go to stdout; a check that cannot run is an error on stderr.
func (a app) check(s settings) int {
	ws, err := a.openInput(s)
	var syntax *edit.SyntaxError
	switch {
	case errors.As(err, &syntax):
		edit.WriteReport(a.stdout, syntax.Path, []edit.Diagnostic{edit.SyntaxDiagnostic(syntax)})
		return exitError
	case err != nil:
		return a.fail(exitError, err)
	}
	ws.SetRelax(s.Relax)
	schemaCRDs, err := readSchemaFiles(s.Schema)
	if err != nil {
		return a.fail(exitError, err)
	}
	fileCRDs, crdErr := readFileCRDs(ws)
	cluster.RedirectClientErrors(io.Discard)
	src, err := a.connect(s)
	switch {
	case err != nil && len(schemaCRDs)+len(fileCRDs) == 0:
		return a.fail(exitError, cluster.Friendly(err))
	case err != nil:
		src = crd.Unavailable(cluster.Friendly(err))
	}
	schemas := crd.NewSource(src, schemaCRDs)
	schemas.SetFile(fileCRDs)
	src = schemas
	if note := crd.Note(crdErr, schemas.Warnings()); note != "" {
		_, _ = fmt.Fprintln(a.stderr, note)
	}
	load := func(ctx context.Context, apiVersion string) (*schema.Document, error) {
		return tui.LoadDocument(ctx, src, apiVersion)
	}
	ds, err := ws.Check(context.Background(), load)
	if err != nil {
		return a.fail(exitError, cluster.Friendly(err))
	}
	if edit.WriteReport(a.stdout, ws.SourceName(), ds).Errors > 0 {
		return exitError
	}
	return exitOK
}

// readSchemaFiles reads the CRDs of the --schema files; a file that cannot
// be read, is invalid or holds no CRD ends the program.
func readSchemaFiles(paths []string) ([]crd.CRD, error) {
	var all []crd.CRD
	for _, p := range paths {
		f, err := os.Open(p) //nolint:gosec // the file the user named
		if err != nil {
			return nil, fmt.Errorf("--schema %s: %w", p, errors.Unwrap(err))
		}
		crds, err := crd.Parse(f)
		_ = f.Close()
		switch {
		case err != nil:
			return nil, fmt.Errorf("--schema %s: %s", p, strings.ReplaceAll(err.Error(), "\n", "; "))
		case len(crds) == 0:
			return nil, fmt.Errorf("--schema %s: no CustomResourceDefinition in the file", p)
		}
		all = append(all, crds...)
	}
	return all, nil
}

// readFileCRDs reads the CRDs of the objects of the edited file; an invalid one
// only makes its kinds unavailable and is in the error.
func readFileCRDs(ws *edit.Workspace) ([]crd.CRD, error) {
	if ws == nil {
		return nil, nil
	}
	return crd.ParseTexts(ws.CRDSources())
}

// parseMouse reads a --mouse value; empty means on.
func parseMouse(s string) (bool, error) {
	switch s {
	case "", "on":
		return true, nil
	case "off":
		return false, nil
	}
	return false, fmt.Errorf("unknown mouse mode %q (use on or off)", s)
}

func (a app) fail(code int, err error) int {
	_, _ = fmt.Fprintln(a.stderr, "error:", err)
	return code
}

func connect(s settings) (cluster.Source, error) {
	if s.Fixture != "" {
		return cluster.NewFixture(s.Fixture), nil
	}
	return cluster.New(s.Kubeconfig, s.Context)
}

// runProgram runs the terminal UI and returns the text to print (--print)
// and the error that ended it, to be printed after the terminal is restored.
func runProgram(cfg tui.Config, out *os.File) (string, error) {
	var opts []tea.ProgramOption
	if out != nil {
		opts = append(opts, tea.WithOutput(out))
	}
	final, err := tea.NewProgram(tui.New(cfg), opts...).Run()
	if err != nil {
		return "", err
	}
	if m, ok := final.(tui.Model); ok {
		return m.Result(), m.Err()
	}
	return "", nil
}
