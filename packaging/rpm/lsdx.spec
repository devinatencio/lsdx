# Build from a source tarball:
#
#   make dist PKG_VERSION=1.5.0
#   make package-rpm PKG_VERSION=1.5.0
#
# or, on any RPM host:
#
#   rpmbuild -ba packaging/rpm/lsdx.spec \
#       --define "_sourcedir $PWD/dist" \
#       --define "pkgversion 1.5.0"
#
# The build fetches Go modules unless they are already in the module cache. For
# an offline or Fedora-style build, run `go mod vendor` first; Go will then use
# the vendor directory automatically. The Go 1.26 minimum comes from go.mod.

%global import_path github.com/devinatencio/lsdx
%global pkgversion %{?pkgversion}%{!?pkgversion:1.5.0}

Name:           lsdx
Version:        %{pkgversion}
Release:        1%{?dist}
Summary:        Fast, colorful ls alternative with Git and disk-usage views

License:        MIT
URL:            https://github.com/devinatencio/lsdx
Source0:        https://github.com/devinatencio/lsdx/archive/refs/tags/v%{pkgversion}/%{name}-%{pkgversion}.tar.gz

BuildRequires:  golang >= 1.26
BuildRequires:  ca-certificates

Recommends:     git

# A static Go binary has no useful debuginfo.
%global debug_package %{nil}

%description
LSDX is a read-only, fast alternative to ls and lsd. It ships grid, long,
tree, smart, visual, JSON, recursive-find and disk-usage views; built-in and
user YAML themes; Nerd Font icons; read-only Git status markers; a full-screen
explorer; and doctor/config diagnostics. The default view is fast and opt-in
for expensive features, and the binary embeds its built-in themes and
configuration template.

%prep
%autosetup -n %{name}-%{pkgversion}

%build
export CGO_ENABLED=0
export GOTOOLCHAIN=local
go build -trimpath -buildvcs=false \
    -ldflags "-s -w -X %{import_path}/internal/version.Version=%{pkgversion}" \
    -o lsdx ./cmd/lsdx

%check
export CGO_ENABLED=0
export GOTOOLCHAIN=local
go test ./...

%install
install -Dpm0755 lsdx %{buildroot}%{_bindir}/lsdx
install -dpm0755 %{buildroot}%{_docdir}/%{name}
install -pm0644 README.md %{buildroot}%{_docdir}/%{name}/README.md
install -pm0644 docs/CLI_REFERENCE.md %{buildroot}%{_docdir}/%{name}/CLI_REFERENCE.md
install -pm0644 docs/CONFIGURATION.md %{buildroot}%{_docdir}/%{name}/CONFIGURATION.md
install -pm0644 docs/THEMES.md %{buildroot}%{_docdir}/%{name}/THEMES.md
install -Dpm0644 docs/example-theme.yaml %{buildroot}%{_docdir}/%{name}/examples/theme.yaml
install -Dpm0644 man/lsdx.1 %{buildroot}%{_mandir}/man1/lsdx.1

# Shell completions are generated from the built binary.
install -dpm0755 %{buildroot}%{_datadir}/bash-completion/completions
%{buildroot}%{_bindir}/lsdx completion bash > %{buildroot}%{_datadir}/bash-completion/completions/lsdx
install -dpm0755 %{buildroot}%{_datadir}/zsh/site-functions
%{buildroot}%{_bindir}/lsdx completion zsh > %{buildroot}%{_datadir}/zsh/site-functions/_lsdx
install -dpm0755 %{buildroot}%{_datadir}/fish/vendor_completions.d
%{buildroot}%{_bindir}/lsdx completion fish > %{buildroot}%{_datadir}/fish/vendor_completions.d/lsdx.fish
chmod 0644 %{buildroot}%{_datadir}/bash-completion/completions/lsdx \
             %{buildroot}%{_datadir}/zsh/site-functions/_lsdx \
             %{buildroot}%{_datadir}/fish/vendor_completions.d/lsdx.fish

%files
%{_bindir}/lsdx
%{_mandir}/man1/lsdx.1*
%{_datadir}/bash-completion/completions/lsdx
%{_datadir}/zsh/site-functions/_lsdx
%{_datadir}/fish/vendor_completions.d/lsdx.fish
%{_docdir}/%{name}/README.md
%{_docdir}/%{name}/CLI_REFERENCE.md
%{_docdir}/%{name}/CONFIGURATION.md
%{_docdir}/%{name}/THEMES.md
%{_docdir}/%{name}/examples/theme.yaml
%license LICENSE

%changelog
* Thu Dec 10 2026 Devin Atencio <devin@users.noreply.github.com> - 1.5.0-1
- Add `lig-spec` to generate/install lig autocomplete specs.

* Wed Dec 09 2026 Devin Atencio <devin@users.noreply.github.com> - 1.4.1-1
- Give the size column a distinct neutral color and bold weight.

* Wed Dec 09 2026 Devin Atencio <devin@users.noreply.github.com> - 1.4.0-1
- Add `trash --purge` (dry run unless `--yes`); refuse `/` and `$HOME`.
- Brighten no-match, empty-trash and re-run hints.

* Wed Dec 09 2026 Devin Atencio <devin@users.noreply.github.com> - 1.3.2-1
- Add `lsx trash --empty` (dry run by default; `--empty --yes` purges).

* Wed Dec 09 2026 Devin Atencio <devin@users.noreply.github.com> - 1.3.1-1
- Harden trash rollback on ENOSPC; keep stranded files recoverable.

* Wed Dec 09 2026 Devin Atencio <devin@users.noreply.github.com> - 1.3.0-1
- Add `lsdx du`: allocated defaults, complete TOP-LEVEL counts and sizes.
- Add `lsx trash`: dry-run, managed restorable trash, `--list` and `--restore`.
- Brighten and restructure heatmap summaries and file counts.

* Mon Dec 07 2026 Devin Atencio <devin@users.noreply.github.com> - 1.2.1-1
- Color executable names in grid, one-line, visual and tree views.
- Collect mode bits for colored short listings; piped output stays lean.

* Fri Dec 04 2026 Devin Atencio <devin@users.noreply.github.com> - 1.2.0-1
- Add `lsx view` for text, images, PDFs, archives, media and binary files.
- Add embedded syntax highlighting, Markdown/JSON/YAML/TOML/CSV previews.
- Add archive listing, media metadata and PDF page navigation.
- Add explorer open/edit actions, `--print0`, `-x`/`--across` and `-h` compatibility.

* Fri Dec 04 2026 Devin Atencio <devin@users.noreply.github.com> - 1.1.1-1
- Add Sixel image previews for Tabby, foot, Windows Terminal and friends.
- Add preview.pdf manual/auto/off and --pdf-preview.
- Add ls -x style --across grid order.
- Add --exclude as an alias for --ignore.

* Fri Dec 04 2026 Devin Atencio <devin@users.noreply.github.com> - 1.1.0-1
- Preview the first page of PDFs on demand in the explorer.
- Improve image previews: 1024px thumbnails, area-average scaling, HEIC/WebP/TIFF/SVG/RAW fallback.
- Skip cloud-sync directories in every recursive scan.

* Fri Dec 04 2026 Devin Atencio <devin@users.noreply.github.com> - 1.0.3-1
- Find defaults to literal substring matching; add regex mode and -S/-t sorting.
- Add -T as the short flag for --tree.

* Fri Dec 04 2026 Devin Atencio <devin@users.noreply.github.com> - 1.0.2-1
- Make paging opt-in; add listing.pager, LSDX_PAGER and --no-pager.

* Fri Dec 04 2026 Devin Atencio <devin@users.noreply.github.com> - 1.0.1-1
- Keep Nerd Font glyphs printable when paging through less or more.

* Wed Dec 02 2026 Devin Atencio <devin@users.noreply.github.com> - 1.0.0-1
- First stable release.
- Custom YAML themes, shell completions, docs and man page.

* Wed Dec 02 2026 Devin Atencio <devin@users.noreply.github.com> - 0.9.0-1
- Scanner-level filtering, explorer finder workflow, JSON completeness.

* Sun Nov 29 2026 Devin Atencio <devin@users.noreply.github.com> - 0.1.0-1
- Initial package.
