# 0006. Cache identity and implementation versioning

## Status

Accepted

## Context

The cache key is derived from the canonical transform, not from the code that produced the bytes. When an implementation changes how it renders a canonical transform (for example resampling or alpha handling), an existing entry is still served under the same key. This happened during development: a JPEG cached before a fix was returned after it.

Murklet has `CANONICAL_SPEC_VERSION` (currently `v1`) in the canonical form, but it changes only when the canonical form changes, not when the rendering changes.

ADR 0003 requires that gorklet and murklet derive identical cache keys. Adding an implementation version to the key would break that.

## Decision

- Keys and on-disk layout stay exactly as murklet defines them.
- `internal/cache.RenderVersion` is a constant. Bump it whenever bytes or pixels change for an unchanged key.
- The cache root holds a marker file `.gorklet-render` with that version. At startup, if the marker is missing or differs, every variant is removed and the marker is rewritten. The number of removed files is logged.
- A cache root must not be shared with murklet, because a root without the marker is cleared.

## Consequences

- An upgrade that changes rendering costs one cold cache, automatically; nothing has to be remembered by hand.
- Keys stay comparable with murklet's, so the compatibility harness and golden tests are unaffected.
- The cost is coarse: any bump clears the whole cache, not only the affected transforms. Acceptable while the cache is a cache.
- Per-entry versioning (a sidecar per file) was rejected: it adds files that murklet's layout does not have.
