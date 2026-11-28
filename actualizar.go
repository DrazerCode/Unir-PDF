package main

// Botón de estado de actualización (esquina inferior izquierda):
//   verde    = la app está al día (clic: volver a comprobar)
//   amarillo = hay versión nueva (clic: descargarla, instalarla y reiniciar)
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

// pintarBotonAct dibuja el botón según el estado actual.
func (a *app) pintarBotonAct(c *walk.Canvas, _ walk.Rectangle) error {
	fondo, texto := walk.RGB(225, 225, 225), walk.RGB(70, 70, 70)
	switch a.actEstado {
	case actAlDia:
		fondo, texto = walk.RGB(40, 155, 65), walk.RGB(255, 255, 255)
	case actDisponible, actDescargando:
		fondo, texto = walk.RGB(245, 192, 25), walk.RGB(55, 40, 0)
	}
	b := a.actBtn.ClientBoundsPixels()
	brush, err := walk.NewSolidColorBrush(fondo)
	if err != nil {
		return err
	}
	defer brush.Dispose()
	r := b.Height
	if err := c.FillRoundedRectanglePixels(brush, b, walk.Size{Width: r, Height: r}); err != nil {
		return err
	}
	font := a.actFont
	if font == nil {
		font = a.actBtn.Font()
	}
	return c.DrawTextPixels(a.actTexto, font, texto, b, walk.TextCenter|walk.TextVCenter|walk.TextSingleLine|walk.TextEndEllipsis)
}

func (a *app) setEstadoAct(e estadoAct, texto, ayuda string) {
	a.actEstado, a.actTexto = e, texto
	a.actBtn.SetToolTipText(ayuda)
	a.actBtn.Invalidate()
}

// iniciarActualizador limpia restos de una actualización anterior y comprueba
// si hay versión nueva al arrancar y cada pocas horas.
func (a *app) iniciarActualizador() {
	a.actFont, _ = walk.NewFont("Segoe UI", 8, walk.FontBold)
	a.actBtn.SetCursor(walk.CursorHand())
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
	a.setEstadoAct(actComprobando, "Comprobando actualizaciones…", "")
	go func() {
		info, err := actualizador.Consultar(context.Background(), actualizador.URLInfo, versionNum)
		a.mw.Synchronize(func() {
			switch {
			case err != nil:
				a.setEstadoAct(actError, "Sin comprobar actualizaciones · clic para reintentar",
					"No se pudo comprobar si hay versión nueva: "+err.Error())
			case actualizador.EsMasNueva(info.Version, versionNum):
				a.actInfo = info
				a.setEstadoAct(actDisponible, "Nueva versión: "+info.Nombre+" · clic para actualizar",
					fmt.Sprintf("Tienes la %s. Haz clic para descargar la %s (%.0f MB); la app se reiniciará sola y conservará la lista de archivos.",
						version, info.Nombre, float64(info.Tamano)/1e6))
			default:
				a.setEstadoAct(actAlDia, "Actualizado · "+version,
					"Tienes la última versión. Clic para volver a comprobar.")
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
	a.setEstadoAct(actDescargando, "Descargando "+info.Nombre+"…", "")

	go func() {
		ultimo := -1
		nuevo, err := actualizador.Descargar(context.Background(), info, exe, versionNum, func(hecho, total int64) {
			if total <= 0 {
				return
			}
			if p := int(hecho * 100 / total); p != ultimo {
				ultimo = p
				a.mw.Synchronize(func() {
					a.setEstadoAct(actDescargando, fmt.Sprintf("Descargando %s… %d %%", info.Nombre, p), "")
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
		a.setEstadoAct(actDisponible, "Nueva versión: "+info.Nombre+" · clic para actualizar", "")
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
