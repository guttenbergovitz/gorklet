# 0004. Strict TOML configuration; secrets from the environment

## Status

Accepted

## Context

Murklet reads `murklet.toml` with `deny_unknown_fields`, so a typo fails at startup. Secrets (`signing_secret`, `cleanup_token`) can be written in the file, which invites committing them.

## Decision

- Configuration is `gorklet.toml`, decoded with `github.com/pelletier/go-toml/v2` and `DisallowUnknownFields`. Unknown keys are errors that name the key.
- Validation runs at startup (limits positive, log format, preset names and ranges, origin enabled).
- `GORKLET_SIGNING_SECRET` and `GORKLET_CLEANUP_TOKEN` override the file when set. They are the documented way to provide secrets.
- Command-line flags for server settings were removed; `-config` and `-check` remain.

## Consequences

- Config is one source of truth; flags do not shadow it.
- Secrets can stay out of the file, but the file still accepts them, because murklet's configuration shape does too.
