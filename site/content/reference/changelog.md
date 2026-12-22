+++
title = "Changelog"
description = "Release history, with the reasons behind each change."
weight = 7
+++

The full changelog is [CHANGELOG.md](https://github.com/guttenbergovitz/gorklet/blob/develop/CHANGELOG.md)
in the repository. The releases page has the notes for each tag and the binaries.

## Recent releases

| Version | Date | Headline |
| --- | --- | --- |
| 1.4.0 | 2026-12-22 | Metrics token; allowlist ports 80 and 443 by default; passthrough honours transforms; WebP axis refused; deadline and timeout fixes. See the changelog. |
| 1.3.2 | 2026-12-22 | Doc comments on the internal packages. No behaviour change. |
| 1.3.1 | 2026-12-22 | Internal refactor to current Go idioms. No behaviour change. |
| 1.3.0 | 2026-12-22 | `transform_deadline_secs`: a transform past its deadline returns `504`. Library animation memory cap (`MaxDecodedBytes`). |
| 1.2.2 | 2026-12-22 | `-check` no longer clears the cache. Startup refuses a `cache.dir` that overlaps the origin root. |
| 1.2.1 | 2026-12-22 | Compatibility harness scores transparency. Server unchanged. |
| 1.2.0 | 2026-12-22 | A derived output axis above `max_target_dimension` is refused with `413`. |
| 1.1.4 | 2026-12-22 | Library: GIF header guard before any canvas. Server: decoded memory charged from the output. |
| 1.1.3 | 2026-12-22 | Documentation site: theme icons and button styling fixed. |
| 1.1.2 | 2026-12-22 | Documentation site uses the seder docs scheme. |
| 1.1.1 | 2026-12-22 | Documentation site published through GitHub Pages. README rewritten. |
| 1.1.0 | 2026-12-22 | Public `pkg/gorklet` package for library use. Additive. |
| 1.0.0 | 2026-12-22 | First stable release. Promises the HTTP API, configuration, cache layout and CLI. |
| 0.1.9 | 2026-12-22 | Animated GIF resize (`animation_policy = "resize"`), with a frame cap. |
| 0.1.8 | 2026-12-22 | Golden pixel tests on real CC0 photographs. |
| 0.1.7 | 2026-12-22 | Faster JPEG encoding, with the AAN DCT. |
| 0.1.6 | 2026-12-22 | 4:4:4 JPEG output, and exact transparent pixels for WebP. |

Versions before 0.1.6 are in the changelog. Most of them are hardening: the limits, the origin
guards, the cache durability and the audit findings.

## Reading the changelog

Each entry says whether a change is additive, a fix or a break. The 1.x promise is listed at the top
of the 1.0.0 entry: what a major version would be needed for, and what is explicitly not promised.
