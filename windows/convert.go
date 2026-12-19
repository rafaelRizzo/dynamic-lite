package main

import "errors"

// Conversor de áudio ainda não portado pro Windows: LAME e libgsm são bibliotecas em C. A UI esconde o botão;
// o tipo fica pra manter os bindings iguais aos do macOS.

type ConvertOptions struct {
	Format     string `json:"format"`
	SampleRate *int   `json:"sampleRate"`
	Channels   *int   `json:"channels"`
	Bitrate    *int   `json:"bitrate"`
	Normalize  bool   `json:"normalize"`
}

type Converted struct {
	Path    string  `json:"path"`
	Bytes   int64   `json:"bytes"`
	Seconds float64 `json:"seconds"`
}

func (a *App) ConvertAudio(job, input string, outDir *string, suffix string, options ConvertOptions) (Converted, error) {
	return Converted{}, errors.New("O conversor de áudio ainda não existe na versão do Windows")
}
