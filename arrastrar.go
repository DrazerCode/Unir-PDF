package main

// Reordenar la lista arrastrando con el ratón: se pulsa sobre un archivo, se
// arrastra (la fila resaltada marca el destino) y al soltar se mueve allí.

import (
	"fmt"
	"path/filepath"

	"github.com/lxn/walk"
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

func (a *app) onListaMouseDown(x, y int, button walk.MouseButton) {
	if button != walk.LeftButton {
		return
	}
	a.arrDesde, a.arrastrando = a.itemEn(x, y), false
}

func (a *app) onListaMouseMove(x, y int, button walk.MouseButton) {
	if a.arrDesde < 0 || button&walk.LeftButton == 0 {
		return
	}
	hasta := a.itemEn(x, y)
	if hasta != a.arrDesde {
		a.arrastrando = true
	}
	if a.arrastrando {
		win.SetCursor(win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_SIZENS)))
		a.status.SetText(fmt.Sprintf("Suelta para mover «%s» a la posición %d",
			filepath.Base(a.model.paths[a.arrDesde]), hasta+1))
	}
}

func (a *app) onListaMouseUp(x, y int, button walk.MouseButton) {
	desde, arrastrando := a.arrDesde, a.arrastrando
	a.arrDesde, a.arrastrando = -1, false
	if desde < 0 || !arrastrando {
		return
	}
	hasta := a.itemEn(x, y)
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
