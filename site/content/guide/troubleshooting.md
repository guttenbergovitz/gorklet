+++
title = "Troubleshooting"
description = "Start from what you see, a status code or a slow or missing image, and find the cause and the fix. Covers the errors that come up most in practice."
weight = 13
+++

Start from the status code. [Responses and errors](/guide/responses/) has the full table; this page
is the short version, organised by what you are looking at. The response body is plain text and
names the problem, so read it before anything else.

To check a config without starting the server, run `gorklet -config gorklet.toml -check`. It
reports the first problem with the key named, and it does not touch the cache.

## A 400, the request is wrong

The body says which value was rejected. Common ones:

- `width must be an integer between 0 and 8192, got 'abc'`: a size is not a whole number, or it is
  above `max_target_dimension`.
- `unsupported output format: 'bmp'`: use one of `jpg`, `png`, `webp`, `gif` or `avif`.
- `path traversal ('..') is not permitted`: the source path leaves the origin root. Remove the
  `..` segments. Paths are relative to `root`.
- `unknown watermark 'nosuch'`: the name is not in `[watermarks]`.

A value outside a filter's range is also `400`. See [pixel filters](/guide/requests/#pixel-filters).

## A 401, the signature is refused

- `signature required or invalid`: the URL has no `sig`, or the signature was made with a different
  secret or over a different query. The signature covers every other parameter, so adding or
  changing one after signing breaks it.
- `signature expired`: the `exp` time has passed. Sign again with a later expiry.

If you are not using signatures, check `signing_secret` in the server config. An empty value turns
them off.

## A 403, the origin refuses it

- `ad-hoc transformation parameters are forbidden by origin ... (presets_only)`: the origin only
  accepts presets. Use `preset=name` and move the parameters into the preset.
- `output format 'avif' is not permitted for origin ...`: the origin's `allowed_formats` leaves
  that format out.
- `preset 'card' is not permitted for origin ...`: the origin lists which presets it may use.
- `remote host is not permitted by origin allowlist`: add the host to `allowed_hosts` for the HTTP
  origin. Use exact names, or `*.` plus a domain with at least two labels.
- `remote host resolved to a forbidden IP address`: the name points at a private, loopback or
  link-local address. gorklet refuses these on purpose; see [security](/guide/security/).

## A 404, the source is not there

`image not found` means the path does not exist under the origin. Check the path against the
server's `root`, and remember that the lookup is case-sensitive on Linux. For S3, check the bucket,
the prefix and the key.

## A 413, the output or the input is too large

The request is valid, but the work is bigger than the limits allow. The body says which limit. The
usual causes:

- The requested size, after `dpr`, is above `max_target_dimension`. Lower `w`, `h` or `dpr`.
- The output, or the source, has more pixels than `max_decoded_pixels` allows.
- The source is bigger than `max_input_bytes`.
- An animation is too large for the decoded memory budget. Lower `max_animation_frames`, or the
  size.

Raise a limit only after you have checked that the server has the memory for it. The
[capacity page](/operations/capacity/) has the arithmetic.

## A 415, the source cannot be decoded

`unsupported or corrupt source image`. The file is not a format gorklet reads, or it is damaged.
Open it locally first. Animated and unusual variants of supported formats may fall outside what
the decoder accepts; [formats](/guide/formats/) lists what works.

## A 502, the upstream failed

The origin answered with an error status, or redirected too many times. For HTTP origins, check
the URL works directly. For S3, check the credentials and the bucket policy.

## A 503, the server is busy

`Retry-After: 2` is set. gorklet is at a limit: too many transforms in flight, too many fetches,
or the byte budget is full. The [metrics](/operations/observability/) show which one, under
`gorklet_backpressure_rejections_total` with a `reason` label.

What to do, in order:

1. Retry after the header's delay. Most bursts clear in seconds.
2. Check the cache hit ratio. Low hits mean the same work is repeated; a CDN in front helps.
3. If the reason is `transform`, the transforms are slow. Look at the duration histogram, and at
   `max_animation_frames` if animations are involved.
4. Raise `max_concurrent_transforms` only if the host has the CPU for it.

## A 504, the request ran out of time

Two different causes give `504`:

- An origin request timed out. Check the origin, and the origin's timeout settings.
- A transform ran past `transform_deadline_secs` (default 30). The deadline is checked before
  decoding and before rendering each image or animation frame, so a large animation is the usual cause. Reduce the work,
  or raise the deadline if the workload really needs it.

A stage that is already running is not interrupted, so a very large single image can run a little
past the deadline before it stops.

## The cache is not doing its job

- **The first request for a URL is always a `MISS`.** That is expected.
- **Everything is a `MISS` after an upgrade.** A new render version clears the cache on first start.
  That is by design; see [upgrading](/operations/upgrading/).
- **Everything is a `MISS` after changing `animation_policy`.** The policy is part of the cache
  marker, so the cache clears once.
- **Requests that arrive together share one transform.** The later ones report `HIT`, because
  they did not do the work.
- **Entries disappear.** The retention settings evict old variants; see [caching](/guide/caching/).

## Startup refuses to run

- `cache.dir ... overlaps the local origin root`: the cache directory is the origin root, inside it,
  or above it. Use a separate directory. gorklet refuses, because cache cleanup deletes
  two-hex-digit directories under `cache.dir`, and that would delete source files in the origin.
- A key-named validation error: fix the key and run `-check` again.

## The output does not match murklet

Small differences are expected and measured. JPEG input decodes slightly differently in the Go
decoder, and the PSNR figures are in [compatibility](/reference/compatibility/). If a difference is
larger than the documented range, that is a bug: open an issue with the URL, the config, and the
source file.
