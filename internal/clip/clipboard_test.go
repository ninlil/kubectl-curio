package clip

import (
	"errors"
	"testing"
)

func TestParseMode(t *testing.T) {
	tests := []struct {
		in      string
		want    Mode
		wantErr bool
	}{
		{"", ModeAuto, false},
		{"auto", ModeAuto, false},
		{"osc52", ModeOSC52, false},
		{"native", ModeNative, false},
		{"OSC52", ModeAuto, true},
		{"x11", ModeAuto, true},
	}
	for _, tt := range tests {
		got, err := ParseMode(tt.in)
		if got != tt.want || (err != nil) != tt.wantErr {
			t.Errorf("ParseMode(%q) = %v, %v", tt.in, got, err)
		}
		if err == nil && tt.in != "" && got.String() != tt.in {
			t.Errorf("String() = %q, want %q", got.String(), tt.in)
		}
	}
	if _, err := ParseMode("x11"); err == nil || err.Error() != `unknown clipboard mode "x11" (use auto, osc52 or native)` {
		t.Errorf("error = %v", err)
	}
}

func TestPlan(t *testing.T) {
	tests := []struct {
		mode Mode
		env  Env
		want Targets
	}{
		{ModeAuto, Env{}, Targets{OSC52: true}},
		{ModeAuto, Env{Native: true}, Targets{OSC52: true, Native: true}},
		{ModeAuto, Env{SSH: true}, Targets{OSC52: true}},
		{ModeAuto, Env{SSH: true, Native: true}, Targets{OSC52: true}},
		{ModeOSC52, Env{Native: true}, Targets{OSC52: true}},
		{ModeOSC52, Env{SSH: true}, Targets{OSC52: true}},
		{ModeNative, Env{}, Targets{Native: true}},
		{ModeNative, Env{SSH: true, Native: true}, Targets{Native: true}},
	}
	for _, tt := range tests {
		if got := Plan(tt.mode, tt.env); got != tt.want {
			t.Errorf("Plan(%v, %+v) = %+v, want %+v", tt.mode, tt.env, got, tt.want)
		}
	}
}

func TestDetectEnv(t *testing.T) {
	tests := []struct {
		name  string
		vars  map[string]string
		goos  string
		tools []string
		want  Env
	}{
		{"linux without tools", nil, "linux", nil, Env{}},
		{"linux with xclip", nil, "linux", []string{"xclip"}, Env{Native: true}},
		{"wayland", nil, "linux", []string{"wl-copy"}, Env{Native: true}},
		{"xsel", nil, "freebsd", []string{"xsel"}, Env{Native: true}},
		{"clip.exe does not count", nil, "linux", []string{"clip.exe"}, Env{}},
		{"windows", nil, "windows", nil, Env{Native: true}},
		{"darwin", nil, "darwin", nil, Env{Native: true}},
		{"ssh tty", map[string]string{"SSH_TTY": "/dev/pts/1"}, "linux", []string{"xclip"}, Env{SSH: true, Native: true}},
		{"ssh connection", map[string]string{"SSH_CONNECTION": "1.2.3.4 5 6.7.8.9 22"}, "linux", nil, Env{SSH: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			getenv := func(k string) string { return tt.vars[k] }
			lookPath := func(name string) (string, error) {
				for _, tool := range tt.tools {
					if tool == name {
						return "/usr/bin/" + name, nil
					}
				}
				return "", errors.New("not found")
			}
			if got := DetectEnv(getenv, tt.goos, lookPath); got != tt.want {
				t.Errorf("DetectEnv = %+v, want %+v", got, tt.want)
			}
		})
	}
}
