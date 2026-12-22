# Releasing PingInfoViewY

For maintainers. A release is made by pushing a version tag: GitHub Actions
then tests and builds the program for every system, writes the release
notes and publishes the release. Nothing is done by hand afterwards until
the AUR package exists (see [below](#5-update-the-aur-package-pending)).

## Summary

```sh
# 1. changelog: rename [Unreleased] to the version, commit, push
# 2. tag and push
git tag -a v1.2.3 -m "PingInfoViewY 1.2.3"
git push origin v1.2.3
# 3. wait for the Release workflow, check the release page
```

## Version numbers

The project uses [Semantic Versioning](https://semver.org/). The tag is the
version with a `v` in front (`v1.2.3`); everywhere else the version is
written without it (`1.2.3`). The Makefile drops the `v` and passes the
version to the program, which prints it with `pinginfoviewy --version`.

A tag with a `-` in it, such as `v1.2.3-rc1`, is published as a
**pre-release**. Use one to try the release workflow without announcing a
release.

## 1. Before tagging

1. `main` is green in CI, and `make vet test smoke` pass locally.
2. In `CHANGELOG.md`, rename `## [Unreleased]` to `## [1.2.3] - YYYY-MM-DD`
   and add a new, empty `## [Unreleased]` above it. The text of that section
   becomes the first part of the release notes, so read it once as a user
   would. The release fails if the section is missing.
3. If options were added or changed, `docs/pinginfoviewy.1` matches
   `pinginfoviewy --help`.
4. Commit (`Release 1.2.3`) and push to `main`.

To see the release notes before tagging:

```sh
packaging/release-notes.sh v1.2.3
```

## 2. Tag

```sh
git tag -a v1.2.3 -m "PingInfoViewY 1.2.3"
git push origin v1.2.3
```

## 3. What the release workflow does

`.github/workflows/release.yml` runs on the tag, in two stages.

**Build.** It calls `.github/workflows/ci.yml`, the same jobs that run on
every push, with the version of the tag. A failing test or build on any
system stops the release before anything is published.

| Job | Runs on | Produces |
| --- | --- | --- |
| `linux` | Ubuntu 24.04 | `pinginfoviewy_<ver>_ubuntu24.04_amd64.deb`, `pinginfoviewy-<ver>-linux-amd64.tar.gz` |
| `debian` | Debian 13 container | `pinginfoviewy_<ver>_debian13_amd64.deb` |
| `fedora` | Fedora 45 container | `pinginfoviewy-<ver>-1.fc45.x86_64.rpm` |
| `arch` | Arch Linux container | `pinginfoviewy-<ver>-1-x86_64.pkg.tar.zst` |
| `macos` | macOS, Apple silicon and Intel | `pinginfoviewy-<ver>-macos-arm64.tar.gz`, `pinginfoviewy-<ver>-macos-amd64.tar.gz` |
| `windows` | Windows, MSYS2 | nothing; runs the tests and the smoke test on Windows |
| `windows-portable` | Ubuntu 24.04 | `pinginfoviewy-<ver>-windows-amd64.zip` |
| `windows-portable-test` | Windows | nothing; unzips the download on a machine without Qt and runs it |

Each `.deb` and the `.rpm` is installed in its job and the program started,
so a package that cannot be installed stops the release.

**Publish.** The `publish` job collects the files, writes `SHA256SUMS`,
signs it as `SHA256SUMS.asc` if the release key is set up (see
[Signing the checksums](#signing-the-checksums)) and creates the GitHub
release. The notes have three parts, and a signed release adds how to check
the signature:

1. the version's section of `CHANGELOG.md`;
2. the "Downloads" table from `packaging/release-notes-footer.md`, which says
   which file is for which system;
3. GitHub's own list of merged pull requests and new contributors since the
   previous release.

Watch it under **Actions > Release**, or with `gh run watch`.

### If the workflow fails

- **A job failed for a passing reason** (a download timed out): open the run
  and choose **Re-run failed jobs**. Nothing is published until every build
  job has passed.
- **The release needs a change in the code or the workflow**: fix it on
  `main`, then release a new patch version. Do not move a tag that has been
  pushed: people and the AUR package may already refer to it.
- **Only a pre-release tag was affected**: delete the pre-release and its
  tag (`gh release delete v1.2.3-rc1 --cleanup-tag`) and try again with
  `-rc2`.

## 4. Check the release

On the release page there are nine files: two `.deb`, one `.rpm`, one
`.pkg.tar.zst`, three `.tar.gz`, one `.zip` and `SHA256SUMS`, plus `SHA256SUMS.asc` when the
release is signed. Then try at least the ones you can:

```sh
sudo apt install ./pinginfoviewy_1.2.3_ubuntu24.04_amd64.deb
pinginfoviewy --version        # pinginfoviewy 1.2.3
```

On Windows, unzip `pinginfoviewy-1.2.3-windows-amd64.zip` into an empty
folder and start `pinginfoviewy.exe`. The zip holds that file and the
licence, nothing else.

## 5. Update the AUR package (pending)

> **Pending.** There is no AUR package yet: the project has no AUR account.
> Until there is one, skip this section, and keep the AUR out of the README
> and `packaging/release-notes-footer.md`. Arch users install the
> `.pkg.tar.zst` of the release. See [TODO.md](../TODO.md).

The release carries a ready-built Arch package, made by `make archpkg` from
the same PKGBUILD. The AUR package is separate: it is built by its users
from the source of the tag, so it is updated after the release exists. `packaging/aur/PKGBUILD` is the reference
copy; the published one is in the AUR's own git repository.

One-time setup:

1. Create an account on <https://aur.archlinux.org> and add your SSH public
   key to it.
2. Clone the package repository next to this one. For the very first
   release the clone is empty, which is how a new AUR package starts:

   ```sh
   git clone ssh://aur@aur.archlinux.org/pinginfoviewy.git aur-pinginfoviewy
   ```

3. `sudo pacman -S pacman-contrib namcap` for `updpkgsums` and `namcap`.

For every release:

```sh
cd packaging/aur
# set pkgver=1.2.3 and pkgrel=1 in PKGBUILD
updpkgsums                     # downloads the tag's source, fills in sha256sums
makepkg -f                     # builds and runs the tests
namcap PKGBUILD pinginfoviewy-1.2.3-1-x86_64.pkg.tar.zst
makepkg --printsrcinfo > .SRCINFO

cp PKGBUILD .SRCINFO ../../../aur-pinginfoviewy/
cd ../../../aur-pinginfoviewy
git add PKGBUILD .SRCINFO
git commit -m "pinginfoviewy 1.2.3"
git push
```

Then commit the changed `packaging/aur/PKGBUILD` here too. `.SRCINFO`, the
downloaded source and the built packages in `packaging/aur` are ignored by
git.

### Rules

These keep AUR helpers, which cache what they download by file name, from
building something other than what was released.

- **A new program is a new `pkgver`.** Raise `pkgrel` alone only when the
  packaging changed (a dependency, a build flag) and the source did not.
- **A published tag and its release files never change.** A moved tag or a
  replaced file keeps its name, so helpers reuse their cached copy and the
  checksum fails for some users and not for others. Release a new patch
  version instead.
- **`.SRCINFO` is regenerated with every push.** The AUR website and the
  helpers read it, not the `PKGBUILD`.
- **Pre-releases stay out of the AUR package.** `pkgver` cannot contain a
  `-`, and `yay -S pinginfoviewy` should give the latest stable version. If
  testers ever need one, make it a package of its own
  (`pinginfoviewy-rc`, with `pkgver=1.2.3rc1` and `conflicts` and `provides`
  set to `pinginfoviewy`).
- **Checksums of release files come from the release's `SHA256SUMS`, by
  file name.** This matters once the package downloads release files (a
  `pinginfoviewy-bin` package) or has a source per architecture:
  `updpkgsums` hashes the files it finds on disk, and when two
  architectures save their download under one local name it fills in the
  sum of the first for both. Check `SHA256SUMS.asc` first when the release
  is signed. Today's package has one source, the tag's tarball, for which
  `updpkgsums` is right.

## Signing the checksums

A release is signed when the repository has a release key. Until it has
one, the `Sign the checksums` step prints a warning and the release is
published with `SHA256SUMS` only.

One-time setup:

```sh
# 1. a key that only signs; choose a passphrase when asked
gpg --quick-generate-key "PingInfoViewY releases <silversword411@users.noreply.github.com>" ed25519 sign never
gpg --list-keys --with-fingerprint "PingInfoViewY releases"    # note the fingerprint

# 2. the public half goes into the repository
gpg --armor --export <fingerprint> > packaging/release-key.asc
git add packaging/release-key.asc && git commit -m "Add the release key" && git push

# 3. the private half and the passphrase become repository secrets
gpg --armor --export-secret-keys <fingerprint> | gh secret set GPG_PRIVATE_KEY
gh secret set GPG_PASSPHRASE          # type the passphrase when asked
```

Keep a copy of the private key somewhere that is not GitHub. If it is
lost, make a new key and replace `packaging/release-key.asc`; older
releases stay checkable with the old public key from the git history.

`packaging/sign-checksums.sh` does the signing. It checks the signature
against `packaging/release-key.asc` and stops the release if they do not
match, so the key in the secrets and the key users import cannot drift
apart. It then adds a "Checking a download" section to the release notes
with the fingerprint and the commands. Try the setup with a pre-release tag.

Only `SHA256SUMS` is signed: it vouches for every file listed in it. The
tag's source tarball, which the AUR package builds from, is not in it.

## How the downloads are built

All of them can be built by hand, which is the way to try a packaging change
before tagging.

| Command | Where | Result in `dist/` |
| --- | --- | --- |
| `make tarball` | Linux, macOS | `pinginfoviewy-<ver>-<system>-<arch>.tar.gz` |
| `make deb` | Debian, Ubuntu | `pinginfoviewy_<ver>_<distro>_<arch>.deb` |
| `make rpm` | Fedora | `pinginfoviewy-<ver>-1.<distro>.<arch>.rpm` |
| `make archpkg` | Arch Linux, not as root | `pinginfoviewy-<ver>-1-<arch>.pkg.tar.zst` |
| `make windows-static` | Linux with podman or docker | `pinginfoviewy-<ver>-windows-amd64.zip` |

Pass the version when there is no tag to take it from: `make deb VERSION=1.2.3`.

**The `.deb`** depends on the Qt packages of the release it was built on;
the names differ between releases (`libqt6widgets6` on Debian 13,
`libqt6widgets6t64` on Ubuntu 24.04). That is why there is one package per
distribution, built on that distribution. To support another release, add a
job like `debian` to `ci.yml` with its container image, and a row to
`packaging/release-notes-footer.md`.

**The `.rpm`** is built the same way, on the Fedora release it is for:
`packaging/rpm/pinginfoviewy.spec` packages the files of `make install`,
and `rpmbuild` works out the Qt libraries it depends on. The package
requires the Qt version it was built with or newer, so it is for that
Fedora release. In the file name `1` is the package release and `fc45` the
Fedora release. Inside the package a `-` in the version is written `~`
(`1.2.3~rc1`), because rpm does not allow `-` there; the file name keeps
the version of the tag. To support another Fedora release, add a job like
`fedora` to `ci.yml` with its container image, and a row to
`packaging/release-notes-footer.md`. When Fedora 46 replaces 45, change the
image and the `fc45` in the README and the footer.

**The portable Windows program** is cross-compiled on Linux inside the
container image of `packaging/windows/Dockerfile`: Go, MinGW-w64 and a
static build of Qt 6.5.3. `packaging/windows/build.sh` links Qt and its
plugins (window system, Windows style, audio) into the program, adds the
icon and version details, and fails if the result would need any DLL that
is not part of Windows. To move to a newer Qt, change the archive name and
checksum in the Dockerfile, and run `make windows-static`.

Linking Qt statically is allowed because the program is under the GPL and
its source is public; the zip carries the licence text.

## What is not automated

- Code signing. The Windows and macOS programs are unsigned, and the
  release notes say how to get past the warnings.
- A macOS `.app` bundle; arm64 builds for Linux and Windows.
- An apt or dnf repository (pending: the accounts for an Ubuntu PPA and a
  Fedora Copr project are not set up yet, see [TODO.md](../TODO.md)). Users
  install a newer `.deb` or `.rpm` by hand.
- Other packages that are planned are listed in [TODO.md](../TODO.md).
