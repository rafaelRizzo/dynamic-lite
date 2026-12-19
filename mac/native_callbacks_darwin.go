package main

// Arquivo separado: quem usa //export não pode ter definições C no preâmbulo.

import "C"

//export dlScreenChanged
func dlScreenChanged() {
	// reposition usa InvokeSync: fora da main thread pra não travar nela
	if screenChanged != nil {
		go screenChanged()
	}
}

//export dlSpotifyChanged
func dlSpotifyChanged() {
	if spotifyChanged != nil {
		spotifyChanged()
	}
}
