+++
title = "Watermarks"
description = "Naming watermark files in the config, placing them with a query, and what changing a watermark file does to the cache."
weight = 5
+++

A watermark is a PNG that gets composited onto the output. You name it in the config, and
clients refer to it by name.

## Defining one

```toml
[watermarks]
logo = "/srv/brand/logo.png"
sale = "/srv/brand/sale-badge.png"
```

Watermark files are read once, at startup. A file that is missing or unreadable stops the
server from starting, so you find out before a client does.

## Using one

```
/load?url=cat.jpg&w=800&wm=logo&wm_pos=se&wm_opacity=60&wm_scale=20
```

| Parameter | Range | Meaning |
| --- | --- | --- |
| `wm` (or `watermark`) | a name from `[watermarks]` | Which watermark. An unknown name is a `400`. |
| `wm_pos` | the `gravity` values | Where it sits. |
| `wm_opacity` | `1` to `100` | Opacity in per cent. |
| `wm_scale` | `5` to `100` | Width of the watermark as a percentage of the image width. |

Watermarks are applied after the pixel filters, so a `grayscale` does not turn the logo grey.

## A default per origin

An origin can always watermark, even when the request does not ask:

```toml
[origins.http.policy]
default_watermark = "logo"
```

A request that names a watermark uses that one instead of the default.

## Changing a watermark file

When you replace the file at a watermark's path, the next start notices and clears the whole
cache. Variants do not record which watermark they used, so there is no way to clear only the
affected ones. Replace watermarks at a quiet time, or version the file name (`logo-2026.png`) and
switch the config.

## The library does not load watermarks

`pkg/gorklet` refuses requests that name a watermark, with `ErrWatermarkUnsupported`. Loading
files is a server concern. See [library usage](/library/usage/).
