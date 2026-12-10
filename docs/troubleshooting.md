# Troubleshooting and limits

What to do when something does not work, and what curio does not do (yet).

## Troubleshooting

- `--debug-log FILE` appends the timings and errors of the cluster requests to a file; nothing is written to the screen.
- If some API groups are down (for example an aggregated API), the rest still works; the header says how many are unavailable and `?` lists them.
- `kubectl-curio` needs an interactive terminal, except with `-f FILE --check`. With `-f -` stdin is the object and the keys come from the terminal, and `--print` lets stdout be redirected (see [Pipelines](editor-pipes.md)).
- The terminal must be at least 60x10 characters; below that a message asks for more room.
- `-f` reads the OpenAPI document of each object's group-version from the cluster. An object whose group is not served (a CRD that is not installed, a typo in `apiVersion`) cannot be opened and is listed with the reason; give the CRD with `--schema FILE` (see [Schemas from CRD files](editor-schemas.md)).
- No cluster at all: browsing and editing built-in kinds need one, but kinds whose CRD comes from a file work without it.
- Colors unreadable, or boxes drawn with odd characters: see [Colors and characters](themes.md).
- Copying does nothing: the terminal may not support OSC 52; see [Mouse and clipboard](mouse-and-clipboard.md).

## Limits

- Objects without a schema (an unknown kind, an apiVersion the cluster does
  not serve, a document that is not a Kubernetes object) are listed but
  cannot be opened; they are saved as they were. Editing plain YAML is not
  planned. Typed lists such as `DeploymentList` and a `List` inside a `List`
  are not expanded.
- Objects are checked one by one; nothing is checked across objects (a
  Service selector against the Deployments, references to ConfigMaps).
- A `List` is patched like a document when its items are the same objects in
  the same order; items that were added, removed or moved rewrite it, so its
  sequences take the indentation of the YAML library. The `---` lines and
  comment-only documents of a multi-document file stay.
- JSON files can be opened but not saved; use `--print`.
- Stdin input is limited to 32 MiB. A live object brings `status`,
  `managedFields` and other server fields: read-only ones are hidden or not
  editable, and `:clean` or `:cleanall` removes what `kubectl apply` does not
  want.
- Adding an entry, a list element or a key, and changing a list, still
  rewrite the changed object: blank lines inside it are lost and list
  indentation follows the YAML library. Value changes and deletions are
  patched in place. Inserting entries in place is not built.
- Defaults are inserted for single values only, not for objects or lists.
- The view settings are not remembered after quitting and the header does not
  show that `z` hides fields.
- CRDs in the edited file are read at open and reload only; the CRD object
  itself needs the cluster's `apiextensions.k8s.io/v1` schema.
- `alt+up` and `alt+down` may not reach the program in some terminals
  (macOS Terminal.app without Option as Meta, tmux without `xterm-keys`);
  `:up` and `:down` (or the command line entries) do the same. They have
  not been checked terminal by terminal.
