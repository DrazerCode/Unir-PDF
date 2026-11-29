package main

// Botones planos dibujados a mano. Cada botón es un ImageView en modo "ideal":
// ocupa exactamente el tamaño de su imagen y nunca crece, así que no le quita
// espacio a la lista ni al visor. La imagen se vuelve a dibujar al pulsarlo o
// al activarlo/desactivarlo.

import (
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

type estiloBoton int

const (
	botonNormal    estiloBoton = iota // blanco con borde
	botonPrimario                     // azul, texto blanco
	botonPrincipal                    // azul grande ("Unir PDF")
	botonPeligro                      // rojo (acciones que borran, p. ej. "Limpiar")
)

type boton struct {
	iv       *walk.ImageView
	bmp      *walk.Bitmap
	texto    string
	estilo   estiloBoton
	anchoMin int        // a 96 ppp (0 = según el texto)
	alto     int        // a 96 ppp
	fondo    walk.Color // color de la superficie donde está el botón
	activo   bool       // false = desactivado (gris, sin clic)
	pulsado  bool
	alPulsar func()
	ayuda    string // texto al pasar el ratón (incluye el atajo de teclado)
}

func nuevoBoton(texto string, estilo estiloBoton, fondo walk.Color, alPulsar func()) *boton {
	b := &boton{texto: texto, estilo: estilo, fondo: fondo, activo: true, alPulsar: alPulsar, alto: 28}
	if estilo == botonPrincipal {
		b.alto, b.anchoMin = 38, 150
	}
	return b
}

// widget devuelve la declaración para incluirlo en la ventana.
func (b *boton) widget() ImageView {
	return ImageView{
		AssignTo:    &b.iv,
		Mode:        ImageViewModeIdeal,
		OnMouseDown: b.onDown,
		OnMouseUp:   b.onUp,
	}
}

// iniciar se llama una vez creada la ventana.
func (b *boton) iniciar() {
	b.iv.SetCursor(walk.CursorHand())
	if b.ayuda != "" {
		b.iv.SetToolTipText(b.ayuda)
	}
	b.dibujar()
}

func (b *boton) SetEnabled(v bool) {
	if b.activo != v {
		b.activo = v
		b.dibujar()
	}
}

func (b *boton) SetText(t string) {
	if b.texto != t {
		b.texto = t
		b.dibujar()
	}
}

func (b *boton) onDown(x, y int, button walk.MouseButton) {
	if button == walk.LeftButton && b.activo {
		b.pulsado = true
		b.dibujar()
	}
}

func (b *boton) onUp(x, y int, button walk.MouseButton) {
	if !b.pulsado {
		return
	}
	b.pulsado = false
	b.dibujar()
	s := b.iv.ClientBoundsPixels()
	if b.activo && x >= 0 && y >= 0 && x < s.Width && y < s.Height && b.alPulsar != nil {
		b.alPulsar()
	}
}

func (b *boton) dibujar() {
	defer sinPanico()
	if b.iv == nil {
		return
	}
	dpi := b.iv.DPI()
	font := fuenteNormal
	if b.estilo == botonPrimario {
		font = fuenteNegrita
	} else if b.estilo == botonPrincipal {
		font = fuenteBoton
	}
	padding := 12
	if b.estilo == botonPrincipal {
		padding = 28
	}
	w := medirTexto(b.texto, font, dpi) + px(2*padding, dpi)
	if m := px(b.anchoMin, dpi); w < m {
		w = m
	}
	if m := px(320, dpi); w > m { // límite de seguridad: ningún botón más ancho que esto
		w = m
	}
	h := px(b.alto, dpi)

	bmp, err := walk.NewBitmapForDPI(walk.Size{Width: w, Height: h}, dpi)
	if err != nil {
		return
	}
	c, err := walk.NewCanvasFromImage(bmp)
	if err != nil {
		bmp.Dispose()
		return
	}
	r := walk.Rectangle{Width: w, Height: h}
	conPincel(b.fondo, func(br walk.Brush) error { return c.FillRectanglePixels(br, r) })

	cara, texto := colTarjeta, colTexto
	borde := &colBorde
	switch b.estilo {
	case botonPrimario, botonPrincipal:
		cara, texto, borde = colAzul, walk.RGB(255, 255, 255), nil
		if b.pulsado {
			cara = colAzulOsc
		}
	case botonPeligro:
		cara, texto, borde = colErrorBg, colError, &colErrorBorde
		if b.pulsado {
			cara = colErrorPulsado
		}
	default:
		if b.pulsado {
			cara = colSelec
		}
	}
	if !b.activo {
		cara, texto, borde = colGrisClaro, walk.RGB(170, 178, 190), &colLinea
	}
	radio := px(8, dpi)
	if b.estilo == botonPrincipal {
		radio = px(10, dpi)
	}
	rectRedondeado(c, r, radio, cara, borde)
	c.DrawTextPixels(b.texto, font, texto, r, walk.TextCenter|walk.TextVCenter|walk.TextSingleLine)
	c.Dispose()

	b.iv.SetImage(bmp)
	if b.bmp != nil {
		b.bmp.Dispose()
	}
	b.bmp = bmp
}
