# Saving, reviewing and reverting

How the [editor](editor.md) writes your changes back to the file, how to see
what a save will change before it happens, and how to undo a change to one
field or keep a copy of the original file.

## Saving, reloading and quitting

- `ctrl+s` or `:w` saves. Objects that did not change are written back byte
  for byte. A changed object is **patched** when it can be: when only values
  changed, the new text replaces each old value in place, and when entries
  were deleted (`x`, `:clean`) their lines are deleted, so comments, blank
  lines, indentation, quoting and line endings stay and the diff holds the
  changed lines only. An object that also got a new entry, element, list
  change or moved key is **written again** with the file's indentation, line
  endings and comments: blank lines inside it are lost and lists are indented
  under their key. A patch that does not parse back to what you edited falls back to the
  rewrite, so a save never changes content. `D` shows which of the two a
  save does, see [Reviewing a save](#reviewing-a-save).
- The file is replaced atomically and keeps its mode; a symlink is written
  through to its target.
- When the file changed on disk since it was read, you are asked to
  overwrite, reload or cancel. With errors you are asked once whether to
  save anyway.
- `ctrl+r` or `:reload` reads the file again, asking first when there are
  unsaved changes. An object piped in with `-f -` has no file: see
  [Editing a piped object](editor-pipes.md#editing-a-piped-object).
- `q` or `ctrl+x` quits and asks when there are unsaved changes (save,
  quit without saving, or stay). `ctrl+c` and `:q!` quit at once.
- With `--print` the YAML is printed after quitting with `q`.
- `u` and `U` undo and redo up to 200 steps; undoing back to the saved
  state makes the file clean again.
- With `--backup` the status line says `saved FILE, backup FILE~`, see
  [Backups](#backups).

## Ordering on save

If any editable object uses `conventional` or `alpha` display order
(selected with `--order` or `o`), saving asks:

- `f`: save with the existing file key order, including any explicit
  normalization already done.
- `d`: save using each editable object's display order. Conventional-mode
  objects are normalized conventionally; alpha-mode objects alphabetically.
  File-mode objects and objects without a usable schema keep their key order.
- `esc`: cancel without saving or reordering.

This applies to `ctrl+s`, `:w`, Save As and save-and-quit, after any
error or overwrite confirmation. Reordering is undoable per object and does
not change the current selection. Maps keep their entry order, and the outer
`List` wrapper is not reordered.

## Reviewing a save

`D` (or `:diff`) opens a read-only overlay with a unified diff of the file
as it was loaded or last saved against what a save would write. It covers
every object and the whole file, so a moved, added or deleted object shows
too. The title says `diff: +3 -2`, or `no changes`; hunks start with
`@@ -a,b +c,d @@`, lines start with `+`, `-` or a space (so the meaning never
depends on color) and a number column shows the line, which goes away on
narrow screens. For a new file the diff is against nothing, for `<stdin>`
against the text that was read.

| Key | Action |
|-----|--------|
| `up` `down`, `j` `k`, `pgup` `pgdn`, `g` `G` | scroll |
| `n` `N` | next and previous hunk |
| `esc`, `q`, `D` | close |

The wheel scrolls the overlay and a click inside does nothing. The diff is
a snapshot made when it opens; press `D` again for a new one.

## Reverting a field

`r` (or `:revert`) puts the highlighted row back to its value in the file as
last loaded or saved: a changed value or subtree gets its old value back, an
added key or element is removed and a deleted key is restored where it was.
It works where the `●` marker shows, and says `nothing to revert` on a row
that did not change, `select a field to revert` on the object row and `this
row is read-only` on a hidden field. It is one undo step. In edit mode `esc`
reverts the text instead, and `r` is text.

## Backups

`--backup` (or `KUBECTL_CURIO_BACKUP=1`) keeps the file's previous bytes as
`FILE~` next to it before the **first** save to that path in a session; later
saves leave the backup alone, so `FILE~` is the file as the session found it.
That also holds for a save as over an existing file and for an overwrite
after the file changed on disk (the bytes that were on disk are kept).
A new file and `<stdin>` have no previous bytes, so no backup. The copy
keeps the file's mode and is written atomically; when it cannot be written
the save fails with `backup FILE~: REASON` and the file is not touched.
Without `-f` the flag is a usage error (the environment variable is then
ignored).
