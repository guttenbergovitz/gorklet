+++
title = "Presets"
description = "Named bundles of transform settings, how they combine with query parameters, and how origins restrict them."
weight = 4
+++

A preset is a named set of parameters. It keeps the URLs short, and it lets you change a
thumbnail size everywhere by editing one line of config.

## Defining one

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
```

Keys are the same as murklet's presets. A preset can set any field a query can, and each
value is checked at startup by running it through the same parser the requests use. A bad
preset stops the server from starting, so you find out before a client does.

## Using one

```
/load?url=cat.jpg&preset=thumb
```

Query parameters override the preset:

```
/load?url=cat.jpg&preset=thumb&w=320
```

Here the width is 320, and the height and format still come from `thumb`.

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
- a request that adds transform parameters of its own (`w`, `f`, `q` and so on) gets `403`,
  even alongside a valid preset;
- `allowed_presets` limits which presets are usable; an unlisted one gets `403`.

See the full list of policy keys in the [configuration reference](/reference/configuration/#origin-policy).

## Presets and the cache

Presets are resolved before the cache key is built. Two requests that end up with the same
final parameters share a cache entry, whether one used a preset and the other did not.
