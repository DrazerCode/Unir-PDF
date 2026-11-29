package visor

import (
	"image"
	"image/color"
	"image/draw"
)

// Enmarcar coloca la página sobre un fondo de color con un margen y una sombra
// suave debajo, para mostrarla como una hoja apoyada sobre la mesa.
func Enmarcar(pag *image.RGBA, fondo color.RGBA, margen int) *image.RGBA {
	b := pag.Bounds()
	w, h := b.Dx()+2*margen, b.Dy()+2*margen
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(out, out.Bounds(), image.NewUniform(fondo), image.Point{}, draw.Src)

	// Sombra: capas concéntricas cada vez más transparentes, desplazadas hacia abajo.
	const capas = 10
	dy := margen / 6
	for i := capas; i >= 1; i-- {
		a := uint8(6 + (capas-i)*2) // más oscura cerca de la hoja
		r := image.Rect(margen-i, margen-i+dy, margen+b.Dx()+i, margen+b.Dy()+i+dy).Intersect(out.Bounds())
		draw.Draw(out, r, image.NewUniform(color.RGBA{12, 30, 75, a}), image.Point{}, draw.Over)
	}
	draw.Draw(out, image.Rect(margen, margen, margen+b.Dx(), margen+b.Dy()), pag, b.Min, draw.Src)
	return out
}
