+++
title = "Decisions"
description = "The architecture decision records behind gorklet, in order, with their status."
weight = 6
+++

Architecture decision records (ADRs) live in the repository under `docs/adr`. Each one records a
decision, the context that forced it and its consequences. New decisions get a new number; old ones
change status rather than disappear.

| ADR | Title | Status |
| --- | --- | --- |
| [0001](https://github.com/guttenbergovitz/gorklet/blob/develop/docs/adr/0001-go-port-with-murklet-parity.md) | Go port with murklet compatibility as the target | Accepted |
| [0002](https://github.com/guttenbergovitz/gorklet/blob/develop/docs/adr/0002-pure-go-image-engine.md) | Pure-Go image engine without cgo | Accepted |
| [0003](https://github.com/guttenbergovitz/gorklet/blob/develop/docs/adr/0003-compatibility-contract.md) | Compatibility contract and how it is measured | Accepted |
| [0004](https://github.com/guttenbergovitz/gorklet/blob/develop/docs/adr/0004-toml-configuration-and-secrets.md) | Strict TOML configuration; secrets from the environment | Accepted |
| [0005](https://github.com/guttenbergovitz/gorklet/blob/develop/docs/adr/0005-prometheus-without-client-library.md) | Prometheus metrics without client_golang | Accepted |
| [0006](https://github.com/guttenbergovitz/gorklet/blob/develop/docs/adr/0006-cache-versioning.md) | Cache identity and implementation versioning | Accepted |
| [0007](https://github.com/guttenbergovitz/gorklet/blob/develop/docs/adr/0007-animated-resize.md) | Animated GIF and WebP resizing as a post-parity extension | Accepted for GIF; WebP open |
| [0008](https://github.com/guttenbergovitz/gorklet/blob/develop/docs/adr/0008-public-transform-package.md) | A small public package for transforms | Accepted (additive step) |

## Reading them

Start with 0001 for the goal, and 0003 for what "compatible" means. 0004 explains why the
configuration is strict and why secrets are not in the file. 0006 is the reason an upgrade can
clear your cache, and 0007 and 0008 are the two most recent additions beyond murklet.
