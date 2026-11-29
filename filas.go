package main

// Dibujo de las filas de la lista: número, etiqueta de tipo (PDF/JPG/PNG),
// nombre con su carpeta debajo y una pastilla con las páginas o el error.

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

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
	case ".tif", ".tiff":
		return "TIFF"
	case ".webp":
		return "WEBP"
	case ".bmp":
		return "BMP"
	}
	return "PDF"
}

// StyleItem solo se usaría si fallara la interceptación de WM_DRAWITEM
// (ver instalarDibujoFilas); normalmente las filas las dibuja dibujarFila.
func (e *estiloFilas) StyleItem(s *walk.ListItemStyle) {
	defer sinPanico()
	if c := s.Canvas(); c != nil {
		e.a.pintarFila(c, s.Index(), s.BoundsPixels(), e.dpi())
	}
}

// pintarFila dibuja la fila i completa dentro de r.
func (a *app) pintarFila(c *walk.Canvas, i int, r walk.Rectangle, dpi int) {
	if i < 0 || i >= len(a.model.paths) {
		conPincel(colTarjeta, func(b walk.Brush) error { return c.FillRectanglePixels(b, r) })
		return
	}
	p := a.model.paths[i]
	sel := i == a.lb.CurrentIndex()

	// Fondo (selección / ratón encima), línea inferior y franja de selección.
	fondo := colTarjeta
	if sel {
		fondo = colSelec
	} else if i == a.filaHover {
		fondo = colHover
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
		if g := a.model.giro[p]; g != 0 {
			info += fmt.Sprintf(" · %d°", g)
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

	// Línea de destino al arrastrar (ver arrastrar.go).
	if dibujar, arriba := a.lineaInsercion(i); dibujar {
		grosor, d := px(3, dpi), px(9, dpi)
		y := r.Y
		if !arriba {
			y = r.Y + r.Height - grosor
		}
		rectRedondeado(c, walk.Rectangle{X: r.X + px(10, dpi), Y: y, Width: r.Width - px(20, dpi), Height: grosor}, grosor, colAzul, nil)
		yc := y + grosor/2 - d/2
		if yc < r.Y {
			yc = r.Y
		} else if yc+d > r.Y+r.Height {
			yc = r.Y + r.Height - d
		}
		conPincel(colAzul, func(b walk.Brush) error {
			return c.FillEllipsePixels(b, walk.Rectangle{X: r.X + px(6, dpi), Y: yc, Width: d, Height: d})
		})
	}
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

// ---------- Dibujo sin parpadeo ----------
//
// walk pinta primero en pantalla el fondo "resaltado" del tema de Windows y
// después llama a StyleItem, así que al pasar el ratón se veía un destello.
// Para evitarlo se intercepta WM_DRAWITEM en la ventana que contiene la lista
// (antes de que walk lo reenvíe a la lista): cada fila se dibuja entera en
// memoria y se copia a la pantalla de una vez. El resaltado al pasar el ratón
// lo lleva la app (filaHover), también sin parpadeo.

var (
	appFilas       *app
	procPadreLista uintptr
	procLista      uintptr
)

func (a *app) instalarDibujoFilas() {
	appFilas = a
	a.filaHover = -1
	lb := a.lb.Handle()
	procPadreLista = win.SetWindowLongPtr(win.GetParent(lb), win.GWLP_WNDPROC, syscall.NewCallback(wndProcPadreLista))
	procLista = win.SetWindowLongPtr(lb, win.GWLP_WNDPROC, syscall.NewCallback(wndProcLista))
}

func wndProcPadreLista(hwnd win.HWND, msg uint32, wp, lp uintptr) uintptr {
	if msg == win.WM_DRAWITEM {
		dis := *(**win.DRAWITEMSTRUCT)(unsafe.Pointer(&lp))
		if a := appFilas; a != nil && dis.HwndItem == a.lb.Handle() {
			a.dibujarFila(dis)
			return 1
		}
	}
	return win.CallWindowProc(procPadreLista, hwnd, msg, wp, lp)
}

func wndProcLista(hwnd win.HWND, msg uint32, wp, lp uintptr) uintptr {
	if a := appFilas; a != nil {
		switch msg {
		case win.WM_ERASEBKGND:
			// Solo se pinta el hueco bajo la última fila; las filas se pintan
			// enteras en dibujarFila. Borrar todo causaba otro destello.
			a.borrarFondoLista(win.HDC(wp))
			return 1
		case win.WM_LBUTTONDOWN:
			a.arrastreDown(int(int16(lp&0xFFFF)), int(int16((lp>>16)&0xFFFF)))
		case win.WM_MOUSEMOVE:
			x, y := int(int16(lp&0xFFFF)), int(int16((lp>>16)&0xFFFF))
			if a.arrastreMove(x, y, wp&win.MK_LBUTTON != 0) {
				return 0 // arrastrando: que la lista no mueva la selección
			}
			a.ratonSobreLista(x, y)
		case win.WM_LBUTTONUP:
			a.arrastreUp(int(int16(lp&0xFFFF)), int(int16((lp>>16)&0xFFFF)))
		case win.WM_KEYDOWN:
			if wp == win.VK_ESCAPE && a.cancelarArrastre() {
				return 0
			}
		case win.WM_MOUSELEAVE:
			a.setFilaHover(-1)
		}
	}
	return win.CallWindowProc(procLista, hwnd, msg, wp, lp)
}

// enMemoria dibuja con f en una imagen de w x h y la copia a hdc en (x, y).
func enMemoria(hdc win.HDC, x, y, w, h, dpi int, f func(c *walk.Canvas)) {
	defer sinPanico()
	if w <= 0 || h <= 0 {
		return
	}
	bmp, err := walk.NewBitmapForDPI(walk.Size{Width: w, Height: h}, dpi)
	if err != nil {
		return
	}
	defer bmp.Dispose()
	c, err := walk.NewCanvasFromImage(bmp)
	if err != nil {
		return
	}
	defer c.Dispose()
	f(c)
	win.BitBlt(hdc, int32(x), int32(y), int32(w), int32(h), c.HDC(), 0, 0, win.SRCCOPY)
}

func (a *app) dibujarFila(dis *win.DRAWITEMSTRUCT) {
	rc := dis.RcItem
	w, h := int(rc.Right-rc.Left), int(rc.Bottom-rc.Top)
	i := int(dis.ItemID)
	enMemoria(dis.HDC, int(rc.Left), int(rc.Top), w, h, a.lb.DPI(), func(c *walk.Canvas) {
		a.pintarFila(c, i, walk.Rectangle{Width: w, Height: h}, a.lb.DPI())
	})
}

// rectFila devuelve el rectángulo de la fila i en la lista.
func (a *app) rectFila(i int) (win.RECT, bool) {
	var r win.RECT
	ok := a.lb.SendMessage(win.LB_GETITEMRECT, uintptr(i), uintptr(unsafe.Pointer(&r))) != ^uintptr(0)
	return r, ok
}

func (a *app) borrarFondoLista(hdc win.HDC) {
	var cr win.RECT
	win.GetClientRect(a.lb.Handle(), &cr)
	y0 := int32(0)
	if n := len(a.model.paths); n > 0 {
		if r, ok := a.rectFila(n - 1); ok && r.Bottom > 0 {
			y0 = r.Bottom
		}
	}
	if y0 >= cr.Bottom {
		return
	}
	w, h := int(cr.Right), int(cr.Bottom-y0)
	enMemoria(hdc, 0, int(y0), w, h, a.lb.DPI(), func(c *walk.Canvas) {
		conPincel(colTarjeta, func(b walk.Brush) error {
			return c.FillRectanglePixels(b, walk.Rectangle{Width: w, Height: h})
		})
	})
}

func (a *app) ratonSobreLista(x, y int) {
	i := -1
	if n := len(a.model.paths); n > 0 {
		lp := uintptr(uint16(int16(x))) | uintptr(uint16(int16(y)))<<16
		res := a.lb.SendMessage(win.LB_ITEMFROMPOINT, 0, lp)
		if res>>16&0xFFFF == 0 { // dentro de una fila
			if idx := int(uint16(res)); idx < n {
				// Windows devuelve la fila más cercana aunque el ratón esté en el
				// hueco bajo la última: solo cuenta si está dentro de la fila.
				if r, ok := a.rectFila(idx); ok && int32(y) >= r.Top && int32(y) < r.Bottom {
					i = idx
				}
			}
		}
	}
	a.setFilaHover(i)
	// Avisar cuando el ratón salga de la lista (WM_MOUSELEAVE).
	tme := win.TRACKMOUSEEVENT{DwFlags: win.TME_LEAVE, HwndTrack: a.lb.Handle()}
	tme.CbSize = uint32(unsafe.Sizeof(tme))
	win.TrackMouseEvent(&tme)
}

func (a *app) setFilaHover(i int) {
	if i == a.filaHover {
		return
	}
	for _, f := range []int{a.filaHover, i} {
		if r, ok := a.rectFila(f); f >= 0 && ok {
			win.InvalidateRect(a.lb.Handle(), &r, false) // sin borrar el fondo: sin destello
		}
	}
	a.filaHover = i
}
