# kubectl-curio documentation

This folder holds the user documentation of `kubectl curio`. Start with the
[project README](../README.md) for what the tool is, how to install it and a
quick start; the pages below go into the details.

## Schema browser

| Page | Covers |
|------|--------|
| [Browsing schemas](browsing.md) | naming resources, keys, find, field order, small terminals |
| [Mouse and clipboard](mouse-and-clipboard.md) | wheel, clicks, drag-to-copy, the `y` copy overlay, `--mouse`, `--clipboard`, OSC 52 |
| [Colors and characters](themes.md) | `--theme`, truecolor detection, `NO_COLOR`, ASCII fallback |

## The file editor

`kubectl curio -f FILE` edits a YAML file as a schema-aware tree. It writes
files only, never the cluster.

| Page | Covers |
|------|--------|
| [The file editor](editor.md) | starting, flags, browse and edit mode, every key, values, hidden fields, view settings, decoded base64, find, the command line, the mouse |
| [Maps, lists and subtrees](editor-maps-lists.md) | labels, annotations and `data`; lists of values and objects; `$EDITOR`; copy and paste |
| [Files with several objects](editor-objects.md) | `---` documents and `List` files, switching, the objects list, adding, duplicating, deleting and moving objects |
| [New files](editor-new.md) | starting a new object from a skeleton, from the command line or the schema browser |
| [Saving, reviewing and reverting](editor-saving.md) | minimal-diff saving, key order on save, the diff view, reverting a field, `--backup` |
| [Problems and --check](editor-problems.md) | what is checked, markers and the problems list, `--relax`, checking files in CI |
| [Schemas from CRD files](editor-schemas.md) | `--schema FILE` and CRDs in the edited file, for kinds the cluster does not have |
| [Pipelines](editor-pipes.md) | `-f -`, `--print`, `:clean` and `:cleanall` for a `kubectl get` to `kubectl apply` round trip |

## Help

| Page | Covers |
|------|--------|
| [Troubleshooting and limits](troubleshooting.md) | `--debug-log`, unavailable API groups, terminal requirements, known limits |

## Common tasks

| I want to… | Read |
|------------|------|
| see which fields a resource or CRD has | [Browsing schemas](browsing.md) |
| fix a manifest that `kubectl apply` rejects | [The file editor](editor.md), [Problems and --check](editor-problems.md) |
| write a new manifest from scratch | [New files](editor-new.md) |
| edit a live object and apply it again | [Pipelines](editor-pipes.md) |
| check manifests in CI | [Checking files without a terminal](editor-problems.md#checking-files-without-a-terminal) |
| edit a custom resource without its CRD installed | [Schemas from CRD files](editor-schemas.md) |
| see what a save will change | [Reviewing a save](editor-saving.md#reviewing-a-save) |

## Writing documentation

- One topic per page; add every new page to the tables above.
- Link between pages with relative paths, for example
  `[Backups](editor-saving.md#backups)`.
- When keys, commands, flags, checks or messages change, update the page that
  describes them in the same change. The key tables follow the editor's key
  map (`editKeyMap` in `internal/tui/editkeys.go`) and the command list
  (`internal/edit/command.go`); the flags follow `settings` in `main.go`.
