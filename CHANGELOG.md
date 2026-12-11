# Changelog

Notable changes to CraftOps. Older releases are available on the
[GitHub releases page](https://github.com/dacrab/craftops/releases).

## v2.8.4 - 2026-12-11

A maintenance release that modernizes the codebase internally and
tightens a few behaviors. No configuration changes are required —
thanks to everyone who reviewed, tested, and contributed along the way.

### Improved

- Reworked the CLI wiring: commands now build their app lazily, so
  `craftops --help`, `craftops --version`, and a bare `craftops` no
  longer load the config or create log directories.
- Split the CLI commands, Modrinth client, terminal tables, and
  config validation into per-feature files, and removed dead code,
  duplicated logic, global command singletons, and other leftovers.
- Replaced the `fatih/color` dependency with inline ANSI styles
  (still honoring `NO_COLOR`), shrinking the dependency graph.
- Health checks now skip the Modrinth API request when no mod sources
  are configured, and mod download retries reuse the connection
  instead of reopening TLS sessions.
- Terminal tables measure each cell once instead of rescanning them
  when padding.

### Fixed

- GNU screen sessions whose names contain dots (e.g. `my.minecraft`)
  are now detected correctly.
- Modrinth project URLs are parsed with `net/url`, and empty mod
  sources are rejected with a clear error.
- Server startup now reports filesystem errors other than "not found"
  instead of launching anyway.
- CI lint configuration migrated to the golangci-lint v2 schema
  (`linters.default`, dropped removed keys), and `govulncheck` now
  runs via the `go.mod` tool directive.

### Security

- Updated Go to 1.27.5, fixing four standard-library vulnerabilities
  in `net/http` and `encoding/json` (GO-2026-7038, GO-2026-7049,
  GO-2026-7051, GO-2026-7052).

## v2.8.3 - 2026-10-27

A small maintenance release with packaging and reliability improvements.

### Added

- Prebuilt Docker images are now published to the GitHub Container Registry.

### Fixed

- Config files are now saved atomically, so an interrupted write cannot leave
  a damaged file.
- Local builds now show the correct version without a duplicated `v` prefix.

### Improved

- Removed duplicated build information and unused internal code.

## v2.8.2 - 2026-10-27

A maintenance release focused on reliability, security, and clearer
documentation. No configuration changes are required.

### Fixed

- Restart warnings now appear at the intended times.
- Mod downloads retry correctly and clean up temporary files.
- Server start and status checks are more dependable.
- Backups handle their file paths consistently.
- Terminal output stays aligned with long or non-English titles.
- File sizes are displayed the same way across commands.
- Config files with unknown settings now fail with a clear error instead of
  being silently accepted.
- The installer now gives a helpful message when GitHub cannot be reached.

### Security

- Mod downloads now accept only safe filenames from trusted HTTPS sources.
- The build now includes the latest Go standard-library security fixes.

### Improved

- Config files are saved safely, so an interrupted write cannot leave a
  damaged file.
- Docker, README, and configuration docs now match the actual defaults.
- Go patch releases are updated automatically.
