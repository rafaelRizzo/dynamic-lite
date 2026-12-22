package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/draw"
	"image/png"
)

// Imagens do histórico: redução e volta pro formato que os programas antigos do Windows leem.

func toNRGBA(raw []byte) *image.NRGBA {
	src, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	b := src.Bounds()
	img := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(img, img.Bounds(), src, b.Min, draw.Src)
	return img
}

// shrink reduz pela média dos pixels até o lado maior caber em limit.
func shrink(src *image.NRGBA, limit int) *image.NRGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	big := max(w, h)
	if big <= limit {
		return src
	}
	nw, nh := max(1, w*limit/big), max(1, h*limit/big)
	out := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	for y := range nh {
		for x := range nw {
			var sum [4]int
			n := 0
			for sy := y * h / nh; sy < (y+1)*h/nh; sy++ {
				for sx := x * w / nw; sx < (x+1)*w/nw; sx++ {
					for c, v := range src.Pix[sy*src.Stride+sx*4:][:4] {
						sum[c] += int(v)
					}
					n++
				}
			}
			for c := range sum {
				out.Pix[y*out.Stride+x*4+c] = uint8(sum[c] / n)
			}
		}
	}
	return out
}

// clipImage devolve o PNG a guardar (reduzido ao limite) e a miniatura; nil se não for imagem.
func clipImage(raw []byte) (full, thumb []byte) {
	img := toNRGBA(raw)
	if img == nil || img.Rect.Empty() {
		return nil, nil
	}
	encode := func(i image.Image) []byte {
		var b bytes.Buffer
		if png.Encode(&b, i) != nil {
			return nil
		}
		return b.Bytes()
	}
	if max(img.Rect.Dx(), img.Rect.Dy()) > clipImageMax {
		img = shrink(img, clipImageMax)
		raw = encode(img)
	}
	return raw, encode(shrink(img, clipThumbMax))
}

// pngToDIB monta o CF_DIB de 32 bits, de baixo pra cima.
func pngToDIB(raw []byte) []byte {
	img := toNRGBA(raw)
	if img == nil {
		return nil
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := make([]byte, 40+w*h*4)
	le := binary.LittleEndian
	le.PutUint32(out, 40)
	le.PutUint32(out[4:], uint32(w))
	le.PutUint32(out[8:], uint32(h))
	le.PutUint16(out[12:], 1)
	le.PutUint16(out[14:], 32)
	for y := range h {
		for x := range w {
			p := img.Pix[y*img.Stride+x*4:]
			copy(out[40+((h-1-y)*w+x)*4:], []byte{p[2], p[1], p[0], p[3]})
		}
	}
	return out
}
