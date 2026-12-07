---
name: changelog
description: Write CHANGELOG.md entries, including Security entries, and release a version. Use when adding a changelog entry or releasing.
---

`CHANGELOG.md` follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). The release workflow publishes each tag's section and fails when it's missing. `TestChangelogReleases` validates version headings.

- Add user-visible changes under `## [Unreleased]` in the same commit. Omit `docs`, `test`, `style`, `chore` and `ci`.
- Sort entries into `Added`, `Changed`, `Deprecated`, `Removed`, `Fixed` and `Security`. A `perf` entry goes under `Changed` and quotes the gain as a number, as `Speed up locale matching by up to 87%`.
- Use imperative entries like commit titles. Name the API with its package, as `locale.Tag.Direction`, so users can tell whether they are affected.
- A CLDR data update goes under `Changed` and names the new CLDR version.
- A breaking change gives the migration steps: `old -> new` for every removed or renamed symbol and what the caller has to do.
- A `Security` entry follows [Security entries](#security-entries).
- To release:
  1. Rename `## [Unreleased]` to `## [X.Y.Z] - YYYY-MM-DD`, open it with a one-line summary and insert an empty `## [Unreleased]` above it.
  2. Point `[Unreleased]` at `https://github.com/romshark/cldr/compare/vX.Y.Z...HEAD` and add `[X.Y.Z]: https://github.com/romshark/cldr/compare/vPREVIOUS...vX.Y.Z` below it. The first release has no previous tag and links to `https://github.com/romshark/cldr/commits/vX.Y.Z`.
  3. Commit as `chore: release vX.Y.Z`, then tag `vX.Y.Z` and push the tag.

# Security entries

A security entry lets users determine exposure and remediation:

- State what an attacker can do with which input: "a long Accept-Language header makes `locale.ParseAcceptLanguage` allocate gigabytes", not "a DoS issue".
- Describe affected applications with terms users can find in their code.
- Give exact affected versions, verified against the release history.
- Give the version to upgrade to. Include a workaround or say there is none.
- Link the GHSA or CVE when one exists.

Leave severity labels, CVSS scores and exploit steps to the advisory.
