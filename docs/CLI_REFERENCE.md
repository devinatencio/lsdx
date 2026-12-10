# CLI reference

```
lsdx [flags] [path...]
```

With no arguments LSDX lists `.`. Multiple paths are rendered as sections, in
argument order. A file argument is listed as a single entry.

## Views

| Flag | Effect | Notes |
|---|---|---|
| *(none)* | multi-column grid | one entry per line when piped |
| `-1`, `--oneline` | one entry per line | |
| `-l`, `--long` | mode, owner, group, size, time, name | symlink targets appended |
| `--tree` | recursive tree | `--depth` controls levels; `--sizes` adds directory totals |
| `-R`, `--recursive` | recursive flat listing | `ls -R` style: each directory gets a `path:` header; combine with `-l`/`-1` |
| `--visual` | header totals + tree with sizes, counts and bars | recursive; `--depth` applies |
| `--smart` | long view plus detected file type | reads content only for unknown names |
| `--mime` | show MIME types instead of descriptions | requires `--smart` |
| `--json` | stable machine-readable document | one path, or a `sections` wrapper for several paths |
| `--git` | git markers + branch header | overlays any layout, including JSON |
| `--heatmap` | recursive disk usage | own view; add `--json` for the data form |
| `--compare` | diff two directory trees | own view; requires exactly two paths |
| `--watch` | re-list when the directory changes | single path; Ctrl+C stops |
| `--find <query>` | recursive search | own output; long listing by default |
| `--find-mode <mode>` | `auto` | `auto`, `exact`, `literal`, `glob`, `regex`, `fuzzy` |
| `--find-format <fmt>` | `long` | `long` listing (full path, never truncated), `short`, `path` |
| `--find-fast` | off | skip common VCS/build/cache directories |
| `--include-cloud` | off | include iCloud/CloudMounter/Dropbox/Google Drive/OneDrive paths in recursive scans |
| `--find-limit <n>` | `0` | max matches; `0` = unlimited (full walk) |
| `--interactive` | full-screen explorer | requires a TTY; own view |
| `--choose` | interactive picker | implies `--interactive`; chosen paths go to stdout, UI to stderr |

`--git` is a decoration, not a mode: it combines with grid, long, tree,
visual, smart and JSON. `--json` wins over `--tree`/`--long`/`--oneline`.
`--depth` is valid with `--tree`, `--visual`, `--recursive`, `--compare` and
`--heatmap`. `--visual`
cannot be combined with `--long`, `--oneline` or `--smart`; `--smart` cannot
be combined with `--tree` or `--oneline`; `--interactive` rejects every other
view flag (tree, long, oneline, visual, smart, heatmap, git, json) and
`--depth`. These are rejected with exit code 2 rather than silently ignored.

### Recursive flat listing

`-R` walks the whole tree but keeps a flat layout, printing the root's entries
first and then one section per subdirectory, GNU `ls -R` style:

```sh
lsdx -R src
# src/... entries (root section, no header)
#
# src/internal:
# ...
#
# src/internal/fs:
# ...
```

Combine it with any flat layout:

```sh
lsdx -R                        # grid sections
lsdx -1R                       # one name per line, grouped by directory
lsdx -lR                       # long listing, columns sized per directory
lsdx -lR --sort=size --reverse # biggest entries first per directory
lsdx -lRS                      # same, using the ls -S shortcut
lsdx -R --depth 2              # stop after two levels
```

`-R` is mutually exclusive with `--tree` (already recursive) and with
`--visual`, `--heatmap`, `--json`, `--find` and `--interactive`.

### Comparing trees

`--compare A B` scans both trees recursively and prints only the differences:
`-` for entries only in A, `+` for entries only in B, and `~` for entries in
both whose size or kind changed (with `old → new` for files).

```sh
lsdx --compare ./before ./after
# - guide.md
# + main.go
# ~ f.txt  6B → 32B
```

`--compare` requires exactly two paths and rejects the other layout flags.

### Watching for changes

`--watch` polls the directory and redraws (clearing the screen) whenever the
rendered listing changes. Ctrl+C stops it. `--watch-interval` sets the poll
period (default `1s`).

```sh
lsdx --watch ~/build
lsdx -lR --watch --watch-interval 500ms src
```

`--watch` accepts a single path and applies to listing views (not
`--interactive`, `--find` or `--compare`).

### What the visual bars mean

A row's bar is its share of its parent directory; top-level rows compare
against the listing total. A 10 KB file in a 20 KB folder fills half the bar
even if the whole tree is gigabytes. Bars need at least 50 columns and
disappear in pipes. A directory that sits at the `--depth` limit is shown as
`…` (contents unknown), and the header gains `depth N` so partial totals are
never mistaken for complete ones.

## Filtering and ordering

| Flag | Default | Description |
|---|---|---|
| `-a`, `--all` | off | include dotfiles (`.git`, `.env`, …) |
| `-S`, `--sort-size` | off | sort by size, largest first; `-r` flips it |
| `-t`, `--sort-time` | off | sort by modification time, newest first; `-u`/`-c` switch to access/change time; `-r` flips it |
| `-r`, `--reverse` | off | reverse the final order (including tie-breaks) |
| `-x`, `--across` | off | grid: fill rows left-to-right instead of down columns |
| `-h`, `--human-readable` | off | accepted for `ls` compatibility; sizes are already human-readable |
| `--sort <keys>` | `name` | comma-separated keys: `name`, `size`, `time` (`mtime`), `ctime`, `birthtime`, `type`, `ext`, `none` |
| `--dirs-first` | off | group directories before other entries |
| `--depth <n>` | `4` (tree/visual), `0` (heatmap) | levels; `0` = unlimited (hard cap 256) |
| `--allocated` | off | heatmap: `st_blocks*512` instead of apparent size |
| `--top <n>` | `10` | heatmap: rows kept in each ranking |
| `--nested` | off | heatmap: keep nested directories (bytes repeat) |
| `--ignore <glob>` | — | repeatable; base name, or root-relative path when it contains `/`; `**` crosses directories |
| `--exclude <glob>` | — | alias for `--ignore` |
| `--git-ignore` | off | honor `.gitignore` files from the listing root downward (read-only) |
| `--only <kind>` | `all` | flat views: `all`, `dirs`, `files` |
| `--images <mode>` | `auto` | explorer images: `auto`, `blocks`, `kitty`, `sixel` |
| `--pdf-preview <mode>` | `manual` | explorer PDFs: `manual`, `auto`, `off` |

Sorting is natural and case-insensitive: `file2` before `file10`, and `A`
groups with `a`. Ties are broken by name, so output is deterministic. `none`
preserves the filesystem's `readdir` order. `--sort` accepts a comma-separated
key list (`type,name`); the first key is primary and later keys break ties.
`-S` and `-t` are `ls`-compatible shortcuts for size (largest first) and
modification time (newest first); `-r` flips them. `-t` follows `-u`/`-c`,
sorting by access or change time. They cannot be combined with `--sort` or
with each other. Short flags cluster, so `-alS` and `-alt` work as expected.
`ctime` is the inode change time. `birthtime` uses the platform's creation time
where available and falls back to `mtime` on filesystems that do not expose it
(Linux `stat(2)` is one).

### Filtering

Filters are applied by the scanner, before metadata or content detection, so
they cost nothing for entries that are hidden and they compose with every view.

- `--ignore` may be repeated. A pattern without `/` matches a base name at any
  depth (`node_modules`, `*.log`). A pattern with `/` is anchored to the
  listing root (`build/*`, `dist/**`). `**` matches zero or more path segments,
  `?` and `[...]` behave as in `path.Match`, and `!` re-includes a name.
- `--git-ignore` reads `.gitignore` files from the listing root and each
  traversed directory. Standard git semantics apply: comments, negation,
  leading `/`, trailing `/` for directories, `**`, and deeper files override
  shallower ones. `.git/info/exclude` and global excludes are not read.
  Ancestor `.gitignore` files above the listed root are not consulted.
- `--only` narrows a flat listing to `dirs` or `files`. It is rejected with
  `--tree`, `--visual`, `--heatmap` and `--interactive`, where hiding
  directories would change the shape of the tree rather than just the rows.
- In the explorer, `--ignore` and `--git-ignore` remove entries as directories
  are loaded; `--only` is not accepted.

## View

`lsdx view <file>` previews one file outside the explorer. The type is detected
from content first, then name:

| Input | Behavior |
|---|---|
| text | sanitised lines; embedded syntax highlighting |
| Markdown | rendered with glamour |
| JSON/YAML/TOML | pretty-printed and highlighted |
| CSV | aligned table |
| image | Kitty, Sixel or truecolor blocks |
| PDF | first page by default, `--page N` for another |
| zip/tar/tar.gz/tar.bz2 | entry listing without extraction |
| audio/video | metadata from ffprobe, or `mdls` on macOS |
| binary | hex dump |

```sh
lsdx view README.md
lsdx view --lines 100:200 main.go
lsdx view --numbers main.go
lsdx view --page 2 contract.pdf
lsdx view --images=sixel photo.png
lsdx view --output page.png contract.pdf
lsdx view --json file.bin
printf 'hello\n' | lsdx view -
```

| Flag | Meaning |
|---|---|
| `--type auto\|text\|image\|pdf\|archive\|audio\|video\|binary` | force the detected type |
| `--lines A:B`, `--max-lines N`, `--numbers` | plain-text range and line numbers |
| `--page N` | PDF page, default 1 |
| `--images auto\|blocks\|kitty\|sixel` | image backend |
| `--syntax auto\|on\|off` | embedded highlighting |
| `--width N`, `--height N` | override terminal geometry |
| `--output PATH` | write a PNG for images/PDF/video or an audio waveform || `--json` | metadata document |
| `--pager`, `--no-pager` | page long text automatically / never page |

Width comes from the terminal ioctl when available, then an XTWINOPS CSI 18t
query (for terminals such as Tabby), then `$COLUMNS` or 80. `--width`
overrides it.

`--output` writes a preview-sized PNG for images, PDF pages and video
thumbnails; for audio it writes a waveform when `ffmpeg` is available. Piped
output for images/PDF is an error unless `--output` or `--json` is used.
Long text is paged through `$PAGER` by default on a terminal; use
`--no-pager` to write directly. `--syntax=on` forces highlighting;
`auto` uses the embedded highlighter when a lexer matches and falls back to
plain text.

## Find

`--find` is a recursive, name-based search. It is also available as the
`lsdx find <query> [path...]` subcommand, which accepts the same `--mode`,
`--format`, `--limit`, `--ignore`/`--exclude`, `--git-ignore`, `--only` and
`--depth` options under their short names. `--print0` (also `-0`) emits raw
paths separated by NUL bytes for `xargs -0` and similar tools; it forces the
path format and cannot be combined with `--json`.

```sh
lsdx / --find UC_SIRI_ASR_ASSISTANT_EN_US_EN_US_H17S_Cryptex.dmg
lsdx find UC_SIRI_ASR_ASSISTANT_EN_US_EN_US_H17S_Cryptex.dmg /
lsdx find tar.gz ~/Downloads              # literal: foo.tar.gz
lsdx find tar.gz ~/Downloads --exclude cache
lsdx find tar.gz ~/Downloads --mode exact # only a file named tar.gz
lsdx find '^linux-.*\.tar\.gz$' ~/Downloads --regex
lsdx find '*.dmg' ~/Code --format path
lsdx / --find cryptex --depth 6 --ignore .git
```

- The default (`--find-mode=auto`) is literal matching: a bare query matches
  any **base name containing it, case-insensitively** (`tar.gz` matches
  `foo.tar.gz`, and `bash` matches `bashrc`). Exact, prefix and suffix hits
  score highest. A query containing `/` is matched against the root-relative
  path (still as literal text).
  Glob characters (`*`, `?`, `[`) switch to a case-insensitive glob, so quote
  them. `--find-mode=exact` requires the whole base name (or path, with `/`);
  `literal` (alias `substring`) always matches literal text even when the
  query contains glob characters; `regex` treats the query as a Go regular
  expression (case-insensitive unless `(?-i)` is used); `fuzzy` is the
  explorer-style subsequence over names and then paths.
- Matches stream to stdout as they are found, in filesystem walk order; the
  progress line is cleared before the first result. Every match is shown by
  default: the walk runs to the end, or until `--find-limit N` is reached
  (default `0` = unlimited). A reached cap prints a warning.
- Hidden entries are included (this is a search). `--ignore` and
  `--git-ignore` prune as usual; `--exclude` is an alias for `--ignore`. Add
  `--ignore .git` when scanning large trees.
  `--fast` (or `--find-fast` with the flag form) skips common VCS/build/cache
  directories: `.git`, `target`, `node_modules`, `dist`, `build`, `.venv`,
  `__pycache__`, `.cache` and friends.
- Cloud-sync directories are skipped by default in every recursive view
  (`--heatmap`, `--tree`, `--visual`, `-R`, `--find` and `--compare`) because
  macOS can block a directory read while iCloud, CloudMounter or another file
  provider materializes metadata, and a blocked kernel read cannot be
  interrupted with Ctrl-C. This covers `~/Library/Mobile Documents`,
  `~/Library/CloudStorage` (including CloudMounter), `~/Dropbox`,
  `~/Google Drive` and `~/OneDrive`. Use `--include-cloud` to scan them;
  `--find-cloud` remains as a hidden alias. An explicitly supplied cloud root
  is always searched.
- `--depth` limits the walk; otherwise it is unlimited. `--only=dirs|files`
  filters matches. On a TTY the progress line shows entries scanned, matches
  found, and the current directory; after a few seconds it adds a
  `Ctrl-C to stop` hint.
- Output format follows `--find-format`:
  - `long` (default) prints a normal long-listing for every match with the
    **full absolute path** as the name. All rows are rendered as one listing, so
    owner/group, size, date and path columns align. The path is never
    truncated, even when it is wider than the terminal; normal wrapping applies.
  - `short` prints the styled oneline form (icon/color on a TTY, full path).
  - `path` prints only the absolute path, one per line, for scripts.
  `--json` always emits the path document regardless of format:
  `{"schema_version":1,"mode":…,"query":…,"roots":[…],"matches":[{"path","name","kind","score"}],…}`
  (same discovery order, `truncated` when the limit stopped the walk).
- No matches exit `0` with no output. `--find` is its own output and rejects
  the other view/layout flags; `--json` is the exception. It is cancellable with
  `ctrl+c` and reports scan warnings and the entry cap on stderr.

A bare `/` walk is large: macOS exposes a duplicate data volume under
`/System/Volumes/Data`, symlinked directories are never followed, and network
mounts may be slow. Narrow it with `--depth`, `--ignore System/Volumes`, or a
more specific root such as `~/` or `/System`.

### Query DSL

When the query contains a recognized field, `find` switches from literal/glob
matching to a small query language:

```sh
lsdx find 'ext:go'
lsdx find 'ext:go size:>1M -path:vendor type:file'
lsdx find 'mtime:<7d path:src'
lsdx find 'type:dir'
```

| Term | Meaning |
|---|---|
| `ext:go` | base-name extension is `.go`; `ext:go,md` or `ext:go\|md` allows several |
| `size:>1M` | entry size compares with `>`, `>=`, `<`, `<=` or `=`; bare `size:1M` is exact |
| `mtime:<7d` | age compares with the same operators; bare `mtime:7d` means within 7 days |
| `path:src` | root-relative path contains `src`; `path:src/*.go` uses a glob |
| `type:file` | kind is file, dir, symlink, socket, fifo or device |
| `bare` | matches the base name or root-relative path, case-insensitively |
| `-term` | negates any of the above, e.g. `-path:vendor` |

- Units: sizes use binary `B`, `K`, `M`, `G`, `T` (and `KB`/`KiB` spellings);
  ages use `s`, `m`, `h`, `d`, `w`.
- All terms must match. Multiple extensions and kinds may be comma- or
  pipe-separated. Values with spaces can be quoted inside the query:
  `path:"my dir"`.
- `type:` uses the entry's own kind, so a symlink to a directory is
  `type:symlink`, not `type:dir`.
- `size:` is the entry's own size, the same number as the long listing; it is
  not a recursive directory total.
- Unknown `word:value` tokens are treated as bare text, so filenames containing
  a colon keep working. Invalid values for known fields are exit-2 errors.
- The DSL only activates in `--mode auto` (the default). Pass an explicit
  `--mode literal`, `exact`, `glob`, `regex` or `fuzzy` to search for the
  string as-is.
- Size and mtime are only stat'ed when the query uses `size:` or `mtime:`.
  Name-only DSL queries keep the cheap walk. `--json` reports `"mode":"query"`.

A bare `/` walk is large: macOS exposes a duplicate data volume under

## Grep

`lsdx grep <pattern> [path...]` searches **file contents**, not names. It is
also available as `lsdx rg`. `find` stays the name/metadata search; `grep`
owns content.

`grep` uses [ripgrep](https://github.com/BurntSushi/ripgrep) as its engine. It
must be on `PATH` (`brew install ripgrep`, `apt install ripgrep`). LSDX parses
ripgrep's stable `--json` stream and renders it with the active theme, so
matching, ignore rules and parallelism are ripgrep's while the output format
stays LSDX's. Set `LSDX_RG` to use a specific ripgrep binary.

```sh
lsx grep TODO src
lsx grep -i 'func main' --glob '*.go'
lsx grep -F 'a.b' --context 2 notes.txt
lsx grep -l --print0 TODO . | xargs -0 ls -l
lsx grep -c 'import' --glob '*.go'
lsx grep --json 'panic\('
```

| Flag | Default | Meaning |
|---|---|---|
| `-i`, `--ignore-case` | off | case-insensitive matching |
| `-s`, `--case-sensitive` | on | force case-sensitive matching |
| `-S`, `--smart-case` | off | ignore case unless the pattern has an uppercase letter |
| `-F`, `--fixed-strings` | off | treat the pattern as literal text; regex is the default |
| `-g`, `--glob <glob>` | — | include matching paths (repeatable) |
| `--iglob <glob>` | — | case-insensitive include glob (repeatable) |
| `--ignore`, `--exclude <glob>` | — | exclude matching paths (repeatable) |
| `--git-ignore` | off | honor `.gitignore` even outside a git repository |
| `--no-ignore` | off | disable `.gitignore`, `.ignore` and global ignore files |
| `--hidden` | off | search hidden files and directories |
| `--fast` | off | skip `.git`, `node_modules`, `target`, `dist`, `build` and caches |
| `--depth <n>` | `0` | maximum directory depth (`0` = unlimited) |
| `--include-cloud` | off | include iCloud/CloudStorage/Dropbox/Google Drive/OneDrive |
| `-C`, `--context <n>` | `0` | print N lines before and after each match |
| `-B`, `--before-context <n>` | `0` | print N lines before each match |
| `-A`, `--after-context <n>` | `0` | print N lines after each match |
| `-m`, `--max-count <n>` | `0` | stop after N matches per file (`0` = unlimited) |
| `--limit <n>` | `0` | stop after N matches overall (`0` = unlimited) |
| `-l`, `--files-with-matches` | off | print only unique matching paths |
| `-c`, `--count` | off | print `path:count` per file |
| `-0`, `--print0` | off | NUL-terminate unique paths (implies `--files-with-matches`) |
| `--json` | off | emit the versioned JSON document |
| `--color`, `--no-color`, `--theme` | `auto` | same color policy as the listing views |

- The default output is `path:line:text` for every match. Context lines use
  `-` instead of `:` (`path-line-text`), matching `grep -C`. Paths are exactly
  what ripgrep reports: relative to the working directory when the root is
  relative, absolute when the root is absolute.
- `--files-with-matches` prints each path once. `--print0` is the same list
  with NUL separators and no newline, for `xargs -0`; it cannot be combined
  with `--json` or `--count`.
- `--count` prints matching **lines** per file, like `grep -c`/`rg -c`. Files
  with zero matches are omitted, also like `rg -c`.
- `--limit` is a global safety cap. When it stops the search, the JSON document
  sets `truncated: true` and text output ends with a warning. `--max-count` is
  per file.
- `--json` emits `{"schema_version":1,"query":…,"mode":"regex|fixed","case":
  "sensitive|insensitive|smart","roots":[…],"files":[…],"counts":[…],
  "matches":[{"path","line_number","text","submatches":[{"start","end"}]}],
  "context":[{"path","line_number","text"}],"truncated":…}`. `files`,
  `counts`, `matches` and `context` are always arrays, so consumers can index
  them without nil checks. Submatch offsets are byte offsets into `text`.
- Exit status follows grep convention: `0` if at least one match was found,
  `1` if none, `2` on an error (bad regex, unreadable root, ripgrep failure).
  `--json` still prints the document on the no-match exit.
- A missing `rg` is an error with an install hint; there is no silent fallback
  to a second regex engine.

## Trash

`lsdx trash <query> [path...]` uses the same query language as `find`, but
moves matching entries into a managed, restorable trash. It is a dry run unless
`--yes` is given.

```sh
lsdx trash ./scripts.tar              # trash one path directly
lsdx trash ./scripts.tar --purge --yes  # skip the trash, delete permanently
lsdx trash 'size:>1G' ~/Code         # review query matches
lsdx trash 'size:>1G' ~/Code --yes   # move them
lsdx trash --list                    # sessions
lsdx trash --restore last            # undo the newest session
lsdx trash --empty                   # dry run: how much is in the trash
lsdx trash --empty --yes             # permanently delete every session
```

- An existing path is treated as a direct target; otherwise the first argument
  is a query and the remaining arguments are roots.

- The default match kind is `files`; `--only dirs` or `--only all` opts into
  directories. A selected directory moves as a whole, and matches inside it
  are folded into that move.
- `.git` is skipped by default; `--all` includes it. Other hidden entries are
  scanned.
- `$HOME` requires `--force`; the filesystem root is always refused. The trash
  directory itself is excluded from scans.
- `--limit`, `--depth`, `--ignore`, `--git-ignore`, `--fast`, `--mode` and
  `--include-cloud` behave as they do for `find`. The preview lists at most 20
  rows but the summary always covers every match.
- The managed trash lives at `$XDG_DATA_HOME/lsdx/trash` (default
  `~/.local/share/lsdx/trash`); `LSDX_TRASH_DIR` overrides it. Each session
  writes a manifest with original paths, sizes and modes.
- Nothing is permanently deleted by trashing. `--restore` refuses to overwrite
  an existing destination and rolls back partial restores.
- `--empty` is the only permanent deletion path for the trash itself. It is a
  dry run by default; `--empty --yes` removes every session and cannot be
  undone. It refuses `/` or `$HOME` as the trash directory.
- `--purge` skips the trash and permanently removes the matched paths. It is a
  dry run unless `--yes` is also given. It refuses `/` and `$HOME` as roots and
  is the only way for `trash` to unlink a matched entry.
- Cross-device moves are refused with a clear error rather than copying and
  deleting.
- `--json` emits `{"schema_version":1,"dry_run":…,"purged":…,"query":…,
  "roots":[…],"items":…,"total":…,"session":…,"entries":[…],
  "failures":[…]}`. `--list --json` emits sessions; `--restore --json` emits
  the restored session.

## Presentation

| Flag | Default | Description |
|---|---|---|
| `--theme <name>` | `tokyo-night` | built-in slug, user theme ID, or a path to a theme YAML file |
| `--icons <mode>` | `auto` | `auto`, `always`, `never` |
| `--no-icons` | off | same as `--icons=never`; `NO_ICONS` is the environment form |
| `--hyperlink <mode>` | `auto` | OSC 8 file links: `auto`, `always`, `never` |
| `-F`, `--classify` | off | append `ls -F` suffixes (`/`, `@`, `=`, `|`) |
| `--no-classify` | off | never append suffixes; `auto` appends only when icons are off |
| `--quoting-style <style>` | `literal` | quote names: `literal`, `shell`, `shell-escape`, `c`, `escape` |
| `--time-style <style>` | `default` | `default`, `iso`, `long-iso`, `full-iso`, `long`, `relative`, `+FORMAT` |
| `--full-time` | off | same as `--time-style=full-iso`; implies `--long` |
| `-u`, `--access-time` | off | long view shows access time instead of modification time |
| `-c`, `--change-time` | off | long view shows inode change time |
| `--meta-color <mode>` | `theme` | long metadata: `theme` uses role colors, `text` uses the body-text color |
| `-i`, `--inode` | off | inode column (implies `--long`) |
| `--links` | off | link-count column (implies `--long`) |
| `--blocks` | off | allocated 512-byte blocks (implies `--long`) |
| `--total` | off | print `total N` before each long section (implies `--long`) |
| `--group-directories-first` | off | alias for `--dirs-first` |
| `--color <mode>` | `auto` | `auto`, `always`, `never` |
| `--no-color` | off | same as `--color=never`; wins over `--color` |
| `--no-owner` | off | hide owner/group in long views |
| `-n`, `--numeric-owner` | off | print UID/GID numbers (implies `--long`) |
| `--size-color` | off | paint sizes relative to the largest file (implies `--long`) |
| `--block-size <size>` | — | round sizes up to `size` bytes (e.g. `1K`, `1M`, `1024`; implies `--long`) |
| `-k` | off | same as `--block-size=1K` (1024-byte blocks) |
| `--si` | off | decimal (powers of 1000) size units (implies `--long`) |
| `--bars` | off | six-cell size bars (implies `--long`; needs >80 columns) |
| `--sizes` | off | tree: show directory subtree totals (apparent; hardlinks once) |
| `--ls-colors <mode>` | `auto` | color names from `$LS_COLORS`: `auto`, `always`, `never` |
| `--pager <mode>` | `never` | page long output through `$PAGER`: `never`, `auto`, `always` |
| `--no-pager` | off | disable paging (same as `--pager=never`) |
| `-q`, `--quiet` | off | suppress non-fatal warnings; truncation is still reported |
| `--mime` | off | MIME column in `--smart` |
| `--width <n>` | auto | force a layout width; automatic width uses the terminal ioctl, with `$COLUMNS` only as a non-TTY fallback |

`--icons=auto` enables Nerd Font glyphs only on a TTY with a UTF-8 locale and
a terminal that is neither `dumb` nor the Linux console. Glyphs take the same
semantic color as the name (directories, archives, media, etc.). A patched font
cannot be detected; use `--icons=never` if glyphs render as boxes. Without
icons, names use `ls-F`-style suffixes (`/`, `@`, `=`, `|`).

`--classify` forces those suffixes even when icons are on, and `--no-classify`
turns them off even when icons are off. The default (`auto`) is the historic
behavior: suffixes only when icons are unavailable. `NO_ICONS` disables icons
unless `--icons` is passed explicitly.

`--hyperlink=auto` adds OSC 8 `file://` links around names on terminals known to
support them (iTerm2, WezTerm, kitty, Ghostty, VS Code, VTE-based terminals,
Alacritty, foot, …) and never in a pipe. `always` and `never` override the
detection. Links are independent of color and of `--classify`.

### Time styles

`--time-style` controls the long-view date column:

| Style | Example |
|---|---|
| `default` | `Nov 28 21:51` this year, `2024-05-01` otherwise |
| `iso` | `2026-05-01` |
| `long-iso` | `2026-05-01 10:30` |
| `full-iso`, `--full-time` | `2026-05-01 10:30:00 +0000` |
| `long` | `Fri May  1 10:30:00 2026` |
| `relative` | `3m`, `5h`, `2d`, `6w`, `4mo`, `2y` |
| `+FORMAT` | strftime-style, e.g. `+%Y/%m/%d %H:%M` |

The column width follows the formatted values, so custom styles stay aligned.
`--time-style` and `--full-time` require `--long` or `--smart`.

### Metadata colors

`--meta-color` controls the long-view permission, owner/group, date, inode,
links and blocks columns:

- `theme` (default) uses each theme's `perm`, `owner`, `date` and `muted`
  roles, so metadata stays quiet but readable.
- `text` renders those columns in the theme's body-text color (normal
  foreground). Names, size accents and permission risk bits keep their own
  colors. `white`, `foreground` and `default` are aliases.

Equivalent config: `listing.meta_color: text`, or `LSDX_META_COLOR=text`.

### Extra long-view columns

`-i`/`--inode`, `--links` and `--blocks` add columns before the mode string and each
implies `--long`. `--blocks` prints `st_blocks` (512-byte units); unavailable
values render as `-` or `?`, never as a misleading zero. `--total` prints
`total <apparent bytes>` before each section, matching the per-target sections
used with multiple paths.

Well-known folders get distinct glyphs instead of the plain folder: Downloads,
Documents, Desktop, Music, Pictures, Videos/Movies, Public, Library,
Applications, Templates, `src`/`code`/`projects`, `tests`, `docs`, `assets`,
`node_modules`/`vendor`, `bin`/`cmd`/`scripts`, `.git`/`.github`,
`.ssh`, `.config`, `.cache`, `home`, `Trash`. Matching is by base name and
case-insensitive.

`--color=auto` honors `NO_COLOR`, requires a TTY, and detects truecolor via
`COLORTERM` / `TERM=*direct*`, 256 colors via `TERM=*256color*`, otherwise 16.
`--color=always` overrides `NO_COLOR`.

### Time fields

By default the long view shows modification time. `-u` switches it to access
time and `-c` to inode change time. Both imply `--long` and honor
`--time-style`. Sorting is independent: use `--sort=atime`, `--sort=ctime` or
`--sort=birthtime` to order by a timestamp.

```sh
lsdx -l -u                       # access time column
lsdx -l -c --time-style=iso      # change time, ISO dates
lsdx -l --sort=atime --reverse   # least-recently-accessed last
```

`-u` and `-c` are mutually exclusive.

### Filename quoting

`--quoting-style` makes names safe to copy or pipe. It applies to grid, long,
tree and smart views:

| Style | Example |
|---|---|
| `literal` (default) | `a file.txt` |
| `shell` | `'a file.txt'` (quoted only when needed) |
| `shell-escape` | `'a file.txt'` (always quoted) |
| `c` | `"a file.txt"` with `\n`, `\t`, `\"`, `\xHH` escapes |
| `escape` | escapes without surrounding quotes |

```sh
lsdx --quoting-style=shell -1
lsdx -l --quoting-style=c
```

### Size units

Sizes are human-readable by default. `--si` uses decimal (powers of 1000)
units, `--block-size` rounds up to a chosen block, and `-k` is shorthand for
1024-byte blocks. All imply `--long`.

```sh
lsdx -l --si                     # 1.0kB, 12MB
lsdx -l --block-size=1K          # 1.0K per block boundary
lsdx -lk                         # same as --block-size=1K
lsdx -l --block-size=1M --sort=size
```

`--si` and `--block-size` are mutually exclusive.

### LS_COLORS

`--ls-colors=auto` (default) colors entry names from the `LS_COLORS`
environment variable when it is set, so an existing GNU `ls` configuration
carries over. Type codes (`di`, `ln`, `ex`, `or`, `so`, `pi`, `bd`, `cd`) and
`*.extension` suffixes (including multi-dot names such as `*.tar.gz`) are
supported. Metadata columns keep the theme roles.

```sh
LS_COLORS='di=01;34:*.go=32:*.tar.gz=01;35' lsdx
lsdx --ls-colors=never           # ignore $LS_COLORS, keep the theme
```

### Paging

`--pager=never` (default) writes directly, like `ls`. `auto` sends long
listings to `$PAGER` (default `less -R`) only when the output is a terminal and
taller than the screen. `always` pages regardless of length. Piped output is
never paged. `--no-pager` is shorthand for `--pager=never`.

Set it persistently with `listing.pager` in the config or `LSDX_PAGER`.

```sh
lsdx -lR --pager=auto            # page a long recursive listing when needed
PAGER='less -R' lsdx -lR --pager=always
lsdx --no-pager -lR              # explicit; also the default
```

## Disk usage

`lsdx du [path...]` reports how much space each path uses and where it went.
It scans recursively and prints a complete TOP-LEVEL table, the largest files,
and the total, with proportional bars and share-of-total percentages:

```
/path
⟨ 4.2G on disk ⟩ · 1,234 files · 87 dirs

TOP-LEVEL                      FILES    SIZE
node_modules/                 12,431    2.4G  █████████░░░░░░░  57%
.git/                          4,820    980M  ████░░░░░░░░░░░░  23%
dist/                            187    420M  ██░░░░░░░░░░░░░░  10%
src/                             642    210M  █░░░░░░░░░░░░░░░   5%
assets/                           96    190M  █░░░░░░░░░░░░░░░   5%

LARGEST FILES                                           SIZE
node_modules/foo.js                                     240M  █░░░░░░░░░░░░░░░   6%
...
TOTAL  4.2G
```

- `du` measures allocated blocks by default (the space files actually occupy
  on disk); `--apparent` sums file lengths instead. The `--heatmap` view is
  the same engine with apparent sizes by default and `--allocated` as the
  opt-in. Allocated sizes (`st_blocks * 512`) can exceed apparent bytes. The
  summary labels the mode `on disk` or `apparent`. `.git excluded` and
  `depth N` are shown quietly on the header line.
- `du` scans `.` when no path is given. `du -s` prints a single
  `SIZE  PATH` line, like GNU `du -s`, and `du --json` emits the same
  document as `--heatmap --json`.
- Hardlinks are counted once per scan, keyed by `(dev, ino)`.
- Symlinks are never followed; their own size counts.
- `TOP-LEVEL` is complete: every immediate child of the scanned root —
  directories and files together — largest first. Nothing is folded into an
  `other` row. Drill into a row by running `lsdx du <path>`.
- The `FILES` column is the number of non-directory entries in a directory's
  subtree. Files show `—`. The column is hidden below 70 columns and is a
  lower bound when `--depth` stops the walk.
- `--nested` switches the directory section back to a multi-level ranking,
  where a parent and its children can both appear. That duplicates bytes by
  design and is useful only for inspecting unusual trees.
- Bars are share of the whole tree in every section, so equal lengths mean
  equal sizes. A row below half a cell draws no filled block; the percentage
  still shows that it is non-zero.
- `--depth` limits the walk; the header then shows `depth N` and totals are
  prefixed with `≥`. A directory at the limit is shown with `≥`/`…`.
- `.git` is skipped by default (and the header says so) because it usually
  dwarfs the work tree; `--all` includes it and other hidden entries.
- `--ignore` and `--git-ignore` prune before totals are computed, so
  `lsdx du --ignore node_modules` reports the size without dependencies.
- `--top N` caps the `LARGEST FILES` ranking (default 10). The header says
  `top 10 of 1234` when the list is cut; `TOP-LEVEL` is never cut.
- On a TTY, a throttled `scanning… N entries` progress line is written to
  stderr and cleared before rendering.

`--heatmap` cannot be combined with `--tree`, `--long`, `--visual`, `--smart`
or `--git`; use the dedicated view. `--json` is the exception: it switches the
same data to the machine-readable heatmap document.

## Interactive explorer

`lsdx explore [path]` opens the full-screen explorer; `--interactive` is the
equivalent flag form. One path only, defaulting to `.`. It requires a terminal
on both stdin and stdout; otherwise it exits with code 1 before touching the
screen.

`lsdx explore` exposes only browsing flags: `--all`, `--sort`, `--theme`,
`--icons`, `--color`, `--no-color`, `--images`, `--pdf-preview`,
`--ignore`/`--exclude`, `--git-ignore`, `--choose` and `--print0`. Other view
flags are rejected, and `--config` is inherited.


| Key | Action |
|---|---|
| `↑`/`↓`, `j`/`k`, `home`/`end`, `pgup`/`pgdown` | move |
| `→`/`l`, `←`/`h` | expand a directory / collapse or go up to the parent |
| `enter` | open the directory as the new root |
| `backspace` | go up one directory |
| `space` | toggle selection (advances) |
| `a` / `c` | select all visible / clear selection |
| `o` / `e` | open in the default app / edit in `$VISUAL`/`$EDITOR` |
| `y` / `Y` | copy selected (or current) absolute / relative paths via OSC 52 |
| `ctrl+y` / `alt+y` | copy base names / a JSON array |
| `/` | fuzzy filter loaded nodes; `enter` keeps, `esc` clears |
| `ctrl+f` | find across the whole tree; `enter` keeps results |
| `f` / `H` | cycle type filter (find/filter results) / toggle hidden entries |
| `s` | cycle sort: name, size (largest first), time (newest first), type |
| `p` | preview the first page of a PDF |
| `[` / `]` | scroll preview · previous/next PDF page |
| `r` | reload the current directory |
| `?` | help overlay |
| `q`, `ctrl+c` | quit |

### Picking paths

`--choose` (or `lsdx explore --choose`) implies interactive mode and reserves
stdout for the result. The UI is drawn on stderr, so this works:

```sh
cd "$(lsdx --choose)"
$EDITOR $(lsdx --choose)
```

Selection follows the normal explorer keys: `space` toggles a selection,
`enter` accepts the selection. With nothing selected, `enter` on a file returns
that file; on a directory it navigates as usual, so `space` then `enter` picks a
directory. `q`, `esc` and `ctrl+c` cancel without output. When stdout is
captured, stdin must still be a terminal and stderr must be the terminal that
shows the UI.

Use `--print0` (or `-0`) to separate chosen paths with NUL bytes:

```sh
lsdx --choose --print0 | xargs -0 ls -l
```

The tree is lazy: a directory is scanned when expanded or opened. Results
carry a tree generation and per-node token, so a slow load cannot overwrite a
newer directory. The preview pane appears at ≥96 columns and shows metadata
plus content:

- PNG, JPEG and GIF decode natively (≤24 megapixels, ≤32 MiB); HEIC, WebP,
  AVIF, TIFF, SVG and RAW are converted to PNG by `sips` on macOS or
  ImageMagick on Linux when available.
- Markdown is rendered; JSON/YAML/TOML are pretty-printed; CSV becomes a table.
- zip/tar archives show their member table.
- audio/video show metadata from `ffprobe` or macOS `mdls`.
- `--images=auto` (default) uses kitty graphics when the terminal is known to
  support it (kitty, WezTerm, Ghostty, Warp, Konsole ≥22.04, iTerm2 ≥3.5),
  Sixel for Tabby, foot, Windows Terminal, mlterm and Contour, and blocks
  otherwise.
- `--images=blocks` renders truecolor half-blocks (`▀`): native, works over SSH,
  needs no external viewer or graphics protocol.
- `--images=kitty` transmits the downsampled raster through the kitty graphics
  protocol and places it under the blank preview cells, so the terminal shows
  the real pixels instead of ~60-column blocks. Inside tmux it requires
  `allow-passthrough`.
- `--images=sixel` transmits a dithered Sixel bitmap. Sixel lives in the
  terminal grid rather than a separate image layer, so the TUI re-emits it when
  the preview changes. `LSDX_CELL_PIXELS=WxH` overrides the detected cell size
  when the image is too small or too large.
- Forcing `--images=kitty` on a terminal without the protocol shows blank
  preview cells; `blocks` is the portable choice. Sixel on an unsupported
  terminal prints escape data, so use it explicitly only when your terminal
  supports it.
- PDFs default to manual: they show `press p` and render page one on demand
  with `sips`/`qlmanage` (macOS) or `pdftoppm`/`mutool` (Linux). Set
  `preview.pdf: auto` (or `--pdf-preview=auto`) to render files up to 10 MiB
  after a 200 ms delay; larger files stay manual. `off` disables PDF previews.
  Rendering runs in a
  separate process with a 4-second timeout, a 48 MiB input cap and a private
  temp copy. External image converters use the same caps and timeout. These
  renderers are not sandboxed, so treat preview as a bounded system tool, not a
  security boundary.
- On a non-truecolor terminal, images show a note instead of cells.
- Text previews are capped at 32 KiB; binary files are refused; symlink escapes
  are blocked by `os.Root`; ESC/OSC/C0/C1/bidi controls are sanitised.

Decoded images are cached (last 6 thumbnails, 1024px max) so moving through a
folder does not re-decode every visit. Downsampling averages source pixels
instead of point-sampling, which keeps screenshots and line art from shimmering.
`--all`, `--sort`, `--theme`, `--icons` and
`--color` apply; other view flags are rejected.

## Git integration

`--git` adds a fixed two-cell marker before each name and a branch line above
the listing:

| Marker | Meaning |
|---|---|
| `✓` | clean (or not reported by git) |
| `▲` | staged change |
| `●` | modified in the worktree |
| `+` | untracked |
| `»` | renamed |
| `-` | deleted (synthesized row if the file is gone) |
| `!` | merge conflict |

Directories aggregate their descendants' states, so a dirty subtree is visible
without expanding it. The branch line shows `main`, `feature → origin/feature`
when an upstream exists, and `↑2 ↓1` for ahead/behind. Deleted files that no
longer exist get a ghost row, placed in sort order and rendered in the deleted
color with a `-` size.

Collection is read-only by construction: one `git status --porcelain=v2 -z`
per repository with `--no-optional-locks`, so `.git/index` is never refreshed.
If the directory is not a repository, git is missing, or status exceeds two
seconds, LSDX prints one warning and lists without markers. `git.enabled:
false` in the configuration is a kill switch.

`--git --json` emits a `repo` object (`root`, `branch`, `upstream`, `head`,
`ahead`, `behind`) and a `git` field per entry (`clean`, `staged`, `untracked`,
`renamed`, `modified`, `deleted`, `conflict`).

## Configuration

| Flag | Description |
|---|---|
| `--config <path>` | config file (default `~/.config/lsdx/config.yaml`) |

Precedence: **flags > `LSDX_*` environment > config file > defaults**.
Only flags that were explicitly set override the file. See
[CONFIGURATION.md](CONFIGURATION.md).

## Global

| Flag | Description |
|---|---|
| `-h`, `--help` | help |
| `--version` | version, commit and build date |

## Subcommands

| Command | Description |
|---|---|
| `lsdx explore [path]` | full-screen explorer (same as `--interactive`) |
| `lsdx du [path...]` | recursive disk usage: total, rankings, bars (`du -s`, `--json`) |
| `lsdx themes` | list built-in and user themes with color swatches; `*` marks the active theme |
| `lsdx theme use <theme>` | write the default theme to the config |
| `lsdx theme current` | show the effective theme and where it came from |
| `lsdx theme preview <theme>` | render a sample grid + long listing with a theme |
| `lsdx themes --verbose` | every role color plus contrast warnings |
| `lsdx find <query> [path...]` | recursive search (same as `--find`) |
| `lsdx trash <query> [path...]` | dry-run then move matches to a restorable trash |
| `lsdx trash --list` | list trash sessions |
| `lsdx trash --restore <id\|last>` | restore a trash session |
| `lsdx trash --empty [--yes]` | dry-run then permanently delete every session |
| `lsdx trash <query> --purge [--yes]` | skip the trash and delete matches permanently |
| `lsdx view <file>` | preview text, image, PDF or binary |
| `lsdx themes --json` | machine-readable theme list |
| `lsdx doctor [path]` | resolved terminal, color, icon, link, theme, git and config facts |
| `lsdx doctor --json` | machine-readable diagnostics |
| `lsdx config check` | validate the config and show where each value came from |
| `lsdx config check --json` | machine-readable provenance |
| `lsdx alias install <name>` | create `$XDG_BIN_HOME/<name>` (or `~/.local/bin/<name>`) |
| `lsdx alias remove <name>` | remove an alias symlink |
| `lsdx alias list` | list aliases pointing at this binary |
| `lsdx config init [--force]` | write a commented default config |
| `lsdx config path` | print the resolved config path |
| `lsdx completion <shell>` | shell completion (from Cobra) |
| `lsdx lig-spec [--install --name N]` | generate/install lig autocomplete specs (hidden from `--help`) |

## JSON output

`--json` is a stable contract, versioned with `schema_version` (currently `1`).
The published schema is [json-schema.json](json-schema.json).

- One path emits a single listing document:
  `{"schema_version":1,"root":"…","entries":[…]}`. Entries carry `name`,
  `path`, `kind`, `size`, `mode`, `mtime`, `uid`, `gid`, `nlink`, `target`,
  `git`, `depth` and `parent`. With `--smart`, a `detected` object adds
  `description`, `mime`, `language`, `interpreter`, `binary` and `source`
  (`name`, `shebang`, `magic` or `mime`).
- Several paths emit `{"schema_version":1,"sections":[…]}`. Each section keeps
  the exact single-path shape, in argument order.
- `--heatmap --json` emits totals plus the two rankings:
  `total`, `files`, `dirs`, `allocated`, `partial`, `depth`, `top`, `nested`,
  `dir_roots`, `git_excluded`, `truncated`, `warnings`,
  `largest_directories` and `largest_files`. Each ranking item has `path`,
  `size`, `percent` (share of the whole tree, two decimals) and, for
  directories, `files` and `unscanned`.
- `lsdx themes --json` emits `default`, the effective `active` theme, and every
  theme with its roles as `#rrggbb` hex values and optional `attributes`
  (`bold`, `dim`, `italic`, `underline`).
- Unknown JSON fields are additive. A breaking change bumps `schema_version`.

## Themes and diagnostics

Custom themes are plain YAML files with the same schema and required roles as
the built-ins (see [THEMES.md](THEMES.md) and the
[example](example-theme.yaml)):

```
$XDG_CONFIG_HOME/lsdx/themes/<id>.yaml
```

`lsdx --theme <id>` resolves a user theme, and `--theme /path/theme.yaml` loads
one explicitly. A user theme overrides a built-in with the same ID; `themes`
marks the effective theme with `*`, user entries with `+`, and shows their ID.
Unknown keys or missing roles are errors, never silent defaults.
`themes --json` adds `custom`, `source`, `default` and `active`.

To change the default:

```sh
lsdx theme use dracula          # writes theme: dracula to the config
lsdx theme use ./forest.yaml    # stores the absolute path
lsdx theme use dracula --dry-run
lsdx theme current
```

`theme use` validates the theme first, preserves comments and the rest of the
file, writes atomically, and warns when `LSDX_THEME` is set and would override
the file. `theme current` reports the effective value and whether it came from
the file, the environment or the default. Theme names complete for `--theme`,
`theme use`, and the find/explore `--theme` flags.

Preview a palette before committing, and inspect every role:

```sh
lsdx theme preview nord       # sample grid + long listing, TrueColor
lsdx theme preview ./mytheme.yaml
lsdx themes --verbose         # every role color, with contrast warnings
```

`theme preview` accepts a built-in ID, a user theme ID, or a path, and renders
a synthetic grid and long listing so you can judge colors without changing the
default. `themes --verbose` prints every role and warns when a required text
role falls below 3:1 contrast on the theme's presumed background, or when a
custom theme omits an optional role such as `dir_type`.

`lsdx doctor [path]` prints the resolved width and source (`ioctl`, `COLUMNS`,
default), color profile, icon and link decisions, locale/UTF-8, `TERM` and
`TERM_PROGRAM`, the config path and validity, the resolved theme and whether it
is custom, and git discovery. `--json` emits the same data with
`schema_version: 1`.

`lsdx config check` validates the resolved configuration and prints every key
with the layer that supplied it: `file`, `env`, or `default`. `--json` is
available for scripts. Flags are not applied inside the subcommand, so nothing
is reported as coming from a flag.

## Short command names

`lsdx` is the canonical, package-owned name. To get a shorter command without a
global collision:

```sh
lsdx alias install lsx     # ~/.local/bin/lsx -> /usr/bin/lsdx
lsdx alias list
lsdx alias remove lsx
```

- The alias directory is `$XDG_BIN_HOME`, or `~/.local/bin` when unset; it must
  be on `PATH` (a warning is printed if it is not).
- `--force` replaces an existing file/link or removes a link that points
  somewhere else.
- The invoked name is reflected in `--help`, `--version` and generated
  completions, so `lsx completion bash` registers `lsx`.
- Packages do not install `/usr/bin/lsx`; that name already belongs to another
  ls replacement. A shell alias (`alias lsx=lsdx`) is the no-symlink
  alternative.

## Exit codes

| Code | Meaning |
|---|---|
| `0` | success, including warnings about unreadable subdirectories |
| `1` | runtime failure (target missing, permission denied on the root) |
| `2` | usage or configuration error, including unimplemented phase flags |
| `130` | interrupted (SIGINT / SIGTERM) |

A closed pipe (`lsdx | head`) terminates output cleanly with status 0.

## Permission colors

In long, smart, tree-long and find-long views the mode string is colored by
meaning:

- the type character follows the entry kind (`d` dir, `l` link, `s` socket,
  `p` FIFO, `b`/`c` device); the leading `d` uses the optional `dir_type`
  theme role (falling back to `dir`), so themes can give it a distinct accent;
- `x` bits use the exec role (or the dir role for directories);
- group/other write bits and setuid/setgid/sticky bits use the warning role;
- `-` placeholders are muted;
- read and owner-write bits use the normal permission role.

Rows with group/other write or a special bit get a trailing `⚠`; the marker is
plain text, so it survives `--color=never`.

`--color=never` and `NO_COLOR` still produce the plain mode string.

## Size heat and bars

`--size-color` paints the size cell relative to the largest file in the listing:

- normal below 15%
- warm at ≥15%
- hot at ≥50%

Files below **1 MiB** stay normal, so a lone small file never turns red.
Directories, deleted ghosts and zero-byte files are never painted. The colors
come from the theme's `size_warm` / `size_hot` roles.

`--bars` adds a six-cell bar before the size column, scaled to the same maximum
(minimum one block for any non-zero file). Bars need **more than 80 columns**
and are dropped first as the terminal narrows. Both options imply `--long` and
are available as `listing.size_color` / `listing.bars` in the configuration.

## Directory sizes

A directory's inode size is not its content size, so `--long`, `--smart` and
`--tree` show `-` for directories instead of a misleading `96B`. Placeholders
(`-`, `?`, `…`) use the muted role, so they recede behind real sizes.

`--tree --sizes` opts into directory totals from the entries the walk already
saw. They are **apparent** bytes (`st_size`), not allocated blocks:

- hardlinks are counted once per `(dev, ino)`, so a folder total is unique bytes
  even though each hardlink row still shows its own size;
- directory inodes are not counted;
- symlinks are not followed, but their own size is included;
- dotfiles, including `.git`, follow the usual `-a` rule;
- a directory at the `--depth` limit or one that cannot be read shows `…`
  (contents unknown), and its ancestors show `≥` because their totals are lower
  bounds.

`--visual` and `--heatmap` show recursive totals too; the heatmap adds rankings
and `--allocated` for allocated-block accounting. For a flat listing, run
`lsdx du <path>` or `lsdx --visual`.

## Output rules

- Piped output is one entry per line, no color, no icons — `lsdx | wc -l` is
  exact.
- Warnings go to stderr. Repeated permission-denied directories collapse into
  one summary line; other warnings are capped at five lines plus a count.
- An unreadable directory is treated as unknown, not empty: recursive views
  mark it `…` and print totals as lower bounds (`≥`).
- `-q` / `--quiet` suppresses non-fatal warnings (scan and git). Truncation is
  still reported because it changes the listing.
- Hitting `performance.max_entries` truncates output and prints a warning; the
  exit code stays 0.
- Long formats degrade by dropping group, owner, then date columns when the
  terminal is too narrow, and truncate names only as a last resort.
