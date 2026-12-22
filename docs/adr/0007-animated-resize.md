# 0007. Animated GIF and WebP resizing is a post-parity extension, GIF first

## Status

Accepted for phase 1 (GIF). Phase 2 (WebP) is open.

## Context

- murklet resizes only the first frame of animated input. ADR 0001 (murklet) defers multi-frame resizing "for future evaluation" and states that animation is not preserved in v0.1. gorklet matches this: `animation_policy` accepts `first_frame` (default) and `passthrough` (PLAN.md, "Animations").
- Animated resize is therefore new behaviour, not parity. It must not change the default output, and it must not be enabled by a request parameter alone.
- Go standard library: `image/gif` decodes every frame with disposal and local palettes, and `gif.EncodeAll` writes an animated GIF. The GIF path needs no new dependency.
- Animated WebP: `golang.org/x/image/webp` (v0.43.0) decodes the first frame only. The `kolesa-team/go-webp/v2` encoder writes static images. Decoding all frames needs our own RIFF/ANMF demuxer that hands each frame to `vp8`/`vp8l` decoders, plus blend and dispose composition. Encoding animated WebP needs a muxer that the current dependency does not provide.
- Cost driver: decoded memory scales with frames × width × height × 4 bytes. The decoded-memory budget (`max_in_flight_decoded_bytes`, PLAN.md "Decoded-memory budget") must account for all frames, not one.

## Decision

1. Phase 1: animated GIF resize, opt-in.
   - Add `animation_policy = "resize"`. Default stays `first_frame`. Existing configs and cache keys are unchanged.
   - Decode all frames with `image/gif`, compose on a logical-screen canvas honouring disposal, resize each composed frame with the existing FIR path, and re-encode with `gif.EncodeAll`, keeping frame delays and loop count.
   - Limits: a configurable `max_animation_frames` (proposed default 100). Frames beyond it are refused (413), not truncated. Decoded budget is charged per frame before composition.
   - Cache: `resize` output is keyed with the policy in the canonical key, under a new render version (ADR 0006).
2. Phase 2: animated WebP, separate ADR. Not started until phase 1 is measured. It needs a demuxer, and an encoder decision (see Consequences).
3. Out of scope: APNG and AVIF sequences.

## Consequences

- Easier: GIF animation resize needs no new dependency and uses code that already exists (GIF encoder, palette quantiser, FIR resize).
- Harder: GIF quantisation is lossy. Output will not match any reference byte for byte. Visual quality is measured with PSNR per frame, not byte equality.
- Deviation from murklet: a new policy value and new limits. Recorded in PLAN.md ("Animated GIF resize").
- Measured cost (phase 1): 30 frames of 800x500 resized to 400 px take 3.6 s on synthetic full-colour content. Default cap of 100 frames is therefore a worst case of about 12 s per request at that size, with no timeout. Lowering the default or adding a transform timeout is a follow-up decision.
- Risk: animated inputs with many frames multiply CPU time. Time per request must be bounded (the transform timeout is currently absent by design, PLAN.md); this decision does not add one, and that needs its own review.
- WebP phase: an encoder that writes animation, without cgo, is not available today. Phase 2 cannot start until an encoder option is chosen (new dependency with a justification, or limit WebP animation to passthrough).
