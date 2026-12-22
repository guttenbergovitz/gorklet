+++
title = "Alternatives"
description = "How gorklet compares with other image proxies, and when a different one is the better choice."
weight = 4
+++

There are good image proxies besides gorklet. Choosing one is mostly about URL style, the image
library underneath, and what else you need from the platform. This page is an honest comparison, as
far as we can state facts about projects we do not run.

We have not benchmarked the others. Where we say something is faster or lighter, we are speaking
about our own measurements, or about what the project itself documents.

## At a glance

| | gorklet | murklet | imgproxy | imagor | thumbor |
| --- | --- | --- | --- | --- | --- |
| Language | Go | Rust | Go | Go | Python |
| Image library | Pure Go | Pure Rust | libvips | libvips | Pillow and others |
| cgo required | No | No | Yes (libvips bindings) | Yes (libvips bindings) | Not applicable |
| URL style | Query string | Query string | Path-based options | Path-based filters | Path-based filters |
| Request signing | HMAC-SHA256, optional `exp` | HMAC-SHA256 | HMAC key and salt | HMAC, thumbor-compatible option | HMAC |
| Animated GIF resize | Yes (opt-in) | No | See project docs | See project docs | See project docs |
| Library use | `pkg/gorklet` | Crate | See project docs | Go package | Python package |

Rows describe design, not measurements, and some cells are left to the project docs on purpose.
Check the current docs of any project before you decide, since they move.

## Choose gorklet if

- You want one static Go binary or a small container, with no native libraries.
- You want query-string URLs that match murklet's contract, so you can move between them.
- You want per-origin policies and a plain config file that `-check` validates before deploy.
- You want the transform pipeline as a Go package, without the server.

## Choose murklet if

- You want the same contract with the faster resize path, which uses SIMD. See the
  [benchmarks](/reference/benchmarks/) for the gap.
- You are already running it and it works.

## Choose imgproxy if

- You need libvips' speed or its breadth of formats, and you can ship a C library.
- You like path-based processing options and a mature signing scheme with a key and a salt.
- You want a well-known project with a large user base and a long track record.

## Choose imagor if

- You want a Go service on libvips with a filter chain in the URL, and thumbor-compatible options
  if you are migrating from thumbor.
- You want the storage and studio features that surround it.

## Choose thumbor if

- You already have a Python stack and plugins you depend on.
- You need the filters and detectors of its ecosystem.

## What gorklet does not try to be

It does not render pages, store originals, offer a dashboard, or support video and PDF. If you need
one of those, a different tool, or a combination, is the right answer.
