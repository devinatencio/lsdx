# LSDX — launch copy

## One-liners / taglines

- A directory lister that is fast by default and beautiful on request.
- `ls`, `du`, `tree`, `find`, and `grep` — one binary.
- Five utilities. One binary. Zero compromises.
- `ls`, but it went to design school.
- Your files, finally worth looking at.
- The terminal lister that thinks in trees, bars, and color.
- Fast as `ls`. Pretty as a dashboard. One static binary.

## Short ad copy (X / Bluesky / Mastodon)

Your terminal called. It wants its file listing to look like 2026.

Meet **LSDX** — a directory lister that's fast by default and beautiful on
request. It folds `ls`, `du`, `tree`, `find`, and `grep` into one static Go
binary, then adds colorized grids, disk-usage bars, Git status, image/PDF
previews, a full-screen explorer, and 10 themes.

No runtime. No config required. Just `lsdx`.

`brew install devinatencio/tap/lsdx`

## Longer launch post (Reddit / LinkedIn / blog)

I got tired of choosing between a lister that's fast and one that's pretty.
So I rebuilt the whole thing from scratch in Go.

**LSDX** is a directory lister that is fast by default and beautiful on
request. It's also the end of juggling five tools: `ls`, `du`, `tree`, `find`,
and `grep` are now one utility. It ships as a single static binary, reads only
what it needs, and streams output as it scans — so it stays snappy on huge
directories.

What's inside:

- **One tool, not five.** Listing (`ls`), disk usage (`du`), recursive trees
  (`tree`), searching (`find`), and content search (`grep`) in a single binary.
- **Beautiful listings** — grids, long view, recursive trees, `--visual`
  totals, and `--heatmap` rankings with proportional bars.
- **A real explorer** — `lsdx explore` is keyboard-first, with fuzzy find,
  type filters, and previews for images, PDFs, Markdown, JSON, YAML, CSV,
  archives, and media metadata.
- **Git-aware** — branch, status markers, and deleted rows, right in the
  listing.
- **Actually safe** — read-only scanning. The scanner never writes and never
  executes anything; `os.Root` makes escaping the directory a kernel
  guarantee. The only write path is an explicit, restorable trash command.
- **Yours to style** — 10 built-in themes, custom YAML themes, Nerd Font icons,
  and `LS_COLORS` import.
- **Scriptable** — stable `--json`, NUL-safe `--print0`, a find query DSL,
  `--watch`, `--compare`, and ripgrep-backed `grep`.

It's not a wrapper around `ls`. It's a from-scratch reimagining of what listing
files should feel like.

**Install:**

```sh
brew install devinatencio/tap/lsdx
```

or:

```sh
go install github.com/devinatencio/lsdx/cmd/lsdx@latest
```

Then just:

```sh
lsdx
```

Your files have been boring long enough.

## Full breakdown (long-form post / blog)

**LSDX — one binary. Five tools. Zero compromises.**

I got tired of choosing between a lister that's fast and one that's pretty — and
of reaching for five different commands just to understand a directory. So I
rebuilt the whole thing from scratch in Go.

LSDX replaces `ls`, `du`, `tree`, `find`, and `grep` with one static binary.
Here's everything it does.

**Listing (`ls`)**

- Colorized multi-column grid, one-per-line, and full long view with mode,
  owner, group, size, time, name, and symlink targets.
- Recursive flat listing (`-R`) and recursive trees (`--tree`) with depth
  limits.
- Natural, case-insensitive sorting by name, size, time, type, or extension,
  with multi-key tie-breakers like `--sort=type,name`.
- The `ls` flags you already type: `-a`, `-S`, `-t`, `-r`, `-x`, `-F`, `-h`,
  `-i`, `--links`, `--total`.
- Nerd Font icons, including named folders such as Downloads, Documents, `src`,
  `tests`, `node_modules`, and `.git`.
- OSC 8 clickable filenames and semantic colors for code, config, archives,
  media, documents, and binaries.
- Permission-risk warnings, symlink classification (ok / broken / external),
  and dimmed backup files.

**Disk usage (`du`)**

- `lsdx --heatmap` ranks the largest directories and files with proportional
  bars and share-of-total percentages.
- Apparent size or actual allocated blocks; hardlinks counted once; symlinks
  never followed.
- `--visual` adds totals, counts, and bars to a tree view.
- `--size-color` and `--bars` make big files jump out in a normal long listing.

**Trees (`tree`)**

- `--tree --depth N` for a clean recursive view.
- `--tree --sizes` adds honest directory totals: hardlinks counted once, `≥` for
  depth-limited totals, `…` for unread directories.

**Find (`find`)**

- `lsdx find <query> [path]` searches names recursively.
- Auto mode: literal, glob, regex, exact, or fuzzy matching.
- Query DSL: `ext:go`, `size:>1M`, `mtime:<7d`, `path:src`, `type:file`, and
  `-term` negation — for example `lsdx find 'ext:go size:>1M -path:vendor'`.
- `--fast` skips `.git`, `node_modules`, `target`, `dist`, `build`, and caches.
- Honors `.gitignore`, custom ignores, `--only=dirs|files`, `--depth`, and match
  limits.
- `--print0` and `--json` for scripts.

**Grep (`grep`)**

- `lsdx grep <pattern>` searches file contents, powered by ripgrep (install it
  separately).
- Case-insensitive, smart-case, fixed-string, glob includes/excludes, context
  lines, counts, files-with-matches, and match limits.
- `--hidden`, `--git-ignore`, `--no-ignore`, `--fast`, and `--depth`.
- `--print0` output and versioned JSON.
- Grep-convention exit codes: 0 match, 1 no match, 2 error.

**Preview anything (`view`)**

- Text with syntax highlighting, line ranges, and line numbers.
- Markdown rendered; JSON/YAML/TOML pretty-printed; CSV as a table.
- Images via kitty graphics, Sixel, or truecolor blocks — works over SSH.
- PDFs page by page; archive member listings; audio/video metadata; binary hex
  dumps.
- Save a PNG preview, read from stdin, or page long output through `$PAGER`.

**Full-screen explorer**

- Keyboard-first browsing with lazy directory loading and async previews.
- Fuzzy filter, tree-wide find, type filters, hidden toggle, and sort cycling.
- Select files, open in the default app, edit in `$EDITOR`, copy
  absolute/relative paths, names, or a JSON array via OSC 52.
- `--choose` turns it into a picker: `cd "$(lsdx --choose)"` or
  `$EDITOR $(lsdx --choose)`, with NUL-safe `--print0`.

**Git, built in**

- Branch, upstream, and ahead/behind in the header.
- Per-file markers for staged, modified, untracked, renamed, deleted, and
  conflicted entries.
- Directories aggregate their children's state, so a dirty subtree is visible at
  a glance.
- Deleted files get ghost rows. Status is read-only — the index is never
  refreshed.

**Scriptable and configurable**

- Versioned `--json` for listings, multiple paths, heatmaps, themes, find, and
  grep.
- `schema_version: 1`, published JSON schema, additive fields.
- Flags > `LSDX_*` environment > config file > defaults.
- `lsdx config init`, `config check`, `doctor`, shell completions, and short
  aliases (`lsdx alias install lsx`).
- `--watch` re-lists on changes; `--compare A B` diffs two trees; pager support.

**Themes**

- 10 built-in themes: tokyo-night, carbon, cyberpunk, dracula, catppuccin,
  minimal, gruvbox-dark, paper, solarized-dark, nord.
- Custom YAML themes, live previews, `theme use`, `theme current`, and contrast
  warnings.
- `LS_COLORS` import when you want your existing palette.

**Fast and safe by construction**

- One static Go binary. No cgo, no runtime assets, no config required.
- Lazy scanner, streaming renderer, metadata only when a view needs it.
- The listing scanner is read-only: it never opens a file for writing and never
  executes anything. `os.Root` makes escaping the listed directory a kernel
  guarantee, even through crafted symlinks.
- Linux and macOS, amd64 and arm64.

**Install**

```sh
brew install devinatencio/tap/lsdx
```

or:

```sh
go install github.com/devinatencio/lsdx/cmd/lsdx@latest
```

Then just:

```sh
lsdx
```

Your files have been boring long enough.

## Feature punch list (for carousels / slides)

1. **Fast by default.** Lazy scanner, streaming renderer, one static binary.
2. **One tool, not five.** Replaces `ls`, `du`, `tree`, `find`, and `grep` in a
   single command.
3. **Beautiful on request.** Grids, trees, totals, bars, heatmaps.
4. **See where the disk went.** `lsdx --heatmap` ranks the biggest files and
   directories.
5. **Explore, don't squint.** Full-screen browser with fuzzy find and previews.
6. **Git at a glance.** Branch, modified, untracked, deleted.
7. **Read-only scanning.** No writes on the listing path, no execution,
   kernel-enforced containment; the explicit trash command only moves files.
8. **Make it yours.** 10 themes, custom YAML, Nerd Font icons, `LS_COLORS`.
9. **Fits your scripts.** Stable JSON, `--print0`, find DSL, `--watch`,
   `--compare`.

## Call-to-action variants

- Install it. Then try to go back to plain `ls`.
- `ls`, `du`, `tree`, `find`, and `grep` — one command. `brew install devinatencio/tap/lsdx`.
- One binary. Zero excuses. `brew install devinatencio/tap/lsdx`.
- Stop parsing columns. Start seeing your files.
- `lsdx` — because your terminal deserves better than beige.
- Fast enough for `/`. Pretty enough to screenshot.
