# New files

The [editor](editor.md) can start a new object from the schema of any
resource, so you never have to remember which fields a kind needs.

`kubectl curio -f FILE RESOURCE` with a FILE that does not exist starts a
new object of RESOURCE (any name `kubectl explain` accepts, with
`--api-version` for another version). The editor starts with a skeleton:
`apiVersion`, `kind`, `metadata` and, when the type has one, `spec`. The
header shows `[new]` and the cursor is on `metadata.name`.

- Required fields stay unset and are listed as problems, so `!` shows what
  is missing.
- The file is created by the first save, with mode 0644. Quitting an
  untouched skeleton leaves nothing behind. The directory must exist.
- If someone creates FILE in the meantime, saving asks before overwriting
  it, and `:reload` loads it. `:reload` on a file that still does not exist
  says so and changes nothing.
- A missing FILE without a RESOURCE is an error that says how to start a
  new object.

**From the schema browser**: on the tree of a resource (`kubectl curio
deploy`), `ctrl+n` asks for a file name (`new object: Deployment`, `file:`)
and starts a new object of that resource in it, as above, with the cursor on
`metadata.name`; `esc` closes the prompt. A path that exists is refused (`FILE
exists; open it with -f`), as are a directory that does not exist, a
directory and a `.json` file; nothing is written until the first save. From
then on the program is the editor: `q` quits the program and there is no way
back to the browser. Kinds from `--schema` files work too.
