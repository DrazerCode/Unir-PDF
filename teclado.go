package main

// Atajos de teclado. Funcionan desde cualquier parte de la ventana.

import (
	"strings"

	"github.com/lxn/walk"
)

type atajo struct {
	mods   walk.Modifiers
	tecla  walk.Key
	nombre string // como se muestra al usuario
	desc   string
	accion func(a *app)
}

// Se rellena en init: la propia tabla incluye "ver atajos", que la lee.
var atajos []atajo

func init() {
	atajos = []atajo{
		{walk.ModControl, walk.KeyO, "Ctrl+O", "Añadir archivos", (*app).onAdd},
		{walk.ModControl | walk.ModShift, walk.KeyO, "Ctrl+Shift+O", "Agregar carpeta", (*app).onAddFolder},
		{walk.ModControl, walk.KeyUp, "Ctrl+↑", "Subir el archivo seleccionado", func(a *app) { a.move(-1) }},
		{walk.ModControl, walk.KeyDown, "Ctrl+↓", "Bajar el archivo seleccionado", func(a *app) { a.move(1) }},
		{walk.ModControl, walk.KeyR, "Ctrl+R", "Girar a la derecha", func(a *app) { a.girar(90) }},
		{walk.ModControl | walk.ModShift, walk.KeyR, "Ctrl+Shift+R", "Girar a la izquierda", func(a *app) { a.girar(-90) }},
		{0, walk.KeyDelete, "Supr", "Quitar el archivo seleccionado", (*app).onRemove},
		{walk.ModControl, walk.KeyDelete, "Ctrl+Supr", "Limpiar la lista", (*app).limpiarConfirmando},
		{0, walk.KeyPrior, "Re Pág", "Página anterior de la vista previa", func(a *app) { a.step(-1) }},
		{0, walk.KeyNext, "Av Pág", "Página siguiente de la vista previa", func(a *app) { a.step(1) }},
		{walk.ModControl, walk.KeyHome, "Ctrl+Inicio", "Primera página del resultado", func(a *app) { a.goGlobal(0) }},
		{walk.ModControl, walk.KeyEnd, "Ctrl+Fin", "Última página del resultado", func(a *app) { a.goGlobal(a.totalPages() - 1) }},
		{walk.ModControl, walk.KeyS, "Ctrl+S", "Unir PDF", (*app).onMerge},
		{walk.ModControl, walk.KeyU, "Ctrl+U", "Unir PDF", (*app).onMerge},
		{0, walk.KeyF1, "F1", "Ver los atajos de teclado", (*app).mostrarAtajos},
	}
}

// instalarAtajos registra los atajos en la ventana y deja el foco en la lista
// para poder moverse con las flechas desde el primer momento.
func (a *app) instalarAtajos() {
	for _, at := range atajos {
		at := at
		act := walk.NewAction()
		act.SetShortcut(walk.Shortcut{Modifiers: at.mods, Key: at.tecla})
		act.Triggered().Attach(func() {
			if a.mw.Enabled() { // no mientras se une o se actualiza
				at.accion(a)
			}
		})
		a.mw.ShortcutActions().Add(act)
	}
	a.lb.SetFocus()
}

// atajoDe devuelve el atajo principal de una acción, para las ayudas de los botones.
func atajoDe(desc string) string {
	for _, at := range atajos {
		if at.desc == desc {
			return at.nombre
		}
	}
	return ""
}

func (a *app) limpiarConfirmando() {
	if len(a.model.paths) == 0 {
		return
	}
	if walk.MsgBox(a.mw, "Limpiar", "¿Quitar todos los archivos de la lista?", walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) == walk.DlgCmdYes {
		a.onClear()
	}
}

func (a *app) mostrarAtajos() {
	var sb strings.Builder
	for _, at := range atajos {
		sb.WriteString(at.nombre + "\t" + at.desc + "\n")
	}
	sb.WriteString("\n↑ / ↓\tMoverse por la lista\n")
	walk.MsgBox(a.mw, "Atajos de teclado", sb.String(), walk.MsgBoxIconInformation)
}
