# Mouse and clipboard

The mouse is an extra in both the schema browser and the editor; everything
also works from the keyboard. This page covers the browser and copying; the
editor's mouse behaviour is in [the editor guide](editor.md#mouse).

With the mouse on (the default):

- The wheel scrolls the tree (3 rows), the details and the resource list. Over the tree the details follow once the wheel stops.
- A click selects a row; on the expander it also opens or closes the row. In the compact layout a click on the description line opens the details. A click outside an overlay closes it.
- Dragging over the tree, the details pane or the details overlay selects text and copies it when you let go; the header says `copied 31 bytes`. The selection stays inside the pane where it started, scrolls when you hold the pointer past the edge, and follows the wheel. Any key clears it. Tree text is copied without the expander symbols, details text keeps its original line breaks.
- The mouse never replaces the keyboard: everything works without it.

With capture on, your terminal's own drag-to-select is off. Hold **Shift** while
dragging (**Option** in iTerm2) to select with the terminal, or press `m`,
start with `--mouse off` or set `KUBECTL_CURIO_MOUSE=off`.

Copied text goes to the clipboard with OSC 52, which the terminal must
support, and which also works over SSH. `--clipboard MODE` (or
`KUBECTL_CURIO_CLIPBOARD`; the flag wins) picks the mechanism:

| Mode | Where the text goes |
|------|---------------------|
| `auto` (default) | OSC 52; also the native clipboard on a local desktop (not over SSH, not when no tool is found) |
| `osc52` | OSC 52 only |
| `native` | the system clipboard through `wl-copy`, `xclip`, `xsel`, or the macOS or Windows clipboard |

Inside tmux, OSC 52 needs `set -g set-clipboard on`.

Tested: wheel, clicks, `y` copy, drag-to-copy and Shift-drag work in
Windows Terminal (with WSL), the VS Code integrated terminal and foot. Not
tested yet: tmux, SSH, the size limit of OSC 52 in each terminal, and
`--clipboard native`. If a terminal ignores OSC 52, `--clipboard native` may
help on a local desktop.
