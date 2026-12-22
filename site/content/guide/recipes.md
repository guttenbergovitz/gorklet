+++
title = "Recipes"
description = "Copy-paste request patterns for thumbnails, responsive images, crops, filters and signed URLs, each checked against a running gorklet."
weight = 12
+++

These are the requests most people end up writing. Each one was run against gorklet 1.3 on a
sample photo, and the status and size shown are what came back. Replace `photo.jpg` with a path
under your origin, and the host with your own.

The full parameter list is in the [requests reference](/guide/requests/). The
[HTTP API reference](/reference/http-api/) has every parameter and status.

## A thumbnail in WebP

```text
/load?url=photo.jpg&w=300&f=webp
```

`200 image/webp`, about 106 KB for the sample. Width is given, height follows the aspect ratio.
Ask for `f=webp` explicitly if you want a predictable format. The `Accept` header only picks the
format when `accept_negotiation` is on in the server config; see [formats](/guide/formats/).

## A PNG when you need transparency

```text
/load?url=logo.png&w=300&f=png
```

PNG keeps the alpha channel. JPEG does not, so do not pick `f=jpg` for transparent sources.

## Sharper on high-density screens

```text
/load?url=photo.jpg&w=300&f=webp&dpr=2
```

`dpr` multiplies `w` and `h`, so this produces a 600-pixel-wide image for a 300-pixel slot. The
output is about 370 KB for the sample, which is why `dpr` is usually paired with a quality setting
(`q`, 1 to 100, default 75 for lossy formats).

## A smaller JPEG

```text
/load?url=photo.jpg&w=400&f=jpg&q=60
```

About 29 KB for the sample at 400 pixels wide. Lower `q` trades detail for bytes. JPEG output is
4:4:4 in gorklet, so colour edges stay crisp at a small size cost.

## A fixed-size crop

```text
/load?url=photo.jpg&w=300&h=150&f=webp&fit=cover&gravity=north
```

`fit=cover` fills the box and crops the overflow. `gravity=north` keeps the top of the image when
cropping, so faces and headlines survive. Other gravities follow the same pattern; see the
[geometry section](/guide/geometry-and-filters/).

Without an explicit `h`, `cover` has nothing to crop against and behaves like a plain width
resize. Give both axes when you want a crop.

## Fit inside a box without enlarging

```text
/load?url=photo.jpg&w=300&h=300&f=webp&fit=scale-down
```

`scale-down` fits the source inside the box and never makes it bigger. Small sources stay small,
which avoids soft, upscaled thumbnails.

## Rotate or flip

```text
/load?url=photo.jpg&w=300&f=webp&rotate=90
```

`rotate` takes 0, 90, 180 or 270. `flip` mirrors the image. Rotation applies before the resize, so
`w` is the width of the rotated image.

## Filters

Pixel filters run after the resize. A few that tend to be useful:

| Request | What it does |
| --- | --- |
| `grayscale=true` | Black and white. `greyscale=true` is the same filter. |
| `blur=2` | Gaussian blur, sigma 0.5 to 20. |
| `tint=ff8800` | Tints the image with one hex colour. |
| `duotone=112233:ffaa00` | Maps dark tones to the first colour and light tones to the second. |
| `sepia=50` | Sepia, strength 0 to 100. |
| `vignette=40` | Darkens the edges, strength 0 to 100. |

Filters combine: `/load?url=photo.jpg&w=300&f=webp&grayscale=true&vignette=40`.

A value outside its range is refused with `400`. `blur=50` on the sample returns `400`, not a
silently clamped image, so a typo shows up in your logs rather than in your design.

## Presets, for public origins

```text
/load?preset=thumb&url=photo.jpg
```

A preset bundles the transform in the server config, so the URL carries only the source and the
name. It is the safest pattern for public traffic, because the set of possible outputs is fixed.
Turn on `presets_only` for an origin and any URL with ad-hoc parameters is refused with `403`.
See [presets](/guide/presets/).

## Signed URLs

When `signing_secret` is set, every URL needs a `sig` made from the rest of the query. Generate the
signature with the same secret the server uses, and add an expiry with `exp` (Unix seconds) if
links should stop working. The exact construction is in [signing](/guide/signing/).

## Animated GIFs

```text
/load?url=loader.gif&w=200&f=gif
```

By default only the first frame is used. To keep the animation, set
`animation_policy = "resize"` on the server, and every frame is resized. Read the
[animations guide](/guide/animations/) first: memory grows with the frame count, and a large
animation can take seconds.

## Checking a URL before you ship it

Use the diagnostic headers on a staging instance, where `diagnostic_headers = true`. A miss returns
the original and processed sizes, the format and the quality, so you can see what the server did
with a parameter. Turn them off in production.
