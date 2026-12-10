# Maps, lists and subtrees

How to grow and reshape an object in the [editor](editor.md): entries of
maps such as labels and `data`, elements of lists, whole subtrees edited in
your own editor, and copying values from one place to another.

## Maps: labels, annotations, data

Maps such as `labels`, `annotations`, `nodeSelector`, `matchLabels` and the
`data` of ConfigMaps and Secrets are rows with one entry per key.

- `a` on the map or one of its entries adds an entry in two steps: a `key:`
  prompt first, then the value. `enter`, `tab`, `up` and `down` accept the
  key; `esc` at either step adds nothing. The whole add is one undo step.
  New entries go at the end of the map.
- The key is checked where it is: label keys like `app.kubernetes.io/name`,
  annotation keys, and ConfigMap and Secret keys each have their own rules.
  A key that already exists is refused.
- `enter` edits the value of an entry, `x` deletes the entry, and
  `:rename` changes its key in place, keeping its position, value and
  comments.
- Maps whose values are objects or lists are edited as YAML with `e`.

## Lists

- **Lists of texts and numbers** (`args`, `command`): `a` appends an element
  and opens edit mode on it; `esc` drops it again.
- **Lists of objects** (`containers`, `ports`, `env`, `volumes`): `a` on the
  list adds an empty element at the end, `a` on an element adds one after
  it. The cursor goes to its first required field (else its first field)
  and opens edit mode there when it is text. `esc` before anything is
  filled in drops the element; moving away keeps it as `{}`.
- Elements are labelled with their keys: `[0] nginx` for a container,
  `[0] 8080/TCP` for a port, else by `name`, else just `[0]`.
- `:dup` duplicates an element after itself. A text name gets `-copy`,
  `-copy2`, … so it stays unique; other duplicate keys show up as problems.
- `alt+up` and `alt+down` (or `:up` and `:down`) swap an element with its
  neighbour; the cursor and the open rows go with it. Each move is one undo
  step.
- Deleting the last field of an element leaves `{}`; `x` on the element
  removes it.

## Editing in your own editor

`e` opens the selected value in your editor: a text as plain text, an
object, list or map as YAML without its key. `enter` on a multi-line text
does the same. The editor is `$VISUAL`, else `$EDITOR`, else `vi` or `nano`
(`notepad` on Windows); the variable may hold arguments, such as
`code --wait`, and is run without a shell.

- The temporary file is created with mode 0600 (it can hold Secret data)
  and removed in every case. Its extension follows the key when it has one
  (`nginx.conf`), else `.txt` for texts and `.yaml` for subtrees.
- When you save and quit the editor, the value is set as one undo step.
  `no change` means the text was the same.
- Invalid YAML or a value of the wrong shape (a list where a mapping
  belongs) keeps the old value and shows `press e to fix it`; `e` on the
  same row reopens your text. An editor that exits with an error changes
  nothing.
- Problems deeper inside a subtree are accepted and shown as problems, as
  for any other change.
- One trailing newline added by the editor is removed from texts that had
  none.

## Copy and paste

`y` opens the copy overlay for the selected row:

| Key | Copies |
|-----|--------|
| `v` | the value, or the subtree as YAML (set rows only) |
| `p` | the field path |
| `d` | the description |
| `s` | the summary |
| `t` | the defining type |
| `x` | the extensions |
| `a` | everything |

`yy` copies the first entry: the value of a set row, the path of an unset
one. Copied text goes to the clipboard like any copy (see the
[Mouse and clipboard](mouse-and-clipboard.md)), and `yy` also keeps the value with
its type for pasting. The other entries copy text only.

`p` pastes after, `P` before:

| Target | Result |
|--------|--------|
| a field of the same type | replaced, or created when unset; checked like typing |
| a list element | inserted after it (`P`: before) |
| a list | appended (`P`: first); created when unset |
| an object of the same type | replaced or created |
| a map of the same type | replaced; every key and value is checked |

A copy of another type is refused, such as
`the copy is a Container, not a ResourceRequirements`. A paste is one undo
step and a failed paste changes nothing. `p` never reads the system
clipboard; to paste text from elsewhere, use the terminal's paste in edit
mode.
