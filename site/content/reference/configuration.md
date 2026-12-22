+++
title = "Configuration"
description = "Every key in gorklet.toml, its default, its range and what it does."
weight = 2
+++

`gorklet.toml` is parsed strictly. An unknown key, a wrong type or a value out of range stops the
server at startup and names the key. Run `gorklet -config gorklet.toml -check` to validate a file
without starting.

Defaults below are those of `config.Default()`. Keys you leave out keep their defaults.

Secrets come from the environment and override the file: `GORKLET_SIGNING_SECRET`,
`GORKLET_CLEANUP_TOKEN`, and `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY` when the S3 keys are
empty. See [ADR 0004](/reference/decisions/).

## [server]

| Key | Default | Meaning |
| --- | --- | --- |
| `bind` | `"127.0.0.1:9876"` | Address to listen on. The container image uses `0.0.0.0:9876`. |
| `cache_control` | `"public, max-age=31536000, immutable"` | `Cache-Control` for successful responses. Origins can override it. |
| `diagnostic_headers` | `false` | Adds `X-Original-*`, `X-Processed-*`, `X-Size-Reduction`, `X-Format`, `X-Quality` and `X-Resize-Filter` on MISS. |
| `accept_negotiation` | `false` | Chooses the output format from `Accept` when `f` is absent. Adds `Vary: Accept`. |
| `metrics_enabled` | `true` | Serves `GET /metrics`. Off in the container image. |
| `log_format` | `"pretty"` | `"pretty"` or `"json"`. |
| `signing_secret` | unset | HMAC secret for `sig`. Prefer `GORKLET_SIGNING_SECRET`. |
| `metrics_token` | unset | Bearer token required on `GET /metrics`. Prefer `GORKLET_METRICS_TOKEN`. Unset leaves `/metrics` open; the server logs a warning at startup when it is open on a non-loopback bind. |
| `cleanup_token` | unset | Token for the cache endpoints. Prefer `GORKLET_CLEANUP_TOKEN`. Unset means the endpoints are closed. |

## [cache]

| Key | Default | Meaning |
| --- | --- | --- |
| `dir` | `"./cache"` | Cache directory. Do not share with murklet, and do not nest it inside or around the local origin `root`: startup refuses an overlap, because cleanup deletes two-hex-digit directories under `dir`. |
| `max_entry_bytes` | `52428800` (50 MiB) | Largest single variant stored. Larger ones are served but not cached. |
| `max_total_bytes` | unset | Optional disk budget. Oldest entries are evicted above it. |
| `ttl_secs` | unset | Optional entry lifetime, enforced on read and by sweeps. |
| `sweep_interval_secs` | `300` | Period between eviction sweeps, when a budget or TTL is set. |

## [limits]

| Key | Default | Meaning |
| --- | --- | --- |
| `max_input_bytes` | `52428800` (50 MiB) | Largest accepted source. Above it: `413`. |
| `max_source_dimension` | `16384` | Per-axis limit on the source. Above it: `413`. |
| `max_target_dimension` | `8192` | Per-axis limit on requested output, after `dpr`. Above it: `400`. |
| `max_decoded_pixels` | `50000000` | Source and output pixel limit. Above it: `413`. |
| `max_concurrent_transforms` | `8` | Transforms running at once. |
| `max_concurrent_fetches` | `32` | Origin fetches running at once. |
| `max_pending_transforms` | `64` | Requests waiting for a transform slot. |
| `max_in_flight_source_bytes` | `268435456` (256 MiB) | Raw source bytes held across requests. |
| `max_in_flight_decoded_bytes` | `1073741824` (1 GiB) | Decoded memory across requests. A still reserves `(source + output) × 8` bytes; an animation is charged per frame. |
| `transform_queue_timeout_secs` | `10` | Longest wait for a gate slot before `503`. |
| `transform_deadline_secs` | `30` | Longest run time of one transform once it holds a slot, checked before decoding and before rendering each image or frame. Exceeding it returns `504`. |
| `animation_policy` | `"first_frame"` | `"first_frame"`, `"passthrough"` or `"resize"`. See [animations](/guide/animations/). |
| `max_animation_frames` | `100` | Frame cap for `resize`. Valid range 2 to 1000. |

A note on the two limits: `transform_queue_timeout_secs` bounds the wait for a slot, and
`transform_deadline_secs` bounds the transform once it has one. The deadline does not interrupt a
stage already running. See [capacity](/operations/capacity/).

Cross-field rule: `max_in_flight_decoded_bytes` must be at least `8 × max_decoded_pixels`, so one
maximal request always fits.

## [origins.local]

| Key | Default | Meaning |
| --- | --- | --- |
| `enabled` | `true` | Serve local files. |
| `root` | `"./assets"` | Directory that `url=` paths are relative to. Paths cannot escape it. |

## [origins.http]

| Key | Default | Meaning |
| --- | --- | --- |
| `enabled` | `false` | Fetch from remote HTTP(S) hosts. |
| `allowed_hosts` | `[]` | Hosts that may be fetched. Exact names, or `*.` plus a domain with at least two labels. Add `:port` for a non-default port; without it only 80 and 443 are reachable. |
| `timeout_secs` | `15` | Whole-request timeout. |
| `connect_timeout_secs` | `5` | Connect timeout. |
| `max_redirects` | `5` | Redirects followed. Each target is checked again. |

Deny by default: with `enabled = true` and an empty list, nothing is fetched.

## [origins.s3]

| Key | Default | Meaning |
| --- | --- | --- |
| `enabled` | `false` | Fetch from S3 or an S3-compatible service. |
| `bucket` | unset | Bucket name. Required when enabled. |
| `region` | `"us-east-1"` | Signing region. |
| `endpoint` | unset | Custom endpoint for S3-compatible services. `http` or `https`. |
| `path_style` | unset | Use path-style addressing. Set it when the service asks for it. |
| `prefix` | unset | Added in front of every key, slashes trimmed. |
| `access_key_id` | unset | Prefer `AWS_ACCESS_KEY_ID`. |
| `secret_access_key` | unset | Prefer `AWS_SECRET_ACCESS_KEY`. |
| `timeout_secs` | `15` | Whole-request timeout. |
| `connect_timeout_secs` | `5` | Connect timeout. |

## Origin policy

Each origin can have a `policy` table, for example `[origins.http.policy]`. A zero value means no
restriction.

| Key | Type | Effect |
| --- | --- | --- |
| `presets_only` | bool | Requires `preset=` and refuses any transform parameter of the request's own (`403`). |
| `allowed_presets` | list | Restricts which presets are usable (`403` for others). |
| `allowed_formats` | list | Output formats allowed for this origin. Also applies to passthrough. |
| `max_target_dimension` | int | A tighter cap than `[limits]`, for this origin only. |
| `default_watermark` | string | Watermark applied when the request names none. |
| `cache_control` | string | `Cache-Control` for this origin. |

## [presets.&lt;name&gt;]

Keys as in murklet: `width`, `height`, `quality`, `format`, `fit`, `gravity`, `filter`, `rotate`,
`flip`, `dpr`, `bg`, and the pixel filters. Each preset is validated at startup by the same parser
the requests use. Query parameters override a preset, unless `presets_only` forbids them.

```toml
[presets.thumb]
width = 200
height = 200
fit = "cover"
format = "webp"
quality = 80
```

## [watermarks]

A table of name to file path, read at startup. A missing file stops the server from starting.

```toml
[watermarks]
logo = "/srv/brand/logo.png"
```

## Minimal example

```toml
[server]
bind = "0.0.0.0:9876"
metrics_enabled = true
log_format = "json"

[cache]
dir = "/var/cache/gorklet"
max_total_bytes = 10737418240  # 10 GiB
ttl_secs = 2592000             # 30 days

[limits]
max_concurrent_transforms = 4
animation_policy = "first_frame"

[origins.local]
enabled = true
root = "/srv/assets"

[origins.http]
enabled = true
allowed_hosts = ["img.example.com", "*.cdn.example.com"]
```
