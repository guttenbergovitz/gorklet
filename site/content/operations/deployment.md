+++
title = "Deployment"
description = "Run the container behind a reverse proxy or CDN, with a config file, a cache volume and secrets from the environment."
weight = 1
+++

## The container

```bash
docker run -d --name gorklet \
  -p 127.0.0.1:9876:9876 \
  -v "$PWD/gorklet.toml:/etc/gorklet/gorklet.toml:ro" \
  -v "$PWD/assets:/srv/assets:ro" \
  -v gorklet-cache:/var/cache/gorklet \
  -e GORKLET_SIGNING_SECRET="$SIGNING_SECRET" \
  -e GORKLET_CLEANUP_TOKEN="$CLEANUP_TOKEN" \
  ghcr.io/guttenbergovitz/gorklet:1.1.0
```

Things to notice:

- **Pin a version.** `latest` moves. Use a release tag in production.
- **Publish on localhost**, and put a reverse proxy or a CDN in front. Do not expose the port
  directly.
- **Mount your config** over `/etc/gorklet/gorklet.toml`. The image ships a default that listens on
  all interfaces with metrics off.
- **Mount the cache** as a named volume, so restarts keep it. A cold cache is expensive; see
  [caching](/guide/caching/).
- **Secrets go in the environment**, not in the mounted file.

## Compose

The same, as a Compose file:

```yaml
services:
  gorklet:
    image: ghcr.io/guttenbergovitz/gorklet:1.1.0
    restart: unless-stopped
    ports:
      - "127.0.0.1:9876:9876"
    volumes:
      - ./gorklet.toml:/etc/gorklet/gorklet.toml:ro
      - ./assets:/srv/assets:ro
      - cache:/var/cache/gorklet
    environment:
      GORKLET_SIGNING_SECRET: ${GORKLET_SIGNING_SECRET}
      GORKLET_CLEANUP_TOKEN: ${GORKLET_CLEANUP_TOKEN}
    healthcheck:
      test: ["CMD", "/gorklet", "version"]
      interval: 30s
      timeout: 3s
volumes:
  cache:
```

The image is distroless, so there is no shell, curl or wget in it. The health check above uses
the binary itself, which only proves the binary starts. For a real liveness check, probe
`GET /healthz` from outside the container.

## Behind a reverse proxy

gorklet does not terminate TLS and does not do rate limiting. Put something in front that does:

- **TLS** at the proxy.
- **Caching** at a CDN, keyed on the full URL including the query string. The `Cache-Control`
  header is long and `immutable` by default, which suits a CDN.
- **Rate limits** per client, if the public can reach the endpoint.

The CDN must pass the query string through unchanged, `sig` and `exp` included. Parameter order
does not matter to the signature, which is computed over a sorted form, so a CDN that reorders
parameters is safe. One that drops or rewrites a parameter is not.

If you negotiate formats (`accept_negotiation = true`), the CDN must vary on `Accept`, or it will
serve a WebP to a client that cannot read it.

## Metrics

Metrics are off in the container's default config. To scrape them, mount a config with
`metrics_enabled = true`, keep the port on a private network and scrape `/metrics`. See
[observability](/operations/observability/).

## Upgrading

See [upgrading](/operations/upgrading/). In short: read the changelog, run `-check` against the
new version with your config, then roll it out. Expect a cold cache after an upgrade.

## Checklist

- [ ] A release tag, not `latest`
- [ ] Config validated with `-check` in CI
- [ ] Secrets in the environment, with a long random signing secret
- [ ] `allowed_hosts` short, and no single-label wildcards
- [ ] Cache on a volume, with a sized budget (`max_total_bytes`) or a plan for disk
- [ ] Port bound to localhost or a private network, behind a proxy
- [ ] Metrics scraped, and alerts on `gorklet_backpressure_rejections_total`
- [ ] `max_animation_frames` set to what your traffic can afford, if you use `resize`
