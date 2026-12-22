+++
title = "Command line"
description = "The gorklet command: serve, check, version, explain, sign and test-policy."
weight = 3
+++

```
gorklet [-config path] [-check]           serve (default), or validate and exit
gorklet version                           print the version
gorklet explain '<query>' [config]        show the canonical form, the decision and the cache path
gorklet sign '<raw query>' [config]       print the signature for a query
gorklet test-policy <suite.toml> [config] run a policy test suite
```

The config path is taken from the first of these that is set: the `-config` flag, the
`GORKLET_CONFIG` environment variable, then `gorklet.toml` in the working directory.

## Serve

```bash
gorklet -config gorklet.toml
```

Runs the HTTP server until it receives an interrupt.

## Check

```bash
gorklet -config gorklet.toml -check
```

Loads the file, runs every validation rule, prints a one-line summary (the path, the bind address and
the number of presets) and exits `0`. It does not start the listener. Use it in CI and before every
deploy.

## Version

```bash
gorklet version
```

Prints the version the binary was built with. A plain `go build` reports the default; set
`-ldflags "-X main.version=…"` to put the release number in.

## Explain

```bash
gorklet explain 'url=photos/cat.jpg&w=400&f=webp' gorklet.toml
```

Shows what the server would do with the query: the canonical form the cache key is built from, the
resolved preset and policy, and the cache path. Use it to debug a surprising cache miss, or to check
that two spellings of a request share an entry.

## Sign

```bash
gorklet sign 'url=photos/cat.jpg&w=400&f=webp&exp=1767139200' gorklet.toml
```

Prints the lowercase hex HMAC-SHA256 for the query, with the secret from `GORKLET_SIGNING_SECRET` or
`signing_secret`. Append it as `&sig=…`. See [signing](/guide/signing/).

## Test policy

```bash
gorklet test-policy suite.toml gorklet.toml
```

Runs a suite of expected decisions against your policies: for each case, a query and the status it
should get. It is the same suite format as murklet, so one file can test both servers. Use it in CI
to catch a policy change that opens something by accident.
