# Configuration: `[limits]`

Keys are strict TOML: an unknown key or a value outside its range fails
`gorklet -check` and startup (ADR 0004). Defaults below are those of
`config.Default()`. Run `gorklet -config gorklet.toml -check` to validate a file.

## Admission and size

| Key | Default | Meaning |
| --- | --- | --- |
| `max_input_bytes` | 52428800 (50 MiB) | Largest accepted source. Larger sources get 413. |
| `max_source_dimension` | 16384 | Per-axis limit on the source. Above it, 413. |
| `max_target_dimension` | 8192 | Per-axis limit on requested output. Above it, 400. |
| `max_decoded_pixels` | 50000000 | Source pixels (decompression-bomb guard) and output pixels. Above it, 413. |

## Gates (503 when full)

A request waits for a slot up to `transform_queue_timeout_secs`. If the gate is still
full, the request gets 503.

| Key | Default | Meaning |
| --- | --- | --- |
| `max_concurrent_transforms` | 8 | CPU transforms running at once. |
| `max_concurrent_fetches` | 32 | Origin fetches running at once. |
| `max_pending_transforms` | 64 | Requests allowed to wait for a transform slot. |
| `max_in_flight_source_bytes` | 268435456 (256 MiB) | Raw source bytes held across requests. |
| `max_in_flight_decoded_bytes` | 1073741824 (1 GiB) | Decoded pixel memory held across requests. A request reserves `2 x width x height x 4` bytes. |
| `transform_queue_timeout_secs` | 10 | How long a request waits for a gate slot. |
| `transform_deadline_secs` | 30 | How long one transform may run once it holds a slot. Exceeding it returns `504`. |

### What `transform_queue_timeout_secs` does and does not do

- It bounds the wait for a slot, for fetches, transforms and the byte budgets.
- Once a request holds a transform slot, `transform_deadline_secs` bounds the work. The
  deadline is checked before decoding and before rendering each image or animation frame, so a request
  that runs over stops with `504` and releases its slot.
- The deadline does not interrupt a single decode, resize or encode that is already
  running. A very large still can overrun by the length of that one stage.
- A few expensive requests can still occupy all transform slots for up to the deadline,
  and the rest wait up to 10 s and then get 503.

## Animation

| Key | Default | Meaning |
| --- | --- | --- |
| `animation_policy` | `"first_frame"` | `first_frame`: decode the first frame (default, as murklet). `passthrough`: serve the original bytes unchanged (as murklet). `resize`: resize every frame of an animated GIF when the output format is GIF (gorklet extension, ADR 0007); other output formats keep the first frame. |
| `max_animation_frames` | 100 | Only for `resize`. Valid range 2..1000. An animation with more frames gets 413 before any frame is decoded. |

### Cost of `resize`

Measured on synthetic full-colour content (30 frames, 800×500 source, resized to
400 px): **3.6 s**. At the default of 100 frames the same size costs about 12 s per
request, bounded by `transform_deadline_secs` (see above). Lower `max_animation_frames` if
this is too slow for your traffic.

A change of `animation_policy` clears the variant cache once at the next start (the
render marker records the policy).
