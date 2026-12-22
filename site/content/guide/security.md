+++
title = "Security"
description = "The threat model, the guards that exist, the ones you have to configure, and what gorklet does not protect against."
weight = 11
+++

An image proxy is a program that makes outbound requests on behalf of whoever can reach it, and
parses untrusted files. Both are classic ways to get into trouble. This page lists what gorklet
does about each, and what is left to you.

## Outbound requests (SSRF)

The HTTP origin is the risky one. Without guards, `url=http://169.254.169.254/` asks a cloud
metadata service on your behalf, and `url=http://10.0.0.5/` asks something on your internal
network.

gorklet's guards:

- **Deny by default.** Off until enabled, and then only `allowed_hosts` are reachable.
- **DNS pinning.** The name is resolved once, and the connection goes to that address. A host that
  changes its answer between the check and the connect cannot redirect the request.
- **Redirects are re-checked.** Each hop is validated against the allowlist and the IP rules.
- **IP classes refused.** Loopback, private, link-local and similar ranges. Tunnelling addresses
  (Teredo, 6to4) are classified by the IPv4 they carry, so an embedded private address does not
  slip through.
- **Single-label wildcards refused.** `*.com` fails validation.

What is left to you: keep `allowed_hosts` short, and do not add hosts you do not control.

## Local files

Paths are resolved inside `root` through an `os.Root`. `..` and symlinks that point outside are
refused. A path that looks safe in the URL cannot read `/etc/passwd`.

Keep `root` to a directory that contains only images. The local origin will serve anything that
decodes, including files you forgot were there.

## Untrusted images

Decoding is where image parsers usually break. gorklet:

- reads the header first, and refuses images over `max_source_dimension`, `max_decoded_pixels` and
  `max_input_bytes` before allocating pixel memory;
- bounds the output size as well, so a small input cannot ask for a huge output;
- bounds animations by frame count and charges their memory to the decoded budget;
- runs with no cgo, so there is no C library to exploit through a bad file.

Decompression bombs are a guard, not a guarantee. Set the limits for your memory, not for your
hopes.

## Secrets and tokens

- `GORKLET_SIGNING_SECRET`, `GORKLET_CLEANUP_TOKEN`, and the AWS credentials should come from the
  environment or a secret manager, not from the config file that goes into version control.
- The cache endpoints need `X-Cache-Cleanup-Token`. Without a configured token they are closed.
  Use a long random value.
- Logs do not contain query strings. Upstream URLs can carry tokens, so they are logged without
  the query.

## Metrics and exposure

`/metrics` is off in the container's default config, because it listens on all interfaces. Turn it
on only behind a network boundary.

The container runs as a non-root user (UID 65532) on a distroless base, with no shell.

## Dependencies

The build runs `govulncheck` as part of the quality gate, against the Go toolchain and the
module graph. Dependencies are pinned in `go.sum`. Pin the image by digest in production if you
want reproducible deployments.

## What gorklet does not protect against

- **A signed URL leaking.** A signature stops tampering, not sharing. Use `exp` for links that
  should not last.
- **Abuse within your allowlist.** If a host you allowed serves something you do not want, the
  proxy will serve it. Origins and policies are the control here.
- **Denial of service through many small requests.** Gates and queues bound the work, and return
  `503` when full. They do not rate-limit a single client. Put a CDN or a reverse proxy in front
  for that.
- **Bugs in encoders and decoders.** Mitigated by the limits and by pure-Go code, not eliminated.

If you find a vulnerability, please report it privately through a GitHub security advisory on the
repository, rather than in a public issue.
