package tui

import (
	"bytes"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/term"
)

var editSizes = []struct{ w, h int }{{60, 10}, {80, 24}, {120, 40}}

// TestEditScreenFitsEverySize walks one editor per size through the modes
// and overlays; each state is undone before the next.
func TestEditScreenFitsEverySize(t *testing.T) {
	states := []struct{ name, open, close string }{
		{"browse", "", ""},
		{"edit mode with an error", "<enter>x<enter>", "<esc>"},
		{"help", "?", "<esc>"},
		{"details", "i", "<esc>"},
		{"copy", "y", "<esc>"},
		{"yaml", "Y", "<esc>"},
		{"problems", "!<down>", "!"},
		{"hidden shown", ".", "."},
		{"picker", "<enter>", "<esc>"},
		{"confirm", "+q", ""},
	}
	for _, s := range editSizes {
		d := editDriver(t, s.w, s.h, options{file: "deployment-get.yaml"})
		editGoTo(t, d, "spec.replicas")
		for _, st := range states {
			if st.name == "picker" {
				editGoTo(t, d, "spec.template.spec.restartPolicy")
			}
			d.press(st.open)
			checkFits(t, d, s.w, s.h)
			d.send(sizeMsg(s.w+7, s.h+3))
			checkFits(t, d, s.w+7, s.h+3)
			d.send(sizeMsg(s.w, s.h))
			d.press(st.close)
			if st.name == "picker" {
				editGoTo(t, d, "spec.replicas")
			}
		}
		if d.model().ed.overlay != editOverlayConfirm {
			t.Errorf("%dx%d: the walk did not end in the quit question", s.w, s.h)
		}
	}
}

func TestStatusLinePerLayout(t *testing.T) {
	for _, s := range editSizes {
		d := editDriver(t, s.w, s.h, options{file: "deployment-get.yaml"})
		editGoTo(t, d, "spec.replicas")
		layout := term.LayoutFor(s.w, s.h)
		ls := lines(d)
		switch layout {
		case term.Full:
			if !strings.Contains(ls[s.h-1], "enter edit") || strings.TrimSpace(ls[s.h-2]) != "" {
				t.Errorf("%dx%d: footer %q / %q", s.w, s.h, ls[s.h-2], ls[s.h-1])
			}
		case term.Compact:
			if strings.TrimSpace(ls[s.h-1]) != "? help" {
				t.Errorf("%dx%d: hint %q", s.w, s.h, ls[s.h-1])
			}
		}
		d.press("<enter>x<enter>")
		ls = lines(d)
		statusY := s.h - 1
		if layout == term.Full {
			statusY = s.h - 2
			if !strings.Contains(ls[s.h-1], "enter commit") {
				t.Errorf("%dx%d: edit-mode help %q", s.w, s.h, ls[s.h-1])
			}
		}
		if !strings.HasPrefix(ls[statusY], `error: "1x" is not an integer`) {
			t.Errorf("%dx%d: status line %q", s.w, s.h, ls[statusY])
		}
		d.press("<esc>")
		editGoTo(t, d, "spec.progressDeadlineSeconds")
		d.press("<enter><bs><bs><bs>2147483647<enter>+")
		if ls = lines(d); !strings.HasPrefix(ls[statusY], "at the maximum 2147483647") {
			t.Errorf("%dx%d: notice %q", s.w, s.h, ls[statusY])
		}
	}
}

func TestMarkersAndValueColors(t *testing.T) {
	d := editDriver(t, 120, 40, options{file: "deployment-get.yaml", theme: ThemeANSI})
	editGoTo(t, d, "spec.replicas")
	d.press("+<home>")
	th := d.model().theme
	screen := d.m.View().Content
	for name, want := range map[string]string{
		"modified marker": th.Modified.Render("●"),
		"fixed marker":    th.Muted(false, false).Render("="),
		"key":             th.EditRow(edit.RoleKey, false).Render("replicas"),
		"number":          th.EditRow(edit.RoleNumber, false).Render("2"),
		"string":          th.EditRow(edit.RoleString, false).Render("coredns"),
		"placeholder":     th.EditRow(edit.RolePlaceholder, false).Render("(unset)"),
		"fixed row":       th.Muted(false, false).Render("apps/v1"),
	} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen lacks the %s %q", name, want)
		}
	}
	d.press(".")
	editGoTo(t, d, "metadata.uid")
	d.press("<down>")
	if !strings.Contains(d.m.View().Content, th.Muted(true, false).Render("uid")) {
		t.Error("hidden rows are drawn faint")
	}

	var buf bytes.Buffer
	w := &colorprofile.Writer{Forward: &buf, Profile: colorprofile.ASCII}
	_, _ = w.Write([]byte(screen))
	plain := buf.String()
	for _, want := range []string{"●", "="} {
		if !strings.Contains(plain, want) {
			t.Errorf("without colors the marker %q is lost", want)
		}
	}

	a := editDriver(t, 120, 40, options{file: "deployment-get.yaml", ascii: true})
	editGoTo(t, a, "spec.replicas")
	a.press("+")
	ls := lines(a)
	found := false
	for _, l := range ls {
		if strings.Contains(l, "*       replicas: 2") {
			found = true
		}
	}
	if !found || strings.ContainsAny(a.screen(), "●▾▸") {
		t.Errorf("ASCII markers:\n%s", a.screen())
	}
}

// TEST-022: the E3 prompts and overlays fit every size.
func TestE3ScreensFitEverySize(t *testing.T) {
	for _, s := range editSizes {
		d := editDriver(t, s.w, s.h, options{file: "deployment-get.yaml", resource: "metadata.labels"})
		check := func(name string) {
			t.Helper()
			checkFits(t, d, s.w, s.h)
			d.send(sizeMsg(s.w+7, s.h+3))
			checkFits(t, d, s.w+7, s.h+3)
			d.send(sizeMsg(s.w, s.h))
			checkFits(t, d, s.w, s.h)
			if t.Failed() {
				t.Fatalf("%dx%d %s:\n%s", s.w, s.h, name, d.screen())
			}
		}
		d.press("a")
		if !strings.Contains(d.screen(), "key:") {
			t.Errorf("%dx%d: the key step is on screen:\n%s", s.w, s.h, d.screen())
		}
		check("key step")
		d.press("tier<enter>")
		check("value step")
		d.press("<esc>")

		editGoTo(t, d, "spec.template.spec.containers")
		d.press("<down>")
		check("labelled elements")
		d.press(":" + strings.Repeat("x", 120))
		check("command line with a long filter")
		d.press("<esc>")
		check("command line")
		if s.h == 10 {
			if n := len(d.model().ed.cmd.shown); n > 0 && d.model().cmdListLines() != 5 {
				t.Errorf("60x10: %d list rows", d.model().cmdListLines())
			}
		}
		d.press("<esc>/image")
		check("find prompt")
		d.press("<enter>")
		if !strings.Contains(d.screen(), "/image ") {
			t.Errorf("%dx%d: the counter:\n%s", s.w, s.h, d.screen())
		}
		check("find counter")
		d.press("<esc>")

		editGoTo(t, d, "metadata.name")
		d.press("y")
		check("copy with the value entry")
		if s.h == 10 {
			c := d.model().ed.copy
			for _, l := range c.lines() {
				if !strings.Contains(d.screen(), strings.TrimSpace(l[3:])) {
					t.Errorf("60x10: copy entry %q is cut:\n%s", l, d.screen())
				}
			}
		}
		d.press("<esc>")

		cm := editDriver(t, s.w, s.h, options{file: tempCopyFrom(t, testdata+"/edit/configmap.yaml"), resource: "data"})
		cm.press("<right><down>")
		if !strings.Contains(cm.screen(), "(+2 lines)") {
			t.Errorf("%dx%d: the multi-line row:\n%s", s.w, s.h, cm.screen())
		}
		checkFits(t, cm, s.w, s.h)
	}

	for _, s := range editSizes {
		path := t.TempDir() + "/new.yaml"
		d := newDriver(t, s.w, s.h, options{newFile: path, resource: "deploy"})
		d.start()
		if !strings.Contains(lines(d)[0], "[new]") {
			t.Errorf("%dx%d: header %q", s.w, s.h, lines(d)[0])
		}
		checkFits(t, d, s.w, s.h)
	}
}

// TEST-022: the Prompt and Match roles show without colors and in ASCII.
func TestPromptAndMatchWithoutColors(t *testing.T) {
	for _, ascii := range []bool{false, true} {
		th := NewTheme(ThemeANSI, ascii, true)
		if _, none := th.Match.GetBackground().(lipgloss.NoColor); !none {
			t.Errorf("ascii %v: no background without colors: %v", ascii, th.Match.GetBackground())
		}
		if !th.Match.GetUnderline() || !th.Match.GetBold() || !th.Prompt.GetBold() {
			t.Errorf("ascii %v: roles %v %v", ascii, th.Match.GetUnderline(), th.Prompt.GetBold())
		}
	}
	for _, name := range []string{ThemeANSI, ThemeRichDark, ThemeRichLight} {
		th := NewTheme(name, false, false)
		if _, none := th.Match.GetBackground().(lipgloss.NoColor); none || !th.Match.GetUnderline() {
			t.Errorf("%s: Match", name)
		}
	}
}
