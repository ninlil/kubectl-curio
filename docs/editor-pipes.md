# Pipelines: stdin, --print and clean for apply

curio never reads live objects from the cluster. To edit one, pipe it in
from `kubectl get`, change it in the [editor](editor.md), and pipe the result
on to `kubectl apply`.

## Editing a piped object

`kubectl curio -f -` reads the object from stdin to the end, then opens it
like a file. The tool never asks the cluster for objects; piping
`kubectl get -o yaml` is the way to edit a live one. The header shows
`<stdin>` where a file name would be. Several objects (`kubectl get
deploy,svc -o yaml`, a `List`) open like any file with several objects. The
object's schema still comes from the cluster, so the cluster is read for
definitions only.

Keys come from the terminal, not from stdin, so everything works as with a
file, with these differences because `<stdin>` is not a file:

- `ctrl+s` and the palette entry `save` ask for a file name (`save as:`);
  `:w FILE` is the same. `:w` without a name says `<stdin> has no file; use
  :w FILE` and does nothing. After a save as the object is a normal file:
  `ctrl+s` saves it, `ctrl+r` reloads it and the header shows its name. The
  rules of save as are the same as everywhere: an existing file asks before
  it is overwritten, the directory must exist and `.json` is refused.
- `ctrl+r`, `:reload` and `:e!` say `<stdin> cannot be read again; save it
  with :w FILE first`.
- `q` and `ctrl+x` quit at once when nothing changed, otherwise they ask
  `<stdin> has unsaved changes.` with `y` save as, `n` quit without saving
  and `esc` stay. `:wq` and `:x` ask for a file name and quit after saving.
  `ctrl+c` and `:q!` quit at once.
- Nothing is written anywhere unless you save as; there is no temporary
  copy.

`--print` is how the result leaves the program. When stdout is not a
terminal the screen is drawn on the terminal itself (`/dev/tty`), so stdout
carries only the YAML:

```sh
kubectl get deploy web -o yaml | kubectl curio -f - --print | kubectl apply -f -
```

The YAML is printed after `q` (also after "quit without saving", because for
a pipeline the text is the result and the choice only means "no file"). It
is the whole input with your changes, byte for byte where nothing changed.
`ctrl+c` and `:q!` print nothing and exit with status 0, which is how to
abort a pipeline; with no input `kubectl apply` fails by itself. The same
rule holds for `-f FILE --print` with a redirected stdout. An object from
`kubectl get` brings `status` and server fields; `:clean` (or `:cleanall`
for a `List`) removes them before you quit, see
[Cleaning an object for apply](#cleaning-an-object-for-apply).

Errors, all with exit status 1: stdin is a terminal (`-f - reads the object
from a pipe, for example: ...`), stdin is empty (`nothing to read on stdin;
did the command before the pipe fail?`), stdin has no objects
(`<stdin> has no objects`) or is larger than 32 MiB, a YAML syntax error
(`<stdin>: yaml: line N: ...`). `--api-version` cannot be used with `-f -`.
JSON on stdin (`kubectl get -o json`) opens like a JSON file: it can be
edited and printed with `--print`, but not saved.

## Cleaning an object for apply

An object from `kubectl get -o yaml` carries what the cluster added, which
`kubectl apply` does not want. `:clean` removes it from the current object,
as one undo step, and the status line says what happened (`cleaned: removed
11 fields`, or `nothing to clean`). `:cleanall` does it for every object of
the file after asking (`Clean 4 objects (23 fields)?`; objects without a
usable schema are skipped and counted); each object is its own undo step. There is no key:
it is a rare action, reached from the `:` palette.

What goes, in the root and in every `metadata` (also `spec.template.metadata`):

- the root `status`, and the fields the API server writes: `uid`,
  `resourceVersion`, `generation`, `creationTimestamp` (also
  `creationTimestamp: null`), `deletionTimestamp`,
  `deletionGracePeriodSeconds`, `selfLink` and `managedFields`;
- the annotations `kubectl.kubernetes.io/last-applied-configuration` and
  `deployment.kubernetes.io/revision`;
- an `annotations` map, or the `metadata` of a pod template, that the clean
  left empty. The root `metadata` stays.

Other fields of a live object (`spec.clusterIP`, `spec.nodeName`) stay: they
are valid input to `kubectl apply`. A `List`'s own keys are not touched.

```sh
kubectl get deploy web -o yaml | kubectl curio -f - --print | kubectl apply -f -
```

with `:cleanall` before `q` is the whole round trip.
