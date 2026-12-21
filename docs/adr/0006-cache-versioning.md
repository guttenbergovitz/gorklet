# 0006. Cache identity and implementation versioning

## Status

Proposed

## Context

The cache key is derived from the canonical transform, not from the code that produced the bytes. When an implementation changes how it renders a canonical transform (for example resampling or alpha handling), an existing entry is still served under the same key. This happened during development: a JPEG cached before a fix was returned after it.

Murklet has `CANONICAL_SPEC_VERSION` (currently `v1`) in the canonical form, but it changes only when the canonical form changes, not when the rendering changes.

## Decision

Not yet decided. Options:

1. Add an implementation version to the canonical form, bumped on any rendering change. Breaks key compatibility with murklet unless murklet makes the same bump.
2. Keep keys as they are and clear the cache on upgrade (documented in the release notes).
3. Store the implementation version next to each entry and treat mismatches as misses. Keeps keys compatible; needs a sidecar or a header in the file.

## Consequences

Until this is decided, rendering changes require a manual cache cleanup. The issue is tracked in beads.
