# LSDX — Architecture

Status: **Approved — Phases 1–5 implemented; Phase 6 polish remaining** · Revision 6
Module path: `github.com/devinatencio/lsdx` · License: MIT
Minimum Go: **1.26** (Bubble Tea v2.2 requires it; `os.Root` needs 1.25)
Targets: Linux and macOS (tier 1), Windows (tier 2) · Default theme: Tokyo Night · Icons: on for TTY + UTF-8

### Confirmed decisions (2026-11-28)

| Question | Answer |
|---|---|
| Module path | `github.com/devinatencio/lsdx` |
| License | MIT |
| Default theme | Tokyo Night |
| Icons by default | Yes, on TTY + UTF-8; `--icons=never` / `NO_COLOR` remain escapes |
| Platforms | Linux + macOS tier 1 |

Phase 1–2 status and measured performance: see `README.md` and `docs/BENCHMARKS.md`.

---

## 1. Goals and non-goals

### Goals

1. **Fast by default.** `lsdx` with no flags must be competitive with `ls` on a 10k-entry
   directory and must not spawn goroutines, read file contents, or touch Git.
2. **Beautiful when asked.** `--visual`, `--heatmap`, `--interactive` are opt-in and
   allowed to cost real time — but must remain cancellable and bounded in memory.
3. **One model, many views.** Filesystem metadata is scanned once into a single immutable
   `Snapshot`; every feature (git, detection, usage, rendering) is a decoration over it.
   No feature re-walks the tree.
4. **Read-only by default, provably.** Listing, scanning, preview and Git paths never open a
   file for writing, never execute a discovered file, and never let Git refresh the index
   (`--no-optional-locks`). For discovered entries the only write path is the explicit
   `lsx trash` command, which moves files into a managed, restorable trash.
   Permanent removal requires the separate, explicitly confirmed `--purge --yes`.
5. **Single static binary**, cross-compiled, no cgo, no runtime assets (themes/icons embedded).

### Non-goals (v1)

Plugin system, remote/SSH backends, general file management (mv/cp/rm); the only write
operation is the explicit managed trash. Syntax highlighting, i18n, watch mode,
Windows-first polish, custom user theme authoring beyond
YAML files.

---

## 2. Decisions at a glance

| # | Decision | Rationale |
|---|----------|-----------|
| D1 | **No Viper.** Hand-rolled loader (~150 LOC): YAML → env → flags. | Viper pulls ~25 transitive modules, does reflection-based env mapping, and hides precedence. Startup cost and binary size are product requirements here. |
| D2 | **No go-git.** Shell out to `git status --porcelain=v2 -z`, one call per repo, parsed in-process. | go-git's status walks the worktree from scratch and allocates heavily on large repos; it also lags on index extensions, sparse checkout, and partial clone. Git's own status is C-optimised and fsmonitor-aware. Behind an interface so it can be swapped. |
| D3 | **`os.Root` + a hand-written walker** instead of `filepath.WalkDir`. | `Root` gives kernel-enforced "cannot escape the listing root" semantics for symlinks, plus `Lstat`/`Readlink`. `WalkDir` stats eagerly, has no pruning or context, and cannot express our symlink policy. |
| D4 | **Stat lazily via a `Needs` bitmask.** | `ReadDir` gives names + type bits from `d_type` with **zero** `stat` syscalls. Only the renderer's declared needs trigger metadata I/O. This is the single biggest win over lsd/eza on cold caches. |
| D5 | **Bubble Tea v2** (`/v2` module path), isolated in `internal/explorer`. | v2 is stable on its own module path (no v1/v2 conflict), has `tea.View` with alt-screen/title handling, and better input decoding. Core renderer has **zero** TUI dependency. |
| D6 | **Bounded `errgroup` + semaphore**, no unbounded `go func()`. | Deterministic, cancellable, testable with `testing/synctest`. |
| D7 | **Themes are data, not code.** Embedded YAML plus user themes from `$XDG_CONFIG_HOME/lsdx/themes` or `--theme <path>`, role-based, three color variants each. | Downgrade logic exists once; adding a theme is a file, not a code change; golden tests can pin a profile. |
| D8 | **Layered detection, extension first.** Content sniffing is opt-in and capped. | The common case must not read file bytes. `mimetype` only runs when the user asks for MIME/description and the extension is unknown. |
| D9 | **Six concrete renderers, no plugin interface.** | A registry of 6 named layouts with a struct, not an extension framework. |

---

## 3. Dependencies

Verified against the module proxy on 2026-11-28.

| Module | Version | Use | Justification |
|--------|---------|-----|---------------|
| `github.com/spf13/cobra` | v1.10.2 | CLI, help, completion | De-facto standard, zero init work, generates shell completions for free. Alternative `urfave/cli` is fine but has a weaker flag-group story. |
| `charm.land/bubbletea/v2` | v2.2.0 | TUI runtime | Alt-screen, input decoding, throttled redraw, terminal restore. The module moved from GitHub to `charm.land`; v2.2 requires Go 1.26. Isolated behind `internal/explorer`. |
| `go.yaml.in/yaml/v3` | v3.0.6 | Config + theme files | Maintained home of yaml.v3 (`gopkg.in/yaml.v3` is frozen). |
| `golang.org/x/term` | v0.48.0 | isatty, window size | Thin, stdlib-adjacent. |
| `golang.org/x/sync` | v0.25.0 | `errgroup.SetLimit`, `semaphore` | Cancellation-correct pools. |
| `github.com/gabriel-vasile/mimetype` | v1.4.16 | MIME sniff (L4) | Pure Go, header-only, no cgo, far broader than `net/http.DetectContentType`. Adopted in phase 2; measured startup impact is below the 0.1 ms noise floor. |
| stdlib `debug/elf` / `debug/macho` / `debug/pe` | — | Describe binaries without executing | Read-only header parsing. |

**TUI dependencies:** only Bubble Tea is used. Lip Gloss and Bubbles were dropped: the
explorer needs the same role palette and capability downgrade as every other layout, and
adding a second styling engine would duplicate color-profile detection and ANSI handling.
The list, filter input, help overlay and viewport are ~300 lines of testable model code.
Bubble Tea contributes its renderer and input decoder, not our presentation.

**Rejected:** `viper` (see D1), `go-git` (D2), `termenv` (superseded by our own profile),
`dustin/go-humanize` (we need fixed-width, colorable, test-pinned formatting),
`go-nerd-fonts`-style packages (a 300-line embedded table is smaller and reviewable),
`fsnotify` (watch mode is a non-goal), any clipboard library (OSC 52 instead).

**Removed after measurement:** `github.com/charmbracelet/x/ansi` was in the approved
plan and is now gone. Importing it cost **~11 ms of package initialization on macOS**
(grapheme/width tables) — more than the entire startup budget of an `ls` replacement.
Text measurement is now `internal/render/width.go` (~70 lines: ASCII fast path, combining
marks, East Asian wide, emoji planes). It measures plain text only, because escape
sequences are added after layout, so no ANSI parsing is needed. Startup went from 14.4 ms
to 3.5 ms. Cobra/pflag measured at ~0.3 ms and stays.

---

## 4. Layout

```
cmd/lsdx/main.go              # wire up, signal handling, exit codes only
internal/
  cli/                        # cobra commands, flag→Options, mode resolution, validation
  icons/                      # extension/kind→Nerd Font glyph table (imports entry)
  config/                     # YAML load, env, precedence merge, defaults, config init
  entry/                      # DOMAIN MODEL: Entry, Snapshot, Kind, Needs, Sort, Subtree totals
  filetype/                   # name-only type table: category, language, MIME guess, description
  fs/                         # scanner: os.Root walker, symlink policy, metadata loading
  detect/                     # shebang, ELF/Mach-O/PE headers, MIME sniff (opt-in)
  pool/                       # fixed-ceiling indexed work runner shared by fs and detect
  gitx/                       # repo detect, status collection, porcelain-v2 parser, cache
  usage/                      # recursive du, hardlink dedupe, heatmap data, progress
  trash/                      # managed, restorable trash sessions and manifests
  theme/                      # palettes (embedded YAML), capability profiles, style resolution
  render/                     # layouts: grid, long, tree, visual, smart, heatmap, json
  explorer/                   # bubbletea model + panes + preview + keymap
  text/                       # cell width, truncation, padding (shared with the explorer)
  userlook/                   # cached uid/gid -> name lookups
  term/                       # tty/width/color-capability/UTF-8 detection, SIGPIPE, restore
pkg/
  humanize/                   # size/time formatting (fixed-width, tested)
tests/                        # cross-package integration tests (builds the binary)
debian/                       # Debian source package (dpkg-buildpackage)
packaging/                    # RPM spec and Linux packaging notes
docs/                         # CLI, configuration, architecture and benchmarks
```

Mapping to the requested structure: `internal/core` → `internal/entry` (named for the type
it owns, not a catch-all); `internal/filesystem` → `internal/fs`; `internal/git` →
`internal/gitx` (avoids shadowing the `git` concept in imports); `visualization` +
`renderer` merged into `internal/render` (they were the same layer); `terminal` → `term`.

**Dependency rule:** `cmd → cli → {config, fs, gitx, usage, detect, theme, render, explorer}`.
`render → entry, theme, detect, humanize, icons`. `detect → entry, filetype, pool`.
`icons → filetype, entry`. `entry` imports nothing internal.
`explorer → fs, entry, filetype, theme, text, icons, userlook, humanize, usage` — never
`cli`, never `render` (it composes panes itself). No cycles; `pkg/*` never imports
`internal/*`.
`icons` lives under `internal/` rather than `pkg/` because it classifies `entry.Kind`;
moving it to `pkg/` would force an arbitrary boundary between the glyph table and the
domain model.

---

## 5. Domain model

```go
// internal/entry
type Kind uint8 // File, Dir, Symlink, BrokenSymlink, ExternalSymlink, Socket, FIFO, Device, Other

type Entry struct {
    Name     string    // base name
    Rel      string    // slash path relative to scan root; stable identity/key
    Parent   int32     // index into Snapshot.Entries, -1 for root children
    Depth    uint8
    Kind     Kind
    Unscanned bool     // directory at the scan depth limit: contents unknown
    Meta     Meta      // zero value means "not loaded"
    Has      Needs     // which Meta fields are valid
    Err      error     // per-entry lstat/permission error, non-fatal
}

type Meta struct {
    Size    int64
    Mode    fs.FileMode
    ModTime time.Time
    Ctime, BirthTime time.Time // birth is platform-dependent
    Nlink   uint32
    Dev, Ino uint64
    Blocks  int64      // allocated, from statx/lstat; -1 unknown
    LinkTo  string     // readlink result, if Kind==Symlink
    UID, GID uint32
}

type Snapshot struct {
    Root    string
    Entries []Entry    // flat, parent-indexed — cache friendly, trivially sortable
    Warns   []Warning
    Truncated bool
}
```

Flat slices instead of a recursive `Node` tree: one allocation arena, cheap sorting, no
pointer chasing across 100k nodes, and tree rendering is a single linear pass using
`Depth`/`Parent`. Sorted order is always the render order; **the scanner never emits rows
as workers finish** (D6/§7 guarantees determinism).

`Needs` is a bitmask: `NeedSize | NeedMode | NeedMtime | NeedOwner | NeedBlocks | NeedLink`.
Each renderer declares its needs up front, e.g. grid = `NeedLink` (for `→ target`
icons) plus `NeedMode` when color is enabled so executable names keep their green
role, long = `NeedSize|NeedMode|NeedMtime|NeedOwner`, heatmap = `NeedBlocks`.

---

## 6. Filesystem scanning

### Algorithm

1. `root, err := os.OpenRoot(dir)` — one fd for the whole scan.
2. Enumerate with an explicit stack (DFS) or a queue (BFS for visual), never `WalkDir`:
   - `f, _ := root.Open(rel)`; `des, _ := f.ReadDir(-1)` — one 32 KiB getdents batch.
     The descriptor stays open through the metadata batch, then closes. **At most 2 fds
     open at any time**, regardless of depth.
   - `d_type` from `DirEntry.Type()` decides file/dir/link without `stat`.
3. Apply policy per entry: hidden filtering, ignore-file rules (`.git/` in non-git mode,
   `node_modules/` only in heatmap? — no: only `.git` is skipped by default in recursive
   modes, and it is configurable), depth pruning **before** descending.
4. Metadata: if `needs != 0`, batch stat the entries of this directory with
   `fstatat(dirfd, name, AT_SYMLINK_NOFOLLOW)`, reusing the open directory descriptor.
   This avoids re-resolving every path component through `os.Root` (9.5 → 2.1 µs/entry).
   Non-Linux/macOS builds fall back to `root.Lstat(rel)`. Symlink targets still use
   `root.Stat(rel)`, which fails closed outside the root.
5. Sort once per directory level with a stable total order: primary key from `--sort`,
   tie-break always `Name` (case-folded, numeric-aware when `--sort=natural`).

### Symlink policy (safe by default)

| Situation | Behaviour |
|---|---|
| Unreadable directory | `Unscanned=true` and one warning; contents are unknown, not empty. Recursive totals become lower bounds. |
| Symlink anywhere | **Never followed** during traversal. `Kind=Symlink`, target shown via `Readlink`. |
| Target inside root | `root.Stat` succeeds → target kind/size shown as secondary info. |
| Target absolute or escaping root | `root.Stat` fails → `Kind=ExternalSymlink`, rendered `↗ /usr/lib/...`, **not** an error. |
| Target missing | `root.Stat` fails + `root.Lstat` ok → `Kind=BrokenSymlink`. |
| `--follow` (explicit) | Follow, with `visited (dev,ino)` set + depth cap; loop → `Warn` and skip. |

`os.Root` is the right primitive precisely because it turns "don't escape the root" into a
kernel guarantee rather than a `filepath.EvalSymlinks` string check (which is TOCTOU-prone).

### Filtering

`internal/ignore` is the one matcher used by every view and by the explorer.

- `--ignore` compiles to an ordered rule set. A pattern without `/` matches a
  base name at any depth; a pattern with `/` is anchored to the listing root.
  `**` matches zero or more path segments and `!` negates.
- `--git-ignore` parses `.gitignore` while descending. Each directory gets a
  `Rules` value whose parent is the enclosing directory's rules, so a nested
  file overrides its ancestors without copying them. Matching walks deepest to
  shallowest and last pattern to first, which is exactly git's precedence.
  `abc/**` matches everything inside `abc` but not `abc` itself, and a negation
  cannot resurrect a child of a directory that was already excluded, because
  the scanner never descends into it.
- Filtering happens immediately after `d_type` classification and before the
  metadata batch. Ignored subtrees cost zero stats, zero reads and zero bytes in
  any total.
- The explorer loads directories piecemeal, so it rebuilds the rule chain from
  its session root to the node being loaded and passes it as
  `Options.Rules` + `Options.RulePrefix`; the matcher stays immutable and
  path-relative rules still apply correctly.

### Large directories

- Entry cap default `max_entries = 500_000` (config), overridable. Beyond it: `Truncated=true`,
  a warning, and exit code still 0. Prevents OOM on pathological mounts.
- Piped output (`!isatty`) defaults to one name per line, no color, no icons, no links —
  matching `ls` semantics and making `lsdx | wc -l` exact.
- Repeated permission-denied warnings collapse into one summary line, because macOS
  system directories produce a screenful on external volumes. Other warnings keep up to
  five paths plus a count. `--quiet`/`quiet` suppresses non-fatal warnings, but never the
  truncation notice.

---

## 7. Concurrency

```
           ┌──────────── scan (sequential per dir) ────────────┐
           │ ReadDir → filter → [stat batch, bounded pool]     │
           └───────────────────────┬──────────────────────────┘
                                   ▼
              ┌──────── Snapshot + Needs (immutable) ────────┐
     ┌────────┴────────┐        ┌────────┴────────┐   ┌──────┴───────┐
     │ gitx.Collect    │        │ usage.Scan      │   │ detect.Decorate│
     │ 1 subprocess    │        │ worker pool     │   │ capped reads   │
     └────────┬────────┘        └────────┬────────┘   └──────┬───────┘
              └──────────── decorators, merged by key ───────┘
                                   ▼
                         render.Snapshot → string
```

- **Pool:** `internal/pool.Run` — a fixed set of workers pulling indices from an atomic
  counter, with `errgroup` for cancellation. Default `min(8, NumCPU)`; items run inline
  below 64 entries. Stat is I/O-bound but on NVMe ~1–2 µs, so wide parallelism stops
  helping fast; the default is deliberately modest.
- **Cancellation:** every loop checks `ctx.Err()` each iteration; a cancelled scan returns
  `context.Canceled` and **partial results** (`Snapshot` + `Err`), so a TUI can still paint.
- **No global pools**, no package-level state: pools are created per operation and joined
  before return. `go test -race` in CI.
- **Git runs concurrently with scanning** because it depends only on the directory, not on
  the entry list. Its latency disappears behind the scan.
- **Usage scan** is the only unbounded-depth operation: it uses a work-queue (channel of
  directories) with `NumCPU` workers, atomic accumulation into a `sync.Map`-free slab
  indexed by entry, and a throttled (100 ms) progress channel consumed by the TUI only.
- **Determinism tests:** run the scanner 100× on the same fixture with different worker
  counts and assert byte-identical rendered output.

---

## 8. Detection

Shipped in phase 2. Two packages, split so that the hot path is pure data:

- `internal/filetype` — one table keyed by extension **and** well-known filename
  (`Makefile`, `Dockerfile`, `go.mod`, `.gitignore`, …) holding category, language,
  MIME guess, description. Zero I/O. Icons consume it too, so the two views can
  never disagree.
- `internal/detect` — content layers, only for names the table cannot explain.

| Layer | Cost | When | Output |
|---|---|---|---|
| L0 name table (~330 keys) | 99 ns, **0 opens** | every `--smart` entry | language, MIME, description |
| L1 empty check | 0 opens (size already known) | size == 0 | `Empty file` |
| L2 shebang | one ≤128 B read | unknown name | interpreter + `Python script`, … |
| L3 binary headers | one ≤512 B read | unknown name | `ELF 64-bit LSB executable, x86-64`, `Mach-O executable, arm64`, `PE executable` |
| L4 MIME sniff | same 512 B buffer | unknown name, no magic | real MIME, used to refine text/data descriptions |
| fallback | same buffer | still unknown | `Text file` / `Binary file` |

Guards enforced by construction and tests: only `KindFile` entries are opened (never
symlinks, FIFOs, sockets, devices — a FIFO read would block forever), the read is capped
at 512 bytes, opens go through `os.Root` anchored at the snapshot root, and per-file
failures are silent. `--mime` changes what is displayed, not how much is read.

Measured: 1,000 known-extension files cost 0.10 ms and zero opens; 1,000 unknown files
with content reads cost 6.3 ms in-process.

No layer ever executes anything, and `--smart` never changes the filesystem.

---

## 9. Git integration

Shipped in phase 3. `internal/gitx` has three parts:

- `provider.go` — work-tree discovery, one status call, timeout, process-wide cache.
- `parse.go` — NUL-delimited porcelain-v2 parser.
- `apply.go` — scan-relative view, directory aggregation, deleted ghost rows.

**Discovery.** Walk up from the listed directory to the nearest `.git` (a directory for a
clone, a file for a worktree or submodule) and compute the prefix locally. No process is
spawned in the common case. If `GIT_DIR`, `GIT_WORK_TREE` or `GIT_CEILING_DIRECTORIES` is
set, fall back to `git rev-parse --show-toplevel --show-prefix` so explicit git environment
configuration keeps working.

**Collection.** One
`git --no-optional-locks -c core.fsmonitor=false status --porcelain=v2 -z --branch
--untracked-files=normal` per repository, run at the work-tree root, cached for the process.
`--no-optional-locks` plus `GIT_OPTIONAL_LOCKS=0` mean status cannot refresh or rewrite
`.git/index`; a test chmods the index read-only and asserts collection still succeeds and
its mtime is unchanged. `GIT_TERMINAL_PROMPT=0` and `LC_ALL=C` keep credentials out and
error classification stable.

**Parsing.** NUL fields; headers (`branch.head`, `branch.upstream`, `branch.ab`,
`branch.oid`); record types 1, 2 (renames consume the following NUL field) and u; `?` and
`!`. Paths with spaces or newlines are preserved by construction because `-z` is used.

**Mapping.** Status is repo-relative. `Apply` re-keys it to the listing root using the
prefix, aggregates dirty states onto ancestor directories (a directory containing a
deletion or rename is "modified", not "deleted"), expands collapsed `dir/` untracked
records to every listed descendant, and synthesizes ghost rows for deleted paths whose
parent directory was scanned. Ghost rows render in the deleted role with `-` markers and a
`-` size; the snapshot is re-flattened so Parent, Depth, Last and sort order stay consistent.

**Display.** Fixed two-cell marker before the name: `✓` clean, `▲` staged, `●` modified,
`+` untracked, `»` renamed, `-` deleted, `!` conflict. A branch line (with `↑n`/`↓n` when
an upstream is configured) appears above the listing, or in the visual header. JSON carries
`repo` and per-entry `git` states.

**Failure is soft.** Not a repository, missing git, a 2 s timeout (with `WaitDelay` so
spawned children cannot hold the pipes), or any git error → one warning on stderr, and the
listing continues unchanged. `--git` overlays any layout, including JSON; `git.enabled:
false` is a kill switch. Measured overhead is ~8.5 ms for the single git process, overlapped
with the scan.

---

## 10. Disk usage / heatmap

Shipped in phase 4. `internal/usage` is arithmetic over the existing snapshot — it never
touches the filesystem, so `--heatmap` still walks the tree exactly once.

- **Aggregation.** Set each entry's self size, then iterate the flat snapshot **backwards**
  adding each total to its parent. The scanner appends parents before descendants, so one
  reverse pass is a complete post-order traversal.
- **Hardlinks.** A file with `Nlink > 1` is keyed by `(dev, ino)` and counted once. Requires
  `NeedOwner` (which carries dev/ino/nlink), so heatmap requests it even with `--no-owner`.
- **Sizes.** Apparent bytes by default; `--allocated` uses `st_blocks * 512`. Symlinks are
  not followed and contribute their own size. Directory inodes are excluded, so totals are
  sums of file bytes. Git ghost rows are skipped.
- **Rankings.** Largest files use a **min-heap of size N** (default 10), so file memory is
  proportional to the ranking, not the tree. Directories are sorted by subtree size and
  **pruned**: once a directory is kept, none of its descendants are, because subtree totals
  would otherwise report the same bytes up to four times (`app/`, `app/Contents/`,
  `app/Contents/MacOS/`). `--nested` disables pruning for users who want the duplicates.
  The section header reports top-level roots and omitted nested counts so `--top` is not
  blamed for pruning. Ties break by path for determinism. 100k entries aggregate in
  0.82 ms and 0.87 MB.
- **Depth.** `--depth` limits the scan; `Unscanned` directories and `snap.Truncated` mark the
  result `Partial`, and the renderer prefixes totals and affected rows with `≥`.
- **.git.** Hidden entries are included (disk usage should be real), but `.git` is skipped by
  default because it usually dwarfs the work tree. `--all` includes it; the header announces
  the exclusion only when a `.git` exists at the listing root.
- **Progress.** `fs.Options.Progress` is called with the scanned count at directory
  boundaries; the CLI throttles it to ~8 Hz and draws `scanning… N entries` on stderr when
  stderr is a TTY, clearing the line before rendering.
- **Rendering.** Header (path, counts, total, apparent/allocated, depth), then two sections
  ranked by size with right-aligned size, a bar scaled to the largest row in that section
  (`Heat2..Heat5`), and a percentage of the whole tree. Bars need ≥50 columns, percentages
  ≥60. Long paths truncate from the left so the leaf stays visible. Piped output drops bars
  and padding.

---

## 11. Rendering and themes

### Pipeline (pure functions, no global state)

```go
type Renderer struct {
    Name  string
    Needs func(Options) entry.Needs
    Render func(w io.Writer, snap *entry.Snapshot, o Options) error
}
```

A registry maps `grid|oneline|long|tree|visual|smart|json` to a `Renderer` (heatmap joins
in phase 4). `Needs` is a function because `--tree --long` costs more metadata than plain
`--tree`. Renderers stream through one reusable buffer; `term` turns `EPIPE` into a silent
exit.

**Two-phase cell rendering** (the key to correctness and speed):
1. Build each row as `[]Cell{Text, Role}` where `Text` is plain (no ANSI).
2. Compute column widths on plain text with `render.displayWidth` (ASCII fast path,
   combining marks, East Asian wide, emoji), pad by **display cells**.
3. Emit: one SGR sequence per contiguous run of the same role. No per-character styling,
   no style-library call per row, no ANSI-width bugs from nesting.

Golden tests operate on step 1 (plain, deterministic) and step 3 (fixed profile).

### Capability profiles

`theme.Profile` is resolved **once** at startup:

| Input | Profile |
|---|---|
| `NO_COLOR` set, or `--color=never`, or not a TTY without `always` | `None` |
| `TERM=dumb` | `None` + ASCII glyphs |
| `COLORTERM=truecolor|24bit`, or `TERM` contains `direct` | `TrueColor` |
| `TERM` contains `256color` | `ANSI256` |
| otherwise (TTY) | `ANSI16` |

Size heat adds `size_warm` and `size_hot` roles beside `size`. Each theme role carries
`hex`, `ansi256`, `ansi16` and optionally a text attribute
(bold/dim). `theme.Resolve(profile)` produces the final `Style` struct with pre-computed
SGR prefixes per role. **Icons** are gated by a separate `IconMode` (`auto|always|never`);
`auto` = TTY + UTF-8 locale + non-dumb terminal. Font support cannot be detected — a
documented `--icons=never` / `NO_ICONS=1` is the escape hatch, and the default grid remains
readable if every glyph renders as `?`. Folder icons are a second, name-based table in
`internal/icons` (`Downloads` → download, `Public` → globe, `.git` → git, …); unknown
folders always fall back to the plain folder, and the same table feeds every layout and the
explorer.

### Layouts

- **grid** — `ls`-like multi-column, column-major. The column count is found by binary-searching
  the smallest row count whose real per-column maxima fit the terminal (not by assuming every
  cell is as wide as the longest name), so mixed-width names use the full width. Terminal size
  comes from the ioctl; `$COLUMNS` is only a non-TTY fallback and `--width` overrides both.
- **long** — permission string, owner/group (names, cached and prefetched per distinct ID;
  `-n` prints numbers and skips lookups), size (right-aligned, humanized; directories show
  `-` because their inode size is not content size; placeholders use the muted role),
  timestamp, symlink target, optional git marker. `--time-style` selects
  default / iso / long-iso / full-iso / relative / strftime `+FORMAT`, and the
  date column is sized from the formatted values. `--inode`, `--links` and
  `--blocks` prepend extra columns; `--total` prints the section's apparent
  size. Optional `--size-color` paints the size by share of the largest file
  (warm ≥15%, hot ≥50%, 1 MiB floor) and `--bars` adds a six-cell bar scaled to
  the same maximum; bars require >80 columns. Columns drop in the order
  bars → group → owner → date as width shrinks, and owner lookups are skipped
  when those columns cannot fit.
- **tree** — box-drawing prefixes precomputed in one pass, sibling-aligned sizes; directory
  rows show `-` by default. `--sizes` opts into apparent subtree totals computed from the
  same scan (hardlinks deduped by `dev/ino`), with `…` for an unread directory and `≥` for
  ancestors whose subtrees were depth-limited. Optional `--long` mode and date columns.
- **visual** — header (path shortened to `~`, dirs/files/total, `depth N` when partial),
  separator, then tree rows with size, descendant file count and a bar. A row's bar is its
  share of its **parent**; top-level rows compare against the total, so every directory
  stays legible. Bars need ≥50 columns and vanish in pipes. `Unscanned` directories show
  `…` instead of a false zero.
- **smart** — long columns plus an aligned description column (detected language/kind, or
  MIME with `--mime`). Name and description columns shrink before names are truncated.
- **heatmap** — §10: header totals, largest directories and files (ancestors pruned),
  section-scaled bars, percentages; bars and percentages drop at narrow widths.
- **json** — versioned contract (`schema_version: 1`) for scripting/tests:
  `name`, `path`, `kind`, `size`, `mode`, `mtime`, `git`, `depth`, `parent`.
  Several targets wrap per-target documents in `sections`, preserving argument
  order; `heatmap-json` emits totals, mode flags and both rankings with
  percentages. The schema lives in `docs/json-schema.json`. Also our
  integration-test oracle.

---

## 12. Interactive explorer

`internal/explorer` is a Bubble Tea v2 program, exposed as both `lsdx explore` and
`--interactive`; `tea.View` handles alt-screen/cursor.

**Model.** The tree is lazy: each directory is scanned once, on demand, with
`fs.Scan(Depth: 1)`. A node keeps its children, expanded/collapsed and load state; visible
rows are a DFS flatten. The cursor is an index into that flattening; scrolling is viewport
math, so rendering never searches the tree.

**Async correctness.** Every load carries `treeGen` (incremented on root changes) and a
per-node token. Results from a reset tree or a superseded node load are dropped. The same
token scheme protects previews. `Update` performs no I/O; all reads happen in `tea.Cmd`
goroutines.

**Large directories.** A 100k-entry directory is scanned asynchronously while the UI keeps
responding (status shows `scanning…`), then rendered virtually: only `bodyHeight` rows are
formatted per frame. Batching the initial scan into progressive appends is deliberately
deferred; the current model trades first-row latency for one consistent, sorted list.

**Preview pane.** 32 KiB cap for text; regular files only; opened through `os.Root`
anchored at the explorer root (symlink escapes blocked), binary detection by NUL in the
first 8 KiB. ESC is dropped and all other C0/C1 controls plus bidi overrides are replaced
with `·`, so a file cannot emit CSI/OSC and hijack the terminal. Directory rows show
loaded-child stats instead of a preview.

**Image previews.** PNG/JPEG/GIF are decoded with the standard library (first frame for
GIF), capped at 32 MiB and 24 MP before decode, then downsampled once to ≤512 px and cached
(last 8). Two backends share the same fitted cell rectangle:

- `blocks`: truecolor half-blocks, each cell painting the upper pixel as foreground and the
  lower as background (`▀`). Portable over SSH and through any multiplexer.
- `kitty`: PNG transmission plus a placement at the pane rectangle
  (`a=T,f=100,t=d,c/r,C=1`, chunked base64), cursor saved/restored around it. Kitty draws
  graphics below text, so the view leaves those cells blank and the raster shows through;
  metadata and borders remain text. The preview is re-placed on image, cursor or resize
  changes, and deleted when it goes away. `auto` is the default: it enables kitty for kitty,
  WezTerm, Ghostty, Warp, Konsole ≥22.04 and iTerm2 ≥3.5, otherwise blocks. tmux requires
  `allow-passthrough`.
- Chafa was rejected as the default: a subprocess adds an install requirement and, for
  kitty, the same placement problem. The protocol path writes at most one PNG per image and
  keeps the text grid intact through blank cells.

In both backends the image is decoded, never printed; non-truecolor profiles get a note and
undecodable formats fall back to the text preview.

**Layout.** Header, status bar and separators; a split list/preview appears at ≥96 columns
and ≥12 body rows. Metadata (type, size, mode, time, owner, relative path) sits above the
preview. Every rendered line is clipped to the terminal width.

**Finder.** `/` fuzzy-filters the nodes that are already loaded. `ctrl+f` runs
a one-shot recursive scan of the session root through the same `fs.Scan` path,
with the same ignore rules, entry cap and context cancellation; the result is a
flat index of name/kind/metadata and every keystroke matches it in memory. The
walk carries a generation, so changing the root or toggling hidden entries
discards an in-flight index. `H` rescans with dotfiles, `f` cycles an all/files/
dirs filter for flat result lists, and result rows are synthetic nodes that
reuse the preview and selection paths without entering the lazy tree.
`--choose` implies interactive mode, draws the UI on stderr, and writes the
accepted selection (or cursor file) to stdout after Bubble Tea restores the
screen; `q`/`esc` cancel with no output.

**Keys.** `↑/↓` or `j/k`, `←/→` or `h/l` collapse/expand, `enter` opens a directory as the
new root, `backspace` goes up, `space` selects, `a` selects visible, `c` clears,
`y`/`Y` copy absolute/relative paths with **OSC 52** (works over SSH, no clipboard
lib), `ctrl+y`/`alt+y` copy names/JSON, `/` fuzzy-filters loaded nodes, `ctrl+f`
finds across the tree, `f`/`H` filter by kind/toggle hidden,
`s` cycles name/size/time/type, `[`/`]` scroll the preview, `r` reloads, `?` opens help,
`q`/`ctrl+c` quit.

**Restoration.** Bubble Tea owns alt-screen entry/exit and cursor visibility, driven by
`tea.WithContext(ctx)`; on SIGINT/SIGTERM the context cancels and the program tears down.
A hard `SIGKILL` cannot be handled; `reset` remains the recovery. No raw-mode handler is
installed by LSDX itself.

---

## 13. CLI, config, exit codes

Root command = listing (no subcommands for the default path), plus the useful
subcommands `du`, `find`, `trash`, `grep`, `view`, `explore`, `themes`, `theme`,
`doctor`, `alias` and `config`.

**Mode resolution** is a single function with a table test, because flag combinations are
where CLIs rot:

| Combination | Result |
|---|---|
| `--interactive` + anything except `--theme/--git/--icons` | interactive wins, others are defaults |
| `--heatmap` + `--tree`/`--long`/`--visual` | usage error (exit 2) with a hint |
| `--heatmap --depth N` | allowed (scan depth) |
| `--visual` + `--tree` | `--visual` implies tree; allowed, no-op |
| `--long` + `--visual` | usage error; visual is already "long-ish" |
| `--tree --depth N` | allowed |
| `--smart` + any non-heatmap | composable (adds columns) |
| `--json` + `--interactive` | usage error |
| `--git` in a non-repo | soft warn, no column |

**Config precedence:** `flag (only if Changed) > LSDX_* env > --config file > XDG user config > defaults`.
Project-local config files are intentionally **not** auto-loaded (surprising, and a supply-chain
foot-gun: cloning a repo must not change how your listing renders).

**Exit codes:** `0` success (including partial/permission warnings), `1` runtime failure
(cannot read target dir), `2` usage/config error, `130` cancelled, silent on `EPIPE`
(so `lsdx | head` behaves like `ls`).

---

## 14. Safety invariants

1. No write syscalls in `internal/fs`, `internal/usage`, `internal/detect`, `internal/gitx`
   (enforced by `forbidigo` rules in golangci-lint: ban `os.Remove*`, `os.Rename`,
   `os.WriteFile`, `os.Create`, `os.OpenFile` with write flags, `os.Chmod`, `exec.Command`
   outside `gitx`).
2. Never open FIFOs/sockets/devices; only regular files and directories.
3. `os.Root` prevents traversal escapes; `--follow` is explicit and cycle-checked.
4. Git invoked with `--no-optional-locks`, `GIT_TERMINAL_PROMPT=0`, context timeout.
5. Preview text is control-character sanitised.
6. Broken pipe → clean, silent exit.
7. `context` cancellation everywhere; terminal restored via Bubble Tea, not raw termios.
8. All size calculations are read-only; no `unlink`, no `truncate`, no atime-poking.

---

## 15. Performance budget

Measured results (Apple M5 Pro, macOS, warm cache) are recorded in
`docs/BENCHMARKS.md`: 1.8 µs/entry name-only scan, 2.1 µs/entry with full metadata after
the dirfd `fstatat` fast path, 8 ms to render a 100k-row grid, 3.5 ms startup,
99 ns/entry name-based detection, 8.7 ms for `-l` (7.1 ms with `-n`), 6.3 µs/entry when
content is read, 8.5 ms for one git
status call (21-file repo), 0.13 ms to parse 1,000 changed paths, 0.82 ms to aggregate
100k entries for disk usage, 67 ms end-to-end for 20k files (one syscall per entry).
The table below is the budget new phases must not regress.

| Scenario | Target | Notes |
|---|---|---|
| `lsdx` startup → first byte, 1k entries | < 20 ms | measured with hyperfine, warm cache |
| 100k entries, grid | < 250 ms | `d_type` only, no stats |
| 100k entries, long | < 700 ms | 100k stats in a bounded pool |
| Heatmap, 200k files / 20 GB | < 4 s | 8 workers, hardlink dedupe |
| Git status, 50k-file repo | < 200 ms | dominated by `git`, run concurrently |
| RSS, 100k entries | < 40 MB | flat slab: ~64 B/entry + names |
| Explorer first paint | < 60 ms | batched streaming |
| Binary size | < 12 MB stripped | bubbletea + yaml are the bulk |

Methodology lives in `docs/BENCHMARKS.md`: hardware, kernel, cache state (`vmtouch -e`),
hyperfine `--warmup 3 -r 10`, compared against `ls`, `eza`, `lsd` when installed. Numbers
are only published after measurement on the recorded machine.

---

## 16. Testing strategy

| Layer | Approach |
|---|---|
| `entry` (sorting, needs) | Table tests incl. numeric-aware sort, case-fold ties, unicode names, newline names |
| `fs` | `t.TempDir` fixtures: empty, hidden, deep, symlink matrix (inside/outside/broken/loop), permission denied (skip as root), 10k-entry perf fixture. Assert *exact* `Snapshot`. A dedicated test compares every `fstatat` field and mode bit against `os.Lstat` |
| `fs` safety | Assert scans never escape root even with crafted symlinks; assert no fd growth over 10k dirs (`/proc/self/fd`) |
| `filetype` | Every extension resolves; descriptions/MIME present; dotfiles and well-known names; case folding |
| `detect` | Injected opener counts opens: known names and empty files must be zero. Shebang, ELF/Mach-O/PE, PNG/text sniffing, FIFO/socket/symlink entries never opened, unreadable files silent, cancellation |
| `gitx` | Fixture repos in `t.TempDir` (skip if git missing): staged, modified, untracked directory collapse, renamed, deleted, conflict, spaces/newlines; fake-git script asserts `--no-optional-locks`, env and argument shape; read-only index test; timeout test |
| `usage` | Totals against hand-computed fixtures, hardlink dedupe, allocated blocks, top-N heap order/tie-break, deleted ghosts skipped, unscanned/truncated partial, cancellation |
| `render` | **Golden files** per layout × width tier (40/80/120/200) × profile (none/16/256/true) × icon mode. `-update` flag to regenerate; goldens reviewed in PR |
| `theme` | Every embedded theme loads, validates, and resolves for all 4 profiles; contrast check (WCAG-ish ratio) as a soft warning |
| `cli` | Mode-resolution table (every combination in §13), flag parsing, config precedence, `--json` schema snapshot |
| `explorer` | Key-level model tests (no tty): navigation, expand/collapse, enter/up, sort, filter, selection, stale load/preview tokens, preview scrolling, help. Rendered-output tests across 20–160 columns assert exact height and line width. Preview tests cover binary, truncation, OSC/ESC sanitisation and symlink escapes |
| Concurrency | `testing/synctest` for pools/cancellation; `-race` in CI; determinism test ×100 |
| Integration | `tests/`: build binary → run against fixture tree → compare file set with `ls -A`, check exit codes, EPIPE (`| head -1`), `NO_COLOR`, non-TTY output |
| Fuzz | porcelain-v2 parser (NUL records), `humanize.FormatSize`, tree-prefix builder, ANSI truncator |
| Benchmarks | `go test -bench=. -benchmem` per package + end-to-end script with generated trees |

CI: GitHub Actions, Ubuntu + macOS, Go 1.26 and stable, `-race`, `go vet`, `staticcheck`,
`golangci-lint`, `govulncheck`, `goreleaser` snapshot, coverage reported per package
(no arbitrary global gate).

---

## 17. Milestones

| Phase | Scope | Exit criteria |
|---|---|---|
| **0. Scaffold** (½ d) | Module, layout, CI, lint, Makefile, `--version` | `go test ./...` green in CI on 2 OSes |
| **1. Foundation** (3–4 d) | `entry`, `fs`, grid + long, humanize, icons, `term`, cobra flags, `--json`, config | ✅ byte-identical set vs `ls -A`; goldens; `-race`; <20 ms on 1k |
| **2. Visual + themes** (3 d) | tree, visual, smart, summaries, 8 themes, capability downgrade, width tiers, filetype/detect | ✅ golden matrix (8 themes × 4 profiles × 4 widths); zero reads for known names; special files never opened; Go 1.26 build |
| **3. Git** (2 d) | `gitx` discovery, v2 parser, prefix mapping, ghost rows, directory aggregation | ✅ fixture repos (staged, modified, untracked dirs, rename, delete, conflict, spaces/newlines); index never written; discovery avoids extra process; soft-fail tested |
| **4. Usage** (2 d) | `usage` aggregation, heap rankings, allocated mode, heatmap layout, progress, cancellation | ✅ hardlink counted once, symlink/ghost/partial tests, allocated fallback, width tiers, TTY progress hook; 100k aggregation 0.82 ms |
| **5. Explorer** (5–6 d) | lazy tree, navigation, collapse, fuzzy filter, sorts, multi-select, preview, metadata, help, responsive layout, OSC 52 | ✅ model tests without a terminal, rendered-width matrix 20–160 cols, async generation discard, escape sanitisation, alt-screen entered/left in a pty smoke test |
| **6. Polish** (3–4 d) | ✅ dirfd `fstatat` fast path; remaining: Linux benchmarks + published numbers, docs (README/INSTALL/CONFIGURATION/CLI_REFERENCE/CONTRIBUTING), goreleaser, install script, man page, demo GIF | v1.0 tag with signed binaries for linux/amd64, arm64, macos; docs complete; `govulncheck` clean |

Ordering note: Phase 1 ships a **usable tool** (that is the point of the roadmap), and
`--json` exists from day one so integration tests have a stable oracle.

---

## 18. Risks

| Risk | Impact | Mitigation |
|---|---|---|
| Bubble Tea v2 API churn | Explorer churn | Pin minor version; all TUI code behind `internal/explorer`; core is testable without it |
| Nerd Font glyph widths disagree with `StringWidth` | Alignment drift | Widths computed from measured text, never from icon count; icons separated by a space; `--icons=never`; ASCII fallback set for `TERM=dumb` |
| `os.Root` blocks legitimate outside-symlink stats | Wrong "broken" labels | Distinguish `ExternalSymlink` via `Readlink`; document `--follow` semantics |
| git status slow on huge repos | `--git` feels broken | Timeout + async + cache; document `--git` cost; future fsmonitor opt-in |
| `stat` storms on cold NFS/SMB | long/heatmap slow | Bounded pool, progress, cancel, `--depth`, documented "cold cache" expectations |
| Hardlink/overlay/btrfs oddities | Wrong totals | Dedupe by `(dev,ino)`; `--allocated`; document lower-bound semantics |
| 100k+ entry memory | OOM | Entry cap + `Truncated`; the explorer loads asynchronously and renders only visible rows |
| Terminal hijack via previewed control chars | Security | Sanitise preview text; never pass raw bytes; test with ESC/OSC fixtures. Images are decoded, never printed |
| Image bombs (huge dimensions/files) | Memory | 32 MiB file cap, 24 MP cap from `DecodeConfig` before decoding, 512 px thumbnails, 8-image cache |
| Kitty placement on unsupported terminals | Blank preview | Conservative `auto` detection (blocks fallback); forced kitty is documented as opt-in |
| `EPIPE` mid-render with goroutines | Ugly panic/stack trace | Single writer goroutine, `errors.Is(err, syscall.EPIPE)` → silent exit; test via `head` |
| Scope creep (plugins, remote, watch) | Never ships | Explicit non-goals in §1; roadmap freeze after Phase 6 |

---

## 19. Deliberate simplifications

- **No plugin/extension system.** Six layouts, one registry. Add a layout = add a file.
- **No `internal/core` catch-all.** Domain types live in `entry`; options structs live next
  to their consumer (`fs.Options`, `usage.Options`, `render.Options`).
- **No abstraction over `os.Root`.** Wrapping it in a `FileSystem` interface buys fake-FS
  tests we don't need (temp dirs are fast) and costs indirection on every syscall.
- **No TOML/JSON config** initially; YAML only. The loader is 150 lines behind
  `config.Load(path)`, so format support is a later, contained change.
- **No clipboard library.** OSC 52.
- **No i18n / no l10n.** English only, stable machine-readable `--json` for tooling.
- **No theme authoring UI.** YAML + validation + `lsdx themes` listing.
- **No automatic Nerd Font detection** (impossible); locale+TTY heuristic plus explicit flags.

---

## 20. Resolved questions and open ones

Resolved before Phase 1: module path, MIT license, Tokyo Night default, icons on for
TTY+UTF-8, Linux+macOS tier 1 (see the top of this document).

Still open, deferred until they matter:

1. **Binary alias** — ship an `lx` symlink for typing speed? Decide after the explorer lands.
2. **Release signing** — cosign/minisign for phase 6 binaries.
3. **Linux benchmark harness** — which distro/kernel/filesystem to publish numbers on.
