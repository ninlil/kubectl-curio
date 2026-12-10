package tui

import (
	"strings"
	"testing"
)

func TestEnumPickerChoosesAValue(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	editGoTo(t, d, "spec.template.spec.containers.imagePullPolicy")
	d.press("<enter>")
	m := d.model()
	if m.ed.overlay != editOverlayPicker || m.ed.pick.shown[m.ed.pick.cursor] != "IfNotPresent" {
		t.Fatalf("picker not open on the current value: %v", m.ed.overlay)
	}
	if got := d.screen(); !strings.Contains(got, "▸ IfNotPresent") || !strings.Contains(got, "type to filter") {
		t.Errorf("picker not drawn:\n%s", got)
	}
	d.press("nev<enter>")
	if d.model().ed.overlay != editOverlayNone || !strings.Contains(yamlOf(d), "imagePullPolicy: Never") {
		t.Errorf("filter and enter should choose Never:\n%s", d.screen())
	}
	d.press("<enter><esc>")
	if d.model().ed.overlay != editOverlayNone || !strings.Contains(yamlOf(d), "imagePullPolicy: Never") {
		t.Error("esc cancels without a change")
	}
	d.press("<space>")
	if !strings.Contains(yamlOf(d), "imagePullPolicy: Always") {
		t.Error("space steps an enum, wrapping")
	}
}

func TestPickerFitsSmallTerminals(t *testing.T) {
	for _, s := range []struct{ w, h int }{{60, 10}, {80, 24}, {120, 40}} {
		d := editDriver(t, s.w, s.h, options{file: "deployment-get.yaml"})
		editGoTo(t, d, "spec.template.spec.dnsPolicy")
		d.press("<enter>")
		if d.model().ed.overlay != editOverlayPicker {
			t.Fatalf("%dx%d: no picker", s.w, s.h)
		}
		checkFits(t, d, s.w, s.h)
		if !strings.Contains(d.screen(), "Cluster") {
			t.Errorf("%dx%d: no choices shown:\n%s", s.w, s.h, d.screen())
		}
	}
}

func TestYAMLViewMarksChangedLines(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "indent4.yaml"})
	d.press("Y")
	if m := d.model(); m.ed.overlay != editOverlayYAML || strings.Contains(d.screen(), "changed line") {
		t.Fatalf("unchanged YAML view:\n%s", d.screen())
	}
	if !strings.Contains(d.screen(), "    replicas: 2") {
		t.Errorf("the view shows the raw text of an unchanged object:\n%s", d.screen())
	}
	d.press("<esc>")
	editGoTo(t, d, "spec.replicas")
	d.press("+Y")
	screen := d.screen()
	if !strings.Contains(screen, "●     replicas: 3") || !strings.Contains(screen, "1 changed line") {
		t.Errorf("YAML view:\n%s", screen)
	}
	d.press("Y")
	if d.model().ed.overlay != editOverlayNone {
		t.Error("Y closes the view")
	}
}

func TestHelpOverlayListsTheEditorKeys(t *testing.T) {
	d := editDriver(t, 100, 30, options{file: "deployment-get.yaml"})
	d.press("?")
	screen := d.screen()
	for _, want := range []string{"step up", "set true", "add", "YAML view", "problems", "next problem"} {
		if !strings.Contains(screen, want) {
			t.Errorf("help lacks %q:\n%s", want, screen)
		}
	}
	text := strings.Join(d.model().helpLines(76), "\n")
	for _, want := range []string{"Edit mode:", "undo", "show hidden", "paste after", "find", "commands", "move element up", "edit in $EDITOR"} {
		if !strings.Contains(text, want) {
			t.Errorf("help lacks %q:\n%s", want, text)
		}
	}
	d.press("<f1>")
	if d.model().ed.overlay != editOverlayNone {
		t.Error("? or F1 closes the help")
	}
}
