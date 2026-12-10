# Problems and --check

The [editor](editor.md) checks the whole object as you edit and marks what
the API server would reject or what is probably wrong. `--check` prints the
same problems without a terminal, for scripts and CI.

## Problems

The whole object is checked when the file is opened and after every change.
A problem is an **error** where the API server would reject the object, a
**warning** where it is probably wrong or depends on the cluster version,
and **info** for what is not checked (CEL rules of custom resources).

The checks: the schema's types, keywords and formats (a quoted `"3"` for a
number is an error), required fields, unknown fields with a suggestion
(`replica`: did you mean `replicas`?), duplicate keys, list items and list
keys, unions, deprecated fields, and curated Kubernetes rules: object,
container, port and env var names, port numbers, label, annotation and
selector keys and values, ConfigMap and Secret keys, non-negative counts,
`maxSurge`/`maxUnavailable`, and a `matchLabels` selector that is not in the
labels of the pod template (Deployment, StatefulSet, DaemonSet, ReplicaSet, Job;
`matchExpressions` are not evaluated). A missing `metadata.name` is a warning (not
with `generateName`). Hidden fields are not checked.

- Rows with a problem are marked `✗` (error) or `!` (warning) in front of
  the change marker and tinted red or amber; a closed row shows the worst
  problem inside it. ASCII mode uses `x` and `!`; with `NO_COLOR` the
  markers and words remain.
- The header counts them, like `✗2 !1`. The status line shows the first
  problem of the selected row; the details list the row's problems, its
  limits, its default and the Kubernetes rule it follows.
- `!` lists every problem in tree order; `enter` jumps to one. `F8` and
  `shift+F8` go to the next and previous problem. When `z` hides the field of
  a problem, the jump shows unset fields again, see
  [View settings](editor.md#view-settings).
- Problems never block editing. Only a value you type is refused when it is
  invalid; saving with errors asks once.

`--relax` (or `KUBECTL_CURIO_RELAX=true`) reports every curated Kubernetes
rule as a warning instead of an error: names, ports, label, annotation and
`data` keys, selectors, and so on. Use it when you stretch those rules on
purpose. Typed values that break them are then accepted with a warning, and
saving does not ask about them. Schema errors stay errors: syntax, types,
formats, allowed values, required fields, limits, unknown fields and
duplicate list keys. The help overlay (`?`) starts with a `Status:` line
while it is on.

## Checking files without a terminal

`kubectl curio -f FILE --check` checks every object of the file without a
terminal and prints one line per problem, then a summary. `-f - --check`
checks stdin the same way and names it `<stdin>`
(`kubectl get deploy -o yaml | kubectl curio -f - --check`):

```text
deploy.yaml:14: error: spec.replica: unknown field "replica"; did you mean "replicas"?
deploy.yaml:39: warning: spec.template.spec.containers[0].env[0].name: "1X" is accepted only by clusters with relaxed environment variable names: ...
deploy.yaml: info: 2 CEL rules are not checked
deploy.yaml: 1 error, 1 warning, 1 info
```

The format is `FILE:LINE: severity: FIELD.PATH: message`; the line is left
out when unknown, the field path for the object itself. A YAML syntax error
is reported the same way. An object that cannot be checked is one error on
its first line: a document that is not an object (`not an object`), a nested
List, a kind the schema does not have, or an apiVersion the cluster does not
serve (`schema for GROUP/VERSION could not be loaded: ...`); the other
objects are still checked. With `--relax` the curated rules are `warning:`
lines and the summary counts them, as in `deploy.yaml: 2 errors, 5 warnings
(4 relaxed)`.

The exit status is `0` when there are no errors (warnings and info do not
fail), `1` when there are errors or the check could not run (missing file,
no cluster; the reason goes to stderr as `error: ...`),
and `2` for a bad command line (`--check` with a field path, `--print` or
`--api-version`). The cluster is only read for the OpenAPI document of each
apiVersion in the file. In CI:

```sh
for f in deploy/*.yaml; do kubectl curio -f "$f" --check || failed=1; done
exit ${failed:-0}
```
