+++
title = "Responses and errors"
description = "Response headers, cache reporting, diagnostic headers, status codes and the wording of error bodies."
weight = 10
+++

For what to do about a particular status, see [troubleshooting](/guide/troubleshooting/). This page is the reference.

## Success

A successful `GET /load` returns the image with:

| Header | Value |
| --- | --- |
| `Content-Type` | The output format, for example `image/webp`. |
| `Cache-Control` | From `[server].cache_control`, default `public, max-age=31536000, immutable`. A policy can override it with its own `cache_control`. |
| `ETag` | A quoted hex digest of the body (BLAKE3, first 16 bytes). |
| `X-Cache` | `HIT` or `MISS`. |
| `Vary` | `Accept`, only when the format was negotiated. |

`X-Cache` reports how this request was served. A request that waited for another identical
request in flight (request coalescing) reports `HIT`, because it did not do the work. Only the
request that did the work reports `MISS`.

A request with `If-None-Match` matching the current `ETag` gets `304 Not Modified` with no body.

## Diagnostic headers

Set `diagnostic_headers = true` in `[server]` to add these. They appear on a **MISS only**, and
never on a HIT, because a HIT does not run the pipeline:

| Header | Meaning |
| --- | --- |
| `X-Original-Width`, `X-Original-Height` | Source dimensions. |
| `X-Original-Size` | Source size in bytes. |
| `X-Processed-Width`, `X-Processed-Height` | Output dimensions. |
| `X-Processed-Size` | Output size in bytes. |
| `X-Size-Reduction` | Percentage saved, to two decimals. |
| `X-Format` | Output format. |
| `X-Quality` | Quality used, where it applies. |
| `X-Resize-Filter` | Resampling filter used. |

They are useful while tuning, and off by default because they tell anyone who asks a little
more about your originals than you might want.

## Errors

Error bodies are short plain-text messages (`Content-Type: text/plain`, with
`X-Content-Type-Options: nosniff`). Their wording matches murklet's, so a client that parses
them works against both.

| Status | When |
| --- | --- |
| `400 Bad Request` | A parameter is malformed or out of range, or a preset or watermark name is unknown. |
| `401 Unauthorized` | A signature is missing or wrong (`signature required or invalid`), or expired (`signature expired`). |
| `403 Forbidden` | A policy refuses the request (`presets_only`, a disallowed format, a host not on the allowlist), a path escapes the local root, or a forbidden IP is reached. |
| `404 Not Found` | The source does not exist. |
| `413 Request Entity Too Large` | The source is larger than `max_input_bytes`, has too many pixels or dimensions, or an animation has more frames than `max_animation_frames`. A variant that is too large for the cache is still served; it is just not stored. |
| `415 Unsupported Media Type` | The source is not a decodable image, or is corrupt. |
| `502 Bad Gateway` | The upstream returned an error, or too many redirects were followed. |
| `503 Service Unavailable` | A gate is full (fetch, transform, pending queue, or a byte budget). Sent with `Retry-After: 2`. |
| `504 Gateway Timeout` | The upstream did not answer in time. |

For `503`, the request waited up to `transform_queue_timeout_secs` for a slot and did not get
one. Retrying after two seconds is usually enough; if it keeps happening, see
[capacity](/operations/capacity/).

## Health

`GET /healthz` returns `200` and the body `ok`. It checks nothing else: not the upstreams, not
the cache directory. Use it for liveness, not as a deep health check.
