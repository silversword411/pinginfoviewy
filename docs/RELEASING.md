# Releasing PingInfoViewY

For maintainers. A release is made by pushing a version tag: GitHub Actions
then tests and builds the program for every system, writes the release
notes and publishes the release. The only manual part afterwards is the AUR
package.

## Summary

```sh
# 1. changelog: rename [Unreleased] to the version, commit, push
# 2. tag and push
git tag -a v1.2.3 -m "PingInfoViewY 1.2.3"
git push origin v1.2.3
# 3. wait for the Release workflow, check the release page
# 4. update the AUR package (see below)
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
| `macos` | macOS, Apple silicon | `pinginfoviewy-<ver>-macos-arm64.tar.gz` |
| `windows` | Windows, MSYS2 | nothing; runs the tests and the smoke test on Windows |
| `windows-portable` | Ubuntu 24.04 | `pinginfoviewy-<ver>-windows-amd64.zip` |
| `windows-portable-test` | Windows | nothing; unzips the download on a machine without Qt and runs it |

Each `.deb` is installed in its job and the program started, so a package
that cannot be installed stops the release.

**Publish.** The `publish` job collects the files, writes `SHA256SUMS` and
creates the GitHub release. The notes have three parts:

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

On the release page there are six files: two `.deb`, two `.tar.gz`, one
`.zip` and `SHA256SUMS`. Then try at least the ones you can:

```sh
sudo apt install ./pinginfoviewy_1.2.3_ubuntu24.04_amd64.deb
pinginfoviewy --version        # pinginfoviewy 1.2.3
```

On Windows, unzip `pinginfoviewy-1.2.3-windows-amd64.zip` into an empty
folder and start `pinginfoviewy.exe`. The zip holds that file and the
licence, nothing else.

## 5. Update the AUR package

The Arch package is built by its users from the source of the tag, so it is
updated after the release exists. `packaging/aur/PKGBUILD` is the reference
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

If only the packaging changes (a dependency, a build flag), keep `pkgver`
and raise `pkgrel` instead.

## How the downloads are built

All of them can be built by hand, which is the way to try a packaging change
before tagging.

| Command | Where | Result in `dist/` |
| --- | --- | --- |
| `make tarball` | Linux, macOS | `pinginfoviewy-<ver>-<system>-<arch>.tar.gz` |
| `make deb` | Debian, Ubuntu | `pinginfoviewy_<ver>_<distro>_<arch>.deb` |
| `make windows-static` | Linux with podman or docker | `pinginfoviewy-<ver>-windows-amd64.zip` |

Pass the version when there is no tag to take it from: `make deb VERSION=1.2.3`.

**The `.deb`** depends on the Qt packages of the release it was built on;
the names differ between releases (`libqt6widgets6` on Debian 13,
`libqt6widgets6t64` on Ubuntu 24.04). That is why there is one package per
distribution, built on that distribution. To support another release, add a
job like `debian` to `ci.yml` with its container image, and a row to
`packaging/release-notes-footer.md`.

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
- A macOS `.app` bundle and Intel build; arm64 builds for Linux and Windows.
- An apt repository. Users install a newer `.deb` by hand.
