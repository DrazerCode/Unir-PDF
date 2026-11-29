package main

// Indicador de actualización (abajo a la izquierda): un punto de color con un
// texto corto, dibujado como imagen de tamaño fijo.
//   verde    = "Actualizado" (clic: volver a comprobar)
//   amarillo = "Actualizar a Beta X" (clic: descargarla, instalarla y reiniciar)
//   gris     = comprobando, o sin conexión (clic: reintentar)

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/lxn/walk"

	"unirpdf/actualizador"
)

type estadoAct int

const (
	actComprobando estadoAct = iota
	actAlDia
	actDisponible
	actDescargando
	actError
)

const intervaloComprobacion = 6 * time.Hour

// dibujarIndicador dibuja el punto de color y el texto en una imagen del
// tamaño justo (un ImageView en modo "ideal", que nunca crece).
func (a *app) dibujarIndicador() {
	defer sinPanico()
	punto, texto := walk.RGB(170, 170, 170), colGris
	switch a.actEstado {
	case actAlDia:
		punto = walk.RGB(40, 160, 70)
	case actDisponible, actDescargando:
		punto, texto = walk.RGB(235, 175, 0), walk.RGB(150, 105, 0)
	}
	dpi := a.actIV.DPI()
	d := px(9, dpi) // diámetro del punto
	sep := px(6, dpi)
	w := d + sep + medirTexto(a.actTexto, fuentePeq, dpi) + px(2, dpi)
	h := px(20, dpi)
	bmp, err := walk.NewBitmapForDPI(walk.Size{Width: w, Height: h}, dpi)
	if err != nil {
		return
	}
	c, err := walk.NewCanvasFromImage(bmp)
	if err != nil {
		bmp.Dispose()
		return
	}
	conPincel(colFondo, func(b walk.Brush) error { return c.FillRectanglePixels(b, walk.Rectangle{Width: w, Height: h}) })
	conPincel(punto, func(b walk.Brush) error {
		return c.FillEllipsePixels(b, walk.Rectangle{X: 0, Y: (h - d) / 2, Width: d, Height: d})
	})
	c.DrawTextPixels(a.actTexto, fuentePeq, texto, walk.Rectangle{X: d + sep, Y: 0, Width: w - d - sep, Height: h},
		walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	c.Dispose()
	a.actIV.SetImage(bmp)
	if a.actBmp != nil {
		a.actBmp.Dispose()
	}
	a.actBmp = bmp
}

func (a *app) setEstadoAct(e estadoAct, texto, ayuda string) {
	a.actEstado, a.actTexto = e, texto
	a.actIV.SetToolTipText(ayuda)
	a.dibujarIndicador()
}

// iniciarActualizador limpia restos de una actualización anterior y comprueba
// si hay versión nueva al arrancar y cada pocas horas.
func (a *app) iniciarActualizador() {
	a.actIV.SetCursor(walk.CursorHand())
	if exe, err := ejecutable(); err == nil {
		go actualizador.LimpiarAntiguo(exe)
	}
	a.comprobar()
	go func() {
		t := time.NewTicker(intervaloComprobacion)
		for range t.C {
			a.mw.Synchronize(func() {
				if a.actEstado != actDescargando {
					a.comprobar()
				}
			})
		}
	}()
}

func (a *app) onClickAct(x, y int, button walk.MouseButton) {
	if button != walk.LeftButton {
		return
	}
	switch a.actEstado {
	case actDisponible:
		a.actualizar()
	case actAlDia, actError:
		a.comprobar()
	}
}

// comprobar consulta en segundo plano la última versión publicada.
func (a *app) comprobar() {
	a.setEstadoAct(actComprobando, "Comprobando…", "")
	go func() {
		info, err := actualizador.Consultar(context.Background(), actualizador.URLInfo, versionNum)
		a.mw.Synchronize(func() {
			switch {
			case err != nil:
				a.setEstadoAct(actError, "Sin conexión",
					"No se pudo comprobar si hay versión nueva ("+err.Error()+"). Clic para reintentar.")
			case actualizador.EsMasNueva(info.Version, versionNum):
				a.actInfo = info
				a.setEstadoAct(actDisponible, "Actualizar a "+info.Nombre,
					fmt.Sprintf("Tienes la %s. Haz clic para descargar la %s (%.0f MB); la app se reiniciará sola y conservará la lista de archivos.",
						version, info.Nombre, float64(info.Tamano)/1e6))
			default:
				a.setEstadoAct(actAlDia, "Actualizado",
					"Tienes la última versión ("+version+"). Clic para volver a comprobar.")
			}
		})
	}()
}

// actualizar descarga la versión nueva, reemplaza el ejecutable y reinicia la
// app con la misma lista de archivos.
func (a *app) actualizar() {
	info := a.actInfo
	exe, err := ejecutable()
	if info == nil || err != nil {
		return
	}
	a.mw.SetEnabled(false) // evitar cambios mientras se actualiza
	a.setEstadoAct(actDescargando, "Descargando…", "")

	go func() {
		ultimo := -1
		nuevo, err := actualizador.Descargar(context.Background(), info, exe, versionNum, func(hecho, total int64) {
			if total <= 0 {
				return
			}
			if p := int(hecho * 100 / total); p != ultimo {
				ultimo = p
				a.mw.Synchronize(func() {
					a.setEstadoAct(actDescargando, fmt.Sprintf("Descargando… %d %%", p), "")
				})
			}
		})
		if err == nil {
			err = actualizador.Reemplazar(exe, nuevo)
		}
		a.mw.Synchronize(func() { a.terminarActualizacion(exe, info, err) })
	}()
}

func (a *app) terminarActualizacion(exe string, info *actualizador.Info, err error) {
	if err != nil {
		a.mw.SetEnabled(true)
		a.setEstadoAct(actDisponible, "Actualizar a "+info.Nombre, "Clic para descargar e instalar la "+info.Nombre)
		if err == actualizador.ErrSinPermiso {
			if walk.MsgBox(a.mw, "Actualizar",
				"No se puede actualizar automáticamente porque el programa está en una carpeta protegida:\n\n"+
					filepath.Dir(exe)+"\n\n¿Quieres descargar la nueva versión con el navegador?",
				walk.MsgBoxYesNo|walk.MsgBoxIconWarning) == walk.DlgCmdYes {
				abrirURL(info.URL)
			}
			return
		}
		walk.MsgBox(a.mw, "Actualizar", "No se pudo actualizar:\n\n"+err.Error(), walk.MsgBoxIconError)
		return
	}

	// Reiniciar con la misma lista de archivos.
	args := []string{}
	if len(a.model.paths) > 0 {
		if p, err := actualizador.GuardarLista(a.model.paths); err == nil {
			args = append(args, "--lista="+p)
		}
	}
	if err := exec.Command(exe, args...).Start(); err != nil {
		walk.MsgBox(a.mw, "Actualizar",
			"Se instaló la "+info.Nombre+". Cierra y vuelve a abrir la app para usarla.", walk.MsgBoxIconInformation)
		a.mw.SetEnabled(true)
		return
	}
	a.mw.Close() // main limpia y termina el proceso
}

// argumentosIniciales devuelve los archivos con los que arrancar: los pasados
// por línea de comandos y, tras una actualización, la lista guardada.
func argumentosIniciales() []string {
	var out []string
	for _, arg := range os.Args[1:] {
		if len(arg) > 8 && arg[:8] == "--lista=" {
			out = append(out, actualizador.LeerLista(arg[8:])...)
			continue
		}
		out = append(out, arg)
	}
	return out
}

func ejecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return exe, nil
}

func abrirURL(url string) {
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
