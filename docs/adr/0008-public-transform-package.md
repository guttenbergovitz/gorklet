# 0008. A small public package for transforms, without the server

## Status

Accepted for the additive step (`pkg/gorklet`, string query, explicit limits).
Whether a later step breaks v1 (and so needs `/v2` in the module path) is open.

## Context

- Everything under `internal/` cannot be imported from outside the module (Go rule),
  so the repository offered no library surface.
- A library user wants transforms, not the HTTP server, the cache or origin fetching.
- Exporting `server` and `config` would publish the HTTP contract as a Go API and
  tie every config change to a library change.

## Decision

- `pkg/gorklet` exposes `Transform(src []byte, query string, lim Limits) (Result, error)`.
  The query uses the server's parameter syntax (`spec.Parse`), so the same request
  means the same thing in both places.
- `Limits` is an explicit struct. `DefaultLimits()` mirrors the server defaults. Zero
  values are refused, so a forgotten field cannot disable a guard.
- Errors are `ErrInvalidQuery`, `ErrUnsupportedMedia`, `ErrTooLarge` and
  `ErrWatermarkUnsupported`. Internal sentinels are mapped, not re-exported.
- Watermarks are refused: loading watermark files is server policy.
- Animated GIF with `f=gif` is resized frame by frame, as in the server with
  `animation_policy = "resize"`. Other formats use the first frame.
- No type from `internal/` appears in the public API.

## Consequences

- Adding `pkg/gorklet` is additive: it does not change the binary or the v1 contract.
  It can ship as v1.1.0.
- Not included yet: origin fetching, cache, watermarks, metrics, the server handler.
  Each needs its own decision.
- The package inherits the internal behaviour, including the accepted JPEG decoder
  difference (PLAN.md). Documented there, not repeated here.
- Public API is a promise. Changing a signature or an error meaning later needs a
  new major version.
