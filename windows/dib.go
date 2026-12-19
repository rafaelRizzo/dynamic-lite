package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
)

// dibToPNG converte o CF_DIB da área de transferência (24 ou 32 bits, sem compressão) em PNG.
func dibToPNG(dib []byte) []byte {
	if len(dib) < 40 {
		return nil
	}
	le := binary.LittleEndian
	header := int(le.Uint32(dib))
	w, h := int(int32(le.Uint32(dib[4:]))), int(int32(le.Uint32(dib[8:])))
	bits, compression := int(le.Uint16(dib[14:])), le.Uint32(dib[16:])
	topDown := h < 0
	if topDown {
		h = -h
	}
	// 0 = BI_RGB, 3 = BI_BITFIELDS (máscaras BGRA padrão nos prints)
	if header < 40 || w <= 0 || h <= 0 || w > 16384 || h > 16384 || (bits != 24 && bits != 32) || (compression != 0 && compression != 3) {
		return nil
	}
	start := header
	if compression == 3 && header == 40 {
		start += 12
	}
	stride := (w*bits/8 + 3) &^ 3
	if start+stride*h > len(dib) {
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		row := y
		if !topDown {
			row = h - 1 - y
		}
		line := dib[start+row*stride:]
		for x := range w {
			p := line[x*bits/8:]
			// o canal alfa do CF_DIB quase sempre vem zerado: imagem opaca
			copy(img.Pix[y*img.Stride+x*4:], []byte{p[2], p[1], p[0], 255})
		}
	}
	var out bytes.Buffer
	if png.Encode(&out, img) != nil {
		return nil
	}
	return out.Bytes()
}
