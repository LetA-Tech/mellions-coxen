# Changelog

All notable Mellions Engineer changes intended for public users are recorded here.

## Unreleased

- Closing keywords and message times warn instead of refusing. `pr-body-check` names a keyword that would close an issue in a pull request into the default branch, a merge message or a commit message, says nothing about a pull request into any other branch, and stops no call it can read. `clock-check` gives the right time for a `SendMessage` stamped ahead of the clock and stops none. Under Antigravity, whose hooks carry no context beside a call, both are silent.
- The credential-read safeguard also refuses to print a file in a deployed secrets folder, such as `/run/secrets/db_password`, and an old version of a credential file from git, such as `git show HEAD:.env`. Capturing either into a variable, reading metadata, and a branch, a search pattern, or a container's mount where nothing it runs is known to print, stay allowed.
- A finished assignment leaves the disk: `assign close`, `assign abandon` and `assign sweep -apply` delete its folder, record and scratch included, unless a pull request is not merged or deleting it would lose work or break a checkout or process, in which case they print why. No branch is deleted.
- Added the `mellions-release-center` Skill: after a release event, a session finds the estate's own release-center procedure and follows it.
- The credential-read safeguard can admit one reviewed Bash command by the sha256 of its exact bytes, against an expiring table compiled into the binary. A denied Bash command's reason now ends with its sha256, and an admission adds an audit line and never grants permission.
- `mellions run start` and `run resume` wait up to 5 seconds for an ended run to release its worktree, and Ctrl-C ends the wait. A refusal names the run holding the worktree when the lock records one. `run status` reports an ended run whose worktree is still held.

## 0.1.0 — 2026-09-03

### First public release

- Repositioned Mellions Engineer around engineering responsibility, reliability, falsifiable completion, and long-running agent work.
- Added a fast-scan evidence section to the README.
- Added [`docs/benchmarks.md`](docs/benchmarks.md) with public methodology, feature-level evidence, limitations, and benchmark-reproduction guidance.
- Added [`docs/integrations.md`](docs/integrations.md) with an explicit Claude Code / Codex integration matrix and truthful future-runtime boundaries.
- Added LetA Tech branding to the repository landing page.
- Rewrote contribution guidance for sustained production use and evidence-backed community development.
- Added a complete fork/branch/pull-request contribution workflow targeting `dev`.
- Added GitHub issue forms and an evidence-focused pull-request template.
- Established `make check` as the pull-request verification contract. Hosted CI
  is currently disabled; authors and maintainers run the gate locally against
  the reviewed commit and merge result.
- Adopted the **Apache License, Version 2.0**, with LetA Tech Ltd. attribution and `leta@letatech.ca` as the project contact.
- Published the source at [`LetA-Tech/mellions-coxen`](https://github.com/LetA-Tech/mellions-coxen) with a clean public history and protected `dev` and `main` branches.

### Engineering behavior

Current public capabilities include:

- durable engineering identity and responsibility;
- program and partnership context;
- autonomous engineering-state survey and work selection;
- responsibility continuity across sessions;
- engineering falsification and adversarial verification methods;
- intelligent escalation inside delegated boundaries;
- parallel-engineer awareness and claims;
- attended and unattended operation;
- evidence-backed learning and self-evolution;
- Claude Code and Codex plugin integrations.

### Distribution and verification

- Added reproducible release archives for macOS and Linux on `amd64` and `arm64`, with SHA-256 checksums.
- Verified the complete local gate, public-document links, privacy controls, release archive contents, and installation from a fresh public clone.
- Kept public release notes focused on product behavior without exposing private project history, internal issue identifiers, infrastructure, or estate-specific production records.

Codex users must review and trust Mellions hooks in `/hooks`; see [`docs/integrations.md`](docs/integrations.md) for the current runtime support boundaries.
