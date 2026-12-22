package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Decodificação (Source Reader) e MP3 (Sink Writer) pelo Media Foundation. Os índices das vtables e os GUIDs
// seguem mfobjects.h, mfreadwrite.h e mfapi.h do SDK.

var (
	mfplat             = windows.NewLazySystemDLL("mfplat.dll")
	mfStartup          = mfplat.NewProc("MFStartup")
	mfShutdown         = mfplat.NewProc("MFShutdown")
	mfCreateMediaType  = mfplat.NewProc("MFCreateMediaType")
	mfCreateSample     = mfplat.NewProc("MFCreateSample")
	mfCreateBuffer     = mfplat.NewProc("MFCreateMemoryBuffer")
	mfreadwrite        = windows.NewLazySystemDLL("mfreadwrite.dll")
	mfCreateSourceRead = mfreadwrite.NewProc("MFCreateSourceReaderFromURL")
	mfCreateSinkWriter = mfreadwrite.NewProc("MFCreateSinkWriterFromURL")

	mfMajorType     = windows.GUID{Data1: 0x48eba18e, Data2: 0xf8c9, Data3: 0x4687, Data4: [8]byte{0xbf, 0x11, 0x0a, 0x74, 0xc9, 0xf9, 0x6a, 0x8f}}
	mfSubtype       = windows.GUID{Data1: 0xf7e34c9a, Data2: 0x42e8, Data3: 0x4714, Data4: [8]byte{0xb7, 0x4b, 0xcb, 0x29, 0xd7, 0x2c, 0x35, 0xe5}}
	mfChannels      = windows.GUID{Data1: 0x37e48bf5, Data2: 0x645e, Data3: 0x4c5b, Data4: [8]byte{0x89, 0xde, 0xad, 0xa9, 0xe2, 0x9b, 0x69, 0x6a}}
	mfSampleRate    = windows.GUID{Data1: 0x5faeeae7, Data2: 0x0290, Data3: 0x4c31, Data4: [8]byte{0x9e, 0x8a, 0xc5, 0x34, 0xf6, 0x8d, 0x9d, 0xba}}
	mfBitsPerSample = windows.GUID{Data1: 0xf2deb57f, Data2: 0x40fa, Data3: 0x4764, Data4: [8]byte{0xaa, 0x33, 0xed, 0x4f, 0x2d, 0x1f, 0xf6, 0x69}}
	mfMediaAudio    = windows.GUID{Data1: 0x73647561, Data2: 0x0000, Data3: 0x0010, Data4: [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	mfAvgBytes      = windows.GUID{Data1: 0x1aab75c8, Data2: 0xcfef, Data3: 0x451c, Data4: [8]byte{0xab, 0x95, 0xac, 0x03, 0x4b, 0x8e, 0x17, 0x31}}
	mfBlockAlign    = windows.GUID{Data1: 0x322de230, Data2: 0x9eeb, Data3: 0x43bd, Data4: [8]byte{0xab, 0x7a, 0xff, 0x41, 0x22, 0x51, 0x54, 0x1d}}
	mfAudioMP3      = windows.GUID{Data1: 0x00000055, Data2: 0x0000, Data3: 0x0010, Data4: [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	mfAudioPCM      = windows.GUID{Data1: 0x00000001, Data2: 0x0000, Data3: 0x0010, Data4: [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
)

const (
	mfVersion          = 0x00020070
	mfFirstAudioStream = 0xfffffffd
	mfEndOfStream      = 0x2

	// métodos usados, por posição na vtable
	comRelease             = 2
	attrGetUINT32          = 7
	attrSetUINT32          = 21
	attrSetGUID            = 24
	readerGetCurrentType   = 6
	readerSetCurrentType   = 7
	readerReadSample       = 9
	sampleContiguousBuffer = 41
	bufferLock             = 3
	bufferUnlock           = 4
	bufferSetLength        = 6
	sampleSetTime          = 36
	sampleSetDuration      = 38
	sampleAddBuffer        = 42
	writerAddStream        = 3
	writerSetInputType     = 4
	writerBegin            = 5
	writerWriteSample      = 6
	writerFinalize         = 11
)

// comObject é um ponteiro de interface COM: o primeiro campo aponta pra vtable.
type comObject struct{ vtbl *[64]uintptr }

func (o *comObject) call(method int, args ...uintptr) error {
	hr, _, _ := syscall.SyscallN(o.vtbl[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return hresult(hr)
}

func (o *comObject) release() { syscall.SyscallN(o.vtbl[comRelease], uintptr(unsafe.Pointer(o))) }

func hresult(hr uintptr) error {
	if int32(hr) < 0 {
		return fmt.Errorf("o Media Foundation recusou (0x%08X)", uint32(hr))
	}
	return nil
}

// ptr entrega o endereço ao COM. A atribuição que nunca roda força v pro heap: na pilha, ele poderia mudar de
// lugar entre virar uintptr e a chamada.
func ptr[T any](v *T) uintptr {
	if keepOnHeap {
		escaped = v
	}
	return uintptr(unsafe.Pointer(v))
}

var (
	keepOnHeap bool
	escaped    any
)

// startMF prende a thread (o COM pertence a ela) e inicia o COM e o Media Foundation. Chamar stop no fim.
func startMF() (stop func(), err error) {
	runtime.LockOSThread()
	// S_FALSE (já iniciado nesta thread) também pede o CoUninitialize
	coErr := windows.CoInitializeEx(0, windows.COINIT_MULTITHREADED)
	stop = func() {
		if coErr == nil || coErr == syscall.Errno(1) {
			windows.CoUninitialize()
		}
		runtime.UnlockOSThread()
	}
	if err := mfplat.Load(); err != nil {
		stop()
		return nil, fmt.Errorf("o Media Foundation não está instalado (Windows N precisa do Media Feature Pack): %w", err)
	}
	if hr, _, _ := mfStartup.Call(mfVersion, 0); int32(hr) < 0 {
		stop()
		return nil, hresult(hr)
	}
	uninit := stop
	return func() { mfShutdown.Call(); uninit() }, nil
}

// audioType cria um tipo de mídia de áudio com o subformato e os atributos numéricos dados.
func audioType(subtype windows.GUID, attrs map[*windows.GUID]int) (*comObject, error) {
	var t *comObject
	if hr, _, _ := mfCreateMediaType.Call(ptr(&t)); int32(hr) < 0 {
		return nil, hresult(hr)
	}
	sub := subtype
	err := t.call(attrSetGUID, ptr(&mfMajorType), ptr(&mfMediaAudio))
	if err == nil {
		err = t.call(attrSetGUID, ptr(&mfSubtype), ptr(&sub))
	}
	for key, value := range attrs {
		if err == nil {
			err = t.call(attrSetUINT32, ptr(key), uintptr(value))
		}
	}
	if err != nil {
		t.release()
		return nil, err
	}
	return t, nil
}

func decodeSystem(path string) (pcm, error) {
	stop, err := startMF()
	if err != nil {
		return pcm{}, err
	}
	defer stop()

	url, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return pcm{}, err
	}
	var reader *comObject
	if hr, _, _ := mfCreateSourceRead.Call(ptr(url), 0, ptr(&reader)); int32(hr) < 0 {
		return pcm{}, hresult(hr)
	}
	defer reader.release()

	want, err := audioType(mfAudioPCM, map[*windows.GUID]int{&mfBitsPerSample: 16})
	if err != nil {
		return pcm{}, err
	}
	defer want.release()
	if err := reader.call(readerSetCurrentType, mfFirstAudioStream, 0, ptr(want)); err != nil {
		return pcm{}, err
	}

	var a pcm
	// a taxa e os canais de saída podem mudar no primeiro quadro (HE-AAC): relê depois de cada leitura
	format := func() error {
		var got *comObject
		if err := reader.call(readerGetCurrentType, mfFirstAudioStream, ptr(&got)); err != nil {
			return err
		}
		defer got.release()
		var rate, channels uint32
		if err := got.call(attrGetUINT32, ptr(&mfSampleRate), ptr(&rate)); err != nil {
			return err
		}
		if err := got.call(attrGetUINT32, ptr(&mfChannels), ptr(&channels)); err != nil {
			return err
		}
		a.rate, a.channels = int(rate), int(channels)
		return nil
	}
	for {
		var stream, flags uint32
		var timestamp int64
		var sample *comObject
		if err := reader.call(readerReadSample, mfFirstAudioStream, 0, ptr(&stream), ptr(&flags), ptr(&timestamp), ptr(&sample)); err != nil {
			return pcm{}, err
		}
		if sample != nil {
			if err := format(); err != nil {
				sample.release()
				return pcm{}, err
			}
			data, err := sampleBytes(sample)
			sample.release()
			if err != nil {
				return pcm{}, err
			}
			for i := 0; i+1 < len(data); i += 2 {
				a.samples = append(a.samples, int16(binary.LittleEndian.Uint16(data[i:])))
			}
		}
		if flags&mfEndOfStream != 0 {
			return a, nil
		}
	}
}

// sampleBytes copia o conteúdo de um IMFSample.
func sampleBytes(sample *comObject) ([]byte, error) {
	var buffer *comObject
	if err := sample.call(sampleContiguousBuffer, ptr(&buffer)); err != nil {
		return nil, err
	}
	defer buffer.release()
	var data *byte
	var capacity, size uint32
	if err := buffer.call(bufferLock, ptr(&data), ptr(&capacity), ptr(&size)); err != nil {
		return nil, err
	}
	defer buffer.call(bufferUnlock)
	return append([]byte(nil), unsafe.Slice(data, size)...), nil
}

// encodeMP3 grava com o codificador do Windows (32, 44,1 ou 48 kHz, mono ou estéreo).
func encodeMP3(a pcm, kbps int) ([]byte, error) {
	tmp, err := os.MkdirTemp("", "dynamic-lite-mp3")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	// o codificador recusa algumas combinações (192k em mono): desce da pedida até a primeira que ele aceita
	rates := []int{320, 256, 224, 192, 160, 128, 112, 96, 80, 64, 56, 48, 40, 32}
	for i, bitrate := range rates {
		if bitrate > kbps && i < len(rates)-1 {
			continue
		}
		path := filepath.Join(tmp, fmt.Sprintf("%d.mp3", bitrate))
		if err = writeMP3(path, a, bitrate); err == nil {
			return os.ReadFile(path)
		}
	}
	return nil, fmt.Errorf("falha no MP3: %w", err)
}

func writeMP3(path string, a pcm, kbps int) error {
	stop, err := startMF()
	if err != nil {
		return err
	}
	defer stop()
	url, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	var writer *comObject
	if hr, _, _ := mfCreateSinkWriter.Call(ptr(url), 0, 0, ptr(&writer)); int32(hr) < 0 {
		return hresult(hr)
	}
	defer writer.release()

	out, err := audioType(mfAudioMP3, map[*windows.GUID]int{&mfSampleRate: a.rate, &mfChannels: a.channels, &mfAvgBytes: kbps * 125})
	if err != nil {
		return err
	}
	defer out.release()
	in, err := audioType(mfAudioPCM, map[*windows.GUID]int{&mfSampleRate: a.rate, &mfChannels: a.channels,
		&mfBitsPerSample: 16, &mfBlockAlign: a.channels * 2, &mfAvgBytes: a.rate * a.channels * 2})
	if err != nil {
		return err
	}
	defer in.release()

	var stream uint32
	if err := writer.call(writerAddStream, ptr(out), ptr(&stream)); err != nil {
		return err
	}
	if err := writer.call(writerSetInputType, uintptr(stream), ptr(in), 0); err != nil {
		return err
	}
	if err := writer.call(writerBegin); err != nil {
		return err
	}
	// um bloco por segundo; o tempo é contado em unidades de 100 ns
	block := a.rate * a.channels
	for at := 0; at < len(a.samples); at += block {
		chunk := a.samples[at:min(at+block, len(a.samples))]
		start := int64(at/a.channels) * 10_000_000 / int64(a.rate)
		length := int64(len(chunk)/a.channels) * 10_000_000 / int64(a.rate)
		if err := writeSample(writer, stream, chunk, start, length); err != nil {
			return err
		}
	}
	return writer.call(writerFinalize)
}

func writeSample(writer *comObject, stream uint32, samples []int16, start, length int64) error {
	size := len(samples) * 2
	var buffer, sample *comObject
	if hr, _, _ := mfCreateBuffer.Call(uintptr(size), ptr(&buffer)); int32(hr) < 0 {
		return hresult(hr)
	}
	defer buffer.release()
	var data *byte
	if err := buffer.call(bufferLock, ptr(&data), 0, 0); err != nil {
		return err
	}
	dst := unsafe.Slice(data, size)
	for i, s := range samples {
		binary.LittleEndian.PutUint16(dst[2*i:], uint16(s))
	}
	if err := buffer.call(bufferUnlock); err != nil {
		return err
	}
	if err := buffer.call(bufferSetLength, uintptr(size)); err != nil {
		return err
	}
	if hr, _, _ := mfCreateSample.Call(ptr(&sample)); int32(hr) < 0 {
		return hresult(hr)
	}
	defer sample.release()
	if err := sample.call(sampleAddBuffer, ptr(buffer)); err != nil {
		return err
	}
	if err := sample.call(sampleSetTime, uintptr(start)); err != nil {
		return err
	}
	if err := sample.call(sampleSetDuration, uintptr(length)); err != nil {
		return err
	}
	return writer.call(writerWriteSample, uintptr(stream), ptr(sample))
}
