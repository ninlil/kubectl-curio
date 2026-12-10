package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// TEST-019: find.
func TestFindIncrementalAndCancel(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "spec.replicas"})
	d.press("/imag")
	m := d.model()
	if !m.ed.find.open || editPath(d) != "spec.template.spec.containers.[0].image" {
		t.Fatalf("incremental: at %s", editPath(d))
	}
	if lines := strings.Split(d.screen(), "\n"); !strings.HasPrefix(strings.TrimSpace(lines[len(lines)-1]), "/imag") &&
		!strings.Contains(d.screen(), "/imag") {
		t.Errorf("prompt on the status line:\n%s", d.screen())
	}
	d.press("q:<c-x><c-p>")
	if m := d.model(); m.ed.find.input.Value() != "imagq:" || m.ed.overlay != editOverlayNone || d.quit {
		t.Errorf("keys at the prompt: %q", m.ed.find.input.Value())
	}
	d.press("<esc>")
	if m := d.model(); m.ed.find.open || editPath(d) != "spec.replicas" || m.ed.s.FindQuery() != "" {
		t.Errorf("esc goes back: at %s", editPath(d))
	}
}

func TestFindNextWrapsAndClears(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "spec.replicas"})
	d.press("/image<enter>")
	if m := d.model(); m.ed.find.open || !strings.Contains(d.screen(), "/image 1/") {
		t.Fatalf("accepted:\n%s", d.screen())
	}
	n := d.model().ed.s.FindCount()
	for range n - 1 {
		d.press("n")
	}
	d.press("n")
	if !strings.Contains(d.screen(), "search wrapped") || d.model().ed.s.FindIndex() != 1 {
		t.Errorf("wrap:\n%s", d.screen())
	}
	d.press("N")
	if d.model().ed.s.FindIndex() != n {
		t.Errorf("N wraps back: %d", d.model().ed.s.FindIndex())
	}
	d.press("<esc>")
	if d.model().ed.s.FindQuery() != "" || d.model().findStatus() != "" {
		t.Error("esc clears the find")
	}
	d.press("n")
	if !strings.Contains(d.screen(), "nothing to find") {
		t.Errorf("n without a find:\n%s", d.screen())
	}
	here := editPath(d)
	d.press("/zzzz<enter>")
	if !strings.Contains(d.screen(), `error: no match for "zzzz"`) || editPath(d) != here {
		t.Errorf("no match:\n%s", d.screen())
	}
}

func TestFindHiddenAndCollapsed(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	d.press("/managedFields<enter>")
	if d.model().ed.s.FindCount() != 0 {
		t.Error("hidden fields are not found")
	}
	d.press(".")
	d.press("/managedFields<enter>")
	if d.model().ed.s.FindCount() == 0 || editPath(d) != "metadata.managedFields" {
		t.Errorf("shown hidden fields are found: at %s", editPath(d))
	}
}

func TestFindHighlight(t *testing.T) {
	for _, theme := range []string{ThemeANSI, ThemeRichDark} {
		d := editDriver(t, 100, 30, options{file: "deployment-get.yaml", resource: "spec.replicas", theme: theme})
		d.press("/replicas<enter>")
		m := d.model()
		want := m.theme.Match.Render("replicas")
		if !strings.Contains(m.View().Content, want) {
			t.Errorf("%s: no Match style on the hit", theme)
		}
	}
	m := editDriver(t, 100, 30, options{file: "deployment-get.yaml"}).model()
	m.theme = NewTheme(ThemeANSI, false, true)
	if got := m.theme.Match.Render("x"); got == "x" || ansi.Strip(got) != "x" {
		t.Errorf("without colors the match is bold and underlined: %q", got)
	}
}
