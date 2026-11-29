package main

// Tema visual: paleta tomada del icono (azules del fondo, marino del contorno
// del ojo y celeste del iris) y tipografía Segoe UI.

import (
	"image/color"
	"syscall"

	"github.com/lxn/walk"
	"github.com/lxn/win"
)

var (
	colAzul      = walk.RGB(45, 120, 225)  // degradado del icono (arriba)
	colAzulOsc   = walk.RGB(20, 70, 160)   // degradado del icono (abajo)
	colMarino    = walk.RGB(12, 30, 75)    // contorno del ojo
	colIris      = walk.RGB(25, 155, 215)  // iris
	colFondo     = walk.RGB(238, 243, 250) // fondo de la ventana
	colBorde     = walk.RGB(214, 224, 238) // bordes de tarjetas y botones
	colTarjeta   = walk.RGB(255, 255, 255)
	colTexto     = walk.RGB(27, 36, 51)
	colGris      = walk.RGB(107, 119, 138)
	colGrisClaro = walk.RGB(242, 245, 250)
	colLinea     = walk.RGB(240, 243, 248)
	colSelec     = walk.RGB(230, 240, 252)
	colHover     = walk.RGB(245, 249, 254) // fila bajo el ratón
	colError     = walk.RGB(180, 35, 24)
	colErrorBg   = walk.RGB(253, 236, 236)
	// Botón "Limpiar": rojo suave, más intenso al pulsarlo.
	colErrorBorde   = walk.RGB(240, 170, 165)
	colErrorPulsado = walk.RGB(250, 212, 210)
	colMesa         = walk.RGB(228, 234, 243) // fondo detrás de la página en la vista previa

	mesaRGBA = color.RGBA{228, 234, 243, 255}
)

// Fuentes, creadas una vez al arrancar.
var (
	fuenteNormal  *walk.Font // texto general
	fuenteNegrita *walk.Font
	fuentePeq     *walk.Font // textos secundarios
	fuenteMini    *walk.Font // etiquetas PDF/JPG/PNG
	fuenteTitulo  *walk.Font // cabecera
	fuenteBoton   *walk.Font // botón principal
)

func crearFuentes() {
	f := func(size int, style walk.FontStyle) *walk.Font {
		ft, err := walk.NewFont("Segoe UI", size, style)
		if err != nil {
			ft, _ = walk.NewFont("Tahoma", size, style)
		}
		return ft
	}
	fuenteNormal = f(9, 0)
	fuenteNegrita = f(9, walk.FontBold)
	fuentePeq = f(8, 0)
	fuenteMini = f(7, walk.FontBold)
	fuenteTitulo = f(12, walk.FontBold)
	fuenteBoton = f(10, walk.FontBold)
}

// px convierte una medida de diseño (a 96 ppp) a píxeles reales.
func px(v, dpi int) int { return v * dpi / 96 }

// medirTexto devuelve el ancho en píxeles del texto con esa fuente.
//
// No se usa Canvas.MeasureTextPixels de walk: no calcula el ancho, devuelve
// el del rectángulo que se le pasa (eso hizo que en la 6.0 cada botón midiera
// 10000 px y la ventana no cupiera en la pantalla). Aquí se le pide a Windows
// el tamaño real con GetTextExtentPoint32 y una fuente idéntica a la de walk.
func medirTexto(texto string, font *walk.Font, dpi int) int {
	aprox := len([]rune(texto)) * px(7, dpi)
	if font == nil || texto == "" {
		return aprox
	}
	hf := fuenteGDI(font, dpi)
	if hf == 0 {
		return aprox
	}
	hdc := win.GetDC(0)
	if hdc == 0 {
		return aprox
	}
	defer win.ReleaseDC(0, hdc)
	old := win.SelectObject(hdc, win.HGDIOBJ(hf))
	defer win.SelectObject(hdc, old)
	u := syscall.StringToUTF16(texto)
	var sz win.SIZE
	if !win.GetTextExtentPoint32(hdc, &u[0], int32(len(u)-1), &sz) || sz.CX <= 0 {
		return aprox
	}
	// Por seguridad, nunca más del doble de la estimación.
	if w := int(sz.CX); w < 2*aprox+px(20, dpi) {
		return w
	}
	return aprox
}

type claveFuente struct {
	familia string
	puntos  int
	negrita bool
	dpi     int
}

var cacheFuentes = map[claveFuente]win.HFONT{}

// fuenteGDI crea (una vez) una fuente de Windows igual a la de walk.
func fuenteGDI(f *walk.Font, dpi int) win.HFONT {
	k := claveFuente{f.Family(), f.PointSize(), f.Bold(), dpi}
	if h, ok := cacheFuentes[k]; ok {
		return h
	}
	var lf win.LOGFONT
	lf.LfHeight = -win.MulDiv(int32(k.puntos), int32(dpi), 72)
	lf.LfWeight = win.FW_NORMAL
	if k.negrita {
		lf.LfWeight = win.FW_BOLD
	}
	lf.LfCharSet = win.DEFAULT_CHARSET
	lf.LfOutPrecision = win.OUT_TT_PRECIS
	lf.LfClipPrecision = win.CLIP_DEFAULT_PRECIS
	lf.LfQuality = win.CLEARTYPE_QUALITY
	lf.LfPitchAndFamily = win.VARIABLE_PITCH | win.FF_SWISS
	copy(lf.LfFaceName[:], syscall.StringToUTF16(k.familia))
	h := win.CreateFontIndirect(&lf)
	if h != 0 {
		cacheFuentes[k] = h
	}
	return h
}

// conPincel ejecuta f con un pincel sólido del color dado.
func conPincel(col walk.Color, f func(walk.Brush) error) error {
	b, err := walk.NewSolidColorBrush(col)
	if err != nil {
		return err
	}
	defer b.Dispose()
	return f(b)
}

// rectRedondeado rellena un rectángulo redondeado, opcionalmente con borde.
func rectRedondeado(c *walk.Canvas, r walk.Rectangle, radio int, relleno walk.Color, borde *walk.Color) error {
	if borde != nil {
		if err := conPincel(*borde, func(b walk.Brush) error {
			return c.FillRoundedRectanglePixels(b, r, walk.Size{Width: radio, Height: radio})
		}); err != nil {
			return err
		}
		r = walk.Rectangle{X: r.X + 1, Y: r.Y + 1, Width: r.Width - 2, Height: r.Height - 2}
		radio -= 1
	}
	return conPincel(relleno, func(b walk.Brush) error {
		return c.FillRoundedRectanglePixels(b, r, walk.Size{Width: radio, Height: radio})
	})
}

// sinPanico evita que un fallo al dibujar un elemento cierre la app (y con
// ella el actualizador): ese elemento simplemente queda sin dibujar.
func sinPanico() { recover() }
