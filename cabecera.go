package main

// Cabecera: franja baja con degradado azul, el icono y el nombre de la app.

import (
	"github.com/lxn/walk"
)

const altoCabecera = 40 // a 96 ppp

func mezclar(a, b walk.Color, t float64) walk.Color {
	ar, ag, ab := float64(a.R()), float64(a.G()), float64(a.B())
	br, bg, bb := float64(b.R()), float64(b.G()), float64(b.B())
	return walk.RGB(byte(ar+(br-ar)*t), byte(ag+(bg-ag)*t), byte(ab+(bb-ab)*t))
}

func (a *app) pintarCabecera(c *walk.Canvas, _ walk.Rectangle) error {
	defer sinPanico()
	r := a.cabecera.ClientBoundsPixels()
	dpi := a.cabecera.DPI()

	// Degradado horizontal en franjas finas.
	paso := px(4, dpi)
	for x := 0; x < r.Width; x += paso {
		col := mezclar(colAzul, colAzulOsc, float64(x)/float64(max(r.Width, 1)))
		conPincel(col, func(b walk.Brush) error {
			return c.FillRectanglePixels(b, walk.Rectangle{X: x, Y: 0, Width: paso, Height: r.Height})
		})
	}

	// Icono.
	lado := px(26, dpi)
	x := px(16, dpi)
	if a.iconoCab == nil {
		a.iconoCab, _ = walk.NewIconFromResourceWithSize("APP", walk.Size{Width: lado, Height: lado})
	}
	if a.iconoCab != nil {
		c.DrawImagePixels(a.iconoCab, walk.Point{X: x, Y: (r.Height - lado) / 2})
	}
	x += lado + px(10, dpi)

	// Nombre y subtítulo en una línea.
	blanco := walk.RGB(255, 255, 255)
	titulo := "Unir PDF"
	wt := medirTexto(titulo, fuenteTitulo, dpi)
	c.DrawTextPixels(titulo, fuenteTitulo, blanco, walk.Rectangle{X: x, Y: 0, Width: wt + 2, Height: r.Height},
		walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	x += wt + px(12, dpi)
	c.DrawTextPixels("Combina PDF, JPG y PNG en un solo documento", fuentePeq, mezclar(blanco, colAzul, 0.2),
		walk.Rectangle{X: x, Y: px(2, dpi), Width: r.Width - x - px(16, dpi), Height: r.Height},
		walk.TextLeft|walk.TextVCenter|walk.TextSingleLine|walk.TextEndEllipsis)
	return nil
}
