package main

// Dibujo de las filas de la lista: número, etiqueta de tipo (PDF/JPG/PNG),
// nombre con su carpeta debajo y una pastilla con las páginas o el error.

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/lxn/walk"
	"github.com/lxn/win"
)

const altoFila = 46 // a 96 ppp

// estiloFilas implementa walk.ListItemStyler.
type estiloFilas struct{ a *app }

func (e *estiloFilas) ItemHeightDependsOnWidth() bool { return false }
func (e *estiloFilas) DefaultItemHeight() int         { return px(altoFila, e.dpi()) }
func (e *estiloFilas) ItemHeight(int, int) int        { return px(altoFila, e.dpi()) }

func (e *estiloFilas) dpi() int {
	if e.a.lb != nil {
		return e.a.lb.DPI()
	}
	return 96
}

// carpetaCorta muestra las dos últimas carpetas de la ruta ("Hospital Castro\Martin Paves").
func carpetaCorta(p string) string {
	d := filepath.Dir(p)
	partes := strings.Split(filepath.ToSlash(d), "/")
	if len(partes) > 2 {
		partes = partes[len(partes)-2:]
	}
	return strings.Join(partes, string(filepath.Separator))
}

func tipoArchivo(p string) string {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".jpg", ".jpeg":
		return "JPG"
	case ".png":
		return "PNG"
	}
	return "PDF"
}

func (e *estiloFilas) StyleItem(s *walk.ListItemStyle) {
	defer sinPanico()
	a := e.a
	i := s.Index()
	if i < 0 || i >= len(a.model.paths) {
		return
	}
	c := s.Canvas()
	if c == nil {
		return
	}
	dpi := e.dpi()
	r := s.BoundsPixels()
	p := a.model.paths[i]
	sel := i == a.lb.CurrentIndex()

	// Fondo, línea inferior y franja de selección.
	fondo := colTarjeta
	if sel {
		fondo = colSelec
	}
	conPincel(fondo, func(b walk.Brush) error { return c.FillRectanglePixels(b, r) })
	conPincel(colLinea, func(b walk.Brush) error {
		return c.FillRectanglePixels(b, walk.Rectangle{X: r.X, Y: r.Y + r.Height - 1, Width: r.Width, Height: 1})
	})
	if sel {
		conPincel(colAzul, func(b walk.Brush) error {
			return c.FillRectanglePixels(b, walk.Rectangle{X: r.X, Y: r.Y, Width: px(3, dpi), Height: r.Height})
		})
	}

	x := r.X + px(8, dpi)
	// Número.
	c.DrawTextPixels(fmt.Sprint(i+1), fuentePeq, colGris,
		walk.Rectangle{X: x, Y: r.Y, Width: px(20, dpi), Height: r.Height},
		walk.TextRight|walk.TextVCenter|walk.TextSingleLine)
	x += px(28, dpi)

	// Etiqueta de tipo.
	tipo := tipoArchivo(p)
	colTipo := colMarino
	if tipo != "PDF" {
		colTipo = colIris
	}
	et := walk.Rectangle{X: x, Y: r.Y + (r.Height-px(18, dpi))/2, Width: px(36, dpi), Height: px(18, dpi)}
	rectRedondeado(c, et, px(6, dpi), colTipo, nil)
	c.DrawTextPixels(tipo, fuenteMini, walk.RGB(255, 255, 255), et, walk.TextCenter|walk.TextVCenter|walk.TextSingleLine)
	x += px(46, dpi)

	// Pastilla de páginas / error (a la derecha).
	info, colInfo, colInfoBg := "…", colGris, colGrisClaro
	if msg, bad := a.model.errs[p]; bad {
		info, colInfo, colInfoBg = "(!) "+msg, colError, colErrorBg
	} else if n, ok := a.model.pages[p]; ok {
		info = fmt.Sprintf("%d págs.", n)
		if n == 1 {
			info = "1 pág."
		}
	}
	wInfo := medirTexto(info, fuentePeq, dpi) + px(16, dpi)
	if max := r.Width / 3; wInfo > max {
		wInfo = max
	}
	pi := walk.Rectangle{X: r.X + r.Width - wInfo - px(12, dpi), Y: r.Y + (r.Height-px(20, dpi))/2, Width: wInfo, Height: px(20, dpi)}
	rectRedondeado(c, pi, px(20, dpi), colInfoBg, nil)
	c.DrawTextPixels(info, fuentePeq, colInfo, walk.Rectangle{X: pi.X + px(8, dpi), Y: pi.Y, Width: pi.Width - px(16, dpi), Height: pi.Height},
		walk.TextCenter|walk.TextVCenter|walk.TextSingleLine|walk.TextEndEllipsis)

	// Nombre y carpeta.
	wTexto := pi.X - x - px(10, dpi)
	mitad := r.Height / 2
	c.DrawTextPixels(filepath.Base(p), fuenteNormal, colTexto,
		walk.Rectangle{X: x, Y: r.Y + px(4, dpi), Width: wTexto, Height: mitad - px(2, dpi)},
		walk.TextLeft|walk.TextBottom|walk.TextSingleLine|walk.TextEndEllipsis)
	c.DrawTextPixels(carpetaCorta(p), fuentePeq, colGris,
		walk.Rectangle{X: x, Y: r.Y + mitad + px(1, dpi), Width: wTexto, Height: mitad - px(5, dpi)},
		walk.TextLeft|walk.TextTop|walk.TextSingleLine|walk.TextPathEllipsis)
}

// quitarBordeLista elimina el borde hundido clásico de la lista de Windows.
func quitarBordeLista(lb *walk.ListBox) {
	h := lb.Handle()
	st := win.GetWindowLong(h, win.GWL_STYLE)
	win.SetWindowLong(h, win.GWL_STYLE, st&^win.WS_BORDER)
	ex := win.GetWindowLong(h, win.GWL_EXSTYLE)
	win.SetWindowLong(h, win.GWL_EXSTYLE, ex&^win.WS_EX_CLIENTEDGE)
	win.SetWindowPos(h, 0, 0, 0, 0, 0, win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOZORDER|win.SWP_FRAMECHANGED)
}
