+++
title = "Signing and expiry"
description = "Protect transform URLs from tampering and abuse with an HMAC signature, optionally with an expiry, and how to generate one."
weight = 9
+++

Without a signature, anyone who can reach gorklet can ask for any size, format or filter. That
is fine on a private network and a bad idea on the open internet. Signing lets you hand out URLs
that only your application can make.

Signing is optional. It is on when a secret is set.

## Setting the secret

Prefer the environment:

```bash
export GORKLET_SIGNING_SECRET="$(openssl rand -hex 32)"
```

`GORKLET_SIGNING_SECRET` overrides `signing_secret` in the file, so the file can stay in version
control. Use at least 32 random bytes. A short secret is a short password.

## How the signature works

1. Take every query parameter except `sig`.
2. Sort them by key, then by value, and encode them as a form (`application/x-www-form-urlencoded`).
3. Compute HMAC-SHA256 of that string with the secret.
4. Put the lowercase hex digest in `sig`.

gorklet does the same on every request and compares the two in constant time. Any change to a
parameter, including the source `url`, changes the signature.

## Generating one

From the command line, with the same config and secret:

```bash
gorklet sign 'url=photos/cat.jpg&w=400&f=webp' gorklet.toml
```

Append the printed value as `&sig=…`. Generate URLs in your application with the same algorithm,
or call this from a build step for static pages.

## Expiry

Add `exp` with a Unix timestamp in seconds, and include it in what you sign:

```
url=photos/cat.jpg&w=400&f=webp&exp=1767139200
```

After the timestamp, the request gets `401` with `signature expired`. Expiry is covered by the
signature, so nobody can extend it by editing the URL.

Use expiry for links that should not outlive a page view, such as signed links in an email. For
public assets, skip it, and rely on the cache.

## Errors

| Status | Body | Cause |
| --- | --- | --- |
| `401` | `signature required or invalid` | No `sig`, or it does not match. |
| `401` | `signature expired` | `exp` is in the past. |

Clients should not retry these. A new URL needs a new signature.

## What signing does not cover

- The signature covers the query, not the response. It does not stop someone from caching a
  signed URL and serving it elsewhere. It does stop them from making a new one.
- It does not restrict *which* sources are allowed. Origins and their policies do that. See
  [origins](/guide/origins/).
