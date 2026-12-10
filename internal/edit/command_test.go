package edit

import "testing"

func TestParseCommand(t *testing.T) {
	tests := []struct {
		line string
		want Invocation
		ok   bool
		err  bool
	}{
		{":w", Invocation{ID: CmdWrite, Word: "w"}, true, false},
		{"write", Invocation{ID: CmdWrite, Word: "write"}, true, false},
		{": w  out.yaml ", Invocation{ID: CmdWriteAs, Arg: "out.yaml", Word: "w"}, true, false},
		{":w a b", Invocation{ID: CmdWriteAs, Arg: "a b", Word: "w"}, true, false},
		{":w ~/x.yaml", Invocation{ID: CmdWriteAs, Arg: "~/x.yaml", Word: "w"}, true, false},
		{":q", Invocation{ID: CmdQuit, Word: "q"}, true, false},
		{"quit", Invocation{ID: CmdQuit, Word: "quit"}, true, false},
		{":wq", Invocation{ID: CmdWriteQuit, Word: "wq"}, true, false},
		{":x", Invocation{ID: CmdWriteQuit, Word: "x"}, true, false},
		{":q!", Invocation{ID: CmdForceQuit, Word: "q!"}, true, false},
		{":reload", Invocation{ID: CmdReload, Word: "reload"}, true, false},
		{":e!", Invocation{ID: CmdReload, Word: "e!"}, true, false},
		{":default", Invocation{ID: CmdInsertDefault, Word: "default"}, true, false},
		{":dup", Invocation{ID: CmdDuplicate, Word: "dup"}, true, false},
		{":duplicate", Invocation{ID: CmdDuplicate, Word: "duplicate"}, true, false},
		{":rename", Invocation{ID: CmdRenameKey, Word: "rename"}, true, false},
		{":next", Invocation{ID: CmdNextObject, Word: "next"}, true, false},
		{":n", Invocation{ID: CmdNextObject, Word: "n"}, true, false},
		{":prev", Invocation{ID: CmdPrevObject, Word: "prev"}, true, false},
		{":p", Invocation{ID: CmdPrevObject, Word: "p"}, true, false},
		{":objects", Invocation{ID: CmdObjects, Word: "objects"}, true, false},
		{":o", Invocation{ID: CmdObjects, Word: "o"}, true, false},
		{":newobj", Invocation{ID: CmdNewObject, Word: "newobj"}, true, false},
		{":dupobj", Invocation{ID: CmdDupObject, Word: "dupobj"}, true, false},
		{":delobj", Invocation{ID: CmdDelObject, Word: "delobj"}, true, false},
		{":objup", Invocation{ID: CmdMoveObjUp, Word: "objup"}, true, false},
		{":objdown", Invocation{ID: CmdMoveObjDown, Word: "objdown"}, true, false},
		{":q now", Invocation{ID: CmdQuit, Word: "q"}, true, true},
		{"undo", Invocation{}, false, false},
		{":sav", Invocation{}, false, false},
		{"", Invocation{}, false, false},
	}
	for _, tt := range tests {
		got, ok, err := ParseCommand(tt.line)
		if got != tt.want || ok != tt.ok || (err != nil) != tt.err {
			t.Errorf("ParseCommand(%q) = %+v, %v, %v", tt.line, got, ok, err)
		}
	}
}

func TestParseCommandJump(t *testing.T) {
	tests := []struct {
		line    string
		objects int
		want    Invocation
		ok      bool
	}{
		{":svc", 3, Invocation{ID: CmdJump, Arg: "svc", Word: "svc"}, true},
		{":Deployment/web", 2, Invocation{ID: CmdJump, Arg: "Deployment/web", Word: "Deployment/web"}, true},
		{":nginx conf", 2, Invocation{ID: CmdJump, Arg: "nginx conf", Word: "nginx"}, true},
		{":svc", 1, Invocation{}, false},
		{":w", 3, Invocation{ID: CmdWrite, Word: "w"}, true}, // a command word wins over a name
		{":n", 3, Invocation{ID: CmdNextObject, Word: "n"}, true},
		{"", 3, Invocation{}, false},
	}
	for _, tt := range tests {
		got, ok, err := ParseCommandIn(tt.line, tt.objects)
		if got != tt.want || ok != tt.ok || err != nil {
			t.Errorf("ParseCommandIn(%q, %d) = %+v, %v, %v", tt.line, tt.objects, got, ok, err)
		}
	}
}
