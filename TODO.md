# To do

Work that is planned and not started.

## Packaging

- **Nix.** A `flake.nix` that builds the program (Go with cgo, Qt 6 Widgets
  and Multimedia, wrapped with `wrapQtAppsHook`), so NixOS users can run
  `nix run github:silversword411/pinginfoviewy`. It needs a CI job that
  runs `nix build` on every push, because no maintainer uses NixOS and a
  broken flake would otherwise go unnoticed, and a row in the install
  tables of `README.md` and `packaging/release-notes-footer.md`.
