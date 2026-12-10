package edit

import (
	"errors"
	"reflect"
	"testing"
)

func TestExternalEditor(t *testing.T) {
	env := func(vars map[string]string) func(string) string { return func(k string) string { return vars[k] } }
	have := func(names ...string) func(string) (string, error) {
		return func(n string) (string, error) {
			for _, h := range names {
				if h == n {
					return "/usr/bin/" + n, nil
				}
			}
			return "", errors.New("not found")
		}
	}
	tests := []struct {
		vars  map[string]string
		found []string
		goos  string
		want  []string
		err   error
	}{
		{map[string]string{"VISUAL": "code --wait", "EDITOR": "vim"}, nil, "linux", []string{"code", "--wait"}, nil},
		{map[string]string{"EDITOR": "vim"}, nil, "linux", []string{"vim"}, nil},
		{map[string]string{"EDITOR": "  "}, []string{"nano"}, "linux", []string{"nano"}, nil},
		{nil, []string{"vi", "nano"}, "linux", []string{"vi"}, nil},
		{nil, []string{"notepad"}, "windows", []string{"notepad"}, nil},
		{nil, []string{"vi"}, "windows", nil, ErrNoEditor},
		{nil, nil, "linux", nil, ErrNoEditor},
	}
	for _, tt := range tests {
		got, err := ExternalEditor(env(tt.vars), have(tt.found...), tt.goos)
		if !reflect.DeepEqual(got, tt.want) || !errors.Is(err, tt.err) {
			t.Errorf("%v %v %s: %q, %v", tt.vars, tt.found, tt.goos, got, err)
		}
	}
	if ErrNoEditor.Error() != "no editor found; set $EDITOR" {
		t.Error(ErrNoEditor)
	}
}

func TestSplitCommand(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"vim", []string{"vim"}},
		{"  code  --wait ", []string{"code", "--wait"}},
		{`"/Applications/My Editor/bin/ed" -w`, []string{"/Applications/My Editor/bin/ed", "-w"}},
		{`emacs -nw --eval '(setq x "y")'`, []string{"emacs", "-nw", "--eval", `(setq x "y")`}},
		{`a''b ""`, []string{"ab", ""}},
		{"vim $HOME;rm", []string{"vim", "$HOME;rm"}},
		{"", nil},
	}
	for _, tt := range tests {
		if got := SplitCommand(tt.in); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("SplitCommand(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestTempSuffix(t *testing.T) {
	tests := []struct {
		name   string
		scalar bool
		want   string
	}{
		{"nginx.conf", true, ".conf"},
		{"app.properties", true, ".properties"},
		{"image", true, ".txt"},
		{"resources", false, ".yaml"},
		{"[0]", false, ".yaml"},
		{"weird.ext with space", true, ".txt"},
	}
	for _, tt := range tests {
		if got := TempSuffix(tt.name, tt.scalar); got != tt.want {
			t.Errorf("TempSuffix(%q, %v) = %q, want %q", tt.name, tt.scalar, got, tt.want)
		}
	}
}
