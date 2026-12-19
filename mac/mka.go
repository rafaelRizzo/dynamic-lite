package main

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
)

// Matroska (.mka): o afconvert não abre o contêiner, então os pacotes de áudio saem dele direto pra um
// formato que o macOS lê (MP3, AAC ADTS, FLAC, WAV ou Ogg Vorbis).

type mkaTrack struct {
	number, kind, channels, bits int
	rate                         float64
	codec                        string
	private, prefix              []byte // prefix: bytes que o "header stripping" tirou de cada quadro
}

type mkaPacket struct {
	data []byte
	time int64 // em unidades de TimestampScale
}

// elementos cujo conteúdo são outros elementos: basta entrar neles (serve também pra tamanho desconhecido)
var mkaMasters = map[uint64]bool{
	0x18538067: true, 0x1549A966: true, 0x1654AE6B: true, 0xAE: true, 0xE1: true,
	0x1F43B675: true, 0xA0: true, 0x6D80: true, 0x6240: true, 0x5034: true,
}

// vint lê um inteiro EBML; keepMarker mantém o bit de tamanho (é parte do ID).
func vint(b []byte, keepMarker bool) (value uint64, size int) {
	if len(b) == 0 || b[0] == 0 {
		return 0, 0
	}
	size = 1
	for mask := byte(0x80); b[0]&mask == 0; mask >>= 1 {
		size++
	}
	if size > len(b) {
		return 0, 0
	}
	value = uint64(b[0])
	if !keepMarker {
		value &= 0xFF >> size
	}
	for _, c := range b[1:size] {
		value = value<<8 | uint64(c)
	}
	return value, size
}

func uintOf(b []byte) (v int) {
	for _, c := range b {
		v = v<<8 | int(c)
	}
	return v
}

// laced separa os quadros de um bloco conforme o tipo de lacing.
func laced(data []byte, lacing byte) [][]byte {
	if lacing == 0 {
		return [][]byte{data}
	}
	if len(data) == 0 {
		return nil
	}
	count, data := int(data[0])+1, data[1:]
	sizes := make([]int, 0, count)
	switch lacing {
	case 2: // Xiph: soma de bytes até um menor que 255
		for range count - 1 {
			size := 0
			for len(data) > 0 {
				c := data[0]
				data, size = data[1:], size+int(c)
				if c != 255 {
					break
				}
			}
			sizes = append(sizes, size)
		}
	case 6: // EBML: o primeiro inteiro, depois diferenças com sinal
		previous := 0
		for i := range count - 1 {
			v, n := vint(data, false)
			if n == 0 {
				return nil
			}
			data = data[n:]
			if i == 0 {
				previous = int(v)
			} else {
				previous += int(v) - (1<<(7*n-1) - 1)
			}
			sizes = append(sizes, previous)
		}
	case 4: // tamanho fixo
		for range count - 1 {
			sizes = append(sizes, len(data)/count)
		}
	}
	var out [][]byte
	for _, size := range sizes {
		if size < 0 || size > len(data) {
			return nil
		}
		out, data = append(out, data[:size]), data[size:]
	}
	return append(out, data)
}

// readMKA devolve a primeira trilha de áudio, seus pacotes e o TimestampScale (ns).
func readMKA(raw []byte) (mkaTrack, []mkaPacket, int64) {
	var tracks []mkaTrack
	var audio *mkaTrack
	var packets []mkaPacket
	scale, cluster := int64(1_000_000), int64(0)
	last := func() *mkaTrack {
		if len(tracks) == 0 {
			tracks = append(tracks, mkaTrack{})
		}
		return &tracks[len(tracks)-1]
	}
	for at := 0; at < len(raw); {
		id, n := vint(raw[at:], true)
		size, m := vint(raw[at+n:], false)
		if n == 0 || m == 0 {
			break
		}
		at += n + m
		if mkaMasters[id] {
			if id == 0xAE {
				tracks = append(tracks, mkaTrack{channels: 1, rate: 8000})
			}
			continue
		}
		if size > uint64(len(raw)-at) {
			break // arquivo cortado
		}
		data := raw[at : at+int(size)]
		at += int(size)
		switch id {
		case 0x2AD7B1:
			scale = int64(uintOf(data))
		case 0xD7:
			last().number = uintOf(data)
		case 0x83:
			last().kind = uintOf(data)
		case 0x86:
			last().codec = string(data)
		case 0x63A2:
			last().private = data
		case 0x4255:
			last().prefix = data
		case 0x9F:
			last().channels = uintOf(data)
		case 0x6264:
			last().bits = uintOf(data)
		case 0xB5:
			switch len(data) {
			case 4:
				last().rate = float64(math.Float32frombits(binary.BigEndian.Uint32(data)))
			case 8:
				last().rate = math.Float64frombits(binary.BigEndian.Uint64(data))
			}
		case 0xE7:
			cluster = int64(uintOf(data))
		case 0xA1, 0xA3:
			if audio == nil {
				if i := slices.IndexFunc(tracks, func(t mkaTrack) bool { return t.kind == 2 }); i >= 0 {
					audio = &tracks[i]
				} else {
					continue
				}
			}
			number, k := vint(data, false)
			if k == 0 || len(data) < k+3 || int(number) != audio.number {
				continue
			}
			when := cluster + int64(int16(binary.BigEndian.Uint16(data[k:])))
			for _, frame := range laced(data[k+3:], data[k+2]&0x06) {
				packets = append(packets, mkaPacket{append(slices.Clone(audio.prefix), frame...), when})
			}
		}
	}
	if audio == nil {
		return mkaTrack{}, nil, scale
	}
	return *audio, packets, scale
}

// demuxMKA devolve o áudio num formato que o afconvert lê, com a extensão dele.
func demuxMKA(raw []byte) ([]byte, string, error) {
	t, packets, scale := readMKA(raw)
	if len(packets) == 0 {
		return nil, "", errors.New("não encontrei áudio no arquivo")
	}
	var out []byte
	join := func(head []byte) []byte {
		out = head
		for _, p := range packets {
			out = append(out, p.data...)
		}
		return out
	}
	switch {
	case t.codec == "A_MPEG/L3" || t.codec == "A_MPEG/L2":
		return join(nil), ".mp3", nil
	case t.codec == "A_FLAC":
		return join(slices.Clone(t.private)), ".flac", nil
	case t.codec == "A_PCM/INT/LIT" || t.codec == "A_PCM/FLOAT/IEEE":
		tag := 1
		if t.codec == "A_PCM/FLOAT/IEEE" {
			tag = 3
		}
		align, rate := t.channels*t.bits/8, int(t.rate)
		return riff(fmtChunk(tag, t.channels, rate, rate*align, align, t.bits, nil), chunk{"data", join(nil)}), ".wav", nil
	case len(t.codec) >= 5 && t.codec[:5] == "A_AAC" && len(t.private) >= 2:
		object, freq := t.private[0]>>3, (t.private[0]&7)<<1|t.private[1]>>7
		channels := t.private[1] >> 3 & 15
		for _, p := range packets {
			n := len(p.data) + 7
			out = append(out, 0xFF, 0xF1, (object-1)<<6|freq<<2|channels>>2, channels<<6|byte(n>>11), byte(n>>3), byte(n)<<5|0x1F, 0xFC)
			out = append(out, p.data...)
		}
		return out, ".aac", nil
	case t.codec == "A_VORBIS":
		headers := laced(t.private, 2)
		if len(headers) != 3 {
			return nil, "", errors.New("cabeçalho Vorbis inválido")
		}
		seq := uint32(0)
		page := func(packet []byte, granule int64, flags byte) {
			out = append(out, oggPage(packet, granule, flags, seq)...)
			seq++
		}
		page(headers[0], 0, 2)
		page(headers[1], 0, 0)
		page(headers[2], 0, 0)
		for i, p := range packets {
			// o granule marca o fim do pacote: o começo do seguinte
			end, flags := p.time, byte(0)
			if i+1 < len(packets) {
				end = packets[i+1].time
			} else {
				flags = 4
			}
			page(p.data, int64(float64(end*scale)*t.rate/1e9), flags)
		}
		return out, ".ogg", nil
	}
	return nil, "", errors.New("não sei decodificar o áudio deste .mka (" + t.codec + ")")
}

// oggPage monta uma página com um pacote só (cabe até 65024 bytes, muito acima de um pacote Vorbis).
func oggPage(packet []byte, granule int64, flags byte, seq uint32) []byte {
	le := binary.LittleEndian
	page := append([]byte("OggS"), 0, flags)
	page = le.AppendUint64(page, uint64(granule))
	page = le.AppendUint32(le.AppendUint32(le.AppendUint32(page, 1), seq), 0) // serial, sequência, CRC
	segments := min(len(packet)/255+1, 255)
	page = append(page, byte(segments))
	for range segments - 1 {
		page = append(page, 255)
	}
	page = append(append(page, byte(len(packet)%255)), packet...)
	var crc uint32
	for _, b := range page {
		crc ^= uint32(b) << 24
		for range 8 {
			if crc&0x80000000 != 0 {
				crc = crc<<1 ^ 0x04C11DB7
			} else {
				crc <<= 1
			}
		}
	}
	le.PutUint32(page[22:], crc)
	return page
}
