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
     ghcr.io/guttenbergovitz/gorklet:1.1.0 -config /etc/gorklet/gorklet.toml -check
   ```

   Unknown keys and out-of-range values fail here, with the key named.
3. Try the new version on a copy of the cache directory, or on a staging instance, with your most
   common URLs.
4. Roll out. Watch the hit ratio and the `503` rate for the first hour.

## Rolling back

Downgrading is safe for the cache only if the render version matches the old version, which it
usually does not. The cache is cleared again on the way back. Keep the old image tag available
until you are sure.
