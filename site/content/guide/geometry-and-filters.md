+++
title = "Geometry and filters"
description = "Worked examples for fit, gravity, density, crops and the pixel filter pipeline, in the order gorklet applies them."
weight = 3
+++

The order of operations is fixed, and it matches murklet:

1. EXIF orientation (JPEG, PNG, WebP)
2. Rotation, then flip
3. Crop, from `fit` and `gravity`
4. Resize
5. Pixel filters, in the order listed in [requests](/guide/requests/#pixel-filters)
6. Watermark
7. Encode

Knowing this helps when a result looks wrong. A `grayscale` before a `blur` gives a different
result from `blur` first, and a watermark is always on top of the filters.

## Fit

Take a 1600×900 photo and ask for a 400×400 box:

| `fit` | Result | Notes |
| --- | --- | --- |
| `fill` | 400×400, stretched | Distorts the aspect ratio. Rarely what you want. |
| `contain` | 400×225, letterboxed in the box | Nothing is cropped. |
| `cover` | 400×400, cropped | Fills the box. Use `gravity` to decide what survives the crop. |
| `scale-down` | 400×225, never enlarged | Like `contain`, but a small image stays small. |

```
/load?url=photo.jpg&w=400&h=400&fit=cover&gravity=fp:0.5:0.3
```

## Gravity

Gravity only matters when the crop removes something. Options:

- `center`
- Compass points: `north`, `ne`, `east`, `se`, `south`, `sw`, `west`, `nw`
- A focal point: `fp:x:y`, where `x` and `y` run from 0 (left or top) to 1 (right or bottom)

`n` and `e` on their own are not accepted; write `north` and `east`.

A focal point is the one to use for portraits. `fp:0.5:0.3` keeps the top third, which is
usually where faces are.

## Density

`dpr` multiplies `w` and `h`. The rest of the pipeline sees the bigger numbers, and the cache
keys on them, so `w=300&dpr=2` and `w=600` are the same variant.

```
/load?url=logo.png&w=120&dpr=2.5&f=webp
```

The result is checked against `max_target_dimension` after scaling. A value that pushes it past
the cap is a `400`, not a silent shrink.

## Filters in combination

```
/load?url=photo.jpg&w=640&f=jpeg&q=80&grayscale=true&contrast=10&sharpen=1
```

Greyscale first, then contrast, then sharpen. The order is fixed by the pipeline, so reordering
the parameters changes nothing. If you need a different order, do two requests.

Duotone and tint are both colour maps. Duotone takes two colours and maps luminance between
them; tint multiplies the image by a colour. For a sepia look, `sepia` is usually the closer
match.

## Rotation and flip

```
/load?url=scan.jpg&rotate=90&flip=h&w=800
```

Rotation is applied before the crop, so `rotate=90&w=800&h=600&fit=cover` crops the rotated
image.
