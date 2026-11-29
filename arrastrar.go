package main

// Reordenar la lista arrastrando con el ratón: se pulsa sobre un archivo y se
// arrastra. El archivo arrastrado sigue seleccionado en su sitio y una línea
// azul entre filas marca dónde caerá; al soltar se mueve allí. Esc cancela.
//
// Los mensajes del ratón llegan desde wndProcLista (filas.go). Mientras se
// arrastra, los movimientos no se pasan a la lista de Windows: si no, ella
// movería la selección con el ratón y parecería que se elige otro archivo.

import (
	"fmt"
	"path/filepath"

	"github.com/lxn/win"

	"unirpdf/lista"
)

// itemEn devuelve el índice de la fila bajo el punto (x, y) en píxeles de la
// lista; si el punto queda fuera, la fila más cercana. -1 si la lista está vacía.
func (a *app) itemEn(x, y int) int {
	n := len(a.model.paths)
	if n == 0 {
		return -1
	}
	lp := uintptr(uint16(int16(x))) | uintptr(uint16(int16(y)))<<16
	idx := int(uint16(a.lb.SendMessage(win.LB_ITEMFROMPOINT, 0, lp)))
	if y < 0 {
		idx = int(a.lb.SendMessage(win.LB_GETTOPINDEX, 0, 0))
		if idx > 0 {
			idx--
		}
	}
	if idx >= n {
		idx = n - 1
	}
	return idx
}

// lineaInsercion indica si hay que dibujar la línea de destino en la fila i y
// si va arriba (true) o abajo (false) de ella.
func (a *app) lineaInsercion(i int) (dibujar, arriba bool) {
	if !a.arrastrando || a.arrHasta < 0 || a.arrHasta == a.arrDesde || i != a.arrHasta {
		return false, false
	}
	// Al bajar, el archivo queda después de la fila destino; al subir, antes.
	return true, a.arrHasta < a.arrDesde
}

func (a *app) arrastreDown(x, y int) {
	a.arrDesde, a.arrHasta, a.arrastrando, a.arrCancelado = a.itemEn(x, y), -1, false, false
}

// arrastreMove devuelve true si el movimiento pertenece a un arrastre (y por
// tanto no debe llegar a la lista de Windows).
func (a *app) arrastreMove(x, y int, botonIzq bool) bool {
	if a.arrCancelado && botonIzq {
		return true // cancelado con Esc: ignorar el ratón hasta soltar el botón
	}
	if a.arrDesde < 0 || !botonIzq {
		return false
	}
	// Desplazar la lista si el ratón pasa del borde.
	var cr win.RECT
	win.GetClientRect(a.lb.Handle(), &cr)
	if y < 0 {
		a.lb.SendMessage(win.WM_VSCROLL, win.SB_LINEUP, 0)
	} else if int32(y) >= cr.Bottom {
		a.lb.SendMessage(win.WM_VSCROLL, win.SB_LINEDOWN, 0)
	}

	hasta := a.itemEn(x, y)
	if hasta != a.arrDesde {
		a.arrastrando = true
	}
	if !a.arrastrando {
		return true
	}
	a.setFilaHover(-1)
	win.SetCursor(win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_SIZENS)))
	if hasta != a.arrHasta {
		a.arrHasta = hasta
		win.InvalidateRect(a.lb.Handle(), nil, false) // filas en memoria: sin destello
		if hasta == a.arrDesde {
			a.status.SetText(fmt.Sprintf("«%s» se queda en su sitio", filepath.Base(a.model.paths[a.arrDesde])))
		} else {
			a.status.SetText(fmt.Sprintf("Suelta para mover «%s» a la posición %d  ·  Esc para cancelar",
				filepath.Base(a.model.paths[a.arrDesde]), hasta+1))
		}
	}
	return true
}

func (a *app) arrastreUp(x, y int) {
	desde, hasta, arrastrando := a.arrDesde, a.arrHasta, a.arrastrando
	a.terminarArrastre()
	a.arrCancelado = false
	if desde < 0 || !arrastrando || hasta < 0 || hasta == desde {
		a.updateStatus()
		return
	}
	// Se aplica después de que la lista de Windows termine de procesar el
	// "soltar", para no cambiar su contenido a mitad de ese proceso.
	a.mw.Synchronize(func() {
		if desde >= len(a.model.paths) || hasta >= len(a.model.paths) {
			return
		}
		a.model.paths = lista.Mover(a.model.paths, desde, hasta)
		a.refresh(hasta) // también restaura el texto de estado y la vista previa
	})
}

// cancelarArrastre deja todo como estaba (tecla Esc).
func (a *app) cancelarArrastre() bool {
	if !a.arrastrando {
		return false
	}
	a.terminarArrastre()
	a.arrCancelado = true
	a.updateStatus()
	return true
}

func (a *app) terminarArrastre() {
	hubo := a.arrastrando
	a.arrDesde, a.arrHasta, a.arrastrando = -1, -1, false
	if hubo {
		win.InvalidateRect(a.lb.Handle(), nil, false)
	}
}
