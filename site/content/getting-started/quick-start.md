+++
title = "Quick start"
description = "Serve a local folder of images, make a resized WebP, and see what the cache did."
weight = 3
+++

This takes about five minutes. You will serve a folder of images from disk, ask for a resized
WebP, and check that the second request came from the cache.

## 1. A config file

Create `gorklet.toml` next to a folder called `assets` with one image in it:

```toml
[server]
bind = "127.0.0.1:9876"

[cache]
dir = "./cache"

[origins.local]
enabled = true
root = "./assets"
```

Every key is optional except what you want to change. The file is parsed strictly, so a typo
fails at startup, not silently. Full list in the [configuration reference](/reference/configuration/).

## 2. Validate it

```bash
bin/gorklet -config gorklet.toml -check
```

`-check` loads the file, runs every validation rule and exits. Use it in CI before you deploy.

## 3. Run it

```bash
bin/gorklet -config gorklet.toml
```

## 4. Ask for an image

```bash
curl -s 'http://127.0.0.1:9876/load?url=photo.jpg&w=400&f=webp' -o out.webp -D -
```

The `-D -` prints the response headers. You should see `X-Cache: MISS` and a `Content-Type` of
`image/webp`. Run the same command again and you get `X-Cache: HIT`, and the file is served
straight from disk.

## 5. Try a few more

```bash
# Square crop, centred on the face, sharpened a little
curl -s 'http://127.0.0.1:9876/load?url=photo.jpg&w=200&h=200&fit=cover&gravity=fp:0.5:0.3&sharpen=1&f=jpeg&q=82' -o thumb.jpg

# Greyscale PNG at 2x density, for a retina slot
curl -s 'http://127.0.0.1:9876/load?url=photo.jpg&w=300&dpr=2&grayscale=true&f=png' -o grey.png
```

Parameters are explained in [requests](/guide/requests/), and the formats in
[formats](/guide/formats/).

## 6. Look at what happened

Turn on the extended headers to see sizes and the filter that was used:

```toml
[server]
diagnostic_headers = true
```

Restart, make a fresh request (a MISS), and you get `X-Original-Width`, `X-Processed-Width`,
`X-Size-Reduction` and friends. They are added on a MISS only, because a HIT does not do the
work. See [responses](/guide/responses/).

## Next

- Put a signature in front of it before it faces the internet: [signing](/guide/signing/).
- Read [security](/guide/security/) before you point it at remote origins.
- Deploy the container: [deployment](/operations/deployment/).
