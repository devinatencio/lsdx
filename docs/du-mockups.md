# `du` output — redesign ideas

> Status: **Idea A is implemented**, with one change from the mock: TOP-LEVEL
> is uncapped and lists every immediate child, so there is no `other` row by
> default. An `other` row remains useful only if a future `--top-level` cap is
> added. Bars are share-of-total in every section. Idea B remains a possible
> `--tree` addition; `--nested` keeps the older multi-level flat ranking.

## What the current view gets wrong

1. **Two bar scales.** Directory bars are scaled to the largest directory; file
   bars are scaled to the largest file. Two bars of the same length can mean
   different sizes.
2. **The percentages do not add up.** Only top-level directories are ranked, and
   the rest are described as “12 nested omitted” rather than shown as a size.
3. **`--top N` hides the shape of the tree.** There is no “everything else”
   row, so you cannot tell whether the report covers 60% or 99% of the space.
4. **Directories and files are separate universes.** Each has its own
   denominator, so “where did it go?” needs mental arithmetic.
5. **No obvious next step.** Omitted directories cannot be inspected without
   guessing a path and running the command again.

The goal: one honest denominator, complete accounting at the level being
shown, and a clear way to drill in.

---

## Idea A — complete first level (recommended default)

Show every immediate child of the scanned directory, plus one `other` row for
anything folded away. Bars are scaled to the **whole tree**, so their lengths
are directly comparable and the shares visually add up.

```
~/Code/proj                                    4.2 GB
1,234 files · 87 directories · allocated

  node_modules/   2.4 GB   57%  ██████████████░░░░░░░░░░
  .git/           980 MB   23%  ██████░░░░░░░░░░░░░░░░░░
  dist/           420 MB   10%  ███░░░░░░░░░░░░░░░░░░░░░
  src/            210 MB    5%  █░░░░░░░░░░░░░░░░░░░░░░░
  assets/         120 MB    3%  █░░░░░░░░░░░░░░░░░░░░░░░
  other (3)        75 MB    2%  ░░░░░░░░░░░░░░░░░░░░░░░░

  Largest files
    node_modules/.cache/lib.node   180 MB   4%
    dist/bundle.js                 120 MB   3%
    ...
```

Why it works:

- one denominator; the listed shares plus `other` total 100%;
- `other (3)` is honest: it says how many entries and exactly how much space;
- `--top` becomes a display cap, not a data cap;
- the largest-files section is optional and clearly secondary.

Trade-off: still two sections. If you want a single list, see Idea D.

---

## Idea B — tree drill-down

Turn the report into a readable `dua`-style tree. Immediate children are
ranked by size; children of the biggest directories are shown one level deep,
then folded into `N more`.

```
~/Code/proj                                    4.2 GB
1,234 files · 87 directories · allocated

  node_modules/                                2.4 GB  57%
  ├─ .cache/                                   1.1 GB  26%
  ├─ typescript/                               640 MB  15%
  ├─ webpack/                                  420 MB  10%
  └─ 214 more                                  260 MB   6%
  .git/                                        980 MB  23%
  ├─ objects/                                  900 MB  21%
  └─ 42 more                                    80 MB   2%
  dist/                                        420 MB  10%
  src/                                         210 MB   5%
  assets/                                      120 MB   3%
  other (3)                                     75 MB   2%
```

Why it works:

- preserves hierarchy without hiding it;
- `N more` rows turn omissions into accounting;
- each level can be expanded with `--depth`;
- `lsdx du node_modules` drills in without needing an interactive UI.

Trade-off: taller output and more visual noise for wide trees. Best as
`--depth 2` rather than the default, or behind `--tree`.

---

## Idea C — composition bar

A single stacked bar gives the shape at a glance; the table below gives exact
numbers. Best on wide terminals.

```
~/Code/proj                                    4.2 GB
1,234 files · 87 directories · allocated

  ██████████████████████████░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░
  node_modules 57%  ·  .git 23%  ·  dist 10%  ·  other 10%

  node_modules/   2.4 GB   57%
  .git/           980 MB   23%
  dist/           420 MB   10%
  src/            210 MB    5%
  assets/         120 MB    3%
  other (3)        75 MB    2%
```

Why it works: instant proportion reading. Trade-off: labels get cramped under
~80 columns, so this is a wide-only decoration rather than the core layout.

---

## Idea D — single ranked list (files and directories together)

One list, sorted by size, with directories marked and nested entries indented.
No duplicate section.

```
~/Code/proj   4.2 GB   1,234 files · 87 dirs

  node_modules/                             2.4 GB  57%
    .cache/                                 1.1 GB  26%
      lib.node                              180 MB   4%
    typescript/                             640 MB  15%
  .git/                                     980 MB  23%
  dist/                                     420 MB  10%
    bundle.js                               120 MB   3%
  src/                                      210 MB   5%
  other (9)                                  75 MB   2%
```

Why it works: one list, one denominator, files are shown inside their
directory. Trade-off: needs a depth limit and indentation rules, and “file
inside a directory already counted” can confuse people who expect a ranking
rather than a tree. This is really Idea B with files included.

---

## Idea E — actionable summary (compact)

Minimal output for a daily driver. Trade exact rankings for “where to look
next”.

```
~/Code/proj   4.2 GB   1,234 files · 87 dirs

  Space:
    node_modules/   2.4 GB   57%
    .git/           980 MB   23%
    dist/           420 MB   10%
    src/            210 MB    5%

  Drill in:
    lsdx du node_modules
    lsdx du .git
```

Why it works: fast to read. Trade-off: hides most of the data and is less
useful in scripts.

---

## Recommendation

Use **Idea A as the default** and make **Idea B available as `--tree` (or
`--depth N`)**. Idea C can be a wide-terminal embellishment; D is a useful
tree variant; E is too lossy to be the default.

Concretely:

- bars are always share-of-total;
- TOP-LEVEL is complete by default; an `other (N)` row only appears if a
  display cap such as `--top-level` is added;
- `--top N` caps the largest-files ranking, not the top-level composition;
- `--files` (default on for depth 1) toggles the file section;
- `--tree` / `--depth N` switches to the hierarchy;
- `--summary` (`-s`) stays one line;
- `--json` stays the structured contract.

## What implementation would need

- `usage.Result` now carries the complete first level (every immediate child
  with a non-zero contribution), so the renderer can list it without a cap.
- Bars switch from section-max scaling to share of `u.Total`.
- The tree view needs child totals; those can come from `Totals` plus the
  snapshot's parent links, or from a small child index in `usage.Result`.
- The file section can reuse `LargestF`; it just needs the same denominator
  and a size cap.
