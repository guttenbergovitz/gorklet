+++
title = "Presets"
description = "Named bundles of transform settings: the keys, how they combine with query parameters, the errors they raise, and how origins restrict them."
weight = 4
+++

A preset is a named set of transform settings. It keeps URLs short, and it lets you change a
thumbnail size everywhere by editing one line of config. Presets are the usual way to give
clients a fixed set of sizes.

## Defining one

Presets live under `[presets.<name>]`. The name may contain letters, digits, `_` and `-`.

```toml
[presets.thumb]
width = 200
height = 200
fit = "cover"
format = "webp"
quality = 80

[presets.hero]
width = 1600
format = "jpeg"
quality = 85
watermark = "brand"
wm_pos = "bottom-right"
```

Each key is the query parameter of the same meaning, with three exceptions: `width`, `height`,
`quality` and `format` are the names `w`, `h`, `q` and `f` take in a URL. Everything else keeps its
name.

| Preset key | Query parameter | Type |
|---|---|---|
| `width` | `w` | integer |
| `height` | `h` | integer |
| `quality` | `q` | integer, 1–100 |
| `format` | `f` | string (`jpeg`, `png`, `webp`, `avif`, `gif`) |
| `fit`, `gravity`, `filter`, `bg`, `flip` | same | string |
| `rotate` | same | integer |
| `dpr` | same | string |
| `grayscale`, `invert` | same | boolean |
| `blur`, `sharpen`, `gamma`, `tint`, `duotone` | same | string |
| `brightness`, `contrast`, `saturation`, `hue`, `sepia`, `posterize`, `threshold`, `pixelate`, `vignette` | same | integer |
| `watermark`, `wm`, `wm_pos`, `wm_opacity`, `wm_scale` | same | string or integer |

The aliases `mono` and `monochrome` (for `tint`) and `wm` (for `watermark`) work in presets as they
do in murklet. A preset may set one of `tint`, `mono` or `monochrome`, and one of `watermark` or `wm`,
not both. The aliases `greyscale` and `negative` are request-only; use `grayscale` and `invert` in a
preset.

The [configuration reference](/reference/configuration/) lists the same keys with their limits.

## Checks at startup

Presets are validated when the server starts, so a bad one stops it before a client sees it:

- the name matches `[a-zA-Z0-9_-]+`;
- `width` and `height` are between 0 and `limits.max_target_dimension`;
- `quality` is between 1 and 100;
- only one of each alias pair is set (`tint` with `mono`, `watermark` with `wm`, and so on);
- every name in an origin's `allowed_presets` exists.

These checks cover the shape of each value, not every value the parser would accept. A value
that is well formed but refused by the parser (an unknown filter name, for example) is refused
per request, with `400`. `gorklet -check -config <file>` runs the same startup checks without touching
the cache, so you can run it in a deploy step.

## Using one

```
/load?url=cat.jpg&preset=thumb
```

Query parameters override the preset, one key at a time:

```
/load?url=cat.jpg&preset=thumb&w=320
```

Here the width is 320, and the height, fit and format still come from `thumb`.

Some rules follow from this:

- **Format.** A format in the preset fixes the output format, so `Accept` negotiation does not
  apply. A query `f` overrides it.
- **dpr.** A query `dpr` overrides the preset's `dpr`.
- **Unknown preset.** `preset=nope` returns `400`.
- **Filters.** A preset's `grayscale`, `blur` and the rest apply unless the query sets the same key.

## Watermarks

A preset can set `watermark`, and `wm_pos`, `wm_opacity` and `wm_scale` tune it. The name must be
in `[watermarks]`; the server checks this per request. If the origin's policy sets
`default_watermark`, it applies when neither the preset nor the query names one.

## Animations

A preset that transforms the image also changes how an animated source is handled. Under
`animation_policy = "passthrough"` a bare request returns the animation unchanged, but a request
with a preset is transformed, because it asks for a change. The output of a transformed request on
an animation is the first frame, unless the policy is `resize`. See [animations](/guide/animations/).

## Restricting origins to presets

An origin can refuse anything that is not a preset. This is useful for public image hosting,
where you want clients to use a fixed set of sizes and not ask for a 16,000-pixel image.

```toml
[origins.local.policy]
presets_only = true
allowed_presets = ["thumb", "hero"]
```

With `presets_only`:

- a request without `preset` gets `403`;
- a request that adds any transform parameter of its own (`w`, `h`, `q`, `f`, `watermark` and so
  on) gets `403`, even alongside a valid preset. `f` counts as well, so the format is fixed by the
  preset;
- `allowed_presets` limits which presets are usable; an unlisted one gets `403`.

With `allowed_presets` set, a preset that is not in the list gets `403` even when `presets_only` is
off. See the full list of policy keys in the [configuration reference](/reference/configuration/#origin-policy).

## Presets and the cache

Presets are resolved before the cache key is built. Two requests that end up with the same final
parameters share a cache entry, whether one used a preset and the other did not. The cache key
includes the watermark's name, so requests that name different watermarks never share an entry. It does
not include the watermark file's contents: after you replace a watermark image, purge its cached variants
(see [caching](/guide/caching/)), or the old mark stays in the cache.

## Where to go next

- [Recipes](/guide/recipes/) has a responsive set of presets and the URLs that use them.
- [Troubleshooting](/guide/troubleshooting/) covers the `400` and `403` cases above.
