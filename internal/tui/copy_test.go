package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/ninlil/kubectl-curio/internal/clip"
)

type copied struct {
	text    string
	targets clip.Targets
}

// recordCopies replaces copyCmd for the test and returns what it was asked
// to copy.
func recordCopies(t *testing.T) *[]copied {
	t.Helper()
	saved := copyCmd
	t.Cleanup(func() { copyCmd = saved })
	var got []copied
	copyCmd = func(text string, tg clip.Targets) tea.Cmd {
		got = append(got, copied{text, tg})
		return func() tea.Msg { return nil }
	}
	return &got
}

func TestCopyTextSaysWhatWasCopied(t *testing.T) {
	got := recordCopies(t)
	d := treeDriver(t, 60, 10, options{resource: "deploy"})
	m := d.model()
	if cmd := m.copyText("description", strings.Repeat("x", 412)); cmd == nil {
		t.Fatal("no command")
	}
	d.m = m
	if h := lines(d)[0]; !strings.Contains(h, "copied description (412 bytes)") {
		t.Errorf("header = %q", h)
	}
	checkFits(t, d, 60, 10)
	if len(*got) != 1 || (*got)[0].text != strings.Repeat("x", 412) || (*got)[0].targets != (clip.Targets{OSC52: true}) {
		t.Errorf("copied = %+v", *got)
	}

	m = d.model()
	m.copyText("", "hello")
	if m.flash != "copied 5 bytes" {
		t.Errorf("flash = %q", m.flash)
	}
	m.flash = ""
	if cmd := m.copyText("description", ""); cmd != nil || m.flash != "" || len(*got) != 2 {
		t.Error("empty text copies nothing")
	}
}

// runBatch runs a command and the commands of a batch it returns.
func runBatch(cmd tea.Cmd) []tea.Msg {
	msg := cmd()
	batch, ok := msg.(tea.BatchMsg)
	if !ok {
		return []tea.Msg{msg}
	}
	var out []tea.Msg
	for _, c := range batch {
		if c != nil {
			out = append(out, c())
		}
	}
	return out
}

func TestCopyCmdWritesTheNativeClipboardAndReportsFailures(t *testing.T) {
	saved := nativeWrite
	t.Cleanup(func() { nativeWrite = saved })
	var written []string
	fail := error(nil)
	nativeWrite = func(s string) error {
		written = append(written, s)
		return fail
	}

	msgs := runBatch(copyCmd("hi", clip.Targets{OSC52: true, Native: true}))
	if len(msgs) != 2 || len(written) != 1 || written[0] != "hi" {
		t.Fatalf("msgs = %v written = %v", msgs, written)
	}
	for _, msg := range msgs {
		if _, isErr := msg.(clipboardErrMsg); isErr {
			t.Error("a working native clipboard reports nothing")
		}
	}

	written = nil
	runBatch(copyCmd("hi", clip.Targets{OSC52: true}))
	if len(written) != 0 {
		t.Error("OSC 52 only must not touch the native clipboard")
	}

	fail = errors.New("native clipboard: no xclip")
	msgs = runBatch(copyCmd("hi", clip.Targets{Native: true}))
	if len(msgs) != 1 {
		t.Fatalf("msgs = %v", msgs)
	}
	errMsg, ok := msgs[0].(clipboardErrMsg)
	if !ok {
		t.Fatalf("msg = %#v, want clipboardErrMsg", msgs[0])
	}
	d := treeDriver(t, 60, 10, options{resource: "deploy"})
	d.send(errMsg)
	if h := lines(d)[0]; !strings.Contains(h, "error: copy failed") || !d.model().flashErr {
		t.Errorf("header = %q", h)
	}
}

func TestClipboardTargetsFollowTheModeAndTheSession(t *testing.T) {
	saved := clipEnv
	t.Cleanup(func() { clipEnv = saved })
	tests := []struct {
		mode clip.Mode
		env  clip.Env
		want clip.Targets
	}{
		{clip.ModeAuto, clip.Env{Native: true}, clip.Targets{OSC52: true, Native: true}},
		{clip.ModeAuto, clip.Env{Native: true, SSH: true}, clip.Targets{OSC52: true}},
		{clip.ModeAuto, clip.Env{}, clip.Targets{OSC52: true}},
		{clip.ModeNative, clip.Env{SSH: true}, clip.Targets{Native: true}},
		{clip.ModeOSC52, clip.Env{Native: true}, clip.Targets{OSC52: true}},
	}
	for _, tt := range tests {
		clipEnv = func() clip.Env { return tt.env }
		if got := New(Config{Clipboard: tt.mode}).targets; got != tt.want {
			t.Errorf("%v %+v: targets = %+v, want %+v", tt.mode, tt.env, got, tt.want)
		}
	}
}
