# To do

Work that is planned and not started.

## Packaging

- **AUR package.** Pending an AUR account. `packaging/aur/PKGBUILD` is
  ready and CI builds the Arch package from it. What is left: create the
  account, publish the package as in "Update the AUR package" of
  `docs/RELEASING.md`, then add `yay -S pinginfoviewy` to the Arch rows of
  `README.md` and `packaging/release-notes-footer.md` and take "pending"
  off that section.
- **Ubuntu, Debian and Fedora package repositories.** Pending accounts
  (Launchpad for an Ubuntu PPA, Fedora for a Copr project; Debian has no
  hosted equivalent, so its repository needs a host of its own or a
  sponsor for the Debian archive). Until then the release carries the
  `.deb` and `.rpm` files and users install a newer one by hand. What is
  left once an account exists: publish the package there with each
  release, describe it in `docs/RELEASING.md`, and add the
  `apt install pinginfoviewy` or `dnf install pinginfoviewy` way to that
  system's row in `README.md` and `packaging/release-notes-footer.md`.
  Keep the repositories out of both files until they work.
- **Nix.** A `flake.nix` that builds the program (Go with cgo, Qt 6 Widgets
  and Multimedia, wrapped with `wrapQtAppsHook`), so NixOS users can run
  `nix run github:silversword411/pinginfoviewy`. It needs a CI job that
  runs `nix build` on every push, because no maintainer uses NixOS and a
  broken flake would otherwise go unnoticed, and a row in the install
  tables of `README.md` and `packaging/release-notes-footer.md`.
