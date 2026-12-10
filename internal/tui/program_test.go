package tui

import (
	"bytes"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/ninlil/kubectl-curio/internal/cluster"
	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/schema"
)

func containsText(s string) func([]byte) bool {
	return func(b []byte) bool { return bytes.Contains(b, []byte(s)) }
}

func program(t *testing.T, cfg Config) *teatest.TestModel {
	t.Helper()
	if cfg.Source == nil {
		cfg.Source = cluster.NewFixture(testdata)
	}
	return teatest.NewTestModel(t, New(cfg),
		teatest.WithInitialTermSize(100, 30),
		teatest.WithProgramOptions(tea.WithColorProfile(colorprofile.ASCII)))
}

// TestProgramFromThePickerToTheTree runs the real program: discovery, the
// picker, opening a resource, expanding a field and quitting. Messages are
// handled in order, so only the first render of each screen is waited for.
func TestProgramFromThePickerToTheTree(t *testing.T) {
	tm := program(t, Config{})
	teatest.WaitFor(t, tm.Output(), containsText("Resources"), teatest.WithDuration(5*time.Second))

	tm.Type("deployments")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	teatest.WaitFor(t, tm.Output(), containsText("DeploymentSpec"), teatest.WithDuration(5*time.Second))

	for range 4 { // apiVersion, kind, metadata, spec
		tm.Send(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	tm.Send(tea.KeyPressMsg{Code: tea.KeyRight})
	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))

	m, ok := tm.FinalModel(t).(Model)
	if !ok {
		t.Fatalf("final model is %T", tm.FinalModel(t))
	}
	if m.Err() != nil || m.state != stateTree {
		t.Fatalf("state = %v err = %v", m.state, m.Err())
	}
	sel := m.tv.t.Selected()
	if joinPath(sel.Path) != "spec" || !sel.Expanded || m.tv.req.entry.QualifiedName() != "deployments.apps" {
		t.Errorf("selected = %v expanded = %v entry = %+v", sel.Path, sel.Expanded, m.tv.req.entry)
	}
}

// TestProgramWithAResourceArgument opens the tree at a field path, and ends
// with the error of an unknown name.
func TestProgramWithAResourceArgument(t *testing.T) {
	tm := program(t, Config{Resource: "deploy.spec.template"})
	teatest.WaitFor(t, tm.Output(), containsText("PodTemplateSpec"), teatest.WithDuration(5*time.Second))
	tm.Send(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))
	m, _ := tm.FinalModel(t).(Model)
	if m.Err() != nil || joinPath(m.tv.t.Selected().Path) != "spec.template" {
		t.Errorf("err = %v selected = %v", m.Err(), m.tv.t.Selected().Path)
	}

	bad := program(t, Config{Resource: "nope"})
	bad.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))
	m, _ = bad.FinalModel(t).(Model)
	if m.Err() == nil || !strings.HasPrefix(m.Err().Error(), `resource "nope" not found`) {
		t.Errorf("err = %v", m.Err())
	}
}

// TestProgramWheelScrollsTheDetails sends the wheel over the details pane
// of the real program; the details scroll and the tree cursor stays.
func TestProgramWheelScrollsTheDetails(t *testing.T) {
	const field = "spec.template.spec.volumes.ephemeral.volumeClaimTemplate.spec.dataSourceRef"
	tm := program(t, Config{Resource: "deploy." + field, Mouse: true})
	teatest.WaitFor(t, tm.Output(), containsText("TypedObjectReference"), teatest.WithDuration(5*time.Second))

	tm.Send(tea.MouseWheelMsg{X: 70, Y: 10, Button: tea.MouseWheelDown})
	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))

	m, ok := tm.FinalModel(t).(Model)
	if !ok {
		t.Fatalf("final model is %T", tm.FinalModel(t))
	}
	if m.Err() != nil || m.state != stateTree {
		t.Fatalf("state = %v err = %v", m.state, m.Err())
	}
	if got := m.tv.detail.YOffset(); got != wheelStep {
		t.Errorf("the details scrolled to line %d, want %d", got, wheelStep)
	}
	if got := joinPath(m.tv.t.Selected().Path); got != field {
		t.Errorf("the cursor moved to %q", got)
	}
}

// TestProgramViewDialogBrowse is TEST-TV-009 for the browse screen: the
// dialog opens, a toggle shows in it, esc closes it and the setting stays.
func TestProgramViewDialogBrowse(t *testing.T) {
	tm := program(t, Config{Resource: "deploy"})
	teatest.WaitFor(t, tm.Output(), containsText("apiVersion  string"), teatest.WithDuration(5*time.Second))
	tm.Type("v")
	teatest.WaitFor(t, tm.Output(), containsText("enter/esc/v"), teatest.WithDuration(5*time.Second))
	tm.Type("T")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEscape})
	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))

	m, ok := tm.FinalModel(t).(Model)
	if !ok || m.Err() != nil || !m.view.hideTypes || m.viewOpen() {
		t.Errorf("final model %T err %v hideTypes %v open %v", tm.FinalModel(t), m.Err(), m.view.hideTypes, m.viewOpen())
	}
}

// TestProgramViewDialogEditor is TEST-TV-009 for the editor.
func TestProgramViewDialogEditor(t *testing.T) {
	ws, err := edit.Open(tempCopy(t, "deployment-get.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	tm := program(t, Config{File: ws, Resource: "metadata.name", Order: schema.OrderFile})
	teatest.WaitFor(t, tm.Output(), containsText("kind: Deployment"), teatest.WithDuration(5*time.Second))
	tm.Type("v")
	teatest.WaitFor(t, tm.Output(), containsText("enter/esc/v"), teatest.WithDuration(5*time.Second))
	tm.Type(".Tz") // all three toggles, from the open dialog
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEscape})
	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))

	m, ok := tm.FinalModel(t).(Model)
	if !ok || m.Err() != nil || !m.ed.s.ShowHidden() || !m.view.hideTypes || !m.ed.s.HideUnset() || m.viewOpen() || m.ed.ws.Dirty() {
		t.Errorf("final model %T err %v showHidden %v types %v unset %v open %v dirty %v", tm.FinalModel(t), m.Err(), m.ed.s.ShowHidden(), m.view.hideTypes, m.ed.s.HideUnset(), m.viewOpen(), m.ed.ws.Dirty())
	}
}

// TestProgramEditsAndSavesAFile runs the editor in a real program: change
// replicas by typing and by a step, save, quit; the file equals the golden.
func TestProgramEditsAndSavesAFile(t *testing.T) {
	path := tempCopy(t, "deployment-get.yaml")
	ws, err := edit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	tm := program(t, Config{File: ws, Resource: "spec.replicas", Order: schema.OrderFile})
	teatest.WaitFor(t, tm.Output(), containsText("kind: Deployment"), teatest.WithDuration(5*time.Second))

	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	tm.Send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	tm.Type("2")
	tm.Send(tea.KeyPressMsg{Code: tea.KeyEnter})
	tm.Type("+")
	tm.Send(tea.KeyPressMsg{Code: 's', Mod: tea.ModCtrl})
	teatest.WaitFor(t, tm.Output(), containsText("saved "), teatest.WithDuration(5*time.Second))
	tm.Type("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))

	m, ok := tm.FinalModel(t).(Model)
	if !ok || m.Err() != nil {
		t.Fatalf("final model %T err %v", tm.FinalModel(t), m.Err())
	}
	got, err := os.ReadFile(path) //nolint:gosec // temporary file
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(testdata + "/edit/deployment-get.replicas.golden.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("saved file differs from the golden:\n%s", got)
	}
}

// TestProgramWritesANewObject runs the editor from a skeleton to a saved
// file (TEST-023): name, label, container, duplicate through the palette,
// move, find, :w with the errors question, q.
func TestProgramWritesANewObject(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/new.yaml"
	tm := program(t, Config{NewFile: &NewFile{Path: path, Resource: "deploy"}, Resource: "deploy", Order: schema.OrderFile})
	teatest.WaitFor(t, tm.Output(), containsText("[new]"), teatest.WithDuration(5*time.Second))
	send := func(spec string) {
		for _, k := range keys(t, spec) {
			tm.Send(k)
		}
	}
	send("<enter>web<enter>")                   // metadata.name
	send("/labels<enter>aapp<enter>web<enter>") // a label, key then value
	send("/template<enter><right>/spec<enter><right>/containers<enter>")
	send("aweb<tab>nginx:1.27<enter>") // a container: name, tab, image
	send("<left>:dup<enter>")          // duplicate through the palette
	send("/[0] web<enter><a-dn>")      // move the first one down
	send("/image<enter>n")
	send(":w<enter>")
	teatest.WaitFor(t, tm.Output(), containsText("save anyway?"), teatest.WithDuration(5*time.Second))
	send("y")
	teatest.WaitFor(t, tm.Output(), containsText("saved "), teatest.WithDuration(5*time.Second))
	send("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))

	if m, ok := tm.FinalModel(t).(Model); !ok || m.Err() != nil {
		t.Fatalf("final model %T err %v", tm.FinalModel(t), m.Err())
	}
	got, err := os.ReadFile(path) //nolint:gosec // temporary file
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(testdata + "/edit/skeleton-deployment-filled.golden.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("saved file differs from the golden:\n%s", got)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("files left: %v", entries)
	}
}

// TestProgramEditsAFileWithSeveralObjects runs the editor on a file with
// several objects in a real program (TEST-E4-017): change replicas, switch
// to the Service and change its port, delete the ConfigMap from the list,
// add one, save; the file equals the golden.
func TestProgramEditsAFileWithSeveralObjects(t *testing.T) {
	for _, tt := range []struct{ file, golden string }{
		{"multi.yaml", "multi.e2e.golden.yaml"},
		{"list-get.yaml", "list-get.e2e.golden.yaml"},
	} {
		t.Run(tt.file, func(t *testing.T) {
			path := tempCopy(t, tt.file)
			ws, err := edit.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			loaded := make(chan struct{})
			var once sync.Once
			tm := teatest.NewTestModel(t, New(Config{File: ws, Resource: "spec.replicas", Order: schema.OrderFile, Source: cluster.NewFixture(testdata)}),
				teatest.WithInitialTermSize(100, 30),
				teatest.WithProgramOptions(tea.WithColorProfile(colorprofile.ASCII), tea.WithFilter(func(_ tea.Model, msg tea.Msg) tea.Msg {
					if _, ok := msg.(objDocMsg); ok {
						once.Do(func() { close(loaded) })
					}
					return msg
				})))
			send := func(spec string) {
				for _, k := range keys(t, spec) {
					tm.Send(k)
				}
			}
			teatest.WaitFor(t, tm.Output(), containsText("kind: Deployment"), teatest.WithDuration(5*time.Second))
			send("+")         // replicas 3
			send(":o<enter>") // the list shows the changed object and the others
			teatest.WaitFor(t, tm.Output(), containsText("web-config"), teatest.WithDuration(5*time.Second))
			send("<esc>")
			// the schemas of the other objects load in the background; a key sent
			// after the program took their message is handled after it
			select {
			case <-loaded:
			case <-time.After(5 * time.Second):
				t.Fatal("the other schemas did not load")
			}
			send("}")                     // the Service
			send("/targetPort<enter>+")   // its target port
			send(":o<enter><down><down>") // the ConfigMap
			send("<c-d>")
			teatest.WaitFor(t, tm.Output(), containsText("Delete ConfigMap web-config?"), teatest.WithDuration(5*time.Second))
			send("y<c-n>") // the list is open again: add after the Service
			teatest.WaitFor(t, tm.Output(), containsText("new object:"), teatest.WithDuration(5*time.Second))
			send("configmaps<enter>")
			send("<enter>cfg<enter><c-s>")
			teatest.WaitFor(t, tm.Output(), containsText("saved "), teatest.WithDuration(5*time.Second))
			send("q")
			tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))

			if m, ok := tm.FinalModel(t).(Model); !ok || m.Err() != nil {
				t.Fatalf("final model %T err %v", tm.FinalModel(t), m.Err())
			}
			got, err := os.ReadFile(path) //nolint:gosec // temporary file
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(testdata + "/edit/" + tt.golden)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("saved file differs from the golden:\n%s", got)
			}
		})
	}
}

// TestProgramCleansReviewsAndSavesMinimally is TEST-E5-016: open a recorded
// kubectl get, clean it, change replicas, review the save with D, save; the
// file differs from the input by the removed fields and the changed line.
func TestProgramCleansReviewsAndSavesMinimally(t *testing.T) {
	path := tempCopy(t, "deployment-get.yaml")
	orig, err := os.ReadFile(path) //nolint:gosec // temporary file
	if err != nil {
		t.Fatal(err)
	}
	ws, err := edit.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	tm := program(t, Config{File: ws, Resource: "spec.replicas", Order: schema.OrderFile})
	teatest.WaitFor(t, tm.Output(), containsText("kind: Deployment"), teatest.WithDuration(5*time.Second))
	send := func(spec string) {
		for _, k := range keys(t, spec) {
			tm.Send(k)
		}
	}
	send(":clean<enter>")
	teatest.WaitFor(t, tm.Output(), containsText("cleaned: removed"), teatest.WithDuration(5*time.Second))
	send("+") // replicas 1 -> 2
	send("D")
	teatest.WaitFor(t, tm.Output(), containsText("diff: +1 -"), teatest.WithDuration(5*time.Second))
	send("<esc><c-s>")
	teatest.WaitFor(t, tm.Output(), containsText("saved "), teatest.WithDuration(5*time.Second))
	send("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))

	if m, ok := tm.FinalModel(t).(Model); !ok || m.Err() != nil {
		t.Fatalf("final model %T err %v", tm.FinalModel(t), m.Err())
	}
	got, err := os.ReadFile(path) //nolint:gosec // temporary file
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(testdata + "/edit/deployment-get.minimal.e2e.golden.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("saved file differs from the golden:\n%s", got)
	}
	changed := 0
	for _, c := range edit.ChangedLines(string(orig), string(got)) {
		if c {
			changed++
		}
	}
	if changed != 1 || !strings.Contains(string(got), "  replicas: 2\n") || strings.Contains(string(got), "managedFields") {
		t.Errorf("%d lines of the saved file are not in the input, want the changed replicas line only", changed)
	}
}

// TestProgramStartsANewObjectFromTheBrowseScreen is TEST-E5-016: browse
// deploy, ctrl+n, a path, fill in the name, save.
func TestProgramStartsANewObjectFromTheBrowseScreen(t *testing.T) {
	dir := t.TempDir()
	path := dir + "/new.yaml"
	tm := program(t, Config{Resource: "deploy"})
	teatest.WaitFor(t, tm.Output(), containsText("DeploymentSpec"), teatest.WithDuration(5*time.Second))
	send := func(spec string) {
		for _, k := range keys(t, spec) {
			tm.Send(k)
		}
	}
	send("<c-n>")
	teatest.WaitFor(t, tm.Output(), containsText("new object: Deployment"), teatest.WithDuration(5*time.Second))
	send(path + "<enter>")
	teatest.WaitFor(t, tm.Output(), containsText("[new]"), teatest.WithDuration(5*time.Second))
	send("<enter>web<enter>:w<enter>")
	teatest.WaitFor(t, tm.Output(), containsText("save anyway?"), teatest.WithDuration(5*time.Second))
	send("y")
	teatest.WaitFor(t, tm.Output(), containsText("saved "), teatest.WithDuration(5*time.Second))
	send("q")
	tm.WaitFinished(t, teatest.WithFinalTimeout(5*time.Second))

	if m, ok := tm.FinalModel(t).(Model); !ok || m.Err() != nil {
		t.Fatalf("final model %T err %v", tm.FinalModel(t), m.Err())
	}
	got, err := os.ReadFile(path) //nolint:gosec // temporary file
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(testdata + "/edit/new-from-browse.e2e.golden.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("saved file differs from the golden:\n%s", got)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("files left: %v", entries)
	}
}
