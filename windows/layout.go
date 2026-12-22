package main

// Tamanho da janela em px lógicos: cabe a Island Expanded; a forma anima dentro dela (ADR 0003).
const (
	windowWidth  = 780
	windowHeight = 500
	// folga ao redor da Hit Region pra o hover não "piscar" na borda
	hitPadding = 6.0
	// o Windows não tem Notch: a Island em repouso é uma barra fina
	fakeNotchWidth  = 190.0
	fakeNotchHeight = 32.0
)

type Notch struct {
	Width    float64 `json:"width"`
	Height   float64 `json:"height"`
	HasNotch bool    `json:"hasNotch"`
}

// Rect em px físicos, origem no canto superior esquerdo.
type Rect struct{ X, Y, W, H float64 }

type layout struct {
	screen Rect
	// DPI da tela vezes o "Tamanho da Island"
	scale float64
	notch Notch
	// tamanho atual da Island em px lógicos, definido pelo frontend a cada troca de estado
	islandW, islandH float64
}

// hit diz se o ponto (px físicos) está dentro da Hit Region.
func (l layout) hit(x, y float64) bool {
	if l.islandW <= 0 || l.islandH <= 0 {
		return false
	}
	cx := l.screen.X + l.screen.W/2
	half := (l.islandW/2 + hitPadding) * l.scale
	return x >= cx-half && x <= cx+half && y >= l.screen.Y-1 && y <= l.screen.Y+(l.islandH+hitPadding)*l.scale
}
