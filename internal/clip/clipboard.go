package clip

import (
	"fmt"

	"github.com/atotto/clipboard"
)

// Mode is how copied text reaches the clipboard (--clipboard).
type Mode int

// Clipboard modes.
const (
	ModeAuto   Mode = iota // OSC 52, plus the native clipboard on a local desktop
	ModeOSC52              // the terminal's OSC 52 only
	ModeNative             // the operating system clipboard only
)

func (m Mode) String() string {
	switch m {
	case ModeOSC52:
		return "osc52"
	case ModeNative:
		return "native"
	}
	return "auto"
}

// ParseMode reads a --clipboard value; empty means auto.
func ParseMode(s string) (Mode, error) {
	switch s {
	case "", "auto":
		return ModeAuto, nil
	case "osc52":
		return ModeOSC52, nil
	case "native":
		return ModeNative, nil
	}
	return ModeAuto, fmt.Errorf("unknown clipboard mode %q (use auto, osc52 or native)", s)
}

// Env is what the auto mode needs to know about the session.
type Env struct {
	SSH    bool // running over SSH, so a native clipboard would be the remote one
	Native bool // a native clipboard tool is available
}

// DetectEnv inspects the environment. Windows and macOS always have a
// native clipboard; elsewhere one of wl-copy, xclip or xsel must be on the
// path (the clip.exe fallback of WSL does not count).
func DetectEnv(getenv func(string) string, goos string, lookPath func(string) (string, error)) Env {
	env := Env{SSH: getenv("SSH_TTY") != "" || getenv("SSH_CONNECTION") != ""}
	switch goos {
	case "windows", "darwin":
		env.Native = true
	default:
		for _, tool := range []string{"wl-copy", "xclip", "xsel"} {
			if _, err := lookPath(tool); err == nil {
				env.Native = true
				break
			}
		}
	}
	return env
}

// Targets are the clipboards a copy is sent to.
type Targets struct{ OSC52, Native bool }

// Plan picks the targets for a mode. Auto always uses OSC 52 and adds the
// native clipboard only on a local session that has one.
func Plan(mode Mode, env Env) Targets {
	switch mode {
	case ModeOSC52:
		return Targets{OSC52: true}
	case ModeNative:
		return Targets{Native: true}
	}
	return Targets{OSC52: true, Native: !env.SSH && env.Native}
}

// WriteNative writes text to the operating system clipboard.
func WriteNative(text string) error {
	if err := clipboard.WriteAll(text); err != nil {
		return fmt.Errorf("native clipboard: %w", err)
	}
	return nil
}
