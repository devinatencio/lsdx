# Contributing

## Setup

```sh
git clone https://github.com/devinatencio/lsdx
cd lsdx
make test        # unit + integration
make lint        # gofmt check + go vet
make bench       # microbenchmarks
```

Go 1.26 or newer. No cgo, no code generation, no external services.

## Invariants

These are not style preferences; a change that breaks them is a bug:

1. **Read-only scanner.** `internal/fs` must never add a write syscall
   (`os.Remove*`, `os.Rename`, `os.WriteFile`, `os.Create`, `os.OpenFile` with
   write flags, `os.Chmod`), and no scan path may execute a discovered file.
   `internal/fs` has an AST test that fails on violations; keep it that way.
   Explicit management commands (`trash`, `alias`, `theme`, `config`) live
   outside the scanner. `trash` moves files into the managed trash and never
   follows symlinks. The separate, explicitly confirmed `trash --purge --yes`
   path is the only one allowed to unlink matched entries.
2. **No symlink traversal by default.** `os.Root` anchors every scan. If you add
   a path that resolves names, route it through the existing root handle.
3. **No unbounded goroutines.** Use `fs.parallelFor` or `errgroup.SetLimit`.
4. **Deterministic output.** Workers fill slots; only the final sort decides
   order. Never emit rows as goroutines finish.
5. **Lazy metadata.** New renderers declare a `Needs` bitmask. Do not stat
   entries "just in case".
6. **One type table.** New extensions, languages, MIME guesses and descriptions
   go in `internal/filetype`, never in a renderer or the icon table. Detection
   reads content through `detect`'s opener (anchored with `os.Root`), only for
   `KindFile` entries, and failures stay silent.
7. **Plain text measurement.** `displayWidth`/`truncate` operate on unstyled
   text; escape sequences are added afterwards. Do not measure styled strings.
8. **TUI stays behind one boundary.** Bubble Tea lives only in
   `internal/explorer`. Keys enter through the small abstract `key` type, not
   `tea.KeyPressMsg`, so behaviour is tested without a terminal. `Update` does no
   I/O: reads run in `tea.Cmd` and results carry generation tokens. Previews are
   opened through `os.Root` and pass through `sanitizePreview` before printing.
   Image backends keep protocol encoding (`protocol.go`) and placement math
   (`imageRect`) separate from rendering, so both are unit-tested; visual
   protocol checks need a real kitty/WezTerm/Ghostty/iTerm2 terminal.
9. **Startup is a feature.** Do not add a dependency with heavy package
   initialization without measuring `lsdx --version` before and after. This is
   how `x/ansi` was removed (11 ms).

## Tests

- Filesystem tests use `t.TempDir` and skip root-only caveats explicitly.
- Renderers are tested with handcrafted snapshots and exact string comparisons;
  no terminal or wall-clock dependency (`render.Options.Now` and injectable
  owner lookups).
- Integration tests build the real binary (`tests/`) and treat `--json` as the
  oracle.
- Run `go test -race ./...` before opening a PR.

## Commits

Conventional-ish subjects, imperative mood, one logical change:

```
add fstatat metadata fast path
fix symlink classification for absolute targets
docs: record Linux benchmark methodology
```

Explain *why* in the body when a trade-off is involved. Attach benchmark numbers
for changes that touch scanning or rendering; the harness and hardware matter.

## Adding a theme

Drop a YAML file in `internal/theme/themes/` with every role listed in
`theme.go`. The loader validates completeness at startup and a test covers all
built-ins. Pick hex values that keep directories, executables, symlinks and
broken links distinguishable at 16 colors.

## Adding a layout

Implement a `render.Renderer` in `internal/render/`, register it in `init`, add
a golden test, and wire the mode in `internal/cli`. Keep it a pure function of
`(snapshot, options, width)`.
