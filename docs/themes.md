# Colors and characters

curio picks its colors from the terminal it runs in, and falls back to plain
characters where the terminal or locale needs it.

`--theme NAME` (or `KUBECTL_CURIO_THEME`; the flag wins) picks the colors:

| Theme | Colors |
|-------|--------|
| `auto` (default) | `rich` when the terminal says it supports truecolor, otherwise `ansi` |
| `ansi` | the 16 ANSI colors, so the terminal's own palette decides the shades |
| `rich` | truecolor, `rich-dark` or `rich-light` depending on the terminal background |
| `rich-dark`, `rich-light` | truecolor for a dark or a light background |

Truecolor is detected from the environment and terminfo only (`COLORTERM=truecolor`
or `24bit`, terminals such as kitty, WezTerm, Ghostty and Alacritty, terminfo
`RGB`/`Tc`, tmux); over SSH, `COLORTERM` is often not forwarded, so set
`--theme rich` there. When a rich theme is used, the terminal is asked for its
background color while the cluster is read; without an answer within 100 ms
after that it counts as dark, and the colors no longer change.
On terminals with fewer colors a rich theme is downsampled.

The current row has a muted background and a bold name. `NO_COLOR` is honored:
`auto` then uses `ansi`, the current row is shown in reverse video and required
fields carry a `*`. When the locale is not UTF-8 (`LC_ALL`, `LC_CTYPE`,
`LANG`), borders and symbols switch to ASCII.
