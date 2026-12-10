# kubectl-curio

Explore how Kubernetes resources are constructed, and edit manifests with
their schema at hand. `kubectl curio` opens the OpenAPI schema of any
resource, built-in or custom (CRD), as a tree that expands as you go: like
`kubectl explain`, but interactive, and always the schema your own cluster
publishes. With `-f FILE` the same tree becomes an editor for YAML files that
checks every value as you type.

## Features

- **Schema browser**: every field of a resource as a tree, nested types resolved when you open them, descriptions next to the tree, and a filterable list of all resources.
- **CRDs** work like built-in kinds, also when the CRD is only in a file (`--schema FILE`).
- **Find** (`/`) searches field names and descriptions anywhere in the schema.
- **Manifest order**: `apiVersion`, `kind`, `metadata`, …, `status`, or alphabetical with `o`.
- **File editor** (`-f FILE`): booleans toggle, numbers and choices step, maps and lists grow, `$EDITOR` for long texts and subtrees, copy and paste, undo, and a command palette.
- **Checks as you edit**: schema types and limits, required and unknown fields ("did you mean"), duplicates, and Kubernetes rules the schema does not describe (names, ports, labels, selectors). `--check` prints the same problems for CI.
- **Careful saving**: only the lines you changed are rewritten, comments stay, `D` shows the diff before you save, and `--backup` keeps the original.
- **Several objects per file**: `---` documents and the `List` of `kubectl get -o yaml`.
- **Pipelines**: `kubectl get … -o yaml | kubectl curio -f - --print | kubectl apply -f -`, with `:clean` to strip server fields.
- **Read-only towards the cluster**: it reads discovery and OpenAPI schemas, never objects, and never changes anything.
- Mouse and clipboard support, themes for dark and light terminals, and a layout that works down to 60x10.

## Requirements

- A Kubernetes cluster that serves OpenAPI v3 (Kubernetes 1.27 or newer), reached through your kubeconfig.
- A terminal of at least 60x10 characters.
- Go 1.27 or newer, to build it.

## Install

```sh
go install github.com/ninlil/kubectl-curio@latest
```

Or build from a clone:

```sh
git clone https://github.com/ninlil/kubectl-curio
cd kubectl-curio
go build -o kubectl-curio .
```

Put the `kubectl-curio` binary on your `PATH` and kubectl finds it as a
plugin, `kubectl curio`.

Release archives for Linux, macOS and Windows are on the
[releases page](https://github.com/ninlil/kubectl-curio/releases).
`kubectl curio --version` prints the version, which `--help` also shows.

### Releasing

Pushing a tag such as `v1.2.3` runs the release workflow
(`.github/workflows/release.yml`). [GoReleaser](https://goreleaser.com) builds
the binaries with the tag as their version (`-X main.version`) and attaches the
archives to a GitHub release. Try the configuration locally with
`goreleaser build --snapshot --single-target --clean`.

## Quick start

| Command | Opens |
|---------|-------|
| `kubectl curio` | the list of all resources; type to filter |
| `kubectl curio deploy` | the schema of Deployments |
| `kubectl curio deploy.spec.template.spec` | the tree at that field, with its parents open |
| `kubectl curio hpa --api-version autoscaling/v1` | a version other than the preferred one |
| `kubectl curio -f deploy.yaml` | the editor on the objects in `deploy.yaml` |
| `kubectl curio -f new.yaml deploy` | the editor on a new Deployment, saved to `new.yaml` |
| `kubectl curio -f deploy.yaml --check` | no screen: the problems of every object, for scripts and CI |
| `kubectl get deploy web -o yaml \| kubectl curio -f -` | the editor on a live object; `ctrl+s` asks for a file name |

Press `?` for help on any screen and `q` to quit. `kubectl curio --help`
lists every flag.

## Documentation

The [documentation index](docs/README.md) lists every page. The most used:

- [Browsing schemas](docs/browsing.md): naming resources, keys, find, field order.
- [The file editor](docs/editor.md): modes, keys, values and the command line.
- [Problems and --check](docs/editor-problems.md): what is checked and how to use it in CI.
- [Pipelines](docs/editor-pipes.md): editing live objects with `kubectl get` and `kubectl apply`.
- [Troubleshooting and limits](docs/troubleshooting.md).

## License

MIT, see [LICENSE](LICENSE).
