# Schemas from CRD files

Custom resources need the schema of their CRD. When the cluster does not have
the CRD installed, curio can read it from a file instead, for the
[editor](editor.md), `--check` and the schema browser.

A `CustomResourceDefinition` (`apiextensions.k8s.io/v1`) gives the kinds it
defines a schema, so a file with a custom resource can be edited and checked
without the CRD installed in the cluster. The CRD can be in the edited file
(the objects of the file that are CRDs) or in a file named by `--schema FILE`
(repeatable; a file can hold several documents or a `List`):

```sh
kubectl curio -f widget.yaml --schema crd/widgets.yaml
kubectl curio -f widget.yaml --check              # widget.yaml holds the CRD and an instance
kubectl curio --schema crd/widgets.yaml widget    # browse the kind
```

- **Precedence** for a kind: a `--schema` file, then a CRD in the edited
  file, then the cluster. A kind from a file wins over the same kind of the
  cluster; the other kinds of the cluster stay. A version without a schema is
  left out and named on the status line (`--check`: on stderr).
- `ObjectMeta` comes from the cluster when it has the group-version, else
  from a copy built into the program, so a kind that only a file defines
  needs no cluster. The CRD object itself needs the cluster's
  `apiextensions.k8s.io/v1` schema to be opened; without a cluster it is
  listed with the reason.
- The CRDs of the edited file are read when the file is opened and when it
  is reloaded, not while you edit: after changing a CRD, save and press
  `ctrl+r` to give its new schema to the other objects. `--schema` files are
  read once at start.
- The kinds of the files are listed by the resource picker of the browser and
  by `ctrl+n` in the objects list, and a new object of such a kind starts as a
  skeleton like any other.
- An unreadable or invalid `--schema` file, or one without a CRD, ends the
  program with `error: --schema FILE: REASON` and status 1. An invalid CRD in
  the edited file only makes its kinds unavailable and says why on the
  status line.
