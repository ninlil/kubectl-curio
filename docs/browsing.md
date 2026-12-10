# Browsing schemas

`kubectl curio RESOURCE` opens the OpenAPI schema of a resource as a tree
that expands as you go, like an interactive `kubectl explain`. Without a
resource it starts with a filterable list of every resource the cluster
serves.

## Naming resources

The resource can be a plural, singular, short name or kind, in any case, like
`kubectl explain`. A group and version can follow (`deployments.apps`,
`deployments.v1.apps`), and the rest is the field path. Input is relaxed where
it is unambiguous: `apps.v1` works as well as `apps/v1`, and `--api-version` takes
`group/version`, a bare version (`v1`) or a bare group (`apps`).

When the name exists in several groups, the built-in group wins and the
others are listed in the header. If only custom groups match, you get the
candidates and are asked to qualify the name.

## Keys

| Key | Action |
|-----|--------|
| `up` `down` / `k` `j` | move; `pgup` `pgdn`, `g` `G` for pages and ends |
| `right` / `l` | expand |
| `left` / `h` | collapse, or go to the parent |
| `enter` | toggle |
| `*` | expand everything below |
| `/` | find a field by name or description, see [Find](#find) |
| `n` `N` | next and previous match |
| `p` | jump to the parent |
| `i` | details (on small terminals) |
| `[` `]` | scroll the details pane |
| `o` | change the field order (conventional or alpha) |
| `T` | hide or show the type text of the rows; the details and the copy overlay keep it; the setting stays while you pick other resources |
| `v` | view dialog: the toggles of the screen with their state (`T`); `T` toggles at once, `enter`, `esc` or `v` close it |
| `y` | copy overlay: `p` field path, `d` description, `s` summary, `t` defining type, `x` extensions, `a` everything; `yy` copies the path |
| `m` | mouse capture on or off |
| `?` | help, and the list of API groups that could not be read |
| `esc` | clear a text selection, else clear the find, else back to the list of resources |
| `q` | quit |

In the resource list, typing filters, `up` `down` select, `enter` opens and `esc` quits.

## Find

`/` opens a find prompt in the header. It searches the field names and the
descriptions of the whole schema, case-insensitive, also inside closed rows
(they open when a match is selected); recursive types stop at their cycle
marker, and at most 2000 nodes are searched, like `*`. As you type, the
cursor goes to the first match after where you started; `enter` keeps the
find, `esc` goes back to where you were.

- Name matches come first, then the fields where only the description
  matches, so `n` visits every field called like the query before the
  ones that merely mention it.
- The header shows `/image 2/5`: the query, the match under the cursor and
  the number of matches. Matches are highlighted in the tree and in the
  details.
- `n` and `N` go to the next and previous match and wrap with
  `search wrapped`. `esc` clears the find; the next `esc` goes back to the
  list of resources.

## Field order

The schema itself has no field order, so `kubectl explain` lists fields
alphabetically. `kubectl curio` uses the order people write manifests in
instead. `--order MODE` picks the start mode and `o` switches while browsing:

| Mode | Order |
|------|-------|
| `conventional` (default) | manifest order, see below |
| `alpha` | alphabetical, like `kubectl explain` |
| `file` | the key order of the edited file, the default with `-f`; browsing uses `conventional` |

In conventional order the fields of each object are ranked like this:

1. `apiVersion`, `kind`, `metadata` on a resource or list root.
2. The keys of list elements from the schema (`name` of a container,
   `containerPort` and `protocol` of a port, `type` of a condition), then
   union discriminators (`type`).
3. `metadata` (or any other `ObjectMeta` field); inside `ObjectMeta`,
   `name`, `namespace`, `labels` and `annotations`.
4. Everything else, alphabetically; required fields are not moved.
5. `status` on a resource root.

Errors for unknown field paths always list the available fields
alphabetically.

## Small terminals

The layout adapts: at 100x20 or more the tree and details sit side by side;
below that the details shrink to one line, and at 60x10 only the tree remains
with `i` and `?` as overlays. Below 60x10 a message asks for more room, and
the screen recovers when the terminal grows. The view dialog (`v`) is drawn
in front of the tree and the details, which change behind it as you toggle;
on a 60x10 terminal it drops its title to leave two rows of the tree.
