+++
title = "Formats and encoding"
description = "What goes in, what comes out, what each encoder does to pixels and bytes, and where gorklet differs from murklet."
weight = 2
+++

## Inputs

gorklet decodes **JPEG, PNG, GIF and WebP**, including animated GIF and animated WebP, which
are governed by [animation_policy](/guide/animations/). Header-only checks run first, so an
oversized image is refused before any pixel memory is reserved.

AVIF is an **output** format only. gorklet can encode AVIF, but it does not decode it. If you
need AVIF sources, convert them upstream.

## Outputs

| `f` | Encoder | Notes |
| --- | --- | --- |
| `jpeg` / `jpg` | Built-in baseline encoder, 4:4:4 chroma | See below. Uses `q`. Flattens alpha onto `bg`, or drops it. |
| `png` | Go standard library | Lossless. Pixels match murklet exactly. |
| `webp` | `go-webp/v2` (libwebp in pure Go) | Lossless path is exact; lossy uses `q`. |
| `gif` | Standard library with a quantiser | 256 colours, exact palette when the image has 256 or fewer. Otherwise NeuQuant. |
| `avif` | `gav1d` | Encode only, speed 6. Uses `q`. |

## JPEG and why it is special

Go's standard library writes JPEG with 4:2:0 chroma subsampling. murklet writes 4:4:4, which
keeps colour edges sharp. Sharp coloured edges are exactly what you notice first in a
thumbnail, so gorklet ships its own baseline encoder in `internal/jpegenc` with 4:4:4.

The cost is speed. Encoding a 1600×900 image takes about 38 ms, against roughly 15 ms for the
standard library. The forward DCT uses the AAN factorisation, which is what libjpeg uses.

Decoding is a separate matter. murklet decodes JPEG with `zune-jpeg`, and gorklet uses the Go
standard library. On dense detail at full resolution this shows up as a 35–37 dB difference
in decoded pixels. At 120–200 px it is 48–51 dB. The difference is recorded and accepted; see
[compatibility](/reference/compatibility/).

## ## Quality

`q` is 1 to 100 for lossy formats. The same number does not mean the same thing across
encoders, so if you compare file sizes between gorklet and murklet, compare at equal visual
quality, not at equal `q`.

## Alpha

- **PNG and WebP** keep alpha.
- **JPEG** has no alpha. Pass `bg` to flatten onto a colour, or accept that transparent pixels
  become black. murklet drops alpha in the same way.
- **GIF** is 1-bit transparency. Partially transparent pixels become either opaque or
  transparent. The quantiser reserves an entry for transparency.

Resampling is done on premultiplied alpha, so edges of transparent images do not pick up a
dark fringe. This follows fast_image_resize, which murklet uses.

## Bytes will differ

Even when the pixels match, the bytes will not. Each encoder is a different implementation. For
one lossless WebP the two outputs were 80 kB and 104 kB (see [PLAN.md](https://github.com/guttenbergovitz/gorklet/blob/develop/PLAN.md)).
Do not write tests that compare bytes with murklet. Compare decoded pixels, with PSNR, as the
compatibility harness does.

## Content negotiation

With `accept_negotiation = true` in `[server]`, a request without `f` picks a format from the
`Accept` header. The response carries `Vary: Accept`. Leave it off if your CDN does not vary on
`Accept`, or you will get the wrong cache entry.
