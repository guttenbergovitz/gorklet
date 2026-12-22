+++
title = "Origins"
description = "Where source images come from: a local folder, an allowlisted HTTP host, or an S3 bucket, and the policy each one can carry."
weight = 7
+++

An origin is where `url=` points. Each one is a separate section in the config, and each can
carry its own [policy](#policy). Three exist.

## Local

```toml
[origins.local]
enabled = true
root = "/srv/assets"
```

Local paths are relative to `root`. `url=photos/cat.jpg` reads `/srv/assets/photos/cat.jpg`.

Paths cannot escape `root`. `..` segments are refused with `403`, and symlinks are not followed
out of the root: the lookup runs through an `os.Root`, so a symlink pointing outside it fails.

The local origin is on by default, with `root = "./assets"`. Turn it off if you only serve
remote images.

## HTTP(S)

```toml
[origins.http]
enabled = true
allowed_hosts = ["img.example.com", "*.cdn.example.com"]
timeout_secs = 15
connect_timeout_secs = 5
max_redirects = 5
```

HTTP origins are off by default, and **deny by default** once enabled: a host must be on
`allowed_hosts` or the request gets `403`. Rules:

- An entry is an exact host name, or `*.` followed by a domain with at least two labels.
  `*.com` and similar single-label wildcards are refused at startup, because they would allow
  most of the internet.
- An entry may name a port: `cdn.example.com:8443`. Without one, only the default ports 80 and
  443 are reachable. A URL on any other port gets `403`, even when its host is listed. This keeps
  an allowed name from being used to probe services on other ports.
- The host is resolved once, and the connection is made to that address (DNS pinning). A
  second lookup cannot send the connection somewhere else.
- Redirects are followed up to `max_redirects`, and each target is checked against the
  allowlist and the IP rules again.
- Addresses in private, loopback, link-local and similar ranges are refused. Tunnelling
  addresses (Teredo, 6to4) are classified by the IPv4 they embed.

See [security](/guide/security/) for the reasoning.

## S3

```toml
[origins.s3]
enabled = true
bucket = "photos"
region = "eu-west-1"
prefix = "public/"
timeout_secs = 15
connect_timeout_secs = 5
```

`url=s3://photos/cat.jpg` reads `public/cat.jpg` from the bucket: the prefix is added in front
of the key, with the slashes trimmed.

- **Credentials** come from `access_key_id` and `secret_access_key`, or from the environment
  when those are empty: `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY`. Prefer the environment
  or an instance role. A secret in a config file ends up in backups.
- **Endpoint** is for S3-compatible services. It can be `http` or `https`. Use `https` on
  anything that leaves your network.
- **Path style** (`path_style`) is for services that need it. Leave it unset unless the service
  documentation says otherwise.

Only static keys and `AWS_*` variables are read, as in murklet. Other credential sources are not
read.

## Policy

Each origin can carry a `policy` table. Zero values mean no restriction.

```toml
[origins.http.policy]
presets_only = false
allowed_presets = []
allowed_formats = ["webp", "jpeg"]
max_target_dimension = 2048
default_watermark = "logo"
cache_control = "public, max-age=86400"
```

| Key | Effect |
| --- | --- |
| `presets_only` | Only named presets are allowed. Transform parameters of the request's own get `403`. See [presets](/guide/presets/). |
| `allowed_presets` | Restricts which presets can be used. |
| `allowed_formats` | Output formats this origin may produce. Others get `403`. |
| `max_target_dimension` | A tighter cap than the global one, for this origin only. |
| `default_watermark` | Watermark applied when the request does not name one. |
| `cache_control` | `Cache-Control` for this origin's responses. |

`allowed_formats` also applies to passthrough. An animated GIF served unchanged under
`animation_policy = "passthrough"` is refused on an origin that does not allow GIF output.
