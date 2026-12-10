package tui

import (
	"strings"
	"testing"

	"github.com/ninlil/kubectl-curio/internal/tree"
)

const (
	maxSurge       = "spec.strategy.rollingUpdate.maxSurge"
	maxUnavailable = "spec.strategy.rollingUpdate.maxUnavailable"
)

func header(d *driver) string { return lines(d)[0] }

func TestTreeFindIncrementalAndCancel(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	goTo(t, d, "kind")
	before := d.model().tv.t.Rows()
	n := len(before)

	d.press("/maxun")
	if m := d.model(); !m.tv.find.open || selectedPath(d) != maxUnavailable || !strings.Contains(header(d), "/maxun") || !strings.Contains(header(d), "1/2") {
		t.Fatalf("incremental: at %s, header %q", selectedPath(d), header(d))
	}
	d.press("q?y*o")
	if m := d.model(); m.tv.find.input.Value() != "maxunq?y*o" || m.tv.overlay != overlayNone || d.quit {
		t.Errorf("keys at the prompt are text: %q, overlay %v, quit %v", m.tv.find.input.Value(), m.tv.overlay, d.quit)
	}
	if selectedPath(d) != "kind" || !strings.Contains(header(d), "no match") {
		t.Errorf("no match goes back: at %s, header %q", selectedPath(d), header(d))
	}
	d.press("<bs><bs><bs><bs><bs>")
	d.click(rowCell(d, 1, 4))
	if selectedPath(d) != maxUnavailable {
		t.Errorf("a click at the prompt moved the cursor to %s", selectedPath(d))
	}
	d.press("<esc>")
	m := d.model()
	if m.tv.find.open || m.tv.t.FindQuery() != "" || selectedPath(d) != "kind" || len(m.tv.t.Rows()) != n {
		t.Errorf("esc goes back: at %s with %d rows, want kind with %d", selectedPath(d), len(m.tv.t.Rows()), n)
	}
}

func TestTreeFindNamesFirstWrapsAndClears(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	d.press("/maxunavailable<enter>")
	if m := d.model(); m.tv.find.open || selectedPath(d) != maxUnavailable || !strings.Contains(header(d), "/maxunavailable 1/2") {
		t.Fatalf("accepted: at %s, header %q", selectedPath(d), header(d))
	}
	if h := d.model().keys.Back.Help(); h.Desc != "clear find" {
		t.Errorf("esc help: %q", h.Desc)
	}
	steps := []struct{ keys, path, flash string }{
		{"n", maxSurge, ""}, // only its description matches
		{"n", maxUnavailable, "search wrapped"},
		{"N", maxSurge, "search wrapped"},
		{"N", maxUnavailable, ""},
	}
	for _, s := range steps {
		d.press(s.keys)
		if got, flash := selectedPath(d), d.model().flash; got != s.path || flash != s.flash {
			t.Errorf("%s: at %s with flash %q, want %s with %q", s.keys, got, flash, s.path, s.flash)
		}
	}

	d.press("<esc>")
	if m := d.model(); m.state != stateTree || m.tv.t.FindQuery() != "" || strings.Contains(header(d), "/maxunavailable") {
		t.Fatalf("the first esc clears the find: state %v, header %q", m.state, header(d))
	}
	if h := d.model().keys.Back.Help(); h.Desc != "back" {
		t.Errorf("esc help after the clear: %q", h.Desc)
	}
	d.press("n")
	if !strings.Contains(header(d), "nothing to find") {
		t.Errorf("n without a find: %q", header(d))
	}
	d.press("/zzzz<enter>")
	if !strings.Contains(header(d), `error: no match for "zzzz"`) || selectedPath(d) != maxUnavailable {
		t.Errorf("no match: at %s, header %q", selectedPath(d), header(d))
	}
	d.press("?")
	if screen := d.screen(); !strings.Contains(screen, "/     find") || !strings.Contains(screen, "n/N   next/prev match") {
		t.Errorf("help lacks the find keys:\n%s", screen)
	}
	d.press("<esc><esc><esc>")
	if d.model().state != statePicker {
		t.Errorf("esc without a find goes back to the picker")
	}
}

func TestTreeFindPromptAgainKeepsTheFindOnEsc(t *testing.T) {
	d := treeDriver(t, 100, 30, options{resource: "deploy"})
	d.press("/maxsurge<enter>/max")
	if q := d.model().tv.t.FindQuery(); q != "max" {
		t.Fatalf("typing replaces the find: %q", q)
	}
	d.press("<esc>")
	if m := d.model(); m.tv.t.FindQuery() != "maxsurge" || selectedPath(d) != maxSurge || !strings.Contains(header(d), "/maxsurge 1/2") {
		t.Errorf("esc keeps the earlier find: %q at %s, header %q", m.tv.t.FindQuery(), selectedPath(d), header(d))
	}
}

func TestTreeFindHighlightsNamesAndDetails(t *testing.T) {
	for _, theme := range []string{ThemeANSI, ThemeRichDark} {
		d := treeDriver(t, 100, 30, options{resource: "deploy", theme: theme})
		d.press("/maxunavailable<enter>n")
		m := d.model()
		content := m.View().Content
		if !strings.Contains(content, m.theme.Match.Render("maxUnavailable")) {
			t.Errorf("%s: the name match is not highlighted", theme)
		}
		var hit string
		for _, p := range tree.SplitMatches(m.tv.t.Selected().Field.Description, "maxunavailable") {
			if p.Match {
				hit = p.Text
				break
			}
		}
		if hit == "" {
			t.Fatalf("%s: the description of %s does not match", theme, selectedPath(d))
		}
		detail := strings.Join(m.tv.detail.renderMarked(80, 40, m.detailMark(), nil), "\n")
		if !strings.Contains(detail, m.theme.Match.Render(hit)) {
			t.Errorf("%s: the description match is not highlighted", theme)
		}
	}
}

func TestTreeFindAtAllSizes(t *testing.T) {
	for _, s := range []struct{ w, h int }{{60, 10}, {80, 24}, {100, 30}, {200, 50}} {
		d := treeDriver(t, s.w, s.h, options{resource: "deploy"})
		d.press("/maxsur")
		checkFits(t, d, s.w, s.h)
		d.press("<enter>")
		checkFits(t, d, s.w, s.h)
		if !strings.Contains(header(d), "/maxsur 1/2") || !strings.Contains(d.screen(), "maxSurge") {
			t.Errorf("%dx%d: find not shown:\n%s", s.w, s.h, d.screen())
		}
		d.send(sizeMsg(s.w+1, s.h+1))
		if !strings.Contains(d.screen(), "maxSurge") {
			t.Errorf("%dx%d: match not visible after a resize:\n%s", s.w, s.h, d.screen())
		}
	}
}
