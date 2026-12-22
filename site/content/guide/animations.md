+++
title = "Animations"
description = "What happens to animated GIF and WebP sources: first frame, passthrough, or frame-by-frame resize, with the cost and limits of each."
weight = 6
+++

An animated source has more than one frame, so there is a question to answer before any
resize: what should the output be? gorklet answers it with `animation_policy`, in the
`[limits]` section.

```toml
[limits]
animation_policy = "first_frame"   # "first_frame" (default), "passthrough" or "resize"
max_animation_frames = 100         # only used by "resize"
```

## first_frame (default)

The first frame is decoded and processed like a still image, and the output is a still image.
This is what murklet does, and it is the default so that nothing changes for existing setups.

For animated WebP, the first frame is composed onto the canvas at its offset, with transparent
black as the background, as murklet's decoder does.

## passthrough

The original bytes are served unchanged. No resize, no filters, no watermark. The response is the
source's format, not the requested one, and the `Content-Type` says so.

Use it when clients need the animation and you do not transform animated content. The
`allowed_formats` policy still applies: a format the origin does not allow is refused with `403`.

## resize (gorklet extension)

Every frame of an animated GIF is resized and the result is an animated GIF. Frame delays and the
loop count are kept.

```
/load?url=loader.gif&w=200&f=gif
```

Some things to know before turning it on:

- **Only GIF output.** With any other `f`, the request gets the first frame, as with `first_frame`.
  Animated WebP is not resized; it is served as its first frame or passed through.
- **Frame cap.** An animation with more frames than `max_animation_frames` (default 100, between
  2 and 1000) gets `413` before any frame is decoded.
- **Memory.** Every frame is decoded, so memory grows with the frame count. The decoded-memory
  budget is charged for all frames up front, and a request that does not fit waits or gets `503`.
- **Quantisation per frame.** Each frame gets its own 256-colour palette. Colours can shift
  slightly between frames. A shared palette would look steadier but costs more to compute, and
  is not implemented.
- **Full-frame output.** Every output frame covers the whole canvas and uses disposal "none", so
  transparent pixels in a later frame show what was drawn before them. Test with your own
  animations if transparency matters to you.

### Cost

On synthetic full-colour content, 30 frames at 800×500 resized to 400 px took **3.6 seconds**.
At the default cap of 100 frames, the same size is about 12 seconds per request. There is no
run-time limit beyond `transform_deadline_secs` (see [capacity](/operations/capacity/)), so a large animation holds
a transform slot for that long.

If that is too slow for your traffic, lower `max_animation_frames`, or resize animations upstream
and serve the result with `passthrough`.

The full decision is in [ADR 0007](/reference/decisions/).
