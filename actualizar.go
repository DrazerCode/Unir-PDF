package main

// Indicador de actualización (esquina inferior izquierda): un punto de color
// y un texto corto. Son una etiqueta y un enlace normales, que nunca crecen,
// así que no quitan espacio a la lista ni al visor.
//   verde    = "Actualizado"
//   amarillo = enlace "Actualizar a Beta X" (descarga, instala y reinicia)
//   gris     = "Comprobando…" o "Sin conexión · reintentar"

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

// setEstadoAct pinta el punto y pone el texto. El texto puede llevar un
// enlace <a>...</a>, que es la parte en la que se puede hacer clic.
func (a *app) setEstadoAct(e estadoAct, texto, ayuda string) {
	a.actEstado = e
	color := walk.RGB(170, 170, 170) // gris: comprobando / sin conexión
	switch e {
	case actAlDia:
		color = walk.RGB(40, 160, 70)
	case actDisponible, actDescargando:
		color = walk.RGB(235, 175, 0)
	}
	a.actPunto.SetTextColor(color)
	a.actLink.SetText(texto)
	a.actLink.SetToolTipText(ayuda)
	a.actPunto.SetToolTipText(ayuda)
}

// iniciarActualizador limpia restos de una actualización anterior y comprueba
// si hay versión nueva al arrancar y cada pocas horas.
func (a *app) iniciarActualizador() {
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

// onLinkAct se ejecuta al pulsar el enlace del indicador.
func (a *app) onLinkAct(*walk.LinkLabelLink) {
	switch a.actEstado {
	case actDisponible:
		a.actualizar()
	case actError:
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
				a.setEstadoAct(actError, "Sin conexión · <a>reintentar</a>",
					"No se pudo comprobar si hay versión nueva ("+err.Error()+"). Clic para reintentar.")
			case actualizador.EsMasNueva(info.Version, versionNum):
				a.actInfo = info
				a.setEstadoAct(actDisponible, "<a>Actualizar a "+info.Nombre+"</a>",
					fmt.Sprintf("Tienes la %s. Haz clic para descargar la %s (%.0f MB); la app se reiniciará sola y conservará la lista de archivos.",
						version, info.Nombre, float64(info.Tamano)/1e6))
			default:
				a.setEstadoAct(actAlDia, "Actualizado",
					"Tienes la última versión ("+version+").")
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
		a.setEstadoAct(actDisponible, "<a>Actualizar a "+info.Nombre+"</a>", "Clic para descargar e instalar la "+info.Nombre)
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
