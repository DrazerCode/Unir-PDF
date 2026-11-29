package visor

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
)

func TestEnmarcar(t *testing.T) {
	pag := image.NewRGBA(image.Rect(0, 0, 100, 140))
	draw.Draw(pag, pag.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	fondo := color.RGBA{228, 234, 243, 255}
	out := Enmarcar(pag, fondo, 24)
	if out.Bounds().Dx() != 148 || out.Bounds().Dy() != 188 {
		t.Fatalf("tamaño %v", out.Bounds())
	}
	if out.RGBAAt(0, 0) != fondo {
		t.Fatalf("esquina %v, quería el fondo", out.RGBAAt(0, 0))
	}
	if c := out.RGBAAt(74, 94); c != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("centro %v, quería la página", c)
	}
	// Debajo de la hoja hay sombra: más oscuro que el fondo.
	if c := out.RGBAAt(74, 24+140+3); c.R >= fondo.R {
		t.Fatalf("sin sombra bajo la hoja: %v", c)
	}
}
