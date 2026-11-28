package actualizador

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestEsMasNueva(t *testing.T) {
	casos := []struct {
		r, l string
		want bool
	}{
		{"5.1.0", "5.0.3", true}, {"5.1", "5.1.0", false}, {"5.0.3", "5.1.0", false},
		{"5.10.0", "5.9.9", true}, {"6", "5.99", true}, {"5.1.0", "5.1.0", false},
		{"basura", "5.0", false}, {"5.0", "basura", false},
	}
	for _, c := range casos {
		if got := EsMasNueva(c.r, c.l); got != c.want {
			t.Errorf("EsMasNueva(%q, %q) = %v", c.r, c.l, got)
		}
	}
}

// servidor simula GitHub: /version.json y /UnirPDF.exe.
func servidor(t *testing.T, exe []byte, shaPublicado string) *httptest.Server {
	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/version.json":
			fmt.Fprintf(w, `{"version":"9.0.0","nombre":"Beta 9.0","url":"%s/UnirPDF.exe","sha256":"%s","tamano":%d}`,
				srv.URL, shaPublicado, len(exe))
		case "/roto.json":
			fmt.Fprint(w, `{"version":"9.0.0"}`)
		case "/UnirPDF.exe":
			w.Write(exe)
		default:
			http.NotFound(w, r)
		}
	}))
	cliente = srv.Client()
	t.Cleanup(srv.Close)
	return srv
}

func sha(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func TestActualizacionCompleta(t *testing.T) {
	nuevoExe := []byte(strings.Repeat("version nueva ", 100000))
	srv := servidor(t, nuevoExe, sha(nuevoExe))
	ctx := context.Background()

	info, err := Consultar(ctx, srv.URL+"/version.json", "5.1.0")
	if err != nil || info.Version != "9.0.0" || !EsMasNueva(info.Version, "5.1.0") {
		t.Fatalf("Consultar: %+v %v", info, err)
	}
	if _, err := Consultar(ctx, srv.URL+"/roto.json", "5.1.0"); err == nil {
		t.Fatal("se aceptó una info incompleta")
	}

	dir := t.TempDir()
	exe := filepath.Join(dir, "UnirPDF.exe")
	os.WriteFile(exe, []byte("version vieja"), 0o755)

	var ultimo int64
	nuevo, err := Descargar(ctx, info, exe, "5.1.0", func(h, tot int64) { ultimo = h })
	if err != nil || ultimo != int64(len(nuevoExe)) {
		t.Fatalf("Descargar: %v (progreso %d)", err, ultimo)
	}
	if err := Reemplazar(exe, nuevo); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(exe)
	if string(got) != string(nuevoExe) {
		t.Fatal("el ejecutable no fue reemplazado")
	}
	if old, _ := os.ReadFile(exe + ".old"); string(old) != "version vieja" {
		t.Fatal("no se guardó el .old")
	}
	LimpiarAntiguo(exe)
	if _, err := os.Stat(exe + ".old"); !os.IsNotExist(err) {
		t.Fatal("no se borró el .old")
	}
}

func TestHuellaIncorrecta(t *testing.T) {
	exeData := []byte("contenido alterado")
	srv := servidor(t, exeData, strings.Repeat("0", 64))
	info, err := Consultar(context.Background(), srv.URL+"/version.json", "5.1.0")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "UnirPDF.exe")
	os.WriteFile(exe, []byte("version vieja"), 0o755)
	if _, err := Descargar(context.Background(), info, exe, "5.1.0", nil); err == nil {
		t.Fatal("se aceptó un archivo con huella distinta")
	}
	if _, err := os.Stat(exe + ".new"); !os.IsNotExist(err) {
		t.Fatal("quedó la descarga a medias")
	}
	if got, _ := os.ReadFile(exe); string(got) != "version vieja" {
		t.Fatal("se tocó el ejecutable actual")
	}
}

func TestLista(t *testing.T) {
	rutas := []string{`C:\Hospital Castro\a.pdf`, `C:\Hospital Castro\foto 1.jpg`, `D:\x.png`}
	p, err := GuardarLista(rutas)
	if err != nil {
		t.Fatal(err)
	}
	if got := LeerLista(p); !reflect.DeepEqual(got, rutas) {
		t.Fatalf("lista: %v", got)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("no se borró la lista temporal")
	}
	// Un archivo cualquiera no se acepta como lista.
	otro := filepath.Join(t.TempDir(), "cosa.txt")
	os.WriteFile(otro, []byte("x"), 0o644)
	if LeerLista(otro) != nil {
		t.Fatal("se aceptó un archivo ajeno como lista")
	}
}
