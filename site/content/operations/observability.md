+++
title = "Observability"
description = "Prometheus metrics, what each one tells you, and how logs are formatted."
weight = 2
+++

## Metrics

Enabled with `metrics_enabled = true` in `[server]` (on by default outside the container), served
at `GET /metrics` in the Prometheus text format. Set `metrics_token` (or `GORKLET_METRICS_TOKEN`) to require it as a Bearer token; the Prometheus `bearer_token` setting sends it. Without a token the endpoint is open, and gorklet logs a warning at startup when that happens on a non-loopback address.

| Metric | Type | Labels | Meaning |
| --- | --- | --- | --- |
| `gorklet_load_requests_total` | counter | cache, status | Every `/load` request, by cache result (`hit`, `miss`, `none`) and status code. |
| `gorklet_transforms_total` | counter | origin, format | Transforms that ran, by origin and output format. |
| `gorklet_transform_duration_seconds` | histogram | | Time spent in transforms that ran. |
| `gorklet_in_flight_transforms` | gauge | | Transforms running now. |
| `gorklet_backpressure_rejections_total` | counter | reason | Requests refused with `503`, by reason (`fetch`, `transform`, `budget`). |
| `gorklet_cache_cleanups_total` | counter | | Cache cleanups since start, from the startup check and the cleanup endpoint. |
| `gorklet_cache_errors_total` | counter | | Cache write or read errors since start. |

A few queries that earn their place:

```promql
# Cache hit ratio, last 5 minutes
sum(rate(gorklet_load_requests_total{cache="hit"}[5m]))
  /
sum(rate(gorklet_load_requests_total{cache!="none"}[5m]))

# Requests refused for lack of capacity
sum by (reason) (rate(gorklet_backpressure_rejections_total[5m]))

# p95 transform time
histogram_quantile(0.95, sum by (le) (rate(gorklet_transform_duration_seconds_bucket[5m])))
```

A falling hit ratio after a deploy is expected (see [upgrading](/operations/upgrading/)). A rising
rate of `budget` or `transform` rejections means you need more capacity or smaller limits; see
[capacity](/operations/capacity/).

## Logs

Logs go to standard error with `log_format` in `[server]`:

- `pretty` (default): human-readable, one line per event.
- `json`: one JSON object per line, for log shippers.

Each `/load` request logs one line with the cache result, status and duration. Query strings are
not logged, because upstream URLs can carry tokens.

## Diagnostic headers

For one-off investigation, `diagnostic_headers = true` adds `X-Original-*`, `X-Processed-*` and
`X-Resize-Filter` to MISS responses. See [responses](/guide/responses/). Do not leave them on in
public-facing deployments unless you are happy for the sizes of your originals to be visible.
