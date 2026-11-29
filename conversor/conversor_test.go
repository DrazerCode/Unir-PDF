package conversor

import (
	"context"
	"image"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"unirpdf/visor"
)

// Las imágenes de testdata/ tienen un marco negro y un triángulo rojo en la
// parte de arriba, para poder comprobar giros e inversiones de color.

var (
	visorOnce sync.Once
	visorT    *visor.Visor
)

func dibujar(t *testing.T, pdf string, pag int) *image.RGBA {
	t.Helper()
	visorOnce.Do(func() {
		v, err := visor.Nuevo()
		if err != nil {
			t.Fatal(err)
		}
		visorT = v
	})
	img, err := visorT.Dibujar(context.Background(), pdf, pag, 400, 400)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// centroRojo devuelve dónde está el triángulo rojo, en proporción (0..1) de la página.
func centroRojo(img *image.RGBA) (float64, float64, bool) {
	b := img.Bounds()
	var sx, sy, n float64
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R > 150 && c.G < 90 && c.B < 90 {
				sx, sy, n = sx+float64(x), sy+float64(y), n+1
			}
		}
	}
	if n == 0 {
		return 0, 0, false
	}
	return sx / n / float64(b.Dx()), sy / n / float64(b.Dy()), true
}

func horizontal(img *image.RGBA) bool { return img.Bounds().Dx() > img.Bounds().Dy() }

// fondoClaro comprueba que el interior de la hoja no salió invertido (negro).
func fondoClaro(t *testing.T, img *image.RGBA) {
	t.Helper()
	b := img.Bounds()
	c := img.RGBAAt(b.Dx()/2, b.Dy()*3/4)
	if c.R < 150 || c.G < 150 || c.B < 150 {
		t.Errorf("fondo oscuro %v: ¿colores invertidos?", c)
	}
}

func convertir(t *testing.T, src string, grados int) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "out.pdf")
	var err error
	if !EsImagen(src) {
		err = GirarPDF(src, dst, grados)
	} else {
		err = ImagenAPDFGeneral(src, dst, grados)
	}
	if err != nil {
		t.Fatalf("%s %d°: %v", src, grados, err)
	}
	return dst
}

func paginasPDF(t *testing.T, pdf string) int {
	n, err := api.PageCountFile(context.Background(), pdf)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestFormatosNuevos(t *testing.T) {
	casos := []struct {
		archivo    string
		paginas    int
		horizontal []bool
	}{
		{"multipagina.tif", 3, []bool{false, false, true}},
		{"fax_g4_whiteiszero.tif", 1, []bool{true}},
		{"fax_g4_blackiszero.tif", 1, []bool{true}},
		{"transparente.webp", 1, []bool{false}},
		{"foto.webp", 1, []bool{false}},
		{"imagen.bmp", 1, []bool{false}},
	}
	for _, c := range casos {
		t.Run(c.archivo, func(t *testing.T) {
			src := filepath.Join("testdata", c.archivo)
			n, err := PaginasImagen(src)
			if err != nil || n != c.paginas {
				t.Fatalf("PaginasImagen = %d, %v; quería %d", n, err, c.paginas)
			}
			pdf := convertir(t, src, 0)
			if got := paginasPDF(t, pdf); got != c.paginas {
				t.Fatalf("el PDF tiene %d páginas, quería %d", got, c.paginas)
			}
			for i := 0; i < c.paginas; i++ {
				img := dibujar(t, pdf, i)
				fondoClaro(t, img)
				if horizontal(img) != c.horizontal[i] {
					t.Errorf("página %d: horizontal=%v, quería %v", i+1, horizontal(img), c.horizontal[i])
				}
			}
		})
	}
}

func TestArchivosNoValidos(t *testing.T) {
	for _, f := range []string{"falso.tif"} {
		if _, err := PaginasImagen(filepath.Join("testdata", f)); err == nil {
			t.Errorf("%s: se aceptó un archivo no válido", f)
		}
	}
}

func TestGiros(t *testing.T) {
	// Dónde debe quedar el triángulo (arriba en la original) tras cada giro horario.
	esperado := map[int]func(x, y float64) bool{
		0:   func(x, y float64) bool { return y < 0.4 && x > 0.35 && x < 0.65 }, // arriba
		90:  func(x, y float64) bool { return x > 0.6 && y > 0.35 && y < 0.65 }, // derecha
		180: func(x, y float64) bool { return y > 0.6 && x > 0.35 && x < 0.65 }, // abajo
		270: func(x, y float64) bool { return x < 0.4 && y > 0.35 && y < 0.65 }, // izquierda
	}
	for _, f := range []string{"normal.png", "movil_exif6.jpg", "multipagina.tif", "imagen.bmp", "foto.webp"} {
		for g, ok := range esperado {
			pdf := convertir(t, filepath.Join("testdata", f), g)
			img := dibujar(t, pdf, 0)
			x, y, hay := centroRojo(img)
			if !hay || !ok(x, y) {
				t.Errorf("%s girado %d°: triángulo en (%.2f, %.2f)", f, g, x, y)
			}
			if horizontal(img) != (g == 90 || g == 270) {
				t.Errorf("%s girado %d°: horizontal=%v", f, g, horizontal(img))
			}
		}
	}
}

func TestGirarPDF(t *testing.T) {
	for _, g := range []int{90, 180, 270} {
		pdf := convertir(t, filepath.Join("testdata", "doc.pdf"), g)
		if paginasPDF(t, pdf) != 1 {
			t.Fatal("páginas")
		}
		if img := dibujar(t, pdf, 0); horizontal(img) != (g != 180) {
			t.Errorf("PDF girado %d°: horizontal=%v", g, horizontal(img))
		}
	}
}

// Sin giro, JPG y PNG deben seguir usando ImagenAPDF (el camino de siempre).
func TestCacheSinGiroUsaCaminoDeSiempre(t *testing.T) {
	for _, f := range []string{"normal.png", "movil_exif6.jpg"} {
		if !esJPEGoPNG(filepath.Join("testdata", f)) {
			t.Errorf("%s no se reconoce como JPG/PNG", f)
		}
	}
	for _, f := range []string{"multipagina.tif", "foto.webp", "imagen.bmp"} {
		if esJPEGoPNG(filepath.Join("testdata", f)) {
			t.Errorf("%s se reconoce como JPG/PNG", f)
		}
	}
	c := NuevaCache()
	defer c.Borrar()
	pdf := filepath.Join("testdata", "doc.pdf")
	if p, err := c.PDF(pdf, 0); err != nil || p != pdf {
		t.Errorf("un PDF sin girar debe usarse tal cual: %q %v", p, err)
	}
	p1, _ := c.PDF(filepath.Join("testdata", "normal.png"), 90)
	p2, _ := c.PDF(filepath.Join("testdata", "normal.png"), 90)
	if p1 == "" || p1 != p2 {
		t.Error("la caché no reutiliza la conversión girada")
	}
}

func TestMain(m *testing.M) {
	model.ConfigPath = "disable"
	os.Exit(m.Run())
}
