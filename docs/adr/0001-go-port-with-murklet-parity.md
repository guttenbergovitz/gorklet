# 0001. Go port with murklet compatibility as the target

## Status

Accepted

## Context

Murklet (Rust, v0.10.0) is an image proxy with per-origin policies, a two-tier cache, and strict resource limits. The aim is a second implementation in Go that can stand in for it: same HTTP contract, same cache identities, same policy decisions. A bildverarbeiter (Go, older) exists but does not follow murklet's contract, so it is not the baseline.

## Decision

- gorklet implements murklet's contract as its target, in Go, with the same module boundaries (transport, origin, policy, transform, cache).
- The minimum toolchain is Go 1.27, because `github.com/kolesa-team/go-webp/v2` requires it. The module declares `go 1.27`.
- Compatibility is defined and measured per ADR 0003, not assumed.

## Consequences

- Behaviour that is not in murklet's documentation is copied from its source (`murklet/src`, `specs/`, `docs/adr`) and verified by tests, not guessed.
- Go 1.27 raises the bar for contributors and CI; older toolchains cannot build the module.
- Where Go's libraries behave differently from Rust's (resampling, encoders), the deviation is recorded in ADR 0002 and in PLAN.md, not hidden.
