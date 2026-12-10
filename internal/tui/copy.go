package tui

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"

	tea "charm.land/bubbletea/v2"

	"github.com/ninlil/kubectl-curio/internal/clip"
)

// copyCmd sends text to the clipboards in t: OSC 52 through the terminal,
// and the native clipboard in a command of its own, because it shells out.
// Tests replace it, because the message of tea.SetClipboard is unexported.
var copyCmd = func(text string, t clip.Targets) tea.Cmd {
	var cmds []tea.Cmd
	if t.OSC52 {
		cmds = append(cmds, tea.SetClipboard(text))
	}
	if t.Native {
		cmds = append(cmds, func() tea.Msg {
			if err := nativeWrite(text); err != nil {
				return clipboardErrMsg{err}
			}
			return nil
		})
	}
	return tea.Batch(cmds...)
}

// nativeWrite writes the operating system clipboard; tests replace it.
var nativeWrite = clip.WriteNative

// clipEnv tells the auto clipboard mode about the session; tests replace it.
var clipEnv = func() clip.Env {
	return clip.DetectEnv(os.Getenv, runtime.GOOS, exec.LookPath)
}

// clipboardErrMsg reports a failed write to the native clipboard.
type clipboardErrMsg struct{ err error }

// copyText copies text and says so in the header; label names what was
// copied. Empty text copies nothing.
func (m *Model) copyText(label, text string) tea.Cmd {
	if text == "" {
		return nil
	}
	m.flash, m.flashErr = fmt.Sprintf("copied %d bytes", len(text)), false
	if label != "" {
		m.flash = fmt.Sprintf("copied %s (%d bytes)", label, len(text))
	}
	return copyCmd(text, m.targets)
}
