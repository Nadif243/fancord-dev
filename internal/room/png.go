package room

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"sync"
)

// pngBufPool reuses Go's internal PNG encoder buffers across encodes, avoiding ~400 KB of
// zlib scratch allocations on every rendered room, house, preview, or shop shelf.
type pngBufPool struct {
	pool sync.Pool
}

func (p *pngBufPool) Get() *png.EncoderBuffer {
	if v := p.pool.Get(); v != nil {
		return v.(*png.EncoderBuffer)
	}
	return nil
}

func (p *pngBufPool) Put(b *png.EncoderBuffer) {
	p.pool.Put(b)
}

var sharedPNGPool pngBufPool

// Enlarge makes every pixel of img a square of factor x factor pixels (nearest neighbour), so pixel art stays sharp.
func Enlarge(img *image.NRGBA, factor int) *image.NRGBA {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w*factor, h*factor))
	if w == 0 || h == 0 || factor <= 0 {
		return out
	}
	if factor == 1 {
		for y := 0; y < h; y++ {
			srcOff := img.PixOffset(b.Min.X, b.Min.Y+y)
			dstOff := y * out.Stride
			copy(out.Pix[dstOff:dstOff+w*4], img.Pix[srcOff:srcOff+w*4])
		}
		return out
	}
	rowBytes := w * factor * 4
	for y := 0; y < h; y++ {
		srcRow := img.PixOffset(b.Min.X, b.Min.Y+y)
		firstDstRow := (y * factor) * out.Stride
		dstPos := firstDstRow
		for x := 0; x < w; x++ {
			s := srcRow + x*4
			r, g, bl, a := img.Pix[s], img.Pix[s+1], img.Pix[s+2], img.Pix[s+3]
			for dx := 0; dx < factor; dx++ {
				out.Pix[dstPos] = r
				out.Pix[dstPos+1] = g
				out.Pix[dstPos+2] = bl
				out.Pix[dstPos+3] = a
				dstPos += 4
			}
		}
		firstSlice := out.Pix[firstDstRow : firstDstRow+rowBytes]
		for dy := 1; dy < factor; dy++ {
			dupRow := firstDstRow + dy*out.Stride
			copy(out.Pix[dupRow:dupRow+rowBytes], firstSlice)
		}
	}
	return out
}

// EncodePNG turns an image into the bytes of a .png file.
func EncodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{
		CompressionLevel: png.DefaultCompression,
		BufferPool:       &sharedPNGPool,
	}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("encode png: %w", err)
	}
	return buf.Bytes(), nil
}
