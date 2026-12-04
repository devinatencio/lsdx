# Configuration

LSDX reads one YAML file:

```
$XDG_CONFIG_HOME/lsdx/config.yaml     # else ~/.config/lsdx/config.yaml
```

A missing file is fine. Unknown keys are rejected so typos fail loudly.
Generate a commented template with `lsdx config init`.

## Precedence

```
command-line flags  >  LSDX_* environment  >  config file  >  built-in defaults
```

Only flags you actually pass override the file (the `--sort` default of `name`
does not clobber `listing.sort: size` from the file).

## Schema

```yaml
theme: tokyo-night
icons: auto
color: auto
quiet: false

listing:
  long: false
  all: false
  tree: false
  visual: false
  smart: false
  mime: false
  depth: 4
  sort: name
  dirs_first: false
  owner: true
  numeric_owner: false
  size_color: false
  bars: false
  link_targets: true
  ignore: []
  git_ignore: false
  only: all
  classify: auto
  hyperlink: auto
  time_style: default
  meta_color: theme
  pager: never
  inode: false
  links: false
  blocks: false
  total: false

preview:
  pdf: manual

performance:
  workers: 0
  max_entries: 500000

git:
  enabled: true

heatmap:
  top: 10
  allocated: false
```

| Key | Type | Default | Notes |
|---|---|---|---|
| `theme` | string | `tokyo-night` | built-in slug, user theme ID, or a theme YAML path |
| `icons` | string | `auto` | `auto`, `always`, `never` |
| `color` | string | `auto` | `auto`, `always`, `never` |
| `quiet` | bool | `false` | suppress non-fatal warnings; truncation still reported |
| `listing.long` | bool | `false` | same as `-l` |
| `listing.all` | bool | `false` | same as `-a` |
| `listing.tree` | bool | `false` | same as `--tree` |
| `listing.visual` | bool | `false` | same as `--visual` |
| `listing.smart` | bool | `false` | same as `--smart` |
| `listing.mime` | bool | `false` | MIME column; requires `listing.smart` |
| `listing.depth` | int | `4` | levels; `0` = unlimited |
| `listing.sort` | string | `name` | `name`, `size`, `time`, `type`, `ext`, `none` |
| `listing.dirs_first` | bool | `false` | directories before files |
| `listing.owner` | bool | `true` | owner/group columns in long views |
| `listing.numeric_owner` | bool | `false` | UID/GID numbers; implies long |
| `listing.size_color` | bool | `false` | size heat vs the largest file; implies long |
| `listing.bars` | bool | `false` | six-cell size bars; implies long |
| `listing.link_targets` | bool | `true` | resolve and print symlink targets |
| `listing.ignore` | list | `[]` | ignore globs; a bare name matches at any depth, a path is root-relative; `**` crosses directories |
| `listing.git_ignore` | bool | `false` | honor `.gitignore` from the listing root downward (read-only) |
| `listing.only` | string | `all` | flat views: `all`, `dirs`, `files`; recursive views reject non-`all` from flags |
| `listing.classify` | string | `auto` | type suffixes: `auto` (icons off), `always`, `never` |
| `listing.hyperlink` | string | `auto` | OSC 8 links: `auto`, `always`, `never` |
| `listing.time_style` | string | `default` | `default`, `iso`, `long-iso`, `full-iso`, `long`, `relative`, `+FORMAT` |
| `listing.meta_color` | string | `theme` | long metadata: `theme` (role colors) or `text` (body-text color); `white`/`foreground` are aliases |
| `listing.pager` | string | `never` | page long output: `never`, `auto` (TTY and taller than the screen), `always` |
| `listing.inode` | bool | `false` | inode column; implies long |
| `listing.links` | bool | `false` | link-count column; implies long |
| `listing.blocks` | bool | `false` | allocated 512-byte blocks; implies long |
| `listing.total` | bool | `false` | `total N` per long section; implies long |
| `preview.pdf` | string | `manual` | explorer PDF thumbnails: `manual` (`p`), `auto` (small files after a short delay), `off` |
| `performance.workers` | int | `0` | `0` = auto (`min(8, NumCPU)`) |
| `performance.max_entries` | int | `500000` | truncation guard |
| `git.enabled` | bool | `true` | kill switch: `false` rejects `--git`. Git is only consulted when `--git` is passed |
| `heatmap.top` | int | `10` | rows kept in each ranking |
| `heatmap.allocated` | bool | `false` | count `st_blocks` instead of apparent bytes |

## Mode-specific interactions

- `listing.depth` applies to `--tree` and `--visual`. `--heatmap` starts
  unlimited and only honors `--depth` on the command line, so a depth set in the
  file cannot accidentally truncate disk-usage totals.
- `--heatmap` always includes hidden entries. `listing.all` / `--all` only adds
  `.git` there; it is skipped by default because it usually dwarfs the work
  tree.
- `listing.link_targets` is available in the file and as
  `LSDX_LINK_TARGETS`; there is no command-line flag for it.
- `listing.only` applies to flat listings and JSON. Set to `dirs` or `files` in
  the file, it is ignored by `--tree`, `--visual`, `--heatmap` and interactive
  mode rather than making those views fail; passing `--only` explicitly with
  one of those views is a usage error.
- `listing.ignore` and `LSDX_IGNORE` are additive within their layer: the flag
  replaces the file's list when passed, and the environment replaces the file's
  list when set. `LSDX_IGNORE` is comma-separated.
- `listing.time_style` only changes long and smart views; it is ignored by flat,
  tree, recursive and JSON modes. `listing.inode`, `listing.links`,
  `listing.blocks` and `listing.total` imply long when enabled.
- `listing.meta_color: text` keeps every name and size accent colorful but
  renders permissions, owner/group, date, inode, links and blocks in the
  theme's body-text color. Risk bits (`x`, group/other `w`, setuid/setgid/
  sticky) still use the exec and warn roles.
- `listing.classify: auto` keeps the historical rule (suffixes when icons are
  off). `NO_ICONS` (non-empty) disables icons unless `--icons` is passed.

## Environment variables

| Variable | Equivalent |
|---|---|
| `LSDX_THEME` | `--theme` |
| `LSDX_ICONS` | `--icons` |
| `LSDX_COLOR` | `--color` |
| `LSDX_QUIET` | `-q` / `quiet` |
| `LSDX_SORT` | `--sort` |
| `LSDX_ALL` | `-a` / `listing.all` |
| `LSDX_LONG` | `-l` / `listing.long` |
| `LSDX_TREE` | `--tree` |
| `LSDX_VISUAL` | `--visual` |
| `LSDX_SMART` | `--smart` |
| `LSDX_MIME` | `--mime` |
| `LSDX_DEPTH` | `--depth` |
| `LSDX_DIRS_FIRST` | `--dirs-first` |
| `LSDX_OWNER` | `--no-owner` inverse |
| `LSDX_NUMERIC_OWNER` | `-n` / `listing.numeric_owner` |
| `LSDX_SIZE_COLOR` | `--size-color` / `listing.size_color` |
| `LSDX_BARS` | `--bars` / `listing.bars` |
| `LSDX_LINK_TARGETS` | `listing.link_targets` |
| `LSDX_IGNORE` | `listing.ignore` (comma-separated) |
| `LSDX_GIT_IGNORE` | `listing.git_ignore` / `--git-ignore` |
| `LSDX_ONLY` | `listing.only` / `--only` |
| `LSDX_CLASSIFY` | `listing.classify` / `--classify` |
| `LSDX_HYPERLINK` | `listing.hyperlink` / `--hyperlink` |
| `LSDX_TIME_STYLE` | `listing.time_style` / `--time-style` |
| `LSDX_META_COLOR` | `listing.meta_color` / `--meta-color` |
| `LSDX_PAGER` | `listing.pager` / `--pager` (`--no-pager`) |
| `LSDX_PDF_PREVIEW` | `preview.pdf` / `--pdf-preview` |
| `LSDX_INODE` | `listing.inode` / `--inode` |
| `LSDX_LINKS` | `listing.links` / `--links` |
| `LSDX_BLOCKS` | `listing.blocks` / `--blocks` |
| `LSDX_TOTAL` | `listing.total` / `--total` |
| `LSDX_WORKERS` | `performance.workers` |
| `LSDX_MAX_ENTRIES` | `performance.max_entries` |
| `LSDX_GIT` | `git.enabled` |
| `LSDX_HEATMAP_TOP` | `heatmap.top` |
| `LSDX_HEATMAP_ALLOCATED` | `heatmap.allocated` |

Booleans accept `true/false/1/0`; anything else is a configuration error
(exit 2).

`listing.visual` and `listing.smart` are mutually exclusive, and
`listing.mime` requires `listing.smart`; violating either fails validation with
exit 2.

`NO_COLOR` (non-empty) is honored unless `--color=always` is passed. `TERM`,
`COLORTERM`, `COLUMNS` and the locale are read for capability detection but are
not configuration.

Some presentation features are command-line only for now and have no config
key: `-R`/`--recursive`, `--watch`/`--watch-interval`, `--compare`,
`--ls-colors`, `--quoting-style`, `--block-size`/`-k`/`--si`, and `-u`/`-c`.
`LS_COLORS` and the pager command (`PAGER`) are read from the environment;
`LSDX_PAGER` sets the paging mode (`never`, `auto`, `always`).
`preview.pdf` controls explorer PDFs: `manual` waits for `p`, `auto` renders
files up to 10 MiB after a 200 ms delay, and `off` disables PDF thumbnails.

## Project-local configs

Rejected by design. Cloning a repository must not change how your directory
listing renders; use `--config` explicitly if you want that.

## Custom themes

User themes live in:

```
$XDG_CONFIG_HOME/lsdx/themes/<id>.yaml
```

They use the same YAML schema as the built-ins (`name`, `description`, and every
required role). `--theme <id>` resolves one by filename, and
`--theme /path/to/theme.yaml` loads one explicitly. A user theme overrides a
built-in with the same ID. `lsdx themes` marks custom entries with `+` and
`themes --json` adds `custom` and `source`; `lsdx doctor` reports the resolved
theme and its source. Invalid files fail loudly with the path and role.

Use `lsdx theme use <id|path>` to write the default to the config file
(comments preserved, atomic write), `--dry-run` to preview, and
`lsdx theme current` to see the effective theme and whether it came from the
file, the environment or the default. `LSDX_THEME` overrides the file for a
session and produces a warning after `theme use`.

## Performance knobs

`workers` sets the goroutine ceiling for metadata batches and recursive scans.
More is not always faster: on a local SSD the syscall path saturates quickly.
`max_entries` protects against pathological directories; exceeding it truncates
output with a warning instead of exhausting memory.
