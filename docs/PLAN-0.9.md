# LSDX daily-driver plan (0.9 → 1.0)

Status: **active** · Target: `1.0.0` · Baseline: `0.1.0-dev`
Owner: Devin Atencio

This plan started as the 0.9 cycle. The first five workstreams are in 1.0;
workstreams 6 and 7 are the remaining stretch and release work.

The core engine is already fast, read-only
and well tested; this cycle closes the gaps that make people reach for `eza`,
`lsd`, `fd`, `fzf` or `ncdu` alongside it. Nothing here changes the identity of
the tool: one scan, many views, read-only by construction.

Every workstream lists its exit criteria. A workstream is done only when those
criteria pass in CI on Linux and macOS, the docs are updated, and no benchmark
in `docs/BENCHMARKS.md` regresses beyond noise.

---

## Workstream 1 — Scanner-level filtering (first)

**Problem.** The only skip rules today are hidden entries and the hard-coded
`.git` exclusion in heatmap. In a real repository, `node_modules`, `dist`,
`.venv`, `target`, `vendor` and build output pollute every view. Filtering must
happen before metadata and detection so it stays cheap and composes with every
renderer.

**Scope**

- `--ignore <glob>` (repeatable). A pattern without `/` matches the base name at
  any depth (`node_modules`, `*.log`). A pattern with `/` matches the path
  relative to the listing root (`build/*`, `**/testdata`). `**` matches zero or
  more path segments.
- `--git-ignore`: read `.gitignore` files from the listing root and each
  traversed directory. Standard semantics: comments, blank lines, escaped `#`
  and `!`, negation, leading `/` anchoring, trailing `/` directory-only, `**`.
  Deeper files override shallower ones. `.git/info/exclude` and global excludes
  are out of scope for 1.0 (documented).
- `--only=all|dirs|files` for flat views and JSON. Recursive views cannot hide
  directories without losing structure, so `--only` is rejected with
  `--tree`, `--visual`, `--heatmap` and interactive mode.
- Configuration: `listing.ignore`, `listing.git_ignore`, `listing.only`, plus
  `LSDX_IGNORE` (comma-separated), `LSDX_GIT_IGNORE`, `LSDX_ONLY`.
- Explorer: `--ignore` and `--git-ignore` apply while browsing; a directory
  excluded at load time is simply absent. `--only` is rejected.

**Exit criteria**

- Unit tests for the glob engine: base-name vs path patterns, `**`, anchoring,
  character classes, negation, directory-only rules, inheritance and override.
- Scanner tests: ignored subtrees are never descended into; stats are not paid
  for filtered entries; gitignore negation inside an excluded parent is not
  resurrected (matches git).
- CLI tests: repeatable flags, config/env precedence, invalid glob is exit 2,
  incompatible `--only` combinations are exit 2.
- `lsdx --git-ignore --tree` on a repository shows no ignored build output;
  `lsdx --ignore node_modules --heatmap` totals omit it.
- Cold-path benchmark unchanged within noise when no filter flag is passed.

---

## Workstream 2 — Explorer as a finder

**Problem.** `/` only fuzzy-filters nodes that are already loaded, there is no
hidden-file toggle, and the explorer cannot hand a selection back to the shell.

**Scope**

- `/` searches the loaded tree (current behavior); `ctrl+f` searches the whole
  explorer root lazily and incrementally, with a cancellable walk.
- `H` toggles dotfiles without restarting; `f` cycles all / files / dirs.
- `--choose` and `lsdx explore --choose`: on quit, write selected paths (or the
  cursor path when the selection is empty) to stdout, one per line. Shell usage:
  `cd "$(lsdx --choose)"`, `$EDITOR $(lsdx --choose)`.
- `y` gains variants: absolute (current), relative, base name, and JSON array.
- Status line shows the active filter scope and selected count.

**Exit criteria**

- Key-level model tests for recursive search, cancellation, hidden toggle,
  kind filter and every copy variant.
- `--choose` tested end-to-end from a pty: no TUI bytes on stdout, exact paths,
  exit 0; no output when the user quits without moving (configurable).
- Rendered-width matrix still passes at 20–160 columns.

---

## Workstream 3 — Machine-readable completeness

**Problem.** `--heatmap --json` is rejected, `--json` accepts one path, and the
document has no schema version.

**Scope**

- `--heatmap --json` emits totals, directories, files, allocated/apparent mode
  and partial/depth markers.
- `--json` with multiple targets emits a `sections` document, one per target,
  preserving argument order. Single-path documents keep the current shape.
- Add `"schema_version": 1` and publish `docs/json-schema.json`.
- Add `lsdx themes --json`.

**Exit criteria**

- Golden JSON for grid, git, smart, heatmap and multi-path.
- Schema file validates every golden document.
- Integration test pipes JSON through `jq` and asserts stable keys.
- Backwards compatibility: consumers reading `.entries` on a single path are
  unaffected.

---

## Workstream 4 — Terminal and `ls` parity

**Problem.** The long view hardcodes one date format and the tool lacks several
expected switches. None of these are hard; together they remove reasons to keep
`ls` in muscle memory.

**Scope**

- `--hyperlink=auto|always|never`: OSC 8 `file://` links around names; auto on
  known terminals, off in pipes. Disjoint from `--color`.
- `--time-style=default|iso|long-iso|relative|+FORMAT` and `--full-time`.
  `--sort=ctime` and `--sort=birthtime` where the platform provides them.
- `--classify` / `-F` and `--no-classify`; suffix behavior no longer depends on
  the icon decision.
- `--total` for per-section totals in long views.
- `NO_ICONS` and `--no-icons` honored, matching the documented escape hatch.
- `--group-directories-first` alias for `--dirs-first`.
- `--inode`, `--links`, `--blocks` columns for long/smart views.
- Multi-key sort: `--sort=type,name`.

**Exit criteria**

- Golden tests for every time style, hyperlink on/off (links appear only when
  requested), classify matrix and extra columns.
- `NO_ICONS=1` and `TERM=dumb` produce identical ASCII suffixes.
- Sorting is stable and deterministic for equal keys.

---

## Workstream 5 — Themes and supportability

**Problem.** Themes are embedded data, but adding one still requires a code
change, and diagnosing "why are my icons boxes" needs guesswork.

**Scope**

- `--theme /path/to/theme.yaml` and `$XDG_CONFIG_HOME/lsdx/themes/*.yaml`.
  Custom themes are validated with the same loader as built-ins and listed by
  `lsdx themes` with a `custom` tag.
- `lsdx doctor` prints resolved width and source, color profile, icon decision,
  locale, UTF-8, TERM, config path, git availability and version. `--json`
  supported.
- `lsdx config check` validates the resolved configuration and prints the file
  that supplied each non-default value.

**Exit criteria**

- Invalid theme file: exit 2 with the failing role/key, never a panic.
- Custom theme appears in `themes`, `themes --json` and renders in goldens.
- `doctor` output covered by a snapshot test with injected environment.

---

## Workstream 6 — Size explorer (stretch, phase-sized)

**Problem.** `--heatmap` answers "where did the space go" but not "let me walk
into it". `explore` answers navigation but not size.

**Scope**

- A treemap/du drill-down mode inside the explorer (key `T` or
  `lsdx explore --sizes`), reusing `internal/usage` and the lazy tree.
- Rows sized by subtree bytes, sorted descending, with a proportional bar and
  percent-of-parent. Enter drills in; backspace backs out.
- Hardlink dedupe and `--allocated` semantics identical to `--heatmap`.

**Exit criteria**

- Totals match `--heatmap --json` on byte fixtures.
- 100k-entry directory stays interactive (first paint < 100 ms, no unbounded
  allocations per frame).
- Cancellable aggregation with progress in the status line.

This lands after 1.0.0 if the first five workstreams are not yet released.

---

## Workstream 7 — Production polish (1.0 gate)

- goreleaser: linux/darwin × amd64/arm64, signed checksums, SBOM.
- Man page and installed shell completions (`bash`, `zsh`, `fish`).
- Homebrew formula, AUR `PKGBUILD`, updated deb/rpm recipes at 1.0.0.
- Published Linux benchmark matrix vs `ls`, `lsd`, `eza` with hyperfine.
- Screenshots/GIF, INSTALL per distro, CONTRIBUTING details.
- `govulncheck` clean, `-race` clean, read-only AST guard still green.

**Exit:** v1.0 tag with signed binaries and complete docs.

---

## Explicit non-goals (unchanged)

Watch mode, file management operations, plugins, syntax highlighting, i18n,
remote/SSH listings, Windows-first polish. `--follow` stays unimplemented so the
"symlinks are never followed, escapes are a kernel guarantee" story remains
literally true.

---

## Version and release mechanics

- `internal/version.Version` default becomes `1.0.0`.
- `Makefile` fallbacks become `VERSION=1.0.0`, `PKG_VERSION=1.0.0`.
- Debian changelog and RPM spec default become `1.0.0`.
- `--version` still reports the tag/commit/date injected at link time.
- Each workstream lands as a series of small commits; the release is cut only
  when all exit criteria are green.

## Order of work

1. Filtering (this cycle's first PR series)
2. Explorer as a finder
3. Machine-readable completeness
4. Terminal / `ls` parity
5. Themes and supportability
6. Size explorer (stretch)
7. Production polish → 1.0

## Progress log

- **2026-12-02 — Workstream 1 shipped:** `internal/ignore`, `--ignore`,
  `--git-ignore`, `--only`, config/env keys, explorer wiring, CLI/FS/config/
  integration tests, docs, version bumped at the time to `0.9.0-dev`.
- **2026-12-02 — Workstream 2 shipped:** `ctrl+f` recursive find (one scanner
  walk, in-memory fuzzy matching, generation tokens), `H` hidden toggle, `f`
  type filter, `--choose` with stdout reserved for results, and `y` / `Y` /
  `ctrl+y` / `alt+y` copy formats. Unit and CLI tests added; choose and find
  were verified end-to-end through a real pty (single, cancel, multi-select).
- **2026-12-02 — Workstream 3 shipped:** `schema_version: 1` on every document,
  multi-path `sections`, `--heatmap --json`, `themes --json`, `detected` objects
  for `--smart --json`, published `docs/json-schema.json` (parsed by tests;
  wire a full validator into release CI as part of workstream 7), and
  render/CLI/integration tests.
- **2026-12-02 — Workstream 4 shipped:** OSC 8 hyperlinks, tri-state
  `--classify`, time styles and `--full-time`, `--inode`/`--links`/`--blocks`,
  `--total`, `NO_ICONS`, `--group-directories-first`, multi-key sort, and
  `ctime`/`birthtime` (mtime fallback).
- **2026-12-02 — Requested addition shipped:** recursive CLI find
  (`--find QUERY`, `--find-limit`, `--find-mode`, `--find-format`), auto
  exact/glob/substring/fuzzy, reusing the explorer matcher (`internal/fuzzy`),
  streaming matches with early exact-name/limit stop, long/short/path output,
  JSON output, ignore support, `--only` filtering and scan-cap warnings.
- **2026-12-02 — Workstream 5 shipped:** user theme files by ID/path and in
  `$XDG_CONFIG_HOME/lsdx/themes`, custom markers/source in `themes`, `doctor`
  with terminal/color/icon/theme/git/config diagnostics, and `config check`
  with per-key provenance. All support `--json`.
- **2026-12-02 — 1.0 packaging pass:** version bumped to `1.0.0`; RPM and DEB
  now install the man page, bash/zsh/fish completions, `THEMES.md` and
  `examples/theme.yaml`, and recommend git. Built-in themes remain embedded.
- **2026-12-02 — Short-name aliases:** `lsdx alias install|remove|list` creates
  user-level symlinks in `$XDG_BIN_HOME` or `~/.local/bin`; help, version and
  completions follow the invoked name. Packages still own only `/usr/bin/lsdx`.
- **2026-12-02 — Find subcommand:** `lsdx find <query> [path...]` exposes the
  same finder with `--mode`, `--format`, `--limit`, `--ignore`, `--git-ignore`,
  `--only`, `--depth` and `--json`; `--find` remains available.
- **2026-12-02 — Theme switching:** `lsdx theme use/current`, comment- and
  layout-preserving config writes, `--dry-run`, and theme-name completion for
  `--theme`, `theme use`, find and explore.
- **2026-12-02 — Find progress and fast mode:** the progress line shows the
  current directory and match count; `--fast`/`--find-fast` prune common
  VCS/build/cache directories. Cloud-sync directories (iCloud, CloudStorage,
  Dropbox, Google Drive, OneDrive) are pruned by default to avoid blocked
  provider reads; `--include-cloud`/`--find-cloud` opts back in.
- **2026-12-02 — Semantic file-type colors:** optional theme roles `code`,
  `config`, `archive`, `media`, `document` and `binary` plus muted backup names;
  themes without them fall back to `file`.
- **2026-12-02 — Themes:** added Carbon (high-contrast neutral dark) and made
  `lsdx themes` mark the effective theme with `*`; `themes --json` reports
  `default` and `active`.
- **2026-12-02 — Permission colors:** long/smart/tree/find mode strings segment
  the type character, execute bits, group/other write, special bits and muted
  dashes using existing theme roles.
- **2026-12-02 — Theme pack:** added `paper` (light) and `gruvbox-dark`
  (warm dark); built-ins are now eight.
- **2026-12-02 — lsd-style polish:** icons inherit the name's semantic color,
  and `--time-style=long` adds `Wed Dec 02 10:39:32 2026` timestamps.
- **2026-12-02 — Readability pass:** metadata keeps its semantic roles instead
  of collapsing to `muted`; `perm`/`date` were raised to >=4.5:1 in the dark
  themes, and sub-4.5 accent colors were nudged up.
- **2026-12-02 — `dir_type`:** the leading `d` in the mode string can use an
  optional theme accent, falling back to `dir` for older custom themes; all
  built-ins define one (and directory names use it too).
- **2026-12-02 — `meta_color`:** added `listing.meta_color: theme|text`,
  `LSDX_META_COLOR` and `--meta-color`; `text` renders permissions,
  owner/group, date and extra columns in the body-text color while names and
  size accents stay colorful.
- Remaining for a full 1.0 release: goreleaser/signing, Homebrew/AUR, published
  Linux benchmarks and demo media.
