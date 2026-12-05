# Roadmap

LSDX ships in phases. A phase is done only when its exit criteria pass in CI on
Linux and macOS, not when the code compiles.

**Next cycle:** see [PLAN-1.2.md](PLAN-1.2.md) for the 1.2 → 2.0 plan
(`lsx view`, content search, safe actions, archives and richer previews).

## Phase 1 — Foundation ✅

Scanner, domain model, grid / one-line / long / tree / JSON layouts, themes,
config, icons, tests, benchmarks, docs.

**Exit criteria (met):** byte-identical entry set vs `ls -A`; golden tests for
every layout; `-race` clean; read-only AST guard; Go 1.26 build verified;
startup 3.5 ms; 1k-file grid 6.7 ms end-to-end.

## Phase 2 — Visual experience ✅

- `--visual`: header with path, dir/file counts and total; tree rows with sizes,
  descendant counts and parent-relative bars; `depth N` marker for partial scans.
- `--smart`: shared `filetype` table → shebang → ELF/Mach-O/PE headers → capped
  MIME sniff (`mimetype`) only when the name is unknown. `--mime` swaps
  descriptions for MIME types.
- Icons and detection share one type table; width tiers drop counts, bars and
  descriptions in that order.

**Exit (met):** visual golden matrix over 8 themes × 4 profiles × 4 widths;
zero opens for known extensions (99 ns/entry); special files are never opened;
1,000 unknown files are sniffed in 6.3 ms; startup unchanged at 3.4 ms.

## Phase 3 — Git intelligence ✅

- Local `.git` discovery with a `rev-parse` fallback only for explicit git
  environment overrides; one `git status --porcelain=v2 -z --branch` per repo
  with `--no-optional-locks`, 2 s timeout, cached and overlapped with the scan.
- Two-cell markers, branch/ahead-behind header, directory aggregation,
  collapsed untracked directories, deleted ghost rows.
- Structured `repo` + `git` fields in `--json`.
- Soft failure when git is missing, the directory is not a repo, or status times out.

**Exit (met):** staged, modified, untracked-directory, renamed, deleted and
conflict fixtures pass, including paths with spaces/newlines; the index is never
written (read-only index test); discovery avoids a second process when `.git` is
visible; overhead is 8.5 ms for a small repo.

## Phase 4 — Disk intelligence ✅

- Recursive aggregation over the existing snapshot with hardlink dedupe by
  `(dev, ino)`, `--allocated` via `st_blocks`, symlink non-following, `.git`
  skipped unless `--all`.
- `--heatmap` with largest directories (ancestors pruned so bytes appear once) and
  files, section-scaled bars, percentages, partial-depth markers, and progress on a TTY.

**Exit (met):** exact totals on byte fixtures; hardlinks counted once; depth
limits surface as `≥`; 100k entries aggregate in 0.82 ms and 0.87 MB; 20k-file
heatmap end-to-end in 162 ms, dominated by stat calls.

## Phase 5 — Interactive explorer ✅

- Bubble Tea v2.2 program with a lazy per-directory tree, navigation,
  collapse/expand, enter/up, fuzzy filtering, sort cycling, multi-select,
  metadata and preview panes, help overlay, OSC 52 copying.
- Generation tokens discard stale directory and preview loads; previews are
  32 KiB, `os.Root`-sandboxed and ESC/OSC/C0/C1/bidi-sanitised.
- Responsive layout (split preview at ≥96 columns), virtualized list rendering.

**Exit (met):** key-level model tests without a terminal; rendered output
checked from 20–160 columns with exact height and width; stale loads ignored;
escape-sanitisation and symlink-escape tests; pty smoke test confirms alt-screen
is entered and restored on quit.

## Phase 6 — Production polish

- ✅ `fstatat` on the opened directory descriptor replaces per-entry
  `os.Root.Lstat` path resolution: 9.5 → 2.1 µs/entry, 20k heatmap 160 → 67 ms.
- Remaining: Linux benchmark matrix, release pipeline, packaging, docs/demo.
- Publish Linux benchmarks and comparisons vs `ls`, `lsd`, `eza` with hyperfine.
- Release pipeline: goreleaser, signed checksums, man page, shell completions,
  package recipes (Homebrew, AUR, deb/rpm).
- Remaining docs: INSTALL per distro, screenshots/GIF, CONTRIBUTING details.

**Exit:** v1.0 tag, signed binaries for linux/amd64, linux/arm64, darwin/amd64,
darwin/arm64; `govulncheck` clean; docs complete.

## Phase 7 — Viewer (in progress)

- `lsx view` for text, images, PDFs and binary files
- shared `internal/preview` renderer
- optional `bat` syntax highlighting
- explorer `o`/`e` open/edit actions
- NUL-delimited `find --print0` and `--choose --print0`

See [PLAN-1.2.md](PLAN-1.2.md) for the full 1.2 → 2.0 sequence.

## Deliberately not planned

Plugins, remote/SSH listings, watch mode, i18n, Windows-first polish.
Syntax highlighting and opt-in file management were moved into the 1.2+ plan.
