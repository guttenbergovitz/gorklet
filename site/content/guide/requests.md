+++
title = "Requests"
description = "Every query parameter gorklet understands, with its range and what it does."
weight = 1
+++

For copy-paste patterns, see [recipes](/guide/recipes/). This page is the parameter reference.

Every image comes from one endpoint:

```
GET /load?url=<source>&<parameters>
```

Parameters are ordinary query-string pairs. Order does not matter, and unknown parameters are
ignored. Invalid values of known parameters get a `400`. The canonical form of a request is what
the cache is keyed on, so `w=400&f=webp` and `f=webp&w=400` are the same variant.

## The source

`url` is required. It can be:

| Form | Example | Needs |
| --- | --- | --- |
| Local path | `url=photos/cat.jpg` | `[origins.local]` enabled. Relative to `root`. |
| HTTP(S) | `url=https://img.example.com/cat.jpg` | `[origins.http]` enabled and the host in `allowed_hosts`. |
| S3 | `url=s3://bucket/path/cat.jpg` | `[origins.s3]` enabled. |

Local paths cannot escape `root`. Remote hosts must be on the allowlist, and every redirect is
checked again. See [origins](/guide/origins/) and [security](/guide/security/).

## Size

| Parameter | Range | Meaning |
| --- | --- | --- |
| `w` | 1 to `max_target_dimension` | Target width. |
| `h` | 1 to `max_target_dimension` | Target height. |
| `dpr` | up to `max_target_dimension` after scaling | Device pixel ratio, as a decimal (`2`, `1.5`). Multiplies `w` and `h` when they are given. |

If only one of `w` and `h` is given, the other follows the aspect ratio. Empty values (`w=`)
count as absent, as they do in murklet.

## Fit and gravity

| Parameter | Values | Meaning |
| --- | --- | --- |
| `fit` | `fill`, `contain`, `cover`, `scale-down` | How the image sits inside the box. `scale_down` is accepted as an alias. |
| `gravity` | `center`, `north`, `south`, `east`, `west`, `ne`, `nw`, `se`, `sw`, or `fp:x:y` | Which part to keep when cropping. `fp:0.5:0.3` is a focal point, with x and y from 0 to 1. |

See [geometry and filters](/guide/geometry-and-filters/) for worked examples.

## Output

| Parameter | Range | Meaning |
| --- | --- | --- |
| `f` | `jpeg`, `jpg`, `png`, `gif`, `webp`, `avif` | Output format. If absent, the server uses the default for the origin, or content negotiation when `accept_negotiation = true`. |
| `q` | 1 to 100 | Quality for lossy formats. Ignored by PNG, lossless WebP and GIF. |
| `bg` | colour, e.g. `ffffff` | Background to flatten alpha onto. Only JPEG uses it; without `bg`, JPEG drops alpha. |
| `filter` | `nearest`, `box`, `linear`, `hermite`, `catmullrom`, `bspline`, `gaussian`, `lanczos` | Resampling filter. Without it, gorklet picks one automatically, and reports the choice in `X-Resize-Filter` when diagnostic headers are on. |

## Geometry

| Parameter | Values | Meaning |
| --- | --- | --- |
| `rotate` | `0`, `90`, `180`, `270` | Rotation, applied before resize. |
| `flip` | `h`, `v`, `hv` | Mirror horizontally, vertically or both. |

EXIF orientation is applied first, for JPEG, PNG and WebP, as murklet does.

## Pixel filters

Applied after resize and before the watermark. Ranges are as the parser enforces them.

| Parameter | Range | Notes |
| --- | --- | --- |
| `grayscale` | `true` / `false` | |
| `invert` | `true` / `false` | |
| `blur` | `0.5` to `20.0` | Gaussian sigma. |
| `sharpen` | `0.5` to `10.0` | Sharpen sigma. |
| `brightness` | `-100` to `100` | |
| `contrast` | `-100` to `100` | |
| `saturation` | `-100` to `100` | |
| `hue` | `-360` to `360` | Degrees. |
| `gamma` | `0.2` to `5.0` | Decimal. |
| `sepia` | `0` to `100` | |
| `tint`, `mono`, `monochrome` | hex colour | Three names, one filter (`mono` and `monochrome` are murklet aliases). |
| `duotone` | `dark:light`, both hex | Two-colour mapping, for example `duotone=112233:ffaa00`. |
| `posterize` | `2` to `16` | Levels per channel. |
| `threshold` | `0` to `255` | |
| `pixelate` | `2` to `64` | Block size. |
| `vignette` | `0` to `100` | |

Values outside a range are a `400`. Every accepted parameter is also listed in the
[HTTP API reference](/reference/http-api/).

## Watermarks

| Parameter | Range | Meaning |
| --- | --- | --- |
| `wm` (or `watermark`) | a name from `[watermarks]` | Which watermark to use. |
| `wm_pos` | the `gravity` values | Where the watermark goes. |
| `wm_opacity` | `1` to `100` | |
| `wm_scale` | `5` to `100` | Percentage of the image width. |

See [watermarks](/guide/watermarks/).

## Presets and signatures

| Parameter | Meaning |
| --- | --- |
| `preset` | A named bundle from `[presets.<name>]`. Query parameters override it. See [presets](/guide/presets/). |
| `sig` | HMAC-SHA256 signature when `signing_secret` is set. See [signing](/guide/signing/). |
| `exp` | Optional expiry as Unix seconds, covered by the signature. |

## Other endpoints

| Method and path | Purpose |
| --- | --- |
| `GET /healthz` | Liveness. Returns `200` when the process is up. |
| `GET /metrics` | Prometheus text, when `metrics_enabled = true`. |
| `POST /cache/purge?url=<source>` | Remove one source from the cache. |
| `POST /cache/cleanup` | Clear the whole cache, or one source with `?url=`. |

The two cache endpoints need the `X-Cache-Cleanup-Token` header, matching `cleanup_token` or
`GORKLET_CLEANUP_TOKEN`. Without a token configured they are closed.
