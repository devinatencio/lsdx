# Install

## Homebrew (macOS)

```sh
brew install devinatencio/tap/lsdx
```

The formula builds from source with Go, so no prebuilt binary, code signing or
notarization is involved. It installs the binary, man page and bash, zsh and
fish completions.

```sh
brew upgrade lsdx                    # new tagged release
brew install --HEAD devinatencio/tap/lsdx   # latest main
```

## With Go (any Linux or macOS)

Go **1.26+** is required (verified with `GOTOOLCHAIN=go1.26.0`). Bubble Tea v2.2 sets the floor.

```sh
go install github.com/devinatencio/lsdx/cmd/lsdx@latest
```

The binary lands in `$(go env GOPATH)/bin`, usually `~/go/bin`. Make sure that
directory is on `$PATH`.

## From source

```sh
git clone https://github.com/devinatencio/lsdx
cd lsdx
make build          # bin/lsdx, CGO disabled, version stamped
sudo install -m 0755 bin/lsdx /usr/local/bin/lsdx
```

`make install` runs `go install` with the same flags.

The build is static on Linux (`CGO_ENABLED=0`) and needs no runtime assets:
built-in themes, icons and the config template are embedded. User themes are
plain YAML files under `~/.config/lsdx/themes/` and are optional.

## Linux packages

Native packaging is included:

```sh
make dist                         # source tarball for RPM
make package-rpm                  # -> dist/lsdx-1.4.1-1.*.rpm
make package-deb                  # -> ../lsdx_1.4.1_<arch>.deb
```

The RPM spec lives at `packaging/rpm/lsdx.spec`; Debian metadata is in
`debian/`. Both build the same static binary and install `/usr/bin/lsdx`, the
man page, bash/zsh/fish completions, and the README, CLI, configuration and
theme docs (plus an example theme). Prerequisites, version bumping and
offline/vendored builds are covered in
[packaging/README.md](../packaging/README.md).

## Verify

```sh
lsdx --version
lsdx --tree --depth 1
lsdx themes
lsdx doctor
lsdx config check
```

## Custom themes

```sh
mkdir -p ~/.config/lsdx/themes
cp /usr/share/doc/lsdx/examples/theme.yaml ~/.config/lsdx/themes/forest.yaml
lsdx --theme forest
```

See [THEMES.md](THEMES.md) for the required roles and schema. Packages install
an example at `/usr/share/doc/lsdx/examples/theme.yaml`.

## Terminal setup

- **Icons:** install any Nerd Font and select it in your terminal. `--icons=auto`
  enables glyphs on a TTY with a UTF-8 locale. If you see boxes, use
  `--icons=never` and put `icons: never` in the config.
- **Truecolor:** most modern terminals support it. Check with
  `lsdx --color=always | cat -v` and look for `38;2;`. LSDX downgrades
  automatically to 256 or 16 colors, and to no color for pipes, `NO_COLOR`, or
  `TERM=dumb`.
- **macOS Terminal.app** supports 256 colors, not truecolor; you get the
  ANSI-256 palette automatically.

## Shell completion

```sh
lsdx completion bash   # or zsh, fish, powershell
```

Follow the printed instructions, or drop the output in your completions
directory. If you use `lsdx alias install lsx`, generate the completion through
the alias (`lsx completion bash`) so it registers the short name.

## Short command name

```sh
lsdx alias install lsx     # ~/.local/bin/lsx -> lsdx
lsdx alias list
lsdx alias remove lsx
```

Packages keep `/usr/bin/lsdx` as the only binary; this is a user-level symlink
so it cannot collide with another tool. `alias lsx=lsdx` also works if you
prefer a shell alias.

## Uninstall

Remove the binary and, optionally, `~/.config/lsdx/`. LSDX creates nothing else
and never writes outside its config directory (`lsdx config init` and
`lsdx theme use` are the only commands that write at all).
