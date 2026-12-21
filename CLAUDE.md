# Project Instructions for AI Agents

This file provides instructions and context for AI coding agents working on this project.

<!-- BEGIN BEADS INTEGRATION v:1 profile:minimal hash:1105d646 -->
## Beads Issue Tracker

This project uses **bd (beads)** for issue tracking. Run `bd prime` to see full workflow context and commands.

### Quick Reference

```bash
bd ready              # Find available work
bd show <id>          # View issue details
bd update <id> --claim  # Claim work
bd close <id>         # Complete work
```

### Rules

- Use `bd` for ALL task tracking — do NOT use TodoWrite, TaskCreate, or markdown TODO lists
- Run `bd prime` for detailed command reference and session close protocol
- Use `bd remember` for persistent knowledge — do NOT use MEMORY.md files

**Architecture in one line:** issues live in a local Dolt DB; sync uses `refs/dolt/data` on your git remote; `.beads/issues.jsonl` is a passive export. See https://github.com/gastownhall/beads/blob/main/docs/core-concepts/sync-concepts.md for details and anti-patterns.

## Agent Context Profiles

The managed Beads block is task-tracking guidance, not permission to override repository, user, or orchestrator instructions.

- **Conservative (default)**: Use `bd` for task tracking. Do not run git commits, git pushes, or Dolt remote sync unless explicitly asked. At handoff, report changed files, validation, and suggested next commands.
- **Minimal**: Keep tool instruction files as pointers to `bd prime`; use the same conservative git policy unless active instructions say otherwise.
- **Team-maintainer**: Only when the repository explicitly opts in, agents may close beads, run quality gates, commit, and push as part of session close. A current "do not commit" or "do not push" instruction still wins.

## Session Completion

This protocol applies when ending a Beads implementation workflow. It is subordinate to explicit user, repository, and orchestrator instructions.

1. **File issues for remaining work** - Create beads for anything that needs follow-up
2. **Run quality gates** (if code changed) - Tests, linters, builds
3. **Update issue status** - Close finished work, update in-progress items
4. **Handle git/sync by active profile**:
   ```bash
   # Conservative/minimal/default: report status and proposed commands; wait for approval.
   git status

   # Team-maintainer opt-in only, unless current instructions forbid it:
   git pull --rebase
   git push
   git status
   ```
5. **Hand off** - Summarize changes, validation, issue status, and any blocked sync/commit/push step

**Critical rules:**
- Explicit user or orchestrator instructions override this Beads block.
- Do not commit or push without clear authority from the active profile or the current user request.
- If a required sync or push is blocked, stop and report the exact command and error.
<!-- END BEADS INTEGRATION -->


## Build & Test

```bash
task check          # fmt, vet, golangci-lint, race tests, govulncheck (all must pass)
task test           # go test -race ./...
task test:shuffle   # random order; prints the seed for replay
task build          # bin/gorklet
task smoke          # start the binary, check formats, a preset and traversal
task tools:install  # pinned golangci-lint v2.16.0, needed once for task lint
```

Fuzz targets: `go test -run '^$' -fuzz FuzzParse -fuzztime 30s ./internal/spec`
(also `./internal/origin`, `./internal/sign`, `./internal/config`).

Compatibility against murklet: `go run ./tools/compat -a <murklet url> -b <gorklet url> -q queries.txt`.
Golden rows in `internal/plan/testdata/murklet_golden.tsv` come from `murklet explain`.

Pixel corpus: `go test -run Corpus ./internal/transform` compares decoded pixels of
synthetic sources against `internal/transform/testdata/golden_pixels.txt`. Regenerate
only when output must change on purpose, with `go test -run TestCorpusPixelsMatchGolden ./internal/transform -args -update`,
and say so in the commit. The alpha resize cases were checked against murklet (exact).

## Architecture Overview

See README.md (layout table) and PLAN.md. Request flow: `server` parses the query
(`spec`), `plan` resolves presets and policy with no I/O, `limits` admits the
request, `origin` fetches the source through a bounded reader, `transform`
produces the variant, `cache` stores it under murklet's layout.

## Conventions & Patterns

- Parity first: copy behaviour from murklet's source (`murklet/src`), not from memory; verify with golden tests and the compat harness.
- Match murklet's arithmetic: explicit `float32` where murklet rounds per step, so FMA fusion does not change results.
- No cgo. New dependencies need a reason that the standard library or existing modules do not cover.
- Semantic commits (`feat`, `fix`, `test`, `docs`, `build`, `chore`, `merge`). No tool attribution in commit messages.
- Git flow: `feature/*` from `develop`, `--no-ff` merge, delete the branch; `main` only at release.
- Work is tracked in beads (`bd`), local only; do not push beads data.
- Every deviation from murklet goes in PLAN.md and in the relevant beads issue, with the measured number.
