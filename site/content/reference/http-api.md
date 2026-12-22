+++
title = "HTTP API"
description = "The endpoints, parameters, headers and status codes of gorklet's HTTP contract, with the OpenAPI document that describes them."
weight = 1
+++

The machine-readable contract is [`contracts/openapi.yaml`](https://github.com/guttenbergovitz/gorklet/blob/develop/contracts/openapi.yaml).
This page is the human version. Where the two disagree, the OpenAPI file is the one a test checks
against, and it is the one to fix.

## Endpoints

| Method | Path | Auth | Purpose |
| --- | --- | --- | --- |
| `GET` | `/load` | `sig` when signing is on | Transform and return an image. |
| `GET` | `/healthz` | none | Liveness. Returns `ok`. |
| `GET` | `/metrics` | `Authorization: Bearer` when `metrics_token` is set | Prometheus text. Only when `metrics_enabled`. |
| `POST` | `/cache/purge?url=` | `X-Cache-Cleanup-Token` | Remove one source from the cache. |
| `POST` | `/cache/cleanup` | `X-Cache-Cleanup-Token` | Clear the cache. |

## GET /load

### Query parameters

`url` is required. Everything else is optional. Full descriptions and ranges are in the
[request reference](/guide/requests/).

| Parameter | Type | Notes |
| --- | --- | --- |
| `url` | string | Source: a local path, `http(s)://…` on an allowed host, or `s3://bucket/key`. |
| `preset` | string | A name from `[presets]`. |
| `w`, `h` | integer | Target size. |
| `dpr` | decimal | Multiplies `w` and `h`. |
| `f` | enum | `jpeg`, `jpg`, `png`, `gif`, `webp`, `avif`. |
| `q` | integer 1–100 | Quality. |
| `bg` | hex colour | Flatten background. |
| `fit` | enum | `fill`, `contain`, `cover`, `scale-down`, `scale_down`. |
| `gravity` | enum or `fp:x:y` | `center`, `north`, `south`, `east`, `west`, `ne`, `nw`, `se`, `sw`, `fp:x:y`. |
| `filter` | enum | `nearest`, `box`, `linear`, `hermite`, `catmullrom`, `bspline`, `gaussian`, `lanczos`. |
| `rotate` | enum | `0`, `90`, `180`, `270`. |
| `flip` | enum | `h`, `v`, `hv`. |
| `grayscale`, `invert` | bool | |
| `blur` | decimal 0.5–20.0 | |
| `sharpen` | decimal 0.5–10.0 | |
| `brightness`, `contrast`, `saturation` | integer −100–100 | |
| `hue` | integer −360–360 | |
| `gamma` | decimal 0.2–5.0 | |
| `sepia` | integer 0–100 | |
| `tint`, `mono`, `monochrome` | hex colour | `mono` and `monochrome` are aliases of `tint`. |
| `duotone` | `dark:light` hex pair | |
| `posterize` | integer 2–16 | |
| `threshold` | integer 0–255 | |
| `pixelate` | integer 2–64 | |
| `vignette` | integer 0–100 | |
| `watermark`, `wm` | name | From `[watermarks]`. `wm` is an alias. |
| `wm_pos` | gravity | |
| `wm_opacity` | integer 1–100 | |
| `wm_scale` | integer 5–100 | |
| `sig` | hex | HMAC-SHA256 over the sorted query without `sig`. |
| `exp` | integer | Unix seconds. Covered by `sig`. |

Unknown parameters are ignored.

### Request headers

| Header | Effect |
| --- | --- |
| `Accept` | Format negotiation when `f` is absent and `accept_negotiation = true`. |
| `If-None-Match` | `304 Not Modified` when it equals the current `ETag`. |

### Response headers

| Header | Always | Notes |
| --- | --- | --- |
| `Content-Type` | yes | Output format. |
| `Cache-Control` | yes | From config or origin policy. |
| `ETag` | yes | Quoted hex digest of the body. |
| `X-Cache` | yes | `HIT` or `MISS`. Coalesced requests are `HIT`. |
| `Vary` | when negotiated | `Accept`. |
| `Retry-After` | on `503` | `2`. |
| `X-Original-Width`, `X-Original-Height`, `X-Original-Size`, `X-Processed-Width`, `X-Processed-Height`, `X-Processed-Size`, `X-Size-Reduction`, `X-Format`, `X-Quality`, `X-Resize-Filter` | with `diagnostic_headers` | On MISS only. |

### Status codes

| Code | Meaning |
| --- | --- |
| `200` | Image returned. |
| `304` | Not modified. |
| `400` | Malformed or out-of-range parameter, unknown preset or watermark. |
| `401` | Signature missing or wrong, or expired. |
| `403` | Policy refusal, disallowed host or format, path escape, forbidden IP. |
| `404` | Source not found. |
| `413` | Source, pixels, dimensions or animation frames over a limit. |
| `415` | Not a decodable image. |
| `500` | Internal error. Logged. |
| `502` | Upstream error or too many redirects. |
| `503` | A gate or budget is full. Retry after `Retry-After`. |
| `504` | Upstream timeout. |

Error bodies are plain text, with wording copied from murklet.

## POST /cache/purge and /cache/cleanup

Both need `X-Cache-Cleanup-Token` matching `cleanup_token` or `GORKLET_CLEANUP_TOKEN`. Without a
configured token they are closed. `purge` takes `url=` for one source; `cleanup` clears everything.

```bash
curl -X POST -H "X-Cache-Cleanup-Token: $TOKEN" 'http://gorklet:9876/cache/purge?url=photos/cat.jpg'
```

See [caching](/guide/caching/).

## Examples

```
/load?url=photos/cat.jpg&w=400&f=webp
/load?url=photos/cat.jpg&preset=thumb
/load?url=photos/cat.jpg&w=600&h=400&fit=cover&gravity=fp:0.5:0.3&f=jpeg&q=82&sharpen=1
/load?url=https://img.example.com/hero.png&w=1600&f=webp&exp=1767139200&sig=…
```
