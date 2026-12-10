# Linux packages

Two native packaging paths are provided, plus a portable nfpm path:

- `packaging/nfpm.yaml` — `.deb` and `.rpm` built with `nfpm` on any host
- `packaging/rpm/lsdx.spec` — source RPM, built with `rpmbuild`
- `debian/` — Debian source package, built with `dpkg-buildpackage`

Both build the same static Go binary from source and install `/usr/bin/lsdx`,
the man page, bash/zsh/fish completions, and the README, CLI, configuration and
theme references under `/usr/share/doc/lsdx`. The RPM spec installs the MIT
license through `%license`; the Debian package uses `debian/copyright`.

## Quick packages with nfpm (any host)

`packaging/nfpm.yaml` builds `.deb` and `.rpm` with
[nfpm](https://nfpm.goreleaser.com), a single Go binary. This works on macOS or
Linux without `rpmbuild`, `dpkg`, or root, and it packages the **locally built
binary**, so it includes uncommitted working-tree changes:

```sh
make package-nfpm                  # linux/amd64 .deb + .rpm in dist/
make package-nfpm PKG_ARCH=arm64   # linux/arm64
make package-nfpm-all              # both architectures
```

Artifacts:

```
dist/lsdx_1.5.0-1_amd64.deb
dist/lsdx-1.5.0-1.x86_64.rpm
```

Install:

```sh
sudo apt install ./dist/lsdx_1.5.0-1_amd64.deb
sudo rpm -Uvh dist/lsdx-1.5.0-1.x86_64.rpm
```

`make package-binary` cross-compiles the static Linux binary; `make
package-completions` regenerates the shell completions from the current code.

Use the native spec/`debian` paths below when packaging for a distribution
archive (they build from a committed source tarball and run `go test`). The
nfpm path is for local or release artifacts where you want a quick, portable
package.

## Version

The package version is `1.5.0` in these places:

- `internal/version/version.go` (development fallback)
- `packaging/rpm/lsdx.spec` (`Version`)
- `packaging/nfpm.yaml` (`version`)
- `debian/changelog`
- `PKG_VERSION` in the `Makefile`
- the man page `.TH` line

Bump them together for a release. The RPM path accepts an override:

```sh
make package-rpm PKG_VERSION=0.1.1
```

The Debian path reads the version from `debian/changelog`, so update that file
first.

## RPM

On Fedora/RHEL:

```sh
sudo dnf install rpm-build golang
make dist PKG_VERSION=1.5.0
make package-rpm PKG_VERSION=1.5.0
```

`make dist` creates `dist/lsdx-1.5.0.tar.gz` with a `lsdx-1.5.0/` top-level
directory from `HEAD`, so commit packaging changes before building a release.
`make package-rpm` puts the binary and source RPMs in `dist/`.

Equivalent manual build:

```sh
rpmbuild -ba packaging/rpm/lsdx.spec \
    --define "_sourcedir $PWD/dist" \
    --define "_srcrpmdir $PWD/dist" \
    --define "_rpmdir $PWD/dist" \
    --define "_builddir $PWD/dist/build" \
    --define "_buildrootdir $PWD/dist/buildroot" \
    --define "pkgversion 1.5.0"
```

Install:

```sh
sudo rpm -Uvh dist/lsdx-1.5.0-1.*.$(uname -m).rpm
```

## DEB

On Debian/Ubuntu:

```sh
sudo apt install build-essential debhelper dpkg-dev fakeroot golang-go
make package-deb
```

The resulting `lsdx_1.5.0_<arch>.deb` is written to the parent directory.
`dpkg-buildpackage` runs the Go tests unless `DEB_BUILD_OPTIONS=nocheck` is set.

Equivalent manual build:

```sh
dpkg-buildpackage -us -uc -b
```

Install:

```sh
sudo apt install ../lsdx_1.5.0_$(dpkg --print-architecture).deb
```

The source format is `3.0 (native)`, so no separate `.orig.tar.gz` is needed.
For a Debian archive upload, switch to `3.0 (quilt)` and provide an orig
tarball.

## Requirements and offline builds

Both paths require Go **1.26+** and, because the module requirements are not
vendored in the repository, network access for `go build` unless the module
cache is already populated.

For an offline build, vendor the dependencies before packaging:

```sh
go mod vendor
```

Go then uses `vendor/` automatically; both `rpmbuild` and `dpkg-buildpackage`
will work without fetching modules.

The RPM spec uses `golang` in `BuildRequires`; on distributions where Go 1.26
is packaged under a versioned name, adjust that line. The Debian control file
requires `golang-go (>= 2:1.26~)`; use backports or a matching toolchain
package if your distribution's default Go is older. Package names differ
between distributions, so substitute `golang-1.26-go` or similar where needed.

## What gets installed

```
/usr/bin/lsdx
/usr/share/man/man1/lsdx.1(.gz)
/usr/share/bash-completion/completions/lsdx
/usr/share/zsh/site-functions/_lsdx               # RPM
/usr/share/zsh/vendor-completions/_lsdx           # DEB
/usr/share/fish/vendor_completions.d/lsdx.fish
/usr/share/doc/lsdx/README.md
/usr/share/doc/lsdx/CLI_REFERENCE.md
/usr/share/doc/lsdx/CONFIGURATION.md
/usr/share/doc/lsdx/THEMES.md
/usr/share/doc/lsdx/examples/theme.yaml
/usr/share/licenses/lsdx/LICENSE                  # RPM
/usr/share/doc/lsdx/copyright                     # DEB
```

Built-in themes are embedded in the binary, so packages do not install theme
files. `THEMES.md` documents the schema and `examples/theme.yaml` is a complete
starting point; copy it to `~/.config/lsdx/themes/<id>.yaml` or pass it with
`--theme`. Packages also do not install a short `/usr/bin/lsx`; users can run
`lsdx alias install lsx` to create a user-level symlink, or a shell alias.
Package scripts create nothing at install time: runtime configuration
lives in `~/.config/lsdx/config.yaml` and is only written by
`lsdx config init`.
