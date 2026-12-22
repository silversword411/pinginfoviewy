# SPDX-License-Identifier: GPL-3.0-or-later

NAME    := pinginfoviewy
APPID   := io.github.silversword411.pinginfoviewy
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo 0.1.0)
# The version is written without the "v" of the git tag.
override VERSION := $(patsubst v%,%,$(VERSION))
PREFIX  ?= /usr/local
DESTDIR ?=
GO      ?= go
# Extra flags for the Go linker, for packagers (e.g. -linkmode=external).
EXTRA_LDFLAGS ?=
# Not called LDFLAGS: makepkg and dpkg-buildflags export a C linker LDFLAGS,
# which must reach cgo as it is.
GO_LDFLAGS := -s -w -X main.version=$(VERSION) $(EXTRA_LDFLAGS)
EXE     :=
# Names of the release files.
OSNAME  := $(shell uname -s | tr A-Z a-z | sed 's/darwin/macos/')
ARCH    := $(shell uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
# Runs the container of the portable Windows build.
CONTAINER ?= $(shell command -v podman >/dev/null 2>&1 && echo podman || echo docker)
WINIMAGE := localhost/$(NAME)-windows-static

# On Windows (MSYS2) build a GUI program, so no console window opens.
ifeq ($(OS),Windows_NT)
EXE     := .exe
GO_LDFLAGS += -H windowsgui
endif

.PHONY: all build test vet smoke install uninstall tarball deb rpm archpkg windows-static clean

all: build

build:
	$(GO) build -trimpath -ldflags "$(GO_LDFLAGS)" -o bin/$(NAME)$(EXE) ./cmd/$(NAME)

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...
	@test -z "$$(gofmt -l .)" || { echo "gofmt needed on:"; gofmt -l .; exit 1; }

# Opens the window without a display, pings loopback and saves a picture.
smoke: build
	QT_QPA_PLATFORM=offscreen bin/$(NAME)$(EXE) --config bin/smoke/test.cfg \
		--resolve-addresses=false --interval 1 --screenshot bin/smoke/window.png 127.0.0.1 127.0.0.1:1
	@test -s bin/smoke/window.png && echo "smoke test passed"

install: build
	install -Dm755 bin/$(NAME) $(DESTDIR)$(PREFIX)/bin/$(NAME)
	install -Dm644 assets/$(NAME).desktop $(DESTDIR)$(PREFIX)/share/applications/$(NAME).desktop
	install -Dm644 assets/$(NAME).svg $(DESTDIR)$(PREFIX)/share/icons/hicolor/scalable/apps/$(NAME).svg
	install -Dm644 assets/$(APPID).metainfo.xml $(DESTDIR)$(PREFIX)/share/metainfo/$(APPID).metainfo.xml
	install -Dm644 docs/$(NAME).1 $(DESTDIR)$(PREFIX)/share/man/man1/$(NAME).1
	install -Dm644 LICENSE $(DESTDIR)$(PREFIX)/share/licenses/$(NAME)/LICENSE
	install -d $(DESTDIR)$(PREFIX)/share/bash-completion/completions \
		$(DESTDIR)$(PREFIX)/share/zsh/site-functions \
		$(DESTDIR)$(PREFIX)/share/fish/vendor_completions.d
	bin/$(NAME) --completion bash > $(DESTDIR)$(PREFIX)/share/bash-completion/completions/$(NAME)
	bin/$(NAME) --completion zsh > $(DESTDIR)$(PREFIX)/share/zsh/site-functions/_$(NAME)
	bin/$(NAME) --completion fish > $(DESTDIR)$(PREFIX)/share/fish/vendor_completions.d/$(NAME).fish

uninstall:
	rm -f $(DESTDIR)$(PREFIX)/bin/$(NAME) \
		$(DESTDIR)$(PREFIX)/share/applications/$(NAME).desktop \
		$(DESTDIR)$(PREFIX)/share/icons/hicolor/scalable/apps/$(NAME).svg \
		$(DESTDIR)$(PREFIX)/share/metainfo/$(APPID).metainfo.xml \
		$(DESTDIR)$(PREFIX)/share/man/man1/$(NAME).1 \
		$(DESTDIR)$(PREFIX)/share/licenses/$(NAME)/LICENSE \
		$(DESTDIR)$(PREFIX)/share/bash-completion/completions/$(NAME) \
		$(DESTDIR)$(PREFIX)/share/zsh/site-functions/_$(NAME) \
		$(DESTDIR)$(PREFIX)/share/fish/vendor_completions.d/$(NAME).fish

# Builds dist/pinginfoviewy-<version>-<system>-<arch>.tar.gz: the program
# as built here, to run from any directory. It needs Qt 6 on the machine.
tarball: build
	rm -rf dist/$(NAME)-$(VERSION)-$(OSNAME)-$(ARCH)
	mkdir -p dist/$(NAME)-$(VERSION)-$(OSNAME)-$(ARCH)
	cp bin/$(NAME) LICENSE README.md docs/$(NAME).1 dist/$(NAME)-$(VERSION)-$(OSNAME)-$(ARCH)/
ifeq ($(OSNAME),linux)
	cp assets/$(NAME).desktop assets/$(NAME).svg dist/$(NAME)-$(VERSION)-$(OSNAME)-$(ARCH)/
endif
	tar -C dist -czf dist/$(NAME)-$(VERSION)-$(OSNAME)-$(ARCH).tar.gz $(NAME)-$(VERSION)-$(OSNAME)-$(ARCH)
	rm -rf dist/$(NAME)-$(VERSION)-$(OSNAME)-$(ARCH)

# Builds dist/pinginfoviewy_<version>_<distro>_<arch>.deb. Run it on the
# Debian or Ubuntu release the package is for: the Qt packages it depends
# on are worked out from the libraries the program was linked against.
deb: build
	rm -rf dist/deb dist/shlibdeps
	$(MAKE) install DESTDIR=dist/deb PREFIX=/usr VERSION=$(VERSION)
	rm -rf dist/deb/usr/share/licenses
	install -Dm644 packaging/deb/copyright dist/deb/usr/share/doc/$(NAME)/copyright
	gzip -9n dist/deb/usr/share/man/man1/$(NAME).1
	gzip -9nc CHANGELOG.md > dist/deb/usr/share/doc/$(NAME)/changelog.gz
	mkdir -p dist/deb/DEBIAN dist/shlibdeps/debian
	touch dist/shlibdeps/debian/control
	set -e; \
	version='$(VERSION)'; \
	case "$$version" in [0-9]*) ;; *) version="0~$$version" ;; esac; \
	arch=$$(dpkg --print-architecture); \
	distro=$$(. /etc/os-release && echo "$$ID$$VERSION_ID"); \
	depends=$$(cd dist/shlibdeps && dpkg-shlibdeps -O ../deb/usr/bin/$(NAME) | sed 's/^shlibs:Depends=//'); \
	size=$$(du -sk --exclude=DEBIAN dist/deb | cut -f1); \
	sed -e "s/@VERSION@/$$version/" -e "s/@ARCH@/$$arch/" -e "s/@SIZE@/$$size/" \
		-e "s/@DEPENDS@/$$depends/" packaging/deb/control.in > dist/deb/DEBIAN/control; \
	dpkg-deb --build --root-owner-group dist/deb "dist/$(NAME)_$${version}_$${distro}_$${arch}.deb"
	rm -rf dist/deb dist/shlibdeps

# Builds dist/pinginfoviewy-<version>-1.<distro>.<arch>.rpm, for example
# pinginfoviewy-1.2.3-1.fc45.x86_64.rpm. Run it on the Fedora release the
# package is for: rpmbuild works out the Qt packages it depends on from the
# libraries the program was linked against. Inside the package a "-" of the
# version becomes "~" (1.2.3-rc1 is 1.2.3~rc1), which rpm sorts before 1.2.3.
rpm: build
	rm -rf dist/rpm
	$(MAKE) install DESTDIR=dist/rpm/root PREFIX=/usr VERSION=$(VERSION)
	set -e; \
	version=$$(echo '$(VERSION)' | tr - '~'); \
	case "$$version" in [0-9]*) ;; *) version="0~$$version" ;; esac; \
	rpmbuild -bb --quiet \
		--define "_topdir $(CURDIR)/dist/rpm/build" \
		--define "_rpmdir $(CURDIR)/dist" \
		--define "_rpmfilename $(NAME)-$(VERSION)-%%{RELEASE}.%%{ARCH}.rpm" \
		--define "pkg_version $$version" \
		--define "stagedir $(CURDIR)/dist/rpm/root" \
		packaging/rpm/$(NAME).spec
	rm -rf dist/rpm

# Builds dist/pinginfoviewy-<version>-1-<arch>.pkg.tar.zst on Arch Linux,
# for example pinginfoviewy-1.2.3-1-x86_64.pkg.tar.zst, with makepkg and the
# PKGBUILD of the AUR package, from this source tree in place of the tag's
# download. makepkg refuses to run as root. Inside the package a "-" of the
# version becomes "_" (1.2.3-rc1 is 1.2.3_rc1), as pacman allows no "-" there.
archpkg:
	rm -rf dist/arch
	mkdir -p dist/arch
	set -e; \
	pkgver=$$(echo '$(VERSION)' | tr - _); \
	sed "s/^pkgver=.*/pkgver=$$pkgver/" packaging/aur/PKGBUILD > dist/arch/PKGBUILD; \
	tar --exclude=./.git --exclude=./bin --exclude=./dist \
		--transform "s,^\.,$(NAME)-$$pkgver," -czf "dist/arch/$(NAME)-$$pkgver.tar.gz" .; \
	cd dist/arch; \
	PKGDEST="$$PWD" makepkg --force --skipchecksums; \
	mv "$(NAME)-$$pkgver-1-$$(uname -m).pkg.tar.zst" "../$(NAME)-$(VERSION)-1-$$(uname -m).pkg.tar.zst"
	rm -rf dist/arch

# Builds dist/pinginfoviewy-<version>-windows-amd64.zip: one portable
# pinginfoviewy.exe with Qt linked in. Cross-compiled in a container, so it
# runs on Linux with podman or docker; see packaging/windows.
windows-static:
	$(CONTAINER) build -t $(WINIMAGE) packaging/windows
	$(CONTAINER) run --rm -v "$(CURDIR)":/src -e VERSION=$(VERSION) $(WINIMAGE) packaging/windows/build.sh

clean:
	rm -rf bin dist
