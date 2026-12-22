# Architecture Decision Records

Decisions for gorklet, a Go implementation of murklet (see ../../PLAN.md).

| ADR | Title | Status |
| --- | --- | --- |
| [0001](0001-go-port-with-murklet-parity.md) | Go port with murklet compatibility as the target | Accepted |
| [0002](0002-pure-go-image-engine.md) | Pure-Go image engine without cgo | Accepted |
| [0003](0003-compatibility-contract.md) | Compatibility contract and how it is measured | Accepted |
| [0004](0004-toml-configuration-and-secrets.md) | Strict TOML configuration; secrets from the environment | Accepted |
| [0005](0005-prometheus-without-client-library.md) | Prometheus metrics without client_golang | Accepted |
| [0006](0006-cache-versioning.md) | Cache identity and implementation versioning | Accepted |
| [0007](0007-animated-resize.md) | Animated GIF and WebP resizing is a post-parity extension, GIF first | Accepted (GIF phase) |
| [0008](0008-public-transform-package.md) | A small public package for transforms, without the server | Accepted (additive step) |

New decisions start from [0000-template.md](0000-template.md). Number them in order; change status rather than deleting a record.
