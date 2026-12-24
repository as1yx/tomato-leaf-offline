package vision

import "image"

// applyOrientation rewrites pixels according to an EXIF orientation value.
// The mapping matches PIL.ImageOps.exif_transpose.
func applyOrientation(src *image.RGBA, orientation int) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	switch orientation {
	case 1, 0:
		return src
	case 2: // mirror horizontally
		return flipX(src, w, h)
	case 3: // rotate 180
		return rotate180(src, w, h)
	case 4: // mirror vertically
		return flipY(src, w, h)
	case 5: // transpose across the main diagonal
		return transpose(src, w, h)
	case 6: // rotate 90 degrees clockwise
		return rotateCW(src, w, h)
	case 7: // transverse across the anti-diagonal
		return transverse(src, w, h)
	case 8: // rotate 90 degrees counter clockwise
		return rotateCCW(src, w, h)
	default:
		return src
	}
}

func newRGBA(w, h int) *image.RGBA {
	return image.NewRGBA(image.Rect(0, 0, w, h))
}

func flipX(src *image.RGBA, w, h int) *image.RGBA {
	out := newRGBA(w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			copy(out.Pix[y*out.Stride+x*4:], src.Pix[y*src.Stride+(w-1-x)*4:])
		}
	}
	return out
}

func flipY(src *image.RGBA, w, h int) *image.RGBA {
	out := newRGBA(w, h)
	for y := 0; y < h; y++ {
		copy(out.Pix[y*out.Stride:], src.Pix[(h-1-y)*src.Stride:(h-y)*src.Stride])
	}
	return out
}

func rotate180(src *image.RGBA, w, h int) *image.RGBA {
	out := newRGBA(w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			copy(out.Pix[y*out.Stride+x*4:], src.Pix[(h-1-y)*src.Stride+(w-1-x)*4:])
		}
	}
	return out
}

func transpose(src *image.RGBA, w, h int) *image.RGBA {
	out := newRGBA(h, w)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			copy(out.Pix[x*out.Stride+y*4:], src.Pix[y*src.Stride+x*4:])
		}
	}
	return out
}

func transverse(src *image.RGBA, w, h int) *image.RGBA {
	out := newRGBA(h, w)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			copy(out.Pix[(w-1-x)*out.Stride+(h-1-y)*4:], src.Pix[y*src.Stride+x*4:])
		}
	}
	return out
}

func rotateCW(src *image.RGBA, w, h int) *image.RGBA {
	out := newRGBA(h, w)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			copy(out.Pix[x*out.Stride+(h-1-y)*4:], src.Pix[y*src.Stride+x*4:])
		}
	}
	return out
}

func rotateCCW(src *image.RGBA, w, h int) *image.RGBA {
	out := newRGBA(h, w)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			copy(out.Pix[(w-1-x)*out.Stride+y*4:], src.Pix[y*src.Stride+x*4:])
		}
	}
	return out
}
