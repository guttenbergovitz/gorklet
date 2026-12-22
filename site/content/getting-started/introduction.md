+++
title = "Introduction"
description = "What gorklet does, who it is for, and what it deliberately leaves to other tools."
weight = 1
+++

gorklet is an image proxy. You ask for an image with a URL, it fetches the original from
somewhere you trust, transforms it and sends back the result. It resizes, crops, rotates,
filters, watermarks and re-encodes, and it remembers what it has already made so the same
request is cheap the second time.

It is written in Go, uses no cgo, and ships as one static binary or a small container.

## Where it came from

gorklet is a second implementation of [murklet](https://github.com/guttenbergovitz/murklet),
an image proxy written in Rust. murklet defines the HTTP contract: the parameters, the
status codes, the cache layout and the error wording. gorklet implements that contract, and
the goal is that a client cannot tell them apart. Where the two differ, the difference is
written down. See [compatibility](/reference/compatibility/).

You do not need to know murklet to use gorklet. It is only relevant if you are migrating, or
if you want two implementations to cross-check each other.

## Who it is for

- **Front-end and platform teams** who want thumbnails, responsive sizes and format
  negotiation without a build step per image.
- **Operators** who would rather run one small binary than a stack with a native image
  library and a plugin system.
- **Go developers** who want the transform pipeline in their own program. See the
  [library](/library/) section.

## What it does not do

gorklet is deliberately narrow:

- **No uploads and no editing UI.** It transforms images that already exist in a folder,
  behind HTTP, or in an S3 bucket.
- **No accounts, no storage of originals.** It never writes back to the origin.
- **No video, no PDF, no SVG.** Raster images only.
- **No animated resize for every format.** Animated GIF can be resized frame by frame
  (`animation_policy = "resize"`). Animated WebP is served as its first frame or passed
  through unchanged. See [animations](/guide/animations/).
- **No watermark files in the library.** The server loads them from configuration; the
  library does not (ADR 0008).

## A word on speed

It is not the fastest image pipeline you can buy. Resizing is pure Go, without SIMD, so on the same
machine it is about three times slower than murklet's SIMD path for JPEG, and about six times slower
for lossless WebP (see [benchmarks](/reference/benchmarks/)). For most sites the cache does the heavy lifting, and
the first request for each variant is the only expensive one. If you need raw throughput,
measure with your own images first.
