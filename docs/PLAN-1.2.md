# LSDX 1.2+ plan: from lister to daily driver

Status: **active** · First target: `1.2.0` · Long-range target: `2.0`
Baseline: `1.1.1` · Owner: Devin Atencio

This plan turns LSDX from a strong lister/explorer into a daily-driver file
tool without losing what makes it good: one fast scan, many views, read-only by
default, and no behavior that surprises scripts.

The first slice is a single-file previewer (`lsx view`). Later slices add
content search, safe actions, bookmarks and richer previews.

Every workstream lists exit criteria. A workstream is done only when:

- tests pass on Linux and macOS, including a pty smoke test where relevant
- `go vet`, `staticcheck` and `govulncheck` are clean
- docs, help, man page and completions are updated
- no benchmark regresses beyond noise
- the normal listing path stays fast and read-only

---

## 1. Why this plan

### What is already strong

- Fast grid, long, oneline, tree, visual, recursive and JSON views
- 10 themes, user themes, icons, `LS_COLORS`
- Git markers/branch/deleted rows
- Heatmap and disk-usage rankings
- Recursive `find` with literal, exact, glob, regex and fuzzy modes
- Full-screen explorer with previews, fuzzy filter, find and `--choose`
- Image previews through Kitty, Sixel and truecolor blocks
- PDF first-page previews through external renderers
- Config, env vars, shell completions, man page, Homebrew tap

### What is missing

The gaps are no longer about listing. They are about **looking inside files**,
**acting on files**, and **integrating with the rest of the terminal**:

- No `lsx view` for one file from the shell
- `find` searches names, not contents
- Explorer can preview but cannot open/edit
- No rename, move, copy, mkdir or trash
- No bookmarks, history, tabs or panes
- No archive browsing
- No query language or saved searches
- Scripting output is good but incomplete (`--print0`, JSON everywhere)

### Product principle

Keep the default path read-only, fast and script-safe. Expensive or dangerous
features are explicit, cancellable and bounded.

> One scan, many views. Then: one file, one search, one action.

---

## 2. The first feature: `lsx view`

### Verdict

Build it. It is the highest-leverage next feature because it reuses the preview
stack, makes syntax highlighting worthwhile, and works outside the interactive
explorer (fzf/lf/nnn preview scripts, shell aliases, quick inspection).

Define it as a **one-shot universal previewer**, not a second explorer and not a
replacement for `less`, `bat` or a PDF reader.

### CLI shape

```sh
lsx view FILE
lsx view --lines 100:200 main.go
lsx view --page 2 contract.pdf
lsx view --images=sixel photo.png
lsx view --output page.png contract.pdf
lsx view --json file.bin
lsx view - < README.md
```

Proposed flags:

| Flag | Meaning |
|---|---|
| `--lines A:B` | text line range |
| `--max-lines N` | hard cap for text output |
| `--page N` | PDF page, default 1 |
| `--width N`, `--height N` | override terminal geometry |
| `--images MODE` | `auto`, `blocks`, `kitty`, `sixel` |
| `--syntax MODE` | `auto`, `on`, `off` |
| `--pager` | page long text through the existing pager |
| `--no-pager` | never page |
| `--output PATH` | write image/PDF raster to a file |
| `--json` | metadata/document form |
| `--theme NAME` | syntax/theme selection |
| `--no-color` | plain text |

Keep one input path plus optional stdin. Multiple files turn it into a
different tool; if needed later, require an explicit `--separator` or keep it
out.

### Type detection

Detect by content first, extension second:

| Content | Detection | Behavior |
|---|---|---|
| PDF | `%PDF-` within first KiB | first page render, external renderer |
| PNG/JPEG/GIF | `image.DecodeConfig` | native image preview |
| HEIC/WebP/TIFF/SVG/RAW | signature / known extension | external conversion, then image preview |
| UTF-8 text | valid UTF-8, no NUL in first 8 KiB | syntax-highlighted text |
| binary | NUL or invalid UTF-8 | hex/byte summary |
| archive | zip/tar magic | entry listing (phase 2.0) |

Mismatched extensions must not fool `view`.

### Text behavior

- Sanitize ESC/OSC/C0/C1/bidi controls exactly like the explorer.
- Optional line numbers.
- Tab expansion and optional wrapping.
- Cap input bytes and output lines.
- `--lines A:B` selects a range without reading the whole file twice.
- `--pager` uses the existing pager path; piped output is never paged.
- Syntax highlighting is a presentation layer: failure falls back to plain text.

### Image behavior

- Reuse the existing image decode, resize, cache and Kitty/Sixel/block
  rendering.
- Respect `--images` and terminal capability detection.
- Do not parse unsupported formats in-process; use the existing bounded
  external converters.
- `--output` writes a PNG; otherwise non-TTY output prints metadata (`--json`)
  or a clear note.

### PDF behavior

- First page by default; `--page N` selects another page.
- Reuse `sips`/`qlmanage` on macOS, `pdftoppm`/`pdftocairo`/`mutool` on Linux.
- Private temp copy through `os.Root`, first-page-only default, 4-second
  timeout, 48 MiB cap, process-group kill.
- `--output` writes the rendered PNG.
- No in-process PDF parsing.
- External renderers are not sandboxed; document that clearly.

### Syntax highlighting strategy

**Decision for 1.2:** embedded `chroma`. The highlighter is self-contained, so
`view` does not depend on `bat`, and the lexer/style table is shared with
Markdown code blocks through glamour.

Tradeoff: the binary grows. We accept that for a first-class viewer and will
measure release size. `--syntax=off` and `theme.NoColor` still produce plain
text. A compact native highlighter remains an option only if size becomes a
real problem.

### Structured previews

- Markdown via `glamour`
- JSON, YAML and TOML pretty-print
- CSV aligned tables
- All rendered through the same text sanitiser

### Archive listing

- zip, tar, tar.gz, tar.bz2; no extraction
- entry count cap
- explorer preview shows the member table
- unsupported archive formats fail with a clear message

### Media metadata

- audio/video metadata through `ffprobe`, falling back to macOS `mdls`
- video thumbnails through `ffmpeg`, falling back to Quick Look
- audio waveform PNG through `ffmpeg`
- image EXIF through `exiftool` when installed

### PDF page navigation

- `view --page N` selects a page
- explorer `[`/`]` moves between PDF pages when a PDF preview is active
- page selection beyond the first page requires poppler or mutool on macOS

### Non-TTY behavior

- Text → clean stdout.
- Image/PDF → require `--output` or emit metadata with `--json`.
- Never write raw graphics escape sequences into a pipe.
- Exit non-zero for unsupported input, missing renderer, or invalid range.

### Security guardrails

- No shell; fixed argv; no user-controlled renderer flags.
- Private temp directories; cleanup on every path.
- Input size, output size and pixel caps.
- Timeout and process-group cleanup for external tools.
- Text sanitisation before printing.
- Never follow symlinks outside the requested file.

---

## 3. Architecture: extract `internal/preview`

Do this before `lsx view` grows roots into the explorer.

Move shared code out of `internal/explorer`:

| Current location | New home |
|---|---|
| `preview.go` text read/sanitise/range | `internal/preview/text.go` |
| `image.go` decode/resize/downsample | `internal/preview/image.go` |
| `external.go` PDF/image converters | `internal/preview/external.go` |
| `sixel.go` encoding/clearing | `internal/preview/sixel.go` |
| `protocol.go` image backend detection | `internal/preview/protocol.go` |
| `cellsize*.go` terminal cell size | `internal/preview/cellsize*.go` |
| Kitty placement/clear helpers | `internal/preview/kitty.go` |

Proposed API (names illustrative):

```go
package preview

type Kind uint8 // Text, Image, PDF, Binary, Archive

func Detect(path string) (Kind, error)
func ReadText(path string, opts TextOptions) (TextResult, error)
func LoadImage(path string, opts ImageOptions) (image.Image, error)
func LoadPDF(path string, page int, opts PDFOptions) (image.Image, error)
func EncodeSixel(img image.Image, rect Rect) (string, error)
func PlaceKitty(img image.Image, rect Rect) (string, error)
func BlockLines(img image.Image, width, rows int, profile theme.Profile) []string
```

Rules:

- `preview` does not import `internal/cli` or `internal/explorer`.
- `explorer` and `view` both depend on `preview`.
- Preview rendering stays pure and testable without a terminal.
- Terminal detection can be passed in as an interface/struct, as `explore`
  already does for capabilities.

This refactor is worth doing even if `view` slips: it removes duplicated
preview logic and makes the explorer easier to extend.

---

## 4. Workstreams and release phases

### 1.2 — “Look inside”

**Goal:** a useful one-shot viewer and better explorer hand-off.

- [x] Extract `internal/preview`
- [x] `lsx view` text, image and PDF
- [x] `--lines`, `--page`, `--output`, `--json`
- [x] Embedded syntax highlighting (`chroma`)
- [x] Markdown, JSON/YAML/TOML and CSV previews
- [x] Archive listing for zip/tar/tar.gz/tar.bz2
- [x] Media metadata for audio/video
- [x] PDF page navigation in `view` and the explorer
- [x] Explorer `o` open in system viewer
- [x] Explorer `e` open in `$EDITOR`
- [x] `--print0` for `find` and `--choose`
- [x] `view --json` metadata
- [x] `lsx grep` content search via ripgrep (from 1.3)
- [x] `find` query DSL (`ext:`, `size:`, `mtime:`, `path:`, `type:`, `-term`)
- [x] Docs, man page, completions, tests

**Remaining before release:** benchmark check and the `1.2.0` version
bump/release. `view` has been smoke-tested in a pty for Kitty, Sixel and block
output.

**Exit criteria**

- `view` renders a text file, image and PDF in a pty smoke test.
- Piped `view` never emits terminal graphics.
- Missing renderers fail with a clear message.
- Text sanitisation and symlink containment tests pass.
- Listing benchmarks unchanged.

### 1.3 — “Find anything”

**Goal:** search contents, not just names.

Folded into the 1.2.0 release: content search ships with the viewer work so
the first public 1.2 is a complete “look inside + find anything” release.

- [x] `lsx grep PATTERN [path...]`
- [x] Prefer `ripgrep`; clear error when absent (no second regex engine)
- [x] Glob and ignore filters, `.gitignore` support
- [x] Context lines, case modes, fixed-string and regex modes
- [x] JSON and null-delimited output
- [x] Query DSL for `find`: `ext:`, `size:`, `mtime:`, `path:`, `type:`, `-term`
- [ ] Saved/recent searches

**Exit criteria**

- `lsx grep` and `lsx find 'ext:go size:>1M'` produce stable JSON.
- Ignore rules for grep are ripgrep's, matching `.gitignore` semantics.
- `--print0` output works with `xargs -0`.
- Text output streams; `--limit` bounds the JSON document.
- Name-only DSL queries stay stat-free; `size:`/`mtime:` opt into metadata.

### 1.4 — “Do things”

**Goal:** safe actions without losing the read-only default.

- [ ] Explorer command palette (`:`)
- [ ] Opt-in writes (`explore --write` or equivalent)
- [ ] Rename, mkdir, touch
- [ ] Copy, move
- [ ] Trash by default, never permanent delete by default
- [ ] Confirmation and dry-run
- [ ] Undo stack for reversible actions
- [ ] Bookmarks, recent directories, back/forward
- [ ] Tabs or two-pane mode

**Exit criteria**

- Destructive actions require explicit opt-in and confirmation.
- Trash works on macOS and Linux with a documented fallback.
- A failed operation never leaves a half-moved file without a clear report.
- All actions have tests, including paths with spaces/newlines.
- Read-only mode still passes the existing read-only AST guard.

### 2.0 — “Reach”

- [ ] Archive preview and browsing
- [ ] Markdown/JSON/YAML/CSV/hex previews
- [ ] EXIF, audio tags/waveform, video first frame
- [ ] Windows support (or a documented non-goal)
- [ ] AUR/Nix/Scoop packages
- [ ] goreleaser, signed checksums, release assets
- [ ] Event-based watch rather than polling
- [ ] `govulncheck` in CI

---

## 5. Prioritized feature backlog

### Tier 1 — high impact, natural fit

1. `lsx view` + preview refactor + syntax highlighting
2. `lsx grep` content search
3. Explorer `o`/`e` open/edit and command palette
4. Opt-in file operations with trash and undo
5. Bookmarks, history, tabs/panes

### Tier 2 — differentiators

6. Query DSL *(done in 1.2)* and saved searches
7. Archive preview/browsing
8. Markdown/JSON/CSV/hex and media previews
9. Git diff/per-file history
10. Scripting: `--print0`, JSON everywhere, format templates

### Tier 3 — reach and polish

11. Windows and extra package channels
12. Event-based watch
13. Signed releases and benchmark publishing
14. i18n (still low priority)

### ls-compatibility gaps worth considering

Not full GNU parity. High-value additions only:

- `-d` list the directory entry itself
- `-p` append `/` to directories
- `-Q` / `--quote-name`
- `-I PATTERN` alias for `--ignore`
- `--print0` / `-0` for machine-readable paths
- `-U` no sort, `-X` sort by extension
- follow-symlink flags only if a safe opt-in design exists

Do not burn short flags that conflict with existing meaning:
headless `-h`, `-T`, `-t`, `-S`, `-x` are already assigned.

---

## 6. What not to build

- **Do not reimplement `less`.** Use the pager for long text.
- **Do not reimplement `bat`, `chafa` or a PDF reader.** `view` is a previewer.
- **Do not make file operations default-on.** Keep the read-only promise.
- **Do not add plugins, remote/SSH or i18n early.** They dilute the core.
- **Do not chase every `ls` flag.** Compatibility is selective.
- **Do not embed a huge highlighter before measuring.** `bat` first.
- **Do not let preview parsing run without caps, timeouts and sanitisation.**

---

## 7. Risks and mitigations

| Risk | Mitigation |
|---|---|
| Scope creep into a full file manager | phase it; read-only default; opt-in writes |
| Binary bloat from syntax highlighting | embedded `chroma`; measure release size and trim lexer imports if needed |
| External renderer CVEs | first page only, timeouts, size caps, no shell, document not sandboxed |
| Terminal graphics fragmentation | keep blocks as fallback; test Kitty and Sixel paths |
| TUI regressions | model-level tests plus pty smoke tests |
| Script output drift | version JSON schema; add `--print0`; test pipes |
| Packaging drift | rebuild RPM/DEB for every release; automate with goreleaser |
| Performance regressions | keep benchmarks in CI; preview code must not touch listing path |

---

## 8. Open questions

1. Should `view` accept multiple files? Recommendation: one path plus stdin.
2. Name: `view` vs `preview` vs `cat`. Recommendation: `view`.
3. Syntax highlighting: **decided for 1.2 — embedded `chroma`**; measure the
   release binary size and revisit only if it becomes a problem.
4. Trash implementation: **decided — managed trash under
   `$XDG_DATA_HOME/lsdx/trash` with a manifest and `--restore`; native OS Trash
   integration remains a possible follow-up.**
5. File operations UX: command palette only, or direct keys plus palette?
6. Should `view` support archives in 1.2, or defer to 2.0? Recommendation:
   defer, but reserve the type.
7. Windows: support or document as a non-goal for 2.0?
8. JSON schema version bump policy when `view`/`grep` add documents.

---

## 9. First implementation slice

When work starts, take this narrow slice first:

1. Extract `internal/preview` with no behavior change.
2. Add `lsx view` for text and images.
3. Add PDF page 1 with `--page`/`--output`.
4. Add `--json`, `--lines`, `--max-lines`, `--width`, `--height`.
5. Add `o`/`e` in the explorer.
6. Add `--print0` to `find` and `--choose`.
7. Run full CI, pty smoke tests and benchmarks.
8. Release as `1.2.0`.

Do not start file operations or tabs until this slice is shipped. Content
search now ships with 1.2 alongside the viewer. The preview refactor is the
foundation for everything after it.
