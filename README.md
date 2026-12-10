# LSDX

A directory lister that is fast by default and beautiful on request.

LSDX is a from-scratch Go reimagining of `ls` / `lsd` / `eza`: one static binary,
read-only scanning by default (with an explicit, restorable trash command), a
lazy filesystem scanner, a streaming renderer, a
content detector that only reads what the name cannot explain, read-only Git
status, recursive disk-usage analysis, and a full-screen explorer — all in one
static binary with a design system of its own.

```
$ lsdx --visual --width 72
/tmp/lsdx-readme
3 directories · 6 files · 51K
────────────────────────────────────────────────────────────────────────

├── assets/                                               23K (1) ███░░░
│   └── logo.png                                          23K     ██████
├── docs/                                                4.9K (1) █░░░░░
│   └── README.md                                        4.9K     ██████
├── go.mod                                                 9B     █░░░░░
└── src/                                                  22K (3) ███░░░
    ├── config.go                                        2.9K     █░░░░░
    ├── engine.go                                        7.8K     ██░░░░
    └── main.go                                           12K     ███░░░
```

Disk usage is the same scan, aggregated. `lsdx du` is the subcommand and
defaults to allocated blocks; `--apparent` sums file lengths. The `--heatmap`
view is the same report with apparent sizes by default:

```
$ lsdx du --width 72
/tmp/lsdx-readme
⟨ 51K on disk ⟩ · 6 files · 3 dirs

TOP-LEVEL                                             FILES  SIZE
assets/                                                  6   23K  █████░░░░░  45%
src/                                                     5   22K  ████░░░░░░  43%
docs/                                                    3  4.9K  █░░░░░░░░░  10%
README.md                                                —  1.1K  ░░░░░░░░░░   2%

LARGEST FILES                                     SIZE
assets/logo.png                                     23K  █████░░░░░  45%
src/main.go                                         12K  ██░░░░░░░░  24%
...

TOTAL     51K
```

The explorer is its own command (`lsdx explore [path]`) and keyboard-first:

| Key | Action |
|---|---|
| `↑`/`↓`, `j`/`k` | move |
| `→`/`l`, `←`/`h` | expand / collapse, or go up at the top level |
| `enter`, `backspace` | open directory as root, go up |
| `space`, `a`, `c` | select, select visible, clear |
| `o` / `e` | open in default app / edit in `$EDITOR` |
| `enter` | open directory as root (choose: accept file/selection) |
| `y` / `Y` | copy absolute / relative paths via OSC 52 |
| `ctrl+y` / `alt+y` | copy names / JSON array |
| `/` | fuzzy filter the loaded tree |
| `ctrl+f` | find across the whole tree |
| `f` / `H` | cycle type filter (find/filter) / toggle hidden |
| `s` | cycle sort: name, size, time, type |
| `p` | preview the first page of a PDF |
| `[` / `]` | scroll preview · previous/next PDF page |
| `?`, `q` | help, quit |

Images and PDFs are previews too:

- PNG, JPEG and GIF decode natively; HEIC, WebP, TIFF, SVG and RAW fall back
  to `sips` on macOS or ImageMagick on Linux.
- `--images=auto` (default) picks the kitty graphics protocol for kitty,
  WezTerm, Ghostty, Warp, Konsole ≥22.04 and iTerm2 ≥3.5. Tabby, foot,
  Windows Terminal, mlterm and Contour use Sixel; anything else uses blocks.
- `--images=kitty` transmits the actual raster and places it under the preview
  cells; full resolution and alpha.
- `--images=sixel` uses the Sixel graphics protocol. Tabby, foot, Windows
  Terminal and Contour support it. `LSDX_CELL_PIXELS=WxH` overrides the cell
  size if the image is rendered too small or too large.
- `--images=blocks` draws truecolor half-blocks; works in every truecolor
  terminal and over SSH. Inside tmux, kitty needs `allow-passthrough`;
  otherwise use blocks.
- PDFs default to manual: press `p` to render page one with `sips`/`qlmanage`
  on macOS or `pdftoppm` on Linux. Set `preview.pdf: auto` to render small
  files after a short delay, or `off` to disable. Nothing parses the PDF inside
  `lsdx`, and the renderer runs with a timeout.

## Status

| Feature | State |
|---|---|
| Fast grid / one-line / long listing | shipped |
| Recursive `--tree` with depth limits | shipped |
| Opt-in `--tree --sizes` totals (`≥`, `…` markers) | shipped |
| Nerd Font icons (auto / always / never), incl. named folders | shipped |
| 10 built-in themes + user YAML themes | shipped |
| Natural, case-insensitive sort + size/time/type/ext | shipped |
| Symlink classification (ok / broken / external) | shipped |
| Stable `--json` output | shipped |
| Config file + `LSDX_*` env + flag precedence | shipped |
| `--visual` totals, counts and bars | shipped |
| `--smart` / `--mime` name-first detection | shipped |
| `--git` markers, branch and deleted rows | shipped |
| `--heatmap` usage rankings and bars | shipped |
| `lsdx du` subcommand (total, rankings, `-s`, `--apparent`) | shipped |
| `lsx trash` (dry-run, managed trash, `--list`/`--restore`) | shipped |
| `--interactive` explorer | shipped |
| Size heat (`--size-color`) and bars (`--bars`) | shipped |
| Ignore globs, `.gitignore` filtering, `--only` | shipped |
| Explorer find, hidden/type toggles, `--choose` | shipped |
| `lsx view` text/image/PDF/binary previews | shipped |
| `view` Markdown/JSON/YAML/TOML/CSV previews | shipped |
| `view` archive listing and media metadata | shipped |
| Explorer `o`/`e` open and edit actions | shipped |
| NUL-delimited `find --print0` / `--choose --print0` | shipped |
| Versioned JSON: multi-path sections, heatmap data, themes | shipped |
| OSC 8 hyperlinks, time styles, `-F`, inode/links/blocks, totals | shipped |
| Recursive CLI find (`--find`, literal, glob or regex) | shipped |
| Find query DSL (`ext:`, `size:`, `mtime:`, `path:`, `type:`, `-term`) | shipped |
| Content search (`lsx grep`, ripgrep-backed) | shipped |
| Custom theme files, `lsdx doctor`, `lsdx config check` | shipped |
| User-level short aliases (`lsdx alias install`) | shipped |
| Theme switching: `theme use/current`, name completion | shipped |
| `theme preview`, `themes --verbose` role/contrast view | shipped |
| Recursive flat listing (`-R`) with per-directory sections | shipped |
| Time fields (`-u`/`-c`), quoting styles, block-size/`--si` | shipped |
| `LS_COLORS` import (`--ls-colors`) | shipped |
| Pager integration, `--watch`, `--compare` | shipped |

## Install

macOS, with Homebrew:

```sh
brew install devinatencio/tap/lsdx
```

Any platform with **Go 1.26 or newer** (`os.Root`, `testing/synctest`, and
Bubble Tea v2):

```sh
go install github.com/devinatencio/lsdx/cmd/lsdx@latest
```

From source:

```sh
git clone https://github.com/devinatencio/lsdx
cd lsdx
make build        # -> bin/lsdx (static, trimmed, version stamped)
make test
```

Put the binary anywhere on `$PATH`. Tier 1 platforms are Linux and macOS
(amd64/arm64). No cgo, no runtime assets: themes and icons are embedded.

For native Linux packages, the repository includes an RPM spec and Debian
packaging:

```sh
make package-rpm     # RPM: dist/*.rpm (needs rpmbuild, Linux)
make package-deb     # DEB: ../lsdx_1.5.0_*.deb (needs dpkg-buildpackage)
```

Or build both `.deb` and `.rpm` on any host (including macOS) with
[nfpm](https://nfpm.goreleaser.com), no `rpmbuild`/`dpkg`/root required:

```sh
make package-nfpm                 # dist/lsdx_1.5.0-1_amd64.deb + .x86_64.rpm
make package-nfpm PKG_ARCH=arm64  # arm64
make package-nfpm-all             # both architectures
```

### Short command name

`lsdx` stays the canonical, package-owned name. If you want something shorter,
create a user-level symlink:

```sh
lsdx alias install lsx     # ~/.local/bin/lsx -> lsdx
lsdx alias list
lsdx alias remove lsx
```

The alias uses `$XDG_BIN_HOME`, or `~/.local/bin` when unset, and must be on
`PATH`. Packages deliberately do not install `/usr/bin/lsx`: that name is
already used by another ls replacement. `lsx --help`, `--version` and generated
completions follow the invoked name.

A shell alias is the no-symlink alternative:

```sh
alias lsx=lsdx
```

### lig / fig completion

If you use lig (formerly fig), generate user specs from the real command tree:

```sh
lsdx lig-spec --install --name lsdx --name lsx
```

Or from a checkout:

```sh
make lig-specs
```

The generator writes to the directory reported by `lig specs path`, adds
positional path completion, and includes the common `-al` / `-la` combined
aliases. Restart the shell so lig reloads the specs. Use
`lsdx lig-spec --name lsdx` to print a spec to stdout instead of installing it.

See [packaging/README.md](packaging/README.md) for prerequisites, versioning
and offline builds.

## Usage

```sh
lsdx                          # colorized grid
lsdx -la                      # all entries, long format
lsdx -alh                     # -h is accepted; sizes are already human-readable
lsdx -x                       # grid fills rows left-to-right (ls -x)
lsdx -ln                      # numeric UID/GID, no user lookups
lsdx -l --size-color          # big files stand out in the size column
lsdx -l --bars                # six-cell size bars (implies --long)
lsdx -lF --time-style=iso     # suffixes and ISO timestamps
lsdx -l -u --time-style=iso   # access time instead of modification time
lsdx -l -c                    # inode change time
lsdx -l --quoting-style=shell # shell-quote names with spaces or symbols
lsdx -l --block-size=1K       # sizes in 1K blocks (`-k` is the same)
lsdx -l --si                  # decimal (powers of 1000) sizes
lsdx -li --links --total
                              # extra columns and a section total
lsdx --hyperlink=always       # clickable names (OSC 8)
lsdx --sort=type,name         # primary key plus tie-breaker
lsdx --sort=birthtime         # creation time, or mtime where unsupported
lsdx -alS                     # ls -S: all, long, biggest first
lsdx -alt                     # ls -t: all, long, newest first
lsdx --tree --depth 3 src     # three levels under src
lsdx --tree --sizes           # ...with apparent directory totals
lsdx -R                       # recursive flat listing (ls -R style sections)
lsdx -lR src                  # recursive long listing, grouped by directory
lsdx --visual --depth 3       # totals, counts, proportional bars
lsdx --smart                  # detected types (zero reads for known names)
lsdx --smart --mime           # MIME types instead of descriptions
lsdx --git                    # status markers, branch, deleted rows
lsdx --git --tree             # ...in any layout
lsdx --heatmap --top 20       # where the disk space went
lsdx du                       # the same, allocated by default
lsdx du -s ~/Code             # one line: size and path
lsdx du --apparent .          # sum file lengths instead of blocks
lsdx / --find Cryptex.dmg     # long listing for the found file
lsdx find Cryptex.dmg /       # the same search as a subcommand
lsdx find bash --fast         # skip target/, .git, node_modules, caches
lsdx view README.md           # one-shot text/image/PDF preview
lsdx view --page 2 doc.pdf    # another PDF page
lsdx view --output p.png doc.pdf
                              # save the rendered page
lsdx view archive.zip         # list archive members
lsdx view video.mp4           # duration, codecs and resolution
lsdx find bash --exclude cache
                              # prune cache/ during the search
lsdx find 'ext:go size:>1M -path:vendor'
                              # query DSL: Go files over 1M, no vendor/
lsdx find 'mtime:<7d type:file path:src'
                              # recently modified files under src/
lsdx grep TODO src            # search file contents (uses ripgrep)
lsdx grep -i 'func main' --glob '*.go'
                              # case-insensitive, Go files only
lsdx trash 'size:>1G' ~/Code  # dry-run: review what would be trashed
lsdx trash ./scripts.tar      # trash one path directly
lsdx trash ./scripts.tar --purge --yes
                              # skip the trash; delete permanently
lsdx trash 'size:>1G' --yes   # move matches to a restorable trash
lsdx trash --list             # list trash sessions
lsdx trash --restore last     # undo the newest session
lsdx trash --empty            # dry run: what is in the trash
lsdx trash --empty --yes      # permanently delete every session
lsdx grep -F 'a.b' -C 2 notes.txt
                              # literal pattern with context
lsdx grep -l --print0 TODO . | xargs -0 ls -l
                              # NUL-safe file list for xargs
lsdx find bash --include-cloud
                              # also search iCloud/CloudMounter/Dropbox
lsdx / --find Cryptex.dmg --find-format path
                              # raw path for scripts
lsdx ~/Code --find '*.dmg'    # glob search
lsdx --ignore node_modules    # hide a name at any depth (repeatable)
lsdx --git-ignore --tree      # honor .gitignore while walking
lsdx --only dirs              # flat listing: directories only
lsdx --heatmap --allocated    # blocks on disk, not apparent bytes
lsdx explore                  # browse, filter, preview, select
lsdx --interactive            # same thing as a flag
lsdx --choose                 # pick paths; results go to stdout
lsdx --choose --git-ignore    # ...skipping ignored build output
lsdx --sort size --reverse    # largest first
lsdx --theme cyberpunk        # switch palette for one command
lsdx --ls-colors=never        # ignore $LS_COLORS, keep the theme
lsdx theme preview nord       # render a sample grid + long listing
lsdx theme use dracula        # make dracula the default (writes config)
lsdx theme current            # show the effective theme and source
lsdx --theme ./mytheme.yaml   # load a theme file
lsdx themes --verbose         # every role color + contrast warnings
lsdx -R --pager=auto          # page a long recursive listing through $PAGER
lsdx --watch ~/build          # re-list when the directory changes (Ctrl+C)
lsdx --compare old/ new/      # diff two directory trees
lsdx doctor                   # resolved terminal/theme/config facts
lsdx config check             # validate config + show value sources
lsdx --json | jq .entries     # machine-readable
lsdx --json a b | jq .sections
                              # one section per target, in order
lsdx --heatmap --json         # totals + rankings as data
lsdx themes --json            # palettes and role colors
lsdx themes                   # list palettes with swatches
lsdx config init              # write a commented config
```

Full flag reference: [docs/CLI_REFERENCE.md](docs/CLI_REFERENCE.md).
Configuration: [docs/CONFIGURATION.md](docs/CONFIGURATION.md).
Themes: [docs/THEMES.md](docs/THEMES.md) · [example](docs/example-theme.yaml).

## Design

- **Read-only scanning.** The scanner never opens a file for writing and never
  executes anything. `os.Root` makes escaping the listed directory a kernel
  guarantee, even through crafted symlinks. A test parses the scanner's AST to
  fail the build if a mutating `os.*` call appears. The only writer is the
  explicit `lsx trash` command, which moves files into a restorable trash.
  Permanent deletion requires the separate, explicit `--purge --yes`.
- **Sizes can show magnitude.** `--size-color` paints sizes relative to the
  largest file (warm ≥15%, hot ≥50%, 1 MiB floor), and `--bars` adds six-cell
  bars; both imply `--long`, can be enabled in the config, and cost no extra
  syscalls. Bars appear only above 80 columns.
- **Icons know familiar folders.** `Downloads`, `Documents`, `Desktop`, `Music`,
  `Pictures`, `Movies`, `Public`, `Library`, `src`, `tests`, `node_modules`,
  `.git`, `.ssh`, `.config` and friends get their own glyphs; unknown folders
  keep the plain folder. The same table is used by every layout and the explorer,
  and each glyph takes the name's semantic color, so folders, archives and media
  icons match their labels.
- **Width is real and packing is exact.** Terminal size comes from the ioctl,
  not a possibly stale `$COLUMNS`; the grid finds the smallest row count that
  fits using actual per-column widths instead of assuming every name is as wide
  as the longest one.
- **Metadata is opt-in.** Directory enumeration uses `ReadDir` type bits, and
  each layout declares a `Needs` bitmask. Colored short views collect mode bits
  so executable names keep their green role; uncolored/piped output does not,
  and `--long` pays only for the columns it shows.
- **Names can be links and can classify themselves.** `--hyperlink=auto` wraps
  names in OSC 8 `file://` links on terminals known to support them; links and
  color are independent and nothing is emitted in a pipe. `-F`/`--classify`
  forces `ls -F` suffixes, `--no-classify` suppresses them, and `auto` keeps the
  icon-aware default. File names use semantic category roles (`code`, `config`,
  `archive`, `media`, `document`, `binary`) from the shared filetype table;
  executables, directories, symlinks and backups keep their dedicated roles.
  Permission strings are segmented too: the leading `d` can use its own
  `dir_type` accent, execute bits use the exec/dir role, group/other-write and
  setuid/setgid/sticky bits use the warning role, and placeholder dashes recede
  into muted. Rows with those risks get a trailing `⚠`.
  `--time-style` accepts `iso`, `long-iso`, `full-iso`, `long`,
  `relative` or strftime-style `+FORMAT`; `--inode`, `--links`, `--blocks` and
  `--total` add the long-view columns. `--meta-color=text` (or
  `listing.meta_color: text`) renders permissions, owner/group and dates in the
  normal body-text color while names and size accents stay colorful.
  `--sort` takes a comma-separated key list
  (`type,name`), with `ctime` and `birthtime` (mtime fallback) available.
- **The JSON contract is versioned.** Every document carries
  `schema_version: 1`. One path emits a listing document; several paths emit a
  `sections` wrapper in argument order; `--heatmap --json` emits totals and
  rankings; `themes --json` emits roles and attributes. The schema is published
  in `docs/json-schema.json`, and fields are additive within a version.
- **One file-type table.** Extensions, well-known filenames, MIME guesses and
  language names live in `internal/filetype`. Icons and detection both read it,
  so they cannot disagree. Detection reads content only when the name is
  unknown, and never opens a FIFO, socket, device or symlink.
- **One model, many views.** A scan produces a flat, parent-indexed snapshot.
  Renderers are pure functions of snapshot + width + palette, which is why the
  entire visual layer is covered by golden tests without a terminal.
- **Bounded concurrency.** Fixed worker counts, context cancellation everywhere,
  deterministic output regardless of scheduling. No unbounded `go func()`.
- **Streaming output.** Rows are written through one reusable buffer as they are
  built; a 100k-entry listing does not build a 100k-line string in memory.
- **The explorer is a view, not a second tool.** It reuses the scanner, theme,
  icons, text metrics and preview sandbox: a lazy tree loaded per directory,
  async loads with generation tokens, fuzzy filtering over loaded nodes, and
  32 KiB text / 24 MP image previews read through `os.Root`. PDFs render page
  one on demand through an external tool, never in-process. `ctrl+f` adds a
  one-shot recursive walk through the same scanner, so ignore rules, the entry
  cap and cancellation apply; matching then happens in memory per keystroke.
  `H` rescans with hidden entries, `f` filters results by kind, and `--choose`
  draws the UI on stderr so stdout stays a clean list of paths for
  `cd "$(lsdx --choose)"`. PNG, JPEG and GIF
  are drawn through the terminal's kitty graphics protocol when available
  (`auto` default), or as truecolor half-blocks;
  text is sanitised so a hostile file cannot control the terminal. Paths are copied with OSC 52: no clipboard dependency, no cgo.
- **Find reuses the explorer's matcher.** `--find` walks once with names and
  `d_type` only (no stats, no content reads), applies ignore rules during the
  walk, then matches. `--find-mode=auto` treats the query as literal text
  against the base name (case-insensitive), so `tar.gz` finds `foo.tar.gz`;
  exact, prefix and suffix hits score highest. A slash matches literal text
  in the root-relative path, and wildcard characters switch to a glob.
  `--find-mode=exact`, `substring`, `regex` or `fuzzy` select one strategy
  explicitly. Matches stream as they are found; the walk runs
  to the end, or until `--find-limit` is reached. The default output is a long
  listing with the full absolute path (never truncated); `--find-format=path`
  gives raw paths for scripts, and `--json` emits the same data with a schema
  version. Long matches are rendered with fixed columns so rows stay aligned.
  A query with recognized fields switches to the DSL (`ext:`, `size:`,
  `mtime:`, `path:`, `type:`, with `-term` negation). The walk requests size or
  mtime only when a term needs it, so `find 'ext:go'` stays stat-free while
  `find 'size:>1M'` pays for the metadata it asked for.
- **Grep is a curated ripgrep wrapper.** `lsx grep` keeps the name/metadata
  search in `find` and puts content search in its own verb. It parses
  ripgrep's stable `--json` stream, so matching, ignore rules, globs, context
  and parallelism are ripgrep's, while output, color and the versioned JSON
  document stay LSDX's. It does not reimplement regex or file walking.
- **Filters prune before metadata.** `--ignore` globs and `--git-ignore` rules
  are applied while enumerating, so an ignored subtree is never stat'ed, never
  detected and never added to a total. Bare patterns match a base name at any
  depth; patterns with `/` are root-relative; `**` crosses directories.
  `.gitignore` parsing follows git semantics (negation, anchoring,
  directory-only rules, deeper files win) and is read-only.
- **Disk usage reuses the scan.** `--heatmap` walks once, aggregates bottom-up,
  counts hardlinks by `(dev, ino)` exactly once, and ranks efficiently. Directory
  rankings prune descendants of a listed folder, so the same bytes never appear
  as `app/`, `app/Contents/` and `app/Contents/MacOS/` (`--nested` restores
  them); bars scale within a section while percentages stay share-of-total. Symlinks are never followed;
  `.git` is skipped unless `--all` is passed.
- **Tree sizes are opt-in and honest.** `--tree --sizes` sums what the walk
  already saw: apparent bytes, hardlinks counted once, no second pass. A
  depth-limited ancestor is marked `≥` and an unread directory `…`; without the
  flag, directories show `-` rather than an inode size.
- **Git is read-only too.** Work-tree discovery is a local walk to `.git`; one
  `git status` runs with `--no-optional-locks` and `GIT_OPTIONAL_LOCKS=0`, so the
  index is never refreshed. A test makes the index read-only and asserts status
  still succeeds. No repo, no git, or a timeout degrades to a warning.
- **Color downgrade in one place.** Themes are YAML data with sRGB roles;
  256- and 16-color values are derived once at startup. Built-ins are embedded,
  and user themes are loaded from `$XDG_CONFIG_HOME/lsdx/themes/*.yaml` or an
  explicit `--theme /path/theme.yaml`; a user theme overrides a built-in with
  the same ID. `NO_COLOR`,
  `TERM=dumb`, pipes and `--color` all resolve to the same code path.

Architecture and trade-offs: [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

## Performance

Measured, not asserted. Apple M5 Pro, macOS, Go 1.27.4, warm cache,
`-benchtime=200ms` (full method and caveats in
[docs/BENCHMARKS.md](docs/BENCHMARKS.md)):

| Workload | Time | Allocated |
|---|---|---|
| Scan 1,000 files, no metadata | 1.8 ms | 1.2 MB |
| Scan 1,000 files, full metadata | 2.1 ms | 1.2 MB |
| Render 100k-entry grid, 120 cols | 10.0 ms | 10.9 MB |
| Render 100k-entry tree, 120 cols | 30.2 ms | 5.7 MB |
| Detect 1,000 known-extension files | 0.10 ms | 0.28 MB |
| Detect 1,000 unknown files (content reads) | 6.3 ms | 1.3 MB |
| Git status, 21-file repo (one process) | 8.5 ms | 25 KB |
| Parse 1,000 changed paths | 0.13 ms | 0.33 MB |
| Aggregate 100k entries for usage | 0.82 ms | 0.87 MB |
| Startup with the TUI linked | 3.5 ms | — |

End-to-end on 1,000 files (startup included): **6.7 ms** for the grid,
**8.7 ms** for `-l`, **7.1 ms** for `-ln` and **8.7 ms** for `--smart`, against
`ls` 4.3 / 8.2 ms and `lsd` 4.0 / 3.9 ms. Startup is **3.5 ms**; Bubble Tea adds binary size but no
measurable startup cost. A directory of 1,000 files with no extensions costs
14.9 ms in `--smart` because it actually reads 1,000 headers. `--git` adds
~8.5 ms on a small repository, overlapped with the scan. `--heatmap` on 20,000
files takes **67 ms** after the `fstatat` fast path (down from 160 ms); the
remaining cost is one syscall per entry. `-n` skips the two directory-service
lookups (~1.7 ms) and is the fastest long mode. Details and caveats:
[docs/BENCHMARKS.md](docs/BENCHMARKS.md).

## Roadmap

- **Phase 1 — Foundation:** scanner, model, grid/long/tree/json, themes, config, tests. *(done)*
- **Phase 2 — Visual:** `--visual`, directory summaries, smart detection, width tiers. *(done)*
- **Phase 3 — Git:** porcelain-v2 status, cache, deleted "ghost" rows. *(done)*
- **Phase 4 — Disk:** recursive sizes, hardlink dedupe, heatmap, progress. *(done)*
- **Phase 5 — Explorer:** Bubble Tea v2, fuzzy filter, previews, metadata pane. *(done)*
- **Phase 6 — Polish:** `fstatat` fast path *(done)*; benchmarks vs ls/eza/lsd, release pipeline.
- **1.0 — Daily driver:** scanner filtering *(done)*; explorer finder workflow,
  JSON completeness, terminal parity, custom themes, `doctor`. See
  [docs/PLAN-0.9.md](docs/PLAN-0.9.md).
- **1.2 — Look inside + find anything:** universal viewer, syntax and
  structured previews, archive listing, media metadata, `explore` open/edit,
  content search (`lsx grep`) and the `find` query DSL. See
  [docs/PLAN-1.2.md](docs/PLAN-1.2.md).
- **1.3+ — Next:** safe actions, bookmarks, saved searches, tabs and panes.

## License

MIT © 2026 Devin Atencio. See [LICENSE](LICENSE).
