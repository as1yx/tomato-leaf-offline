package vision

import (
	"image"
	"math"
)

// resizeVariant selects the rounding behaviour of the two dimensional
// bilinear resize. OpenCV uses five fractional bits and a fixed point
// intermediate, the variants below reproduce the candidate behaviours.
type resizeVariant int

const (
	// variantTruncate truncates the fractional weight and truncates the
	// final result.
	variantTruncate resizeVariant = iota
	// variantRound truncates the fractional weight and rounds the final
	// result to the nearest value.
	variantRound
	// variantRoundWeight rounds the fractional weight and truncates the
	// final result.
	variantRoundWeight
	// variantRoundBoth rounds the fractional weight and the final result.
	variantRoundBoth
)

// resizeBilinear reproduces the OpenCV INTER_LINEAR behaviour used by
// reference/infer.py:
//
//	fx    = (i + 0.5) * (src/dst) - 0.5
//	alpha = frac(fx) * 32          (five fractional bits)
//	weights = (32 - alpha, alpha)
//
// The horizontal pass keeps the weighted sum in one thirty second units,
// the vertical pass combines two rows and divides by 1024.
func resizeBilinear(src *image.RGBA, srcW, srcH, dstW, dstH int) *image.RGBA {
	return resizeBilinearVariant(src, srcW, srcH, dstW, dstH, variantRound)
}

// resizeBilinearVariant implements the resize with a selectable rounding.
func resizeBilinearVariant(src *image.RGBA, srcW, srcH, dstW, dstH int, variant resizeVariant) *image.RGBA {
	if srcW == dstW && srcH == dstH {
		return src
	}
	xs, xa := buildTable(srcW, dstW, variant)
	ys, ya := buildTable(srcH, dstH, variant)

	// Horizontal pass: every row keeps the weighted sum in 1/32 units.
	rows := make([][]int32, srcH)
	for y := 0; y < srcH; y++ {
		base := y * src.Stride
		row := make([]int32, dstW*4)
		for x := 0; x < dstW; x++ {
			sx := xs[x]
			w0 := int32(32 - xa[x])
			w1 := int32(xa[x])
			i0 := base + sx*4
			// The second tap is clamped to the last column of the row.
			sx1 := sx + 1
			if sx1 > srcW-1 {
				sx1 = srcW - 1
			}
			i1 := base + sx1*4
			for c := 0; c < 4; c++ {
				row[x*4+c] = int32(src.Pix[i0+c])*w0 + int32(src.Pix[i1+c])*w1
			}
		}
		rows[y] = row
	}

	out := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	for y := 0; y < dstH; y++ {
		sy := ys[y]
		w0 := int32(32 - ya[y])
		w1 := int32(ya[y])
		r0 := rows[sy]
		// The second tap is clamped to the last row.
		sy1 := sy + 1
		if sy1 > srcH-1 {
			sy1 = srcH - 1
		}
		r1 := rows[sy1]
		dst := out.Pix[y*out.Stride : (y+1)*out.Stride]
		for x := 0; x < dstW*4; x++ {
			v := r0[x]*w0 + r1[x]*w1
			if variant == variantRound || variant == variantRoundBoth {
				v += 512
			}
			v >>= 10
			if v < 0 {
				v = 0
			} else if v > 255 {
				v = 255
			}
			dst[x] = uint8(v)
		}
	}
	return out
}

// buildTable returns the source offset and the five bit fractional weight
// for every destination index of one axis. The rules follow OpenCV: the
// offset is floored, an offset below zero is pulled to the first pixel and
// an offset at or behind the last pixel is pulled to the second last one so
// that the second tap of the interpolation always stays inside the image.
func buildTable(srcSize, dstSize int, variant resizeVariant) ([]int, []int) {
	scale := float64(srcSize) / float64(dstSize)
	ofs := make([]int, dstSize)
	alpha := make([]int, dstSize)
	last := srcSize - 2
	if last < 0 {
		last = 0
	}
	for i := 0; i < dstSize; i++ {
		fx := (float64(i)+0.5)*scale - 0.5
		sx := int(math.Floor(fx))
		// Only the fractional part of the source position carries the
		// interpolation weight.
		frac := fx - float64(sx)
		if sx < 0 {
			sx = 0
			frac = 0
		}
		if sx > last {
			sx = last
			frac = 0
		}
		ofs[i] = sx
		a := 0
		if variant == variantRoundWeight || variant == variantRoundBoth {
			a = int(frac*32 + 0.5)
		} else {
			a = int(frac * 32)
		}
		if a < 0 {
			a = 0
		}
		if a > 32 {
			a = 32
		}
		alpha[i] = a
	}
	return ofs, alpha
}
