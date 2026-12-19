package main

import (
	"encoding/binary"
	"math"
)

func float32Bits(f float32) uint32 { return math.Float32bits(f) }
func float32From(b uint32) float32 { return math.Float32frombits(b) }

// mixDown soma os canais intercalados (float32 ou PCM16) num só.
func mixDown(out []float32, raw []byte, channels, bits int) []float32 {
	size := bits / 8
	for at := 0; at+size*channels <= len(raw); at += size * channels {
		var sum float32
		for c := range channels {
			b := raw[at+c*size:]
			if bits == 32 {
				sum += math.Float32frombits(binary.LittleEndian.Uint32(b))
			} else {
				sum += float32(int16(binary.LittleEndian.Uint16(b))) / 32768
			}
		}
		out = append(out, sum/float32(channels))
	}
	return out
}
