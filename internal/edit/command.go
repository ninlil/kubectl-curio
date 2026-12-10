package edit

import (
	"fmt"
	"strings"
)

// CmdID is a direct command of the editor's command line.
type CmdID int

// The direct commands.
const (
	CmdWrite CmdID = iota + 1
	CmdWriteAs
	CmdQuit
	CmdWriteQuit
	CmdForceQuit
	CmdReload
	CmdInsertDefault
	CmdDuplicate
	CmdRenameKey
	CmdMoveUp
	CmdMoveDown
	CmdNextObject
	CmdPrevObject
	CmdObjects
	CmdNewObject
	CmdDupObject
	CmdDelObject
	CmdMoveObjUp
	CmdMoveObjDown
	CmdDiff
	CmdClean
	CmdCleanAll
	CmdRevert
	CmdDecode
	CmdJump // not a command: a kind or name to jump to
)

// Invocation is a parsed command line.
type Invocation struct {
	ID   CmdID
	Arg  string // the file of :w FILE
	Word string // the command word as typed
}

// commands maps the words (names and aliases) to their command.
var commands = map[string]CmdID{
	"w": CmdWrite, "write": CmdWrite,
	"q": CmdQuit, "quit": CmdQuit,
	"wq": CmdWriteQuit, "x": CmdWriteQuit,
	"q!":     CmdForceQuit,
	"reload": CmdReload, "e!": CmdReload,
	"default": CmdInsertDefault,
	"dup":     CmdDuplicate, "duplicate": CmdDuplicate,
	"rename": CmdRenameKey,
	"up":     CmdMoveUp, "down": CmdMoveDown,
	"n": CmdNextObject, "next": CmdNextObject,
	"p": CmdPrevObject, "prev": CmdPrevObject,
	"objects": CmdObjects, "o": CmdObjects,
	"newobj": CmdNewObject, "dupobj": CmdDupObject, "delobj": CmdDelObject,
	"objup": CmdMoveObjUp, "objdown": CmdMoveObjDown,
	"diff": CmdDiff, "clean": CmdClean, "cleanall": CmdCleanAll, "revert": CmdRevert, "decode": CmdDecode,
}

// ParseCommand parses a command line: a leading ":" and spaces are
// ignored, the first word picks the command. Only :w takes an argument,
// the rest of the line as typed. ok is false when the first word is no
// command, so the palette's filter takes over.
func ParseCommand(line string) (inv Invocation, ok bool, err error) {
	return ParseCommandIn(line, 1)
}

// ParseCommandIn is ParseCommand for a file with objects objects. In a
// file with several objects a word that is no command is a CmdJump to the
// object it names; a command word always wins.
func ParseCommandIn(line string, objects int) (inv Invocation, ok bool, err error) {
	line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), ":"))
	word, arg, _ := strings.Cut(line, " ")
	arg = strings.TrimSpace(arg)
	id, known := commands[word]
	if !known {
		if objects > 1 && line != "" {
			return Invocation{ID: CmdJump, Arg: line, Word: word}, true, nil
		}
		return Invocation{}, false, nil
	}
	inv = Invocation{ID: id, Word: word}
	switch {
	case id == CmdWrite && arg != "":
		inv.ID, inv.Arg = CmdWriteAs, arg
	case arg != "":
		return inv, true, fmt.Errorf(":%s takes no argument", word)
	}
	return inv, true, nil
}
