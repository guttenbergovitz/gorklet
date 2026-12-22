+++
title = "Upgrading"
description = "How releases are numbered, what the 1.x promise covers, what an upgrade clears, and how to check a config before you roll it out."
weight = 4
+++

## Versioning

gorklet follows [semantic versioning](https://semver.org/). The first stable release is 1.0.0.

- **Patch** (1.0.x): fixes, no change in behaviour you can rely on.
- **Minor** (1.x.0): new features that do not break existing use. Adding a parameter, an
  origin option or a package is minor.
- **Major** (2.0.0): changes that break something you depend on. A major release is announced in
  the changelog, and gets a new module path for Go users.

## What 1.x promises

The [changelog](https://github.com/guttenbergovitz/gorklet/blob/develop/CHANGELOG.md) states the
promise in full. In short, after 1.0.0 these do not change in breaking ways without a major
version:

- The HTTP API: endpoints, parameters, headers and error statuses.
- The configuration keys, their defaults and their validation.
- The cache layout and canonical keys.
- The command-line interface.

Not promised: the internal packages (they are not importable anyway), the exact bytes of lossy
output between releases, and the exact output of animated GIF resize, which may improve. Pixel
quality is measured against murklet, and may change within the accepted differences.

## What an upgrade clears

A new version that changes output bytes or pixels bumps the render version. On first start, the
cache is cleared. Expect a cold cache, and plan the extra load on your origins.

Changing `animation_policy` clears the cache once too. See [caching](/guide/caching/).

## Before you upgrade

1. Read the changelog between your version and the new one.
2. Validate your config against the new binary, without starting it:

   ```bash
   docker run --rm -v "$PWD/gorklet.toml:/etc/gorklet/gorklet.toml:ro" \
     ghcr.io/guttenbergovitz/gorklet:1.4.0 -config /etc/gorklet/gorklet.toml -check
   ```

   Unknown keys and out-of-range values fail here, with the key named.
3. Try the new version on a copy of the cache directory, or on a staging instance, with your most
   common URLs.
4. Roll out. Watch the hit ratio and the `503` rate for the first hour.

## Changes that affect operations since 1.1

These are the releases where what you see in production can change. Read them before you roll
forward from 1.1.x.

- **1.4.0: allowlisted hosts need a port to leave 80 and 443.** `allowed_hosts` entries now admit
  only the default ports. An origin on another port needs `host:port` in the list, or its requests get
  `403`. Check this before you upgrade.
- **1.4.0: passthrough honours transforms.** Under `animation_policy = "passthrough"` only a bare
  request returns the animation unchanged. A request with a preset, a watermark or a transform gets a
  transformed result.
- **1.4.0: `/metrics` can require a token.** Set `metrics_token` and configure your scraper's bearer
  token. Without it the endpoint stays open, and a warning appears at startup on a non-loopback bind.

- **1.2.2: `-check` is read-only.** It validates the config and exits, and no longer clears the
  cache. Run it against a live cache as often as you like.
- **1.2.2: overlapping `cache.dir` is refused.** If `cache.dir` is the origin root, inside it, or
  above it, startup fails with a message that names both paths. Move the cache before upgrading.
- **1.3.0: transforms have a deadline.** `transform_deadline_secs` (default 30) bounds the work
  once a transform holds a slot. A request that runs past it gets `504`. If your slowest legitimate
  requests take longer than 30 seconds, raise the value before you roll out.
- **1.3.0, library: animations have a memory cap.** `pkg/gorklet` refuses an animation whose
  estimated memory exceeds `MaxDecodedBytes` (default 1 GiB) with `ErrTooLarge`. A zero value means
  the default.

## Rolling back

Downgrading is safe for the cache only if the render version matches the old version, which it
usually does not. The cache is cleared again on the way back. Keep the old image tag available
until you are sure.
