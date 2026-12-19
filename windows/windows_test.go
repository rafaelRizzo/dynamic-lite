package main

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"math"
	"testing"
)

func TestBluetoothMerge(t *testing.T) {
	level := 80
	classic := []btNode{{id: "d412f154e632", name: "Fone", connected: true}, {id: "001122334455", name: "Antigo", connected: true}}
	nodes := []btNode{
		{id: `BTHENUM\{0000111e-0000-1000-8000-00805f9b34fb}_VID&000105d6_PID&000a\8&172c578d&0&D412F154E632_C00000000`, battery: &level},
		{id: `BTHLE\Dev_d0622ccb5b6f\8&770e25&0&d0622ccb5b6f`, name: "Mouse", connected: true},
	}
	got := mergeBluetooth(classic, nodes)
	if len(got) != 3 || got[0].Name != "Fone" || *got[0].Battery != 80 || got[1].Name != "Mouse" || got[2].Connected {
		t.Fatalf("%+v", got)
	}
}

func TestSounds(t *testing.T) {
	if !validSound(defaultSound) || validSound(`..\evil`) || validSound("a/b") || validSound("") {
		t.Fatal("nome de som")
	}
	wav := riffPCM16(1000, -2000)
	applyVolume(wav, 0.5)
	data := wavChunk(wav, "data")
	if int16(binary.LittleEndian.Uint16(data)) != 500 || int16(binary.LittleEndian.Uint16(data[2:])) != -1000 {
		t.Fatal(data)
	}
}

func riffPCM16(samples ...int16) []byte {
	le := binary.LittleEndian
	b := []byte("RIFF\x00\x00\x00\x00WAVEfmt ")
	b = le.AppendUint32(b, 16)
	b = append(b, 1, 0, 1, 0)
	b = le.AppendUint32(le.AppendUint32(b, 8000), 16000)
	b = append(b, 2, 0, 16, 0)
	b = le.AppendUint32(append(b, "data"...), uint32(2*len(samples)))
	for _, s := range samples {
		b = le.AppendUint16(b, uint16(s))
	}
	return b
}

func TestEqualizer(t *testing.T) {
	if _, heard := newAnalyzer(48_000).process(make([]float32, 480)); heard {
		t.Fatal("silêncio não conta")
	}
	a := newAnalyzer(48_000)
	tone := make([]float32, 480)
	for i := range tone {
		tone[i] = float32(math.Sin(2*math.Pi*80*float64(i)/48_000) * 0.5)
	}
	heard := false
	for range 20 {
		_, heard = a.process(tone)
	}
	if !heard || a.env[0] <= a.env[3]*10 {
		t.Fatal(a.env)
	}
	stereo := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, math.Float32bits(1)), 0)
	if got := mixDown(nil, stereo, 2, 32); len(got) != 1 || got[0] != 0.5 {
		t.Fatal(got)
	}
	if wantedSource(true, true) != spotifySource || wantedSource(false, true) != systemSource || wantedSource(false, false) != noSource {
		t.Fatal("fonte do equalizer")
	}
}

func TestLabels(t *testing.T) {
	for in, want := range map[string]string{"msedge.exe": "Microsoft Edge", `C:\x\player.EXE`: "Player", "Pkg_1!app": "App", "": "App"} {
		if got := appLabel(in); got != want {
			t.Fatal(in, got)
		}
	}
	if screenLabel(`\\.\DISPLAY2`, 0) != "Tela 2" || screenLabel("", 1) != "Tela 2" || optional("  ") != nil {
		t.Fatal("rótulos")
	}
}

func TestDIB(t *testing.T) {
	le := binary.LittleEndian
	dib := make([]byte, 40)
	le.PutUint32(dib, 40)
	le.PutUint32(dib[4:], 1)
	le.PutUint32(dib[8:], 1)
	le.PutUint16(dib[14:], 32)
	dib = append(dib, 10, 20, 30, 0)
	img, err := png.Decode(bytes.NewReader(dibToPNG(dib)))
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, al := img.At(0, 0).RGBA(); r>>8 != 30 || g>>8 != 20 || b>>8 != 10 || al>>8 != 255 {
		t.Fatal(r, g, b, al)
	}
	if dibToPNG(dib[:42]) != nil {
		t.Fatal("DIB truncado")
	}
}
