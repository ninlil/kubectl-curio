# Files with several objects

The [editor](editor.md) opens files with several objects, such as a
Deployment and its Service, one object at a time.

A file can hold several objects: documents separated by `---`, or the
`v1` `List` that `kubectl get deploy,svc -o yaml` writes (its `items` are the
objects). The editor shows one object at a time; the header says which:
`2/3 Service web (v1)`.

- `}` and `{` (or `:n` and `:p`) go to the next and previous object. They do
  not wrap: `last object` and `first object` say you are at an end. Each
  object keeps its cursor, expansion, order, hidden fields, scroll position and
  undo history. Switching is refused while a value is being edited.
- `:svc`, `:web` or `:Deployment/web` jump to the object whose kind or name
  matches, starting after the current one.
- `:objects` (`:o`) opens the list of the file's objects: number, state, kind,
  name, namespace and version (the version, then the namespace, are left out
  on narrow terminals). The state is a word or glyphs: `●` changed, `✗2`
  errors, `!1` warnings, `?` schema not loaded yet, `not an object`, or why
  the object cannot be opened. Type to filter by kind, name or namespace,
  `up`/`down` move, `enter` opens the object, `esc` clears the filter and
  then closes the list. In the list, the wheel moves one entry and a click
  only highlights one. `ctrl+n` adds an object after the highlighted one,
  `ctrl+d` deletes it after asking, `alt+up` and `alt+down` move it.
  Two always-visible footer lines show navigation, open/close, new, delete
  and move shortcuts, even at 60x10. `?` remains filter text.
- Adding (`ctrl+n` in the list, `:newobj`) opens the resource picker; the new
  object is a skeleton of the kind (as for a new file), inserted after the
  highlighted object, as an item when that one is an item of a `List` and as
  a new `---` document otherwise. It opens with the cursor on `metadata.name`.
  `:dupobj` inserts a copy after the object, with `-copy`, `-copy2`, … added
  to a `metadata.name` that is a string until no object of the same kind and
  namespace has it. The last object of a file cannot be deleted.
- Moving swaps the object with its neighbour: the objects change places, the
  `---` lines, comment-only documents and the keys of a `List` stay where they
  are, and objects you did not change keep their text.
- `u`/`U` undo and redo in the order the changes were made, whichever object
  they were made in: the last change, an object added, deleted, duplicated
  or moved included, is undone first, and the screen goes to that object. A
  deleted object comes back with its own undo history.
- The schemas of the other apiVersions load in the background. An object
  whose schema cannot be loaded, or that is not a Kubernetes object, cannot
  be opened; it is skipped by `}` and `{`, saved as it was, and counts as an
  error when saving.
- `--print` prints the whole file as it would be saved.
