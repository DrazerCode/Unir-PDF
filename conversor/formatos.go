package conversor

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	_ "golang.org/x/image/bmp" // registra los formatos en image.Decode
	"golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

type formato int

const (
	fDesconocido formato = iota
	fJPEG
	fPNG
	fTIFF
	fWEBP
	fBMP
)

// detectar identifica el formato por el contenido (no por la extensión).
func detectar(cab []byte) formato {
	switch {
	case len(cab) >= 3 && cab[0] == 0xFF && cab[1] == 0xD8 && cab[2] == 0xFF:
		return fJPEG
	case len(cab) >= 8 && string(cab[:8]) == "\x89PNG\r\n\x1a\n":
		return fPNG
	case len(cab) >= 4 && (string(cab[:4]) == "II*\x00" || string(cab[:4]) == "MM\x00*"):
		return fTIFF
	case len(cab) >= 12 && string(cab[:4]) == "RIFF" && string(cab[8:12]) == "WEBP":
		return fWEBP
	case len(cab) >= 2 && string(cab[:2]) == "BM":
		return fBMP
	}
	return fDesconocido
}

var errNoImagen = errors.New("no es una imagen válida (JPG, PNG, TIFF, WEBP o BMP)")

func leerCabecera(f *os.File) []byte {
	cab := make([]byte, 16)
	n, _ := f.ReadAt(cab, 0)
	return cab[:n]
}

// PaginasImagen valida la imagen leyendo poco del archivo y devuelve cuántas
// páginas ocupará en el PDF: 1, salvo los TIFF de varias páginas.
func PaginasImagen(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	switch detectar(leerCabecera(f)) {
	case fJPEG, fPNG:
		if err := ValidarImagen(path); err != nil {
			return 0, err
		}
		return 1, nil
	case fTIFF:
		offs, err := paginasTIFF(f)
		if err != nil {
			return 0, err
		}
		if _, err := tiff.DecodeConfig(&paginaTIFF{f: f, cab: cabeceraTIFF(f, offs[0])}); err != nil {
			return 0, errors.New("TIFF no admitido: " + err.Error())
		}
		return len(offs), nil
	case fWEBP, fBMP:
		if _, _, err := image.DecodeConfig(io.NewSectionReader(f, 0, 1<<62)); err != nil {
			return 0, errNoImagen
		}
		return 1, nil
	}
	return 0, errNoImagen
}

// ---------- TIFF de varias páginas ----------
//
// Un TIFF es una cadena de "directorios" (IFD), uno por página; la cabecera
// indica dónde está el primero. golang.org/x/image/tiff solo lee el primero,
// así que para leer la página k se le presenta el mismo archivo con la
// cabecera apuntando al IFD k (todas las posiciones del archivo son absolutas).

func ordenTIFF(cab []byte) binary.ByteOrder {
	if len(cab) >= 2 && cab[0] == 'M' {
		return binary.BigEndian
	}
	return binary.LittleEndian
}

// paginasTIFF devuelve la posición del IFD de cada página.
func paginasTIFF(f *os.File) ([]uint32, error) {
	cab := leerCabecera(f)
	if len(cab) < 8 {
		return nil, errNoImagen
	}
	bo := ordenTIFF(cab)
	off := bo.Uint32(cab[4:8])
	var offs []uint32
	visto := map[uint32]bool{}
	for off != 0 && !visto[off] && len(offs) < 5000 {
		visto[off] = true
		var b [2]byte
		if _, err := f.ReadAt(b[:], int64(off)); err != nil {
			break
		}
		n := uint32(bo.Uint16(b[:]))
		offs = append(offs, off)
		var nx [4]byte
		if _, err := f.ReadAt(nx[:], int64(off)+2+12*int64(n)); err != nil {
			break
		}
		off = bo.Uint32(nx[:])
	}
	if len(offs) == 0 {
		return nil, errors.New("el TIFF no tiene páginas")
	}
	return offs, nil
}

func cabeceraTIFF(f *os.File, ifd uint32) [8]byte {
	var cab [8]byte
	copy(cab[:], leerCabecera(f))
	ordenTIFF(cab[:]).PutUint32(cab[4:8], ifd)
	return cab
}

// paginaTIFF es el archivo TIFF con la cabecera cambiada (ver arriba).
type paginaTIFF struct {
	f   io.ReaderAt
	cab [8]byte
}

func (p *paginaTIFF) ReadAt(b []byte, off int64) (int, error) {
	n, err := p.f.ReadAt(b, off)
	for i := 0; i < n && off+int64(i) < 8; i++ {
		b[i] = p.cab[off+int64(i)]
	}
	return n, err
}

// Read solo existe para cumplir io.Reader: tiff.Decode usa ReadAt.
func (p *paginaTIFF) Read([]byte) (int, error) { return 0, io.EOF }

// ---------- Conversión general (formatos nuevos y giros) ----------

// girar gira la imagen en sentido horario (0, 90, 180 o 270 grados).
func girar(img image.Image, grados int) image.Image {
	switch (grados%360 + 360) % 360 {
	case 90:
		return aplicarOrientacion(img, 6)
	case 180:
		return aplicarOrientacion(img, 3)
	case 270:
		return aplicarOrientacion(img, 8)
	}
	return img
}

// prepararPagina devuelve la página k de la imagen, ya girada, codificada
// como JPEG (si la original era JPEG) o PNG (sin pérdida), y su tamaño.
func prepararPagina(src string, k, grados int) ([]byte, int, int, error) {
	f, err := os.Open(src)
	if err != nil {
		return nil, 0, 0, err
	}
	defer f.Close()
	var img image.Image
	esJPEG := false
	switch detectar(leerCabecera(f)) {
	case fJPEG:
		data, err := os.ReadFile(src)
		if err != nil {
			return nil, 0, 0, err
		}
		if img, err = jpeg.Decode(bytes.NewReader(data)); err != nil {
			return nil, 0, 0, errors.New("no se pudo leer la imagen JPEG")
		}
		if o := orientacionEXIF(data); o >= 2 && o <= 8 {
			img = aplicarOrientacion(img, o)
		}
		esJPEG = true
	case fTIFF:
		offs, err := paginasTIFF(f)
		if err != nil {
			return nil, 0, 0, err
		}
		if k >= len(offs) {
			return nil, 0, 0, fmt.Errorf("el TIFF no tiene página %d", k+1)
		}
		if img, err = tiff.Decode(&paginaTIFF{f: f, cab: cabeceraTIFF(f, offs[k])}); err != nil {
			return nil, 0, 0, fmt.Errorf("no se pudo leer la página %d del TIFF: %v", k+1, err)
		}
		img = corregirFaxTIFF(f, offs[k], img)
	case fPNG, fWEBP, fBMP:
		if img, _, err = image.Decode(io.NewSectionReader(f, 0, 1<<62)); err != nil {
			return nil, 0, 0, errNoImagen
		}
	default:
		return nil, 0, 0, errNoImagen
	}
	img = girar(img, grados)

	var buf bytes.Buffer
	if esJPEG {
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95})
	} else {
		err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img)
	}
	if err != nil {
		return nil, 0, 0, err
	}
	return buf.Bytes(), img.Bounds().Dx(), img.Bounds().Dy(), nil
}

// importarPagina crea un PDF de una hoja A4 con la imagen, igual que ImagenAPDF.
func importarPagina(data []byte, w, h int, dst string) error {
	hoja := "A4P"
	if w > h {
		hoja = "A4L"
	}
	imp, err := pdfcpu.ParseImportDetails("formsize:"+hoja+", position:c, scalefactor:0.95 rel", types.POINTS)
	if err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	err = api.ImportImages(context.Background(), nil, out, []io.Reader{bytes.NewReader(data)}, imp, model.NewDefaultConfiguration())
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(dst)
		return errors.New("no se pudo convertir la imagen: " + err.Error())
	}
	return nil
}

// ImagenAPDFGeneral convierte cualquier imagen admitida, girada los grados
// indicados (sentido horario), en un PDF con una hoja A4 por página.
func ImagenAPDFGeneral(src, dst string, grados int) error {
	n, err := PaginasImagen(src)
	if err != nil {
		return err
	}
	if n == 1 {
		data, w, h, err := prepararPagina(src, 0, grados)
		if err != nil {
			return err
		}
		return importarPagina(data, w, h, dst)
	}
	// Varias páginas: una hoja por página (cada una vertical u horizontal
	// según su forma) y después se unen.
	tmp, err := os.MkdirTemp(filepath.Dir(dst), "paginas-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	var hojas []string
	for k := 0; k < n; k++ {
		data, w, h, err := prepararPagina(src, k, grados)
		if err != nil {
			return err
		}
		hoja := filepath.Join(tmp, fmt.Sprintf("p%05d.pdf", k))
		if err := importarPagina(data, w, h, hoja); err != nil {
			return err
		}
		hojas = append(hojas, hoja)
	}
	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	if err := api.MergeCreateFile(context.Background(), hojas, dst, false, conf); err != nil {
		os.Remove(dst)
		return errors.New("no se pudo unir las páginas del TIFF: " + err.Error())
	}
	return nil
}

// GirarPDF crea en dst una copia de src con todas las páginas giradas.
func GirarPDF(src, dst string, grados int) error {
	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	if err := api.RotateFile(context.Background(), src, dst, grados, nil, conf); err != nil {
		os.Remove(dst)
		return errors.New("no se pudo girar el PDF: " + err.Error())
	}
	return nil
}

// etiquetaTIFF lee el valor (corto) de una etiqueta del IFD en off; 0 si no está.
func etiquetaTIFF(f *os.File, off uint32, tag uint16) uint16 {
	bo := ordenTIFF(leerCabecera(f))
	var b [2]byte
	if _, err := f.ReadAt(b[:], int64(off)); err != nil {
		return 0
	}
	n := int(bo.Uint16(b[:]))
	e := make([]byte, 12*n)
	if _, err := f.ReadAt(e, int64(off)+2); err != nil {
		return 0
	}
	for i := 0; i < n; i++ {
		ent := e[12*i : 12*i+12]
		if bo.Uint16(ent[0:2]) != tag {
			continue
		}
		if bo.Uint16(ent[2:4]) == 4 { // LONG
			return uint16(bo.Uint32(ent[8:12]))
		}
		return bo.Uint16(ent[8:10]) // SHORT
	}
	return 0
}

// corregirFaxTIFF corrige un fallo de golang.org/x/image/tiff: las páginas en
// blanco y negro con compresión de fax (CCITT G3/G4) y convenio "0 = negro"
// (BlackIsZero) salen con los colores invertidos. (Con el convenio habitual
// de los escáneres, WhiteIsZero, las lee bien y no se toca nada.)
func corregirFaxTIFF(f *os.File, ifd uint32, img image.Image) image.Image {
	comp := etiquetaTIFF(f, ifd, 259)
	if (comp != 3 && comp != 4) || etiquetaTIFF(f, ifd, 262) != 1 {
		return img
	}
	g, ok := img.(*image.Gray)
	if !ok {
		return img
	}
	for i := range g.Pix {
		g.Pix[i] = 255 - g.Pix[i]
	}
	return g
}
