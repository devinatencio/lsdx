BINARY := lsdx
GO      ?= go
VERSION_TAG := $(shell git describe --tags --exact-match 2>/dev/null)
VERSION ?= $(if $(VERSION_TAG),$(patsubst v%,%,$(VERSION_TAG)),1.5.0)
PKG_VERSION ?= 1.5.0
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
MODULE  := github.com/devinatencio/lsdx
LDFLAGS := -s -w \
	-X $(MODULE)/internal/version.Version=$(VERSION) \
	-X $(MODULE)/internal/version.Commit=$(COMMIT) \
	-X $(MODULE)/internal/version.Date=$(DATE)

.PHONY: build install test test-race bench lint fmt fmt-check clean dist package-rpm package-deb \
	package-binary package-completions nfpm-config package-nfpm package-deb-nfpm package-rpm-nfpm \
	package-nfpm-all lig-specs

RPMBUILD ?= rpmbuild

NFPMPKG   ?= nfpm
PKG_ARCH  ?= amd64

RPM_DEFINES := \
	--define "_sourcedir $(CURDIR)/dist" \
	--define "_srcrpmdir $(CURDIR)/dist" \
	--define "_rpmdir $(CURDIR)/dist" \
	--define "_builddir $(CURDIR)/dist/build" \
	--define "_buildrootdir $(CURDIR)/dist/buildroot" \
	--define "pkgversion $(PKG_VERSION)"

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/lsdx

# Write lig/fig user specs for lsdx and the common lsx alias.
lig-specs: build
	./bin/$(BINARY) lig-spec --install --name lsdx --name lsx

install:
	CGO_ENABLED=0 $(GO) install -trimpath -ldflags "$(LDFLAGS)" ./cmd/lsdx

test:
	$(GO) test ./...

test-race:
	$(GO) test -race ./...

bench:
	$(GO) test -run '^$$' -bench . -benchmem ./internal/...

fmt:
	gofmt -w cmd internal pkg tests

fmt-check:
	@test -z "$$(gofmt -l cmd internal pkg tests)" || { gofmt -l cmd internal pkg tests; exit 1; }

lint: fmt-check
	$(GO) vet ./...

dist:
	mkdir -p dist
	git archive --prefix=$(BINARY)-$(PKG_VERSION)/ -o dist/$(BINARY)-$(PKG_VERSION).tar.gz HEAD

package-rpm: dist
	rm -rf dist/build dist/buildroot
	$(RPMBUILD) -ba packaging/rpm/lsdx.spec $(RPM_DEFINES)

package-deb:
	dpkg-buildpackage -us -uc -b

# ── Local .deb/.rpm via nfpm (cross-buildable anywhere) ──────────────
# nfpm is a single Go binary: https://nfpm.goreleaser.com
package-binary:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=$(PKG_ARCH) $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o dist/lsdx ./cmd/lsdx

package-completions:
	mkdir -p dist/completions
	$(GO) run ./cmd/lsdx completion bash > dist/completions/lsdx.bash
	$(GO) run ./cmd/lsdx completion zsh > dist/completions/_lsdx
	$(GO) run ./cmd/lsdx completion fish > dist/completions/lsdx.fish

nfpm-config: package-binary package-completions
	@command -v $(NFPMPKG) >/dev/null 2>&1 || { echo "nfpm is required: https://nfpm.goreleaser.com"; exit 1; }
	@sed -e 's/^arch: .*/arch: $(PKG_ARCH)/' -e 's/^version: .*/version: $(VERSION)/' packaging/nfpm.yaml > dist/nfpm.yaml

package-deb-nfpm: nfpm-config
	$(NFPMPKG) package --config dist/nfpm.yaml --packager deb --target dist

package-rpm-nfpm: nfpm-config
	$(NFPMPKG) package --config dist/nfpm.yaml --packager rpm --target dist

package-nfpm: package-deb-nfpm package-rpm-nfpm

package-nfpm-all:
	$(MAKE) package-nfpm PKG_ARCH=amd64
	$(MAKE) package-nfpm PKG_ARCH=arm64

clean:
	rm -rf bin dist
