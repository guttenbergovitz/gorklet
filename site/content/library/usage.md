+++
title = "Usage"
description = "Transform an image in Go: the API, its limits and errors, what it does not do, and a worked example."
weight = 1
+++

## Install

```bash
go get github.com/guttenbergovitz/gorklet@v1.4.0
```

Requires Go 1.27.5 or later. Pure Go, no cgo.

## One call

```go
package main

import (
	"os"

	"github.com/guttenbergovitz/gorklet/pkg/gorklet"
)

func main() {
	src, err := os.ReadFile("photo.jpg")
	if err != nil {
		panic(err)
	}

	res, err := gorklet.Transform(src, "w=400&fit=cover&gravity=fp:0.5:0.3&f=webp&q=80", gorklet.DefaultLimits())
	if err != nil {
		panic(err)
	}

	os.WriteFile("thumb.webp", res.Bytes, 0o644)
	// res.Format == "webp", res.Width == 400, res.Height == 400 for a cover crop
}
```

`query` takes the same parameters as the server's `/load`, without `url`, `preset`, `wm`, `sig` and
`exp`. Parameters and their ranges are in the [request reference](/guide/requests/). The rest of
the server-side features, such as presets and origins, are not part of the library.

## The result

```go
type Result struct {
	Bytes  []byte // the encoded image
	Format string // "jpeg", "png", "webp", "gif" or "avif"
	Width  int
	Height int
}
```

## Limits

```go
type Limits struct {
	MaxTargetDimension int   // caps requested width and height, after dpr scaling
	MaxSourceDimension int   // caps each axis of the source
	MaxPixels          int64 // caps source and output pixels
	MaxAnimationFrames int   // caps frames of an animated GIF resized to GIF
	MaxDecodedBytes    int64 // caps an animation's estimated memory: frames x (source + output) pixels
}
```

`gorklet.DefaultLimits()` returns the server's defaults. A zero value in the first four fields is
refused with an error, so a forgotten field cannot quietly disable a guard. A zero `MaxDecodedBytes`
means the default of 1 GiB (`gorklet.DefaultMaxDecodedBytes`), so older callers keep working and the
guard still applies. Start from `DefaultLimits()` and lower what you need.

## Errors

Compare with `errors.Is`:

| Error | When |
| --- | --- |
| `gorklet.ErrInvalidQuery` | The query is malformed, has no `f`, or a value is out of range. |
| `gorklet.ErrUnsupportedMedia` | The source is not a decodable image, or is corrupt. |
| `gorklet.ErrTooLarge` | The source, the output or the animation exceeds a limit. |
| `gorklet.ErrWatermarkUnsupported` | The query names a watermark. |

Other errors are returned as they are, and are worth logging: they usually mean an encoder failed.

## Animated GIFs

With `f=gif` and an animated GIF source, every frame is resized and an animated GIF is returned,
with delays and loop count kept. With any other `f`, only the first frame is used. This matches
the server's `animation_policy = "resize"`. See [animations](/guide/animations/) for the cost.

## What it does not do

- **Watermarks.** Loading watermark files is the server's job. Requests that name one are refused.
- **Origins and fetching.** Pass the bytes in. You own the network.
- **Caching.** Each call does the work. Cache the result yourself if you call it repeatedly with
  the same input.
- **Concurrency limits.** Calls are safe to make concurrently, and hold no state between calls. Bound
  the number of concurrent calls yourself; a transform is CPU-bound and memory-hungry.
- **Presets and policies.** They belong to the server's config.

## Memory

A call holds the decoded source, a working copy and the output. For a 6000×4000 source that is
roughly 200 MB at peak. Pass `MaxPixels` and `MaxSourceDimension` that your process can afford, and
run fewer calls at once than you have CPUs if your images are large.

## Compatibility

The library and the server run the same pipeline, so a query gives the same pixels in both. The
differences are the ones listed in [compatibility](/reference/compatibility/), including the JPEG
decoder difference.
