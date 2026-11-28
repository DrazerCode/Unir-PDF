// Package actualizador comprueba en GitHub si hay una versión nueva de la app,
// la descarga verificando su huella SHA-256 y reemplaza el ejecutable.
//
// En Windows un .exe en uso no se puede sobrescribir, pero sí renombrar: el
// actual pasa a "<exe>.old", el nuevo ocupa su lugar y, al arrancar la nueva
// versión, se borra el .old.
package actualizador

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// URLInfo es el archivo que describe la última versión publicada.
const URLInfo = "https://raw.githubusercontent.com/DrazerCode/unir-pdf/main/descarga/version.json"

// Info describe una versión publicada.
type Info struct {
	Version string `json:"version"` // p. ej. "5.1.0"
	Nombre  string `json:"nombre"`  // p. ej. "Beta 5.1"
	URL     string `json:"url"`     // descarga del .exe
	SHA256  string `json:"sha256"`  // huella del .exe
	Tamano  int64  `json:"tamano"`  // bytes
}

var cliente = &http.Client{Timeout: 0} // sin límite global: las descargas usan contexto

func peticion(ctx context.Context, url, versionLocal string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "UnirPDF/"+versionLocal)
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := cliente.Do(req)
	if err != nil {
		return nil, errors.New("sin conexión con GitHub")
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub respondió %d", resp.StatusCode)
	}
	return resp, nil
}

// Consultar descarga y valida la información de la última versión.
func Consultar(ctx context.Context, url, versionLocal string) (*Info, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	resp, err := peticion(ctx, url, versionLocal)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var info Info
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&info); err != nil {
		return nil, errors.New("información de versión no válida")
	}
	if _, err := partes(info.Version); err != nil || info.URL == "" || len(info.SHA256) != 64 {
		return nil, errors.New("información de versión incompleta")
	}
	if !strings.HasPrefix(info.URL, "https://") {
		return nil, errors.New("la descarga debe ser https")
	}
	return &info, nil
}

func partes(v string) ([]int, error) {
	ps := strings.Split(strings.TrimSpace(v), ".")
	out := make([]int, len(ps))
	for i, p := range ps {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("versión no válida: %q", v)
		}
		out[i] = n
	}
	return out, nil
}

// EsMasNueva indica si la versión remota es posterior a la local ("5.1" > "5.0.3").
func EsMasNueva(remota, local string) bool {
	r, err1 := partes(remota)
	l, err2 := partes(local)
	if err1 != nil || err2 != nil {
		return false
	}
	for i := 0; i < len(r) || i < len(l); i++ {
		var a, b int
		if i < len(r) {
			a = r[i]
		}
		if i < len(l) {
			b = l[i]
		}
		if a != b {
			return a > b
		}
	}
	return false
}

// Descargar baja la versión nueva junto al ejecutable actual (mismo disco,
// para poder renombrar) y comprueba su SHA-256. progreso puede ser nil.
func Descargar(ctx context.Context, info *Info, exeActual, versionLocal string, progreso func(hecho, total int64)) (string, error) {
	nuevo := exeActual + ".new"
	resp, err := peticion(ctx, info.URL, versionLocal)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	f, err := os.Create(nuevo)
	if err != nil {
		return "", errSinPermiso(err)
	}
	total := info.Tamano
	if total <= 0 {
		total = resp.ContentLength
	}
	h := sha256.New()
	var hecho int64
	buf := make([]byte, 256<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				os.Remove(nuevo)
				return "", werr
			}
			h.Write(buf[:n])
			hecho += int64(n)
			if progreso != nil {
				progreso(hecho, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			os.Remove(nuevo)
			return "", errors.New("la descarga se interrumpió")
		}
	}
	if err := f.Close(); err != nil {
		os.Remove(nuevo)
		return "", err
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), info.SHA256) {
		os.Remove(nuevo)
		return "", errors.New("el archivo descargado no coincide con el publicado (puede que GitHub aún lo esté actualizando; inténtalo en unos minutos)")
	}
	return nuevo, nil
}

// ErrSinPermiso indica que no se puede escribir en la carpeta del programa.
var ErrSinPermiso = errors.New("no hay permiso para escribir en la carpeta del programa")

func errSinPermiso(err error) error {
	if errors.Is(err, os.ErrPermission) {
		return ErrSinPermiso
	}
	return err
}

// Reemplazar coloca nuevo en lugar de exeActual (el actual queda como .old).
func Reemplazar(exeActual, nuevo string) error {
	viejo := exeActual + ".old"
	os.Remove(viejo) // por si quedó de una actualización anterior
	if err := os.Rename(exeActual, viejo); err != nil {
		os.Remove(nuevo)
		return errSinPermiso(err)
	}
	if err := os.Rename(nuevo, exeActual); err != nil {
		os.Rename(viejo, exeActual) // deshacer
		os.Remove(nuevo)
		return errSinPermiso(err)
	}
	return nil
}

// LimpiarAntiguo borra el ejecutable anterior y descargas a medias. Se llama al
// arrancar; la versión anterior puede tardar un instante en cerrarse, así que
// reintenta durante unos segundos.
func LimpiarAntiguo(exeActual string) {
	os.Remove(exeActual + ".new")
	viejo := exeActual + ".old"
	for i := 0; i < 20; i++ {
		if err := os.Remove(viejo); err == nil || errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}

// GuardarLista escribe las rutas en un archivo temporal para pasárselas a la
// nueva versión al reiniciar, y devuelve su ruta.
func GuardarLista(rutas []string) (string, error) {
	f, err := os.CreateTemp("", "UnirPDF-lista-*.txt")
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(strings.Join(rutas, "\n"))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return f.Name(), err
}

// LeerLista lee (y borra) un archivo creado por GuardarLista. Solo acepta
// archivos de la carpeta temporal con el nombre esperado.
func LeerLista(path string) []string {
	if !strings.HasPrefix(filepath.Base(path), "UnirPDF-lista-") ||
		!strings.EqualFold(filepath.Clean(filepath.Dir(path)), filepath.Clean(os.TempDir())) {
		return nil
	}
	data, err := os.ReadFile(path)
	os.Remove(path)
	if err != nil {
		return nil
	}
	var out []string
	for _, l := range strings.Split(string(data), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}
