# The file editor

`kubectl curio -f FILE` opens the Kubernetes objects of a YAML file as a tree
of their schema and lets you change them. Every value is checked against the
schema your cluster publishes and against Kubernetes rules the schema does
not describe. The editor writes the file only; it never changes the cluster,
which it reads only for the OpenAPI schema of the object.

This page covers starting the editor, its modes, keys and values, and what
the tree shows. The other editor pages are listed in the
[documentation index](README.md#the-file-editor).

## Starting the editor

| Command | What it does |
|---------|--------------|
| `kubectl curio -f deploy.yaml` | edits the object in `deploy.yaml` |
| `kubectl curio -f deploy.yaml spec.template.spec.containers.image` | opens with the cursor on that field (list elements are skipped in the path) |
| `kubectl curio -f new.yaml deploy` | `new.yaml` does not exist: starts a new Deployment, see [New files](editor-new.md) |
| `kubectl curio -f new.yaml hpa --api-version autoscaling/v1` | a new object of another API version |
| `kubectl get deploy web -o yaml \| kubectl curio -f -` | edits the object read from stdin, see [Editing a piped object](editor-pipes.md#editing-a-piped-object) |
| `kubectl curio -f deploy.yaml --print` | prints the edited YAML after quitting with `q` |
| `kubectl curio -f deploy.yaml --check` | no screen: prints the problems, for scripts and CI |
| `kubectl curio -f deploy.yaml --relax` | reports the curated Kubernetes rules as warnings, see [Problems](editor-problems.md#problems) |
| `kubectl curio -f deploy.yaml --backup` | keeps the file's previous bytes as `deploy.yaml~`, see [Backups](editor-saving.md#backups) |
| `kubectl curio -f widget.yaml --schema crd.yaml` | uses the CRDs in `crd.yaml`, see [Schemas from CRD files](editor-schemas.md) |
| `kubectl curio deploy`, then `ctrl+n` | on the schema browser: starts a new object of that resource in a file you name, see [New files](editor-new.md) |

The object's `apiVersion` and `kind` pick its schema: one OpenAPI request, no
discovery. A new file needs discovery to resolve the resource name, as
browsing does. Without `--order` the editor keeps the key order of the file;
`--order conventional` or `alpha` change the display order. Saving then asks
whether to keep the existing YAML key order or persist the displayed order
(see [Ordering on save](editor-saving.md#ordering-on-save)).

On opening an object, populated objects, lists and maps (including labels
and annotations) are expanded so their values are visible in the tree.
Unset containers stay collapsed, and hidden system and status fields stay
hidden until you press `.`. You can still collapse any branch manually.

Flags and environment variables:

| Flag | Environment | Meaning |
|------|-------------|---------|
| `-f FILE`, `--filename FILE` | | the file to edit; `-f -` reads stdin (`./-` is a file named `-`) |
| `--print` | | print the edited YAML on exit with `q` |
| `--check` | | check without a terminal; exit 0, 1 or 2 |
| `--relax` | `KUBECTL_CURIO_RELAX` | curated Kubernetes rules are warnings, not errors |
| `--backup` | `KUBECTL_CURIO_BACKUP` | with `-f`: keep the previous bytes of the file as `FILE~` |
| `--schema FILE` | | read the CRDs in FILE for their schemas; repeatable |
| `--api-version VERSION` | | only with a new file: the version of the resource |
| `--order MODE` | | `file` (default with `-f`), `conventional` or `alpha` |

`--kubeconfig` and `--context` work as in kubectl. `--theme` is described in
[Colors and characters](themes.md), `--mouse` and `--clipboard` in
[Mouse and clipboard](mouse-and-clipboard.md).

## Browse mode and edit mode

The editor has two modes:

- **Browse mode** is the default. The cursor moves over rows and every key
  is a command. Booleans, choices and numbers are changed here with single
  keys.
- **Edit mode** is a text input in place of one value, opened with `enter`
  on a text or number value. Every key is text, including `q`, `a`, `x`,
  `:`, `/`, `?` and `y`. Only these keys leave it:

  | Key | In edit mode |
  |-----|--------------|
  | `enter` | commit |
  | `esc` | revert and leave |
  | `up` `down` | commit and move |
  | `tab` `shift+tab` | commit and edit the next or previous value |
  | `ctrl+s` | commit and save |
  | `ctrl+c` | quit at once without saving |

Text that does not fit the schema stays in the input with an `error:` line
until it is fixed or reverted; after a failed commit it is checked on every
key, so the error goes away as soon as the text is valid.

## Keys

All keys of browse mode. `?` (or `F1`) shows them in the editor, and `:`
lists them with their names, see [Command line](#command-line).

Moving:

| Key | Action |
|-----|--------|
| `up` `down`, `k` `j` | move |
| `pgup` `pgdn`, `ctrl+u` `ctrl+d` | page up and down |
| `g` `G`, `home` `end` | first and last row |
| `right` `l` | expand, or step into an open row |
| `left` `h` | collapse, or go to the parent |
| `backspace` | go to the parent |
| `*` | expand everything set below the row |
| `tab` `shift+tab` | next and previous editable value |

Changing values:

| Key | Action |
|-----|--------|
| `enter` | edit a text or number, toggle a boolean, pick from a list of allowed values, open or close a row; a multi-line text opens in `$EDITOR` |
| `space` | toggle a boolean or a row, or step a choice |
| `+` `-` | step a number or a choice up and down; set a boolean true or false |
| `t` `f` | set a boolean true or false |
| `a` | add: a list element or a map entry, see [Maps](editor-maps-lists.md#maps-labels-annotations-data) and [Lists](editor-maps-lists.md#lists) |
| `x`, `delete` | delete the value, list, map, object or entry |
| `alt+up` `alt+down` | move a list element up or down |
| `e` | edit the text or the subtree in `$EDITOR` |
| `y` | copy overlay; `yy` copies the value, see [Copy and paste](editor-maps-lists.md#copy-and-paste) |
| `p` `P` | paste after or before |
| `u`, `ctrl+z` | undo |
| `U`, `ctrl+y` | redo |
| `r` | revert the row to its value in the file, see [Reverting a field](editor-saving.md#reverting-a-field) |

Finding and viewing:

| Key | Action |
|-----|--------|
| `/` | find, see [Find](#find) |
| `n` `N` | next and previous match |
| `esc` | clear the find |
| `!` | list of problems |
| `F8` `shift+F8` | next and previous problem |
| `i`, `d` | details overlay (small terminals) |
| `[` `]` | scroll the details pane |
| `Y` | the YAML as it would be saved, changed lines marked |
| `D` | the diff of the file as loaded or last saved against what a save writes, see [Reviewing a save](editor-saving.md#reviewing-a-save) |
| `.` | show or hide hidden fields |
| `T` | show or hide the type text of the rows, see [View settings](#view-settings) |
| `z` | show or hide the fields the object has no key for |
| `v` | view dialog: the toggles above (and decoded values on larger screens) in one place |
| `o` | change the field order: file, conventional, alpha |
| `ctrl+o` | normalize the current object's keys in conventional order |
| `ctrl+shift+o` | normalize all editable objects; asks for confirmation when the file has several objects and reports how many objects without a usable schema will be skipped |
| `}` `{` | next and previous object of a file with several objects, see [Files with several objects](editor-objects.md) |

Normalizing all objects preserves the current selection, does not save, and
is undone one object at a time with `u`. With one object, `ctrl+shift+o`
normalizes directly, like `ctrl+o`. Terminals must distinguish Ctrl+Shift+O
from Ctrl+O; otherwise select **normalize all objects** in the `:` palette.
The outer `List` wrapper is not normalized.

The rest:

| Key | Action |
|-----|--------|
| `:`, `ctrl+p` | command line, see [Command line](#command-line) |
| `ctrl+s` | save |
| `ctrl+r` | read the file again |
| `m` | mouse capture on or off |
| `?`, `F1` | help |
| `q`, `ctrl+x` | quit, asking when there are unsaved changes |
| `ctrl+c` | quit at once without saving |

## Values

- **Text** is typed in edit mode. An unset text committed empty stays unset.
- **Integers** are checked against their size (`int32`, `int64`) and the
  schema's limits, and written without leading zeros (`007` becomes `7`).
  `+` and `-` step them and stop at the limits with a notice such as
  `at the maximum 65535`.
- **Numbers** are written as integers when they have no fraction.
- **Booleans** never need typing: `enter` and `space` toggle, `+`/`t` set
  true, `-`/`f` set false. YAML 1.1 forms such as `yes` are a warning.
- **Choices** (enums) are picked from a list with `enter`, or stepped with
  `+`, `-` and `space`; the list wraps.
- **Int-or-string** values (ports, `maxSurge`) are written as integers when
  they are numbers, else as text. Percentages step within 0 to 100.
  Quantities (`500m`, `1Gi`) are checked as Kubernetes quantities.
- **Multi-line texts** show their first line and `(+N lines)`. `enter` or
  `e` opens them in your editor; they are written as `|` blocks.
- **Unset values** show `(unset)` and their type, or
  `(unset, default 3)` when the schema or the description has a default.
  `:default` inserts it.
- Changed values get a `●` marker (`*` in ASCII mode) and the header shows
  `[+]`.

## Hidden and read-only fields

Fields the API server or controllers write (`status`, `uid`,
`resourceVersion`, `managedFields`, …) and unset deprecated fields are
hidden. The header counts them; `.` shows them dimmed and read-only. Their
values are kept when saving, and `x` can still delete them (for example
`status` of an object copied from `kubectl get -o yaml`). `apiVersion` and
`kind` are fixed and marked `=`. Set deprecated fields are dimmed but can be
edited. Keys the schema does not have are read-only `unknown field` rows;
`x` deletes them.

## View settings

Three toggles change what the tree shows, never the file: `T` the type text
of the rows, `z` the fields the object has no key for, `.` the hidden
fields (see [above](#hidden-and-read-only-fields)). `v` opens a **view
dialog** with the three, each with its key and `shown` or `hidden`; on
screens with at least 13 tree rows it has a fourth line, `Decode base64`
(`b`, `on` or `off`), see [Decoded values](#decoded-values).

- **`T`**: hides the datatype text (`replicas: (unset)  integer` becomes
  `replicas: (unset)`). Names, `*`, values, `(unset, default 1)`, counts such
  as `(2)`, `(+3 lines)` and `unknown field` stay. The details, the copy
  overlay (`y`) and the YAML view still show types. A drag copies the text
  as it is displayed.
- **`z`**: hides every schema field the YAML has no key for. A key that
  exists is a row whatever its value (`0`, `false`, `""`, `null`, `[]` and
  `{}` stay). The root row, list elements, map entries and unknown keys are
  never hidden. With `.` also on, set hidden fields show and unset ones
  stay hidden. A required field that is hidden and has a problem still marks
  its parent row (the problem glyph, without the tint).
- **The dialog** is drawn in front of the tree and the details, and they
  change behind it as you toggle. A listed key toggles and the dialog stays
  open; `enter`, `esc` and `v` close it; other keys do nothing. With the
  mouse, a click on a line toggles it and a click outside closes the dialog.
  On a 60x10 terminal it has no title and leaves two rows of the tree
  visible. In the `:` palette the entries are `view options`, `type
  labels` and `unset fields`.
- **Selection**: when `z` hides the selected row, the closest visible parent
  is selected; showing the fields again keeps what is open and does not move
  the selection back. After `x` on a value with `z` on, the parent is
  selected.
- **Problems** are the same with every setting: the header counts, `!` and
  `--check` list all of them. `!`, `F8` and `shift+F8` show unset fields
  again when the problem is on one (the status line says `showing unset
  fields to navigate to problem`); a field path given at startup does the
  same.
- **Lifetime**: the settings last for the running program: they carry over
  to the other objects of the file and to a reloaded file. They are not saved and have no flag; the header does not
  say that `z` is on, so check the dialog when fields seem missing.

## Decoded values

Secret `data` and ConfigMap `binaryData` hold base64. With the decoded view
on, a value shows what it holds after the base64 text, in dim italics:

```text
password: aGVsbG8=  → "hello"
tls.crt: LS0tLS1C…  → "-----BEGIN CERTIFICATE-----" (+23 lines)
blob: AAEC/w==  → (binary, 4 bytes)
```

- `:decode` switches it on and off; the view dialog (`v`) has a `Decode base64`
  line (`b`) when the screen is tall enough, at least 13 tree rows. It is
  **off** when the program starts, and it is a view setting like `z` and
  `T`: it lasts for the running program and follows you across objects and
  reloads. Secrets on a screen can end up in a screenshot, so it is a
  deliberate act.
- UTF-8 text shows its first line, cut to fit, and how many more lines it has;
  anything else shows `(binary, N bytes)`; text that is not valid base64
  shows nothing (the value check reports it). The details pane shows the
  decoded text under `Decoded:` (up to 20 lines).
- Only what is shown changes: editing, copying (`y`), the YAML view (`Y`),
  the diff, `--print` and saving all use the base64 text, and the decoded
  text is never written to the file. A drag over rows copies the base64
  text, without the decoded part.
- ASCII mode draws `->` for the arrow.

## Find

`/` opens a find prompt on the status line. As you type, the cursor goes to
the first match after where you started; `enter` keeps the find, `esc` goes
back to where you were.

- The find looks at key names, element labels and values of the whole
  object, case-insensitive, also inside closed rows (they open when a match
  is selected). Hidden fields and unset fields are searched only while they
  are shown (`.`, `z`); a find never shows them by itself. After a toggle the
  match count and `n` follow the rows that are shown. The type labels (`T`)
  are not searched and do not change the find.
- The status line shows `/image 2/5`: the query, the match under the cursor
  and the number of matches. Matches are highlighted.
- `n` and `N` go to the next and previous match and wrap with
  `search wrapped`. `esc` in browse mode clears the find.

## Command line

`:` or `ctrl+p` opens the command line. Type a command and press `enter`,
or type to filter the list of every action with its keys and pick one with
`up`, `down`, `ctrl+p`, `ctrl+n` and `enter`. `esc` clears the line, then
closes it. Actions that do not apply to the selected row are dimmed.

Selecting an action with navigation keys or a click makes `enter` run that
action, even if the typed text also matches a command or object name.
Typing again clears that explicit selection. Without an explicit selection,
direct commands and object-name jumps take precedence over the filtered list.

| Command | Action |
|---------|--------|
| `:w`, `:write` | save |
| `:w FILE` | save as FILE; the editor then edits FILE. An existing FILE is overwritten only after asking. `~` is not expanded |
| `:q`, `:quit` | quit, asking when there are unsaved changes |
| `:wq`, `:x` | save and quit |
| `:q!` | quit without saving and without `--print` output |
| `:reload`, `:e!` | read the file again |
| `:default` | set the unset value to its default |
| `:dup`, `:duplicate` | duplicate the list element |
| `:rename` | rename the map key |
| `:up`, `:down` | move the list element, where `alt+up`/`alt+down` do not reach the program |
| `:n`, `:next`, `:p`, `:prev` | next and previous object of the file |
| `:objects`, `:o` | the list of the file's objects |
| `:newobj`, `:dupobj`, `:delobj` | add an object of a kind after the current one, duplicate it, delete it (asks first) |
| `:objup`, `:objdown` | move the object up or down the file |
| `:diff` | the diff overlay, like `D` |
| `:revert` | revert the row, like `r` |
| `:clean`, `:cleanall` | clean the object, or every object, for `kubectl apply`, see [Cleaning an object for apply](editor-pipes.md#cleaning-an-object-for-apply) |
| `:decode` | show or hide the decoded text of base64 values, see [Decoded values](#decoded-values) |
| `:svc`, `:web`, `:Deployment/web` | in a file with several objects, a word that is no command jumps to the object whose kind or name matches, after the current one |

A command word always wins over an object name.

## Mouse

With mouse capture on (the default, `m` switches it):

- The wheel moves the cursor in the tree and scrolls the details. In edit
  mode it steps a number in the input.
- A click selects a row; on the expander it opens or closes it. Dragging
  over the rows or the details copies text.
- With the view dialog open (`v`) a click on one of its lines toggles it, a
  click outside closes it without selecting a row, and the wheel and drags
  do nothing.
- In the problems list, the command line and the list of allowed values a
  click only highlights an entry and the wheel moves the highlight; `enter`
  runs it. A click outside a box closes it.
- In edit mode, at the `key:` prompt and at the find prompt, clicks and
  drags are ignored.
