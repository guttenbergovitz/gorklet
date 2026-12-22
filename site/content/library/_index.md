+++
title = "Library"
description = "Use gorklet's transform pipeline from Go, without the server, cache or origins."
weight = 40
+++

`pkg/gorklet` is a small public package. It takes image bytes and a query in the server's syntax,
and returns encoded bytes. No HTTP, no disk cache, no origin fetching, and no global state.

It arrived in 1.1.0. The rest of the internals stay internal, on purpose; see
[ADR 0008](/reference/decisions/).

Start with [usage](usage/).
