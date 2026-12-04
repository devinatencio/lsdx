# Themes

LSDX ships ten built-in themes and accepts user themes as plain YAML files.
Themes are read-only data: they carry sRGB colors and optional text attributes,
and the 256/16-color values are derived at startup.

## Locations and precedence

- Built-ins are embedded in the binary: `tokyo-night`, `carbon`, `cyberpunk`,
  `dracula`, `catppuccin`, `minimal`, `gruvbox-dark`, `paper`,
  `solarized-dark`, `nord`.
- User themes live in `$XDG_CONFIG_HOME/lsdx/themes/<id>.yaml` (default
  `~/.config/lsdx/themes/<id>.yaml`).
- `--theme <id>` loads a user theme by filename (without `.yaml`).
- `--theme /path/to/theme.yaml` loads an explicit file.
- A user theme overrides a built-in with the same ID.
- Invalid files are reported with the path and failing role; an invalid theme
  in the directory is skipped by `lsdx themes` with a warning.

## Schema

```yaml
name: Forest
description: Deep greens and warm bark
roles:
  file: "#d8e2dc"
  dir: "#95d5b2 bold"
  dir_type: "#95d5b2 bold"
  exec: "#74c69d bold"
  symlink: "#8ecae6"
  broken: "#e07a5f"
  fifo: "#f2cc8f"
  socket: "#cdb4db"
  device: "#f2cc8f"
  code: "#8ecae6"
  config: "#f2cc8f"
  archive: "#e07a5f"
  media: "#cdb4db"
  document: "#ffb703"
  binary: "#7d8a80 dim"
  perm: "#7d8a80"
  owner: "#a3b18a"
  size: "#b7c4b1"
  size_warm: "#f2cc8f"
  size_hot: "#e07a5f"
  date: "#7d8a80"
  icon: "#95d5b2"
  muted: "#7d8a80 dim"
  header: "#d8f3dc bold"
  warn: "#f2cc8f"
  git_clean: "#95d5b2"
  git_modified: "#f2cc8f"
  git_untracked: "#8ecae6"
  git_deleted: "#e07a5f"
  heat1: "#1b2a22"
  heat2: "#2d4234"
  heat3: "#405a47"
  heat4: "#52725a"
  heat5: "#6f8a72"
```

`file` through `heat5` are required. The semantic file-type roles
`code`, `config`, `archive`, `media`, `document` and `binary` are optional:
when a theme omits one, that category falls back to the `file` color, so
existing user themes keep working.

`dir_type` is optional and colors **directory names and their icons**, so they
match the leading `d` in the long-view mode string. Without it, directories use
`dir`. The `dir` role is still used for execute bits on directories in the mode
string and for directory names in the `--heatmap` ranking. To keep directories
visually consistent, set `dir_type` equal to `dir` (as the example does) or omit
it entirely. Executable files use `exec`, and backup names (`.bak`, `.tmp`,
`.old`, `.orig`, `.swp`, `~`) use `muted`. A color is `#rrggbb` followed by any
of `bold`, `dim`, `italic`, `underline`. Unknown keys, missing required roles,
malformed colors and duplicate theme IDs are errors.

## Contrast and readability

Names are the primary signal, so `file`, `dir`, `exec` and the semantic
categories should sit comfortably above the terminal background. Aim for at
least **4.5:1** (WCAG AA) for normal text and **3:1** for bold or large text;
in practice the built-ins are tuned to 4.5:1 or better for every text role.

The long columns have their own hierarchy:

- `owner` covers owner and group;
- `size` is the size column, with `size_warm`/`size_hot` only when
  `--size-color` is on;
- `date` is the timestamp;
- `perm` is the base of the permission string (execute bits still use `exec`
  or `dir`, risky bits use `warn`);
- `muted` is for `-` placeholders and ghost rows, so keep it dimmer than body
  text rather than using it for readable metadata.

A common mistake is pointing readable columns at `muted`: with `dim` attached
that lands near 3:1 on a dark background and the row becomes hard to scan. Give
`perm` and `date` their own readable neutral instead.

If a user would rather not tune those roles, `listing.meta_color: text` (or
`--meta-color=text`) renders permissions, owner/group, date, inode, links and
blocks in the theme's `file` color, so metadata reads as normal foreground
while names and size accents keep their hues. Risk bits still use `exec`/`dir`
and `warn`.

## Try it

```sh
mkdir -p "${XDG_CONFIG_HOME:-$HOME/.config}/lsdx/themes"
cp /usr/share/doc/lsdx/examples/theme.yaml \
   "${XDG_CONFIG_HOME:-$HOME/.config}/lsdx/themes/forest.yaml"
lsdx themes                 # active theme marked *, custom entries +
lsdx themes --verbose       # every role color + contrast warnings
lsdx --theme forest         # use it by ID
lsdx --theme ./theme.yaml   # or by path
lsdx theme preview forest   # render a sample grid + long listing
lsdx themes --json          # custom themes carry "custom" and "source"
lsdx doctor                 # reports the resolved theme and its source
```

`lsdx theme preview <id|path>` renders a synthetic grid and long listing in
TrueColor so you can evaluate a palette — including how directory names, the
leading `d`, symlinks and file categories look — before making it the default.
`lsdx themes --verbose` prints every role and warns about low-contrast text
roles (below 3:1 on the theme's background) and custom themes that omit an
optional role such as `dir_type`. Contrast checking skips the `heat1`–`heat5`
bar colors, which are decorative fills rather than text.

Set `theme: forest` in the config file to make it the default.
