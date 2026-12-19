package main

// Tamanho fixo da janela: cabe a Island Expanded; a forma anima dentro dela (ADR 0003).
const (
	windowWidth  = 780
	windowHeight = 340
	// folga ao redor da Hit Region pra o hover não "piscar" na borda
	hitPadding = 6.0
)

type Notch struct {
	Width    float64 `json:"width"`
	Height   float64 `json:"height"`
	HasNotch bool    `json:"hasNotch"`
}

// Rect em coordenadas Cocoa (origem embaixo à esquerda).
type Rect struct{ X, Y, W, H float64 }

type layout struct {
	screen Rect
	notch  Notch
	// tamanho atual da Island, definido pelo frontend a cada troca de estado
	islandW, islandH float64
}

// hit diz se o ponto está dentro da Hit Region.
func (l layout) hit(x, y float64) bool {
	if l.islandW <= 0 || l.islandH <= 0 {
		return false
	}
	cx, top := l.screen.X+l.screen.W/2, l.screen.Y+l.screen.H
	return x >= cx-l.islandW/2-hitPadding && x <= cx+l.islandW/2+hitPadding &&
		y >= top-l.islandH-hitPadding && y <= top+1
}
