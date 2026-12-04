# Benchmarks

All numbers below were measured on the machine listed. Nothing here is
extrapolated, and no comparison is made against a tool that was not run.

## Environment

| | |
|---|---|
| CPU | Apple M5 Pro (arm64), 18 logical cores |
| OS | macOS 27.2.1 |
| Filesystem | APFS, local SSD, warm cache |
| Go | go1.27.4 darwin/arm64 |
| Binary | `CGO_ENABLED=0`, `-trimpath -ldflags="-s -w"` (7.5 MB with the TUI) |
| Date | 2026-11-29 |
| Comparison | `ls` (BSD), `lsd 1.2.0` |

Cache state was warmed by running every command once before timing. Process
wall time includes startup. This is deliberately end-to-end: a lister's startup
cost is part of its usability.

## Microbenchmarks

```sh
go test -run '^$' -bench . -benchmem -benchtime=300ms ./internal/fs ./internal/render
```

| Benchmark | Time/op | Bytes/op | Allocs/op |
|---|---|---|---|
| Scan 1,000 files, 32 dirs, no metadata | 1.78 ms | 1.19 MB | 5,741 |
| Scan 1,000 files, 32 dirs, full metadata | 2.14 ms | 1.21 MB | 6,806 |
| Scan 1,000 files, one directory, sizes | 2.51 ms | 1.11 MB | 5,063 |
| Render 100k-entry grid, 120 cols, truecolor | 9.99 ms | 10.86 MB | 105,219 |
| Render 10k-entry long, owner + date | 4.06 ms | 0.80 MB | 79,979 |
| Render 100k-entry tree, sizes | 30.19 ms | 5.73 MB | 506,180 |
| Detect 1,000 known-extension files | 0.10 ms | 0.28 MB | 33 |
| Detect 1,000 unknown files, content reads | 6.27 ms | 1.27 MB | 9,038 |
| Parse 1,000 porcelain-v2 status records | 0.127 ms | 0.33 MB | 1,025 |
| Collect git status, 21-file repo (one process) | 8.50 ms | 25 KB | 171 |
| Aggregate usage for 100k entries (top 10) | 0.82 ms | 0.87 MB | 1,857 |

Interpretation:

- A name-only scan is **1.6 µs per entry** because `ReadDir` supplies type bits
  and no `stat` is issued.
- Full metadata is **2.1 µs per entry** on APFS. The directory descriptor is
  reused and each entry is stat'ed with
  `fstatat(dirfd, name, AT_SYMLINK_NOFOLLOW)`, instead of re-resolving a path
  through `os.Root` per entry. That cut the benchmark from 9.5 ms to 2.1 ms
  (4.4×) and allocations from 10,870 to 6,806.
- Rendering is not the bottleneck: 100k rows in ~10 ms, and memory stays flat
  because rows stream through one reusable buffer.
- Name-based detection is 99 ns per entry and performs **zero** file opens
  (33 allocations for the whole 1,000-file batch). Content detection costs
  ~6.3 µs per file, which is an `open`/read/`close` plus a MIME table lookup —
  paid only for names that cannot explain themselves.

## Git collection

`--git` starts before the scan and is awaited after it, so its latency overlaps
metadata work. Work-tree discovery walks up to `.git` locally; only one git
process is spawned in the normal case.

| Command (repository with ~70 entries) | Median |
|---|---|
| `lsdx --color=never` | 3.54 ms |
| `lsdx --git --color=never` | 12.95 ms |

The ~9.4 ms difference is process launch plus `git status` itself. Dirty
repositories and larger indexes cost more inside git; the 2 s timeout and
soft-fail path bound the worst case. Two git invocations would add another
~7 ms, which is why discovery is local rather than `rev-parse` in the common
case.

## Disk usage

20,000 files (100 bytes each) in 50 directories, `/tmp` on APFS, warm cache:

| Command | Median |
|---|---|
| `lsdx --color=never` (flat scan) | 4.8 ms |
| `lsdx --heatmap` (20k entries, apparent) | 67 ms |
| `lsdx --heatmap --allocated` | 67 ms |
| `du -sk .` | 31.8 ms |

Totals matched the fixture: 2,000,000 apparent bytes (reported 1.9M) and 78M
allocated against `du`'s 80,000 KiB. `fstatat` on the open directory descriptor
cut this from 160 ms to 67 ms. The remaining gap to BSD `du` is one syscall per
entry versus bulk directory attribute reads; aggregation itself is only
0.82 ms per 100k entries.

`--allocated` costs the same because `st_blocks` arrives in the same `fstatat`
the scanner already performs for apparent mode.

## End-to-end, 1,000 files in one directory

Median of 25 runs, warm cache, stdout discarded, includes process startup:

| Command | Median | Min |
|---|---|---|
| `lsdx --version` | 3.48 ms | 3.15 ms |
| `ls -1` | 4.27 ms | 3.97 ms |
| `lsd --color=never --icons=never` | 3.98 ms | 3.71 ms |
| `lsdx --color=never --icons=never` | 6.70 ms | 6.45 ms |
| `ls -l` | 8.22 ms | 7.69 ms |
| `lsd -l --color=never --icons=never` | 3.88 ms | 3.69 ms |
| `lsdx -l --color=never --icons=never` | 8.73 ms | 7.94 ms |
| `lsdx -ln --color=never --icons=never` | 7.08 ms | 6.66 ms |
| `lsdx --smart --color=never --icons=never` | 8.65 ms | 8.10 ms |
| `lsdx --tree --depth 1 --color=never` | 7.04 ms | 6.72 ms |

Reading this honestly:

- Startup is ~3.5 ms, comparable to `ls` and `lsd`, even with Bubble Tea v2
  linked (it adds ~1.7 MB of binary, but no measurable startup time). It used to
  be 14.4 ms when `x/ansi` was linked directly; text measurement is local
  (`internal/text`).
- The 1,000-file grid is ~2.4 ms slower than `lsd`. LSDX sorts with a natural,
  case-insensitive comparator and classifies symlinks; `lsd` does not do both
  for every entry. This is a deliberate trade, and it is visible.
- Long format is ~4.8 ms slower than `lsd`, but metadata scanning is no longer
  the reason: after `fstatat` a full scan of these 1,000 files is ~1 ms. The gap
  is startup (~3.5 ms), config/theme setup, and two `os/user` directory-service
  lookups for the owner/group columns. `-ln` removes the lookups (7.1 ms) and
  `--no-owner` removes the columns (7.0 ms). Distinct IDs are prefetched in
  parallel, which matters for directories with many owners; the two-ID case is
  dominated by a one-time directory-service cost. Smart is level with long
  because known extensions are classified by name.
- Tree is opt-in and stats everything; it is not compared here.

### Content detection cost

1,000 files in one directory, no extensions, each 11 bytes of plain text:

| Command | Median |
|---|---|
| `lsdx --color=never` (no reads) | 6.5 ms |
| `lsdx --smart` (1,000 opens + sniff) | 14.9 ms |
| `lsdx --smart --mime` | 14.8 ms |

The +8.3 ms is ~8 µs per file: open, 512-byte read, MIME decision, close. It is
opt-in, bounded by the worker pool, and cancellable. With normal source trees
(`.go`, `.ts`, `.md`, …) the cost is the 0.6 ms shown above because nothing is
opened.

## Reproducing

```sh
# microbenchmarks (scan, render, detect)
make bench

# process-level
mkdir -p /tmp/lsdx-bench && cd /tmp/lsdx-bench
for i in $(seq 1 1000); do : > "file-$i.go"; done
hyperfine --warmup 5 'ls -1' 'lsd' 'lsdx'   # or script 25 timed runs
```

Linux results (ext4/XFS, `hyperfine`) and comparisons against `eza` will be
added in phase 6, on a recorded machine, with the same methodology. Until then
no Linux performance claims are made.
