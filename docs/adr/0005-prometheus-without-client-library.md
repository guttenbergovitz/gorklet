# 0005. Prometheus metrics without client_golang

## Status

Accepted

## Context

`/metrics` needs counters, a gauge and a histogram in the Prometheus text format. `github.com/prometheus/client_golang` is the usual choice but adds a large dependency tree for a small, fixed set of metrics.

## Decision

- Metrics are `sync/atomic` values with label sets fixed at construction (cache, status, origin, format). Unknown label values are dropped, so label cardinality is bounded.
- The text format (version 0.0.4) is written by hand in `internal/metrics`.
- Metric names follow murklet's `murklet_*` naming, with the `gorklet_` prefix: `gorklet_load_requests_total`, `gorklet_transforms_total`, `gorklet_in_flight_transforms`, `gorklet_transform_duration_seconds`, `gorklet_cache_cleanups_total`, `gorklet_cache_errors_total`.

## Consequences

- No registry, collectors or Go runtime metrics (`go_*`, `process_*`) unless added by hand.
- Adding a metric means editing `internal/metrics`; this is acceptable at this size and is revisited if the set grows.
