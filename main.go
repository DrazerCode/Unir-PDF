// UnirPDF: aplicación de escritorio para Windows que combina varios PDF en uno.
package main

import (
	"context"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	act "github.com/DrazerCode/Actualizador"
	"github.com/DrazerCode/Actualizador/walkui"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"unirpdf/conversor"
	"unirpdf/nombre"
	"unirpdf/selector"
	"unirpdf/visor"
)

// versionNum se compara con la versión publicada en GitHub; version es el nombre visible.
const (
	versionNum = "7.0.2"
	version    = "Beta 7.0.2"
)

// Tamaño máximo con el que se dibuja cada página; la vista la ajusta al panel.
const renderW, renderH = 1000, 1400

// fileModel alimenta la lista visible; guarda las rutas completas y las páginas de cada PDF.
type fileModel struct {
	walk.ListModelBase
	paths []string
	pages map[string]int    // páginas por ruta (ausente = aún sin contar)
	errs  map[string]string // ruta -> motivo por el que no se puede leer
	giro  map[string]int    // ruta -> grados de giro en sentido horario (0, 90, 180, 270)
}

func (m *fileModel) ItemCount() int { return len(m.paths) }
func (m *fileModel) Value(i int) interface{} {
	p := m.paths[i]
	info := "…"
	if e, ok := m.errs[p]; ok {
		info = "(!) " + e
	} else if n, ok := m.pages[p]; ok {
		if n == 1 {
			info = "1 pág."
		} else {
			info = fmt.Sprintf("%d págs.", n)
		}
		if conversor.EsImagen(p) {
			info += " · imagen"
		}
	}
	return fmt.Sprintf("%d.  %s   (%s)", i+1, filepath.Base(p), info)
}

type app struct {
	mw      *walk.MainWindow
	lb      *walk.ListBox
	status  *walk.Label
	model   *fileModel
	iv      *walk.ImageView
	pvTitle *walk.Label
	pvInfo  *walk.Label
	pvPos   *walk.Label
	btnPrev *boton
	btnNext *boton
	btnFst  *boton
	btnLst  *boton
	btnUnir *boton
	botones []*boton // todos, para dibujarlos al arrancar

	cabecera *walk.CustomWidget
	iconoCab *walk.Icon

	visor    *visor.Visor // nil hasta que PDFium termine de cargar
	conv     *conversor.Cache
	visorErr error
	// Se cierra cuando PDFium termina de cargar (bien o con error).
	visorListo chan struct{}
	counting   bool

	curFile, curPage int // página mostrada en la vista previa (curFile = -1: ninguna)
	navigating       bool
	cancelRender     context.CancelFunc
	bitmap           *walk.Bitmap

	// Arrastrar para reordenar (ver arrastrar.go).
	arrDesde     int // fila pulsada, -1 si ninguna
	arrHasta     int // fila destino mientras se arrastra, -1 si ninguna
	arrastrando  bool
	arrCancelado bool // se pulsó Esc: ignorar el ratón hasta soltar el botón
	filaHover    int  // fila bajo el ratón (-1: ninguna), ver filas.go

	// Indicador de actualización (módulo compartido DrazerCode/Actualizador).
	ind *walkui.Indicador
}

// cfgAct identifica la app ante el actualizador: dónde publica sus versiones.
var cfgAct = act.Config{Repo: "DrazerCode/Unir-PDF", Version: versionNum, App: "UnirPDF"}

func init() {
	// Una app de ventana (-H windowsgui) no tiene consola y os.Stdout/os.Stderr
	// apuntan a un handle inválido. Los redirigimos a NUL para que ninguna
	// librería falle al intentar usarlos.
	if f, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0); err == nil {
		os.Stdout, os.Stderr = f, f
	}
}

func main() {
	a := &app{
		model:    &fileModel{pages: map[string]int{}, errs: map[string]string{}, giro: map[string]int{}},
		curFile:  -1,
		arrDesde: -1,
		arrHasta: -1,
		conv:     conversor.NuevaCache(),

		visorListo: make(chan struct{}),
	}

	crearFuentes()
	a.ind = walkui.Nuevo(cfgAct, walkui.Opciones{
		NombreVersion: version,
		Fondo:         &colFondo,
		Fuente:        fuentePeq,
		ColorTexto:    &colGris,
		Estado:        func() []string { return a.model.paths }, // la lista se conserva al actualizar
		QueConserva:   "la lista de archivos",
	})

	// Botones planos (ver boton.go).
	// desc es la descripción de la acción en teclado.go: da la ayuda con el atajo.
	nb := func(dst **boton, texto, desc string, estilo estiloBoton, fondo walk.Color, f func()) ImageView {
		b := nuevoBoton(texto, estilo, fondo, f)
		b.ayuda = desc
		if k := atajoDe(desc); k != "" {
			b.ayuda += " (" + k + ")"
		}
		if dst != nil {
			*dst = b
		}
		a.botones = append(a.botones, b)
		return b.widget()
	}
	nav := func(dst **boton, texto, desc string, f func()) ImageView {
		w := nb(dst, texto, desc, botonNormal, colTarjeta, f)
		(*dst).anchoMin, (*dst).activo = 40, false
		return w
	}
	// tarjeta: panel blanco con borde fino.
	tarjeta := func(stretch int, hijos ...Widget) Composite {
		return Composite{
			StretchFactor: stretch,
			Background:    SolidColorBrush{Color: colBorde},
			Layout:        VBox{Margins: Margins{Left: 1, Top: 1, Right: 1, Bottom: 1}},
			Children: []Widget{Composite{
				Background: SolidColorBrush{Color: colTarjeta},
				Layout:     VBox{MarginsZero: true, Spacing: 0},
				Children:   hijos,
			}},
		}
	}

	err := MainWindow{
		AssignTo:   &a.mw,
		Title:      "Unir PDF - " + version,
		MinSize:    Size{Width: 900, Height: 560},
		Size:       Size{Width: 1180, Height: 740},
		Font:       Font{Family: "Segoe UI", PointSize: 9},
		Background: SolidColorBrush{Color: colFondo},
		Layout:     VBox{MarginsZero: true, Spacing: 0},
		OnDropFiles: func(files []string) {
			a.addFiles(files)
		},
		Children: []Widget{
			// Cabecera (alto fijo).
			CustomWidget{
				AssignTo:            &a.cabecera,
				MinSize:             Size{Height: altoCabecera},
				MaxSize:             Size{Height: altoCabecera},
				InvalidatesOnResize: true,
				PaintPixels:         a.pintarCabecera,
			},
			// Cuerpo. StretchFactor alto: se queda con todo el alto sobrante
			// (la cabecera también "quiere crecer", pero su alto es fijo).
			Composite{
				StretchFactor: 1000,
				Layout:        VBox{Margins: Margins{Left: 16, Top: 14, Right: 16, Bottom: 6}, Spacing: 10},
				Children: []Widget{
					HSplitter{
						StretchFactor: 1000,
						HandleWidth:   14,
						Children: []Widget{
							// Lista de archivos.
							tarjeta(5,
								Composite{
									Layout: HBox{Margins: Margins{Left: 10, Top: 10, Right: 12, Bottom: 10}, Spacing: 6},
									Children: []Widget{
										nb(nil, "+ Añadir", "Añadir archivos", botonPrimario, colTarjeta, a.onAdd),
										nb(nil, "Agregar carpeta", "Agregar carpeta", botonNormal, colTarjeta, a.onAddFolder),
										nb(nil, "▲", "Subir el archivo seleccionado", botonNormal, colTarjeta, func() { a.move(-1) }),
										nb(nil, "▼", "Bajar el archivo seleccionado", botonNormal, colTarjeta, func() { a.move(1) }),
										nb(nil, "Girar 90°", "Girar a la derecha", botonNormal, colTarjeta, func() { a.girar(90) }),
										nb(nil, "Quitar", "Quitar el archivo seleccionado", botonNormal, colTarjeta, a.onRemove),
										nb(nil, "Limpiar", "Limpiar la lista", botonPeligro, colTarjeta, a.onClear),
										HSpacer{},
										Label{Text: "F1: atajos", Font: Font{Family: "Segoe UI", PointSize: 8}, TextColor: colGris},
									},
								},
								ListBox{
									AssignTo:              &a.lb,
									Model:                 a.model,
									ItemStyler:            &estiloFilas{a: a},
									OnCurrentIndexChanged: a.onSelect,
								},
							),
							// Vista previa.
							tarjeta(4,
								Composite{
									Layout: HBox{Margins: Margins{Left: 14, Top: 11, Right: 14, Bottom: 11}},
									Children: []Widget{
										Label{AssignTo: &a.pvTitle, Text: "Vista previa", Font: Font{Family: "Segoe UI", PointSize: 9, Bold: true}, TextColor: colTexto},
										HSpacer{},
										Label{AssignTo: &a.pvInfo, Font: Font{Family: "Segoe UI", PointSize: 8}, TextColor: colGris},
									},
								},
								ImageView{
									AssignTo:   &a.iv,
									Mode:       ImageViewModeZoom,
									Background: SolidColorBrush{Color: colMesa},
								},
								Composite{
									Layout: HBox{Margins: Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
									Children: []Widget{
										HSpacer{},
										nav(&a.btnFst, "|◀", "Primera página del resultado", func() { a.goGlobal(0) }),
										nav(&a.btnPrev, "◀", "Página anterior de la vista previa", func() { a.step(-1) }),
										Label{AssignTo: &a.pvPos, MinSize: Size{Width: 220}, TextAlignment: AlignCenter, TextColor: colTexto},
										nav(&a.btnNext, "▶", "Página siguiente de la vista previa", func() { a.step(1) }),
										nav(&a.btnLst, "▶|", "Última página del resultado", func() { a.goGlobal(a.totalPages() - 1) }),
										HSpacer{},
									},
								},
							),
						},
					},
					// Pie: indicador de actualización, resumen y botón principal.
					Composite{
						Layout: HBox{MarginsZero: true, Spacing: 14},
						Children: []Widget{
							a.ind.Widget(),
							Label{AssignTo: &a.status, Text: "0 archivos", TextColor: colGris},
							HSpacer{},
							nb(&a.btnUnir, "Unir PDF", "Unir PDF", botonPrincipal, colFondo, a.onMerge),
						},
					},
					Composite{
						Layout: HBox{MarginsZero: true},
						Children: []Widget{
							HSpacer{},
							Label{
								Text:      "APP desarrollada por TMO Martin Paves Ibaceta",
								Font:      Font{Family: "Segoe UI", PointSize: 7},
								TextColor: walk.RGB(138, 148, 166),
							},
						},
					},
				},
			},
		},
	}.Create()
	if err != nil {
		walk.MsgBox(nil, "Error", err.Error(), walk.MsgBoxIconError)
		return
	}

	quitarBordeLista(a.lb)
	a.instalarDibujoFilas()
	for _, b := range a.botones {
		b.iniciar()
	}
	a.instalarAtajos()
	a.updatePreview()
	// Icono de la ventana (barra de título y barra de tareas): el mismo que lleva el .exe.
	if ico, err := walk.NewIconFromResource("APP"); err == nil {
		a.mw.SetIcon(ico)
	}
	a.startVisor()
	a.ind.Iniciar(a.mw)
	// Abrir maximizada (ocupa toda la pantalla, sin ocultar la barra de tareas).
	// Al restaurarla vuelve al tamaño normal de 1180 x 740.
	win.ShowWindow(a.mw.Handle(), win.SW_SHOWMAXIMIZED)

	// Archivos pasados al abrir (o la lista que conservó una actualización).
	if files := act.ArgumentosIniciales(cfgAct.App); len(files) > 0 {
		a.addFiles(files)
	}
	a.mw.Run()

	// La ventana ya se cerró: borrar los PDF temporales de las imágenes (como
	// mucho 2 s, por si una conversión sigue en curso) y terminar el proceso
	// de inmediato. No se espera a que PDFium u otras tareas en segundo plano
	// acaben: Windows libera toda su memoria al salir, y esperar podía dejar el
	// proceso colgado e invisible tras cerrar la ventana.
	hecho := make(chan struct{})
	go func() {
		if a.visor != nil {
			a.visor.SoltarArchivo() // si no, Windows no deja borrar el PDF abierto
		}
		a.conv.Borrar()
		close(hecho)
	}()
	select {
	case <-hecho:
	case <-time.After(2 * time.Second):
	}
	os.Exit(0)
}

// ---------- Lista de archivos ----------

func (a *app) refresh(sel int) {
	if sel >= len(a.model.paths) {
		sel = len(a.model.paths) - 1
	}
	a.navigating = true
	a.model.PublishItemsReset()
	a.lb.SetCurrentIndex(sel)
	a.navigating = false
	a.curFile, a.curPage = sel, 0
	a.updatePreview()
	a.updateStatus()
}

func (a *app) updateStatus() {
	n := len(a.model.paths)
	s := fmt.Sprintf("%d archivos", n)
	if n == 1 {
		s = "1 archivo"
	}
	if n > 0 && a.allCounted() {
		s += fmt.Sprintf("  ·  %d páginas en total", a.totalPages())
	}
	if bad := a.badCount(); bad > 0 {
		s += fmt.Sprintf("  ·  (!) %d no se pueden leer", bad)
	}
	a.status.SetText(s)
}

func (a *app) addFiles(files []string) {
	skipped := 0
	for _, f := range files {
		if info, err := os.Stat(f); err == nil && info.IsDir() {
			a.model.paths = append(a.model.paths, pdfsInFolder(f)...)
			continue
		}
		if conversor.EsAdmitido(f) {
			a.model.paths = append(a.model.paths, f)
		} else {
			skipped++
		}
	}
	a.refresh(len(a.model.paths) - 1)
	a.countPages()
	if skipped > 0 {
		walk.MsgBox(a.mw, "Aviso", fmt.Sprintf("Se ignoraron %d archivo(s) que no son PDF ni imágenes admitidas (JPG, PNG, TIFF, WEBP, BMP).", skipped), walk.MsgBoxIconWarning)
	}
}

func (a *app) onAdd() {
	dlg := &walk.FileDialog{
		Title: "Selecciona archivos PDF o imágenes",
		Filter: "PDF e imágenes (*.pdf;*.jpg;*.jpeg;*.png;*.tif;*.tiff;*.webp;*.bmp)|*.pdf;*.jpg;*.jpeg;*.png;*.tif;*.tiff;*.webp;*.bmp" +
			"|Archivos PDF (*.pdf)|*.pdf|Imágenes JPG (*.jpg;*.jpeg)|*.jpg;*.jpeg|Imágenes PNG (*.png)|*.png" +
			"|Imágenes TIFF (*.tif;*.tiff)|*.tif;*.tiff|Imágenes WEBP (*.webp)|*.webp|Imágenes BMP (*.bmp)|*.bmp",
	}
	if ok, err := dlg.ShowOpenMultiple(a.mw); err != nil || !ok {
		return
	}
	a.addFiles(dlg.FilePaths)
}

func (a *app) onAddFolder() {
	const titulo = "Selecciona una carpeta con archivos PDF o imágenes"
	// Selector moderno de Windows, abierto en el Escritorio.
	dir, ok, err := selector.Carpeta(uintptr(a.mw.Handle()), titulo, selector.Escritorio())
	if err != nil { // si no está disponible, el selector clásico
		dlg := &walk.FileDialog{Title: titulo}
		if ok, err := dlg.ShowBrowseFolder(a.mw); err != nil || !ok {
			return
		}
		dir, ok = dlg.FilePath, true
	}
	if !ok {
		return
	}
	found := pdfsInFolder(dir)
	if len(found) == 0 {
		walk.MsgBox(a.mw, "Agregar carpeta", "La carpeta seleccionada no contiene archivos PDF ni imágenes admitidas.", walk.MsgBoxIconInformation)
		return
	}
	a.addFiles(found)
}

func (a *app) onRemove() {
	i := a.lb.CurrentIndex()
	if i < 0 {
		return
	}
	a.model.paths = append(a.model.paths[:i], a.model.paths[i+1:]...)
	if i >= len(a.model.paths) {
		i = len(a.model.paths) - 1
	}
	a.refresh(i)
}

func (a *app) move(d int) {
	i := a.lb.CurrentIndex()
	j := i + d
	if i < 0 || j < 0 || j >= len(a.model.paths) {
		return
	}
	p := a.model.paths
	p[i], p[j] = p[j], p[i]
	a.refresh(j)
}

func (a *app) onClear() {
	a.model.paths = nil
	a.refresh(-1)
}

// pdfsInFolder devuelve los PDF, JPG y PNG de una carpeta (sin subcarpetas) en orden
// natural: "doc2.pdf" va antes que "doc10.pdf".
func pdfsInFolder(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && conversor.EsAdmitido(e.Name()) {
			names = append(names, e.Name())
		}
	}
	sort.Slice(names, func(i, j int) bool { return naturalLess(names[i], names[j]) })
	paths := make([]string, len(names))
	for i, n := range names {
		paths[i] = filepath.Join(dir, n)
	}
	return paths
}

// naturalLess compara sin distinguir mayúsculas y tratando los números como valores.
func naturalLess(a, b string) bool {
	ra, rb := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	i, j := 0, 0
	for i < len(ra) && j < len(rb) {
		if unicode.IsDigit(ra[i]) && unicode.IsDigit(rb[j]) {
			si := i
			for i < len(ra) && unicode.IsDigit(ra[i]) {
				i++
			}
			sj := j
			for j < len(rb) && unicode.IsDigit(rb[j]) {
				j++
			}
			na := strings.TrimLeft(string(ra[si:i]), "0")
			nb := strings.TrimLeft(string(rb[sj:j]), "0")
			if len(na) != len(nb) {
				return len(na) < len(nb)
			}
			if na != nb {
				return na < nb
			}
			continue
		}
		if ra[i] != rb[j] {
			return ra[i] < rb[j]
		}
		i++
		j++
	}
	return len(ra)-i < len(rb)-j
}

// ---------- Vista previa ----------

// startVisor carga PDFium en segundo plano para no bloquear la ventana.
func (a *app) startVisor() {
	go func() {
		v, err := visor.Nuevo()
		a.mw.Synchronize(func() {
			a.visor, a.visorErr = v, err
			close(a.visorListo) // a partir de aquí a.visor ya no cambia
			a.updatePreview()
		})
	}()
}

// contarUno devuelve las páginas de un archivo lo más rápido posible:
//   - imágenes: solo se valida la cabecera (siempre es 1 página);
//   - PDF: se lee el índice interno con pdfcpu; si falla (cifrado, dañado...),
//     se recurre a PDFium, esperando a que termine de cargar si hace falta.
func (a *app) contarUno(p string) (int, error) {
	if conversor.EsImagen(p) {
		return conversor.PaginasImagen(p) // 1, o varias en un TIFF multipágina
	}
	if n, err := visor.PaginasRapido(p); err == nil && n > 0 {
		return n, nil
	}
	<-a.visorListo
	if a.visor == nil {
		return 0, a.visorErr
	}
	return a.visor.Paginas(p)
}

// countPages cuenta en segundo plano, varios a la vez, las páginas de los
// archivos que aún no se conocen. No espera a PDFium.
func (a *app) countPages() {
	if a.counting {
		return
	}
	var pending []string
	visto := map[string]bool{}
	for _, p := range a.model.paths {
		_, ok1 := a.model.pages[p]
		_, ok2 := a.model.errs[p]
		if !ok1 && !ok2 && !visto[p] {
			visto[p] = true
			pending = append(pending, p)
		}
	}
	if len(pending) == 0 {
		return
	}
	a.counting = true

	trabajos := make(chan string)
	var wg sync.WaitGroup
	for w := 0; w < min(4, runtime.NumCPU()); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range trabajos {
				n, err := a.contarUno(p)
				a.mw.Synchronize(func() { a.resultadoConteo(p, n, err) })
			}
		}()
	}
	go func() {
		for _, p := range pending {
			trabajos <- p
		}
		close(trabajos)
		wg.Wait()
		a.mw.Synchronize(func() {
			a.counting = false
			a.updatePreview() // ya se conoce el total de páginas del resultado
			a.countPages()    // por si se añadieron archivos mientras tanto
			a.preconvertir()
		})
	}()
}

// resultadoConteo guarda las páginas de p y redibuja solo su fila.
func (a *app) resultadoConteo(p string, n int, err error) {
	if err != nil {
		a.model.errs[p] = err.Error()
	} else {
		a.model.pages[p] = n
	}
	for i, q := range a.model.paths {
		if q == p {
			if r, ok := a.rectFila(i); ok {
				win.InvalidateRect(a.lb.Handle(), &r, false)
			}
		}
	}
	a.updateStatus()
	if a.curFile >= 0 && a.curFile < len(a.model.paths) && a.model.paths[a.curFile] == p {
		a.updatePreview()
	}
}

// preconvertir pasa a PDF, en segundo plano y de una en una, las imágenes de
// la lista, para que la vista previa y la unión no tengan que esperar.
func (a *app) preconvertir() {
	var imgs []string
	for _, p := range a.model.paths {
		if _, bad := a.model.errs[p]; conversor.EsImagen(p) && !bad {
			imgs = append(imgs, p)
		}
	}
	if len(imgs) == 0 {
		return
	}
	go func() {
		for _, p := range imgs {
			a.conv.PDF(p, a.model.giro[p]) // queda en la caché; si ya estaba, no hace nada
		}
	}()
}

func (a *app) pagesOf(i int) (int, bool) {
	n, ok := a.model.pages[a.model.paths[i]]
	return n, ok
}

func (a *app) allCounted() bool {
	for i := range a.model.paths {
		if _, ok := a.pagesOf(i); !ok {
			if _, bad := a.model.errs[a.model.paths[i]]; !bad {
				return false
			}
		}
	}
	return true
}

func (a *app) badCount() int {
	n := 0
	for _, p := range a.model.paths {
		if _, bad := a.model.errs[p]; bad {
			n++
		}
	}
	return n
}

func (a *app) totalPages() int {
	t := 0
	for i := range a.model.paths {
		n, _ := a.pagesOf(i)
		t += n
	}
	return t
}

// globalOf convierte (archivo, página) en la página del documento resultante (base 0).
func (a *app) globalOf(file, page int) int {
	g := page
	for i := 0; i < file; i++ {
		n, _ := a.pagesOf(i)
		g += n
	}
	return g
}

// locate hace lo contrario que globalOf.
func (a *app) locate(g int) (file, page int) {
	for i := range a.model.paths {
		n, _ := a.pagesOf(i)
		if g < n {
			return i, g
		}
		g -= n
	}
	return -1, 0
}

// onSelect se ejecuta al seleccionar un archivo: muestra su primera página.
func (a *app) onSelect() {
	if a.navigating || a.arrastrando { // al arrastrar, la vista previa espera a que se suelte
		return
	}
	if a.navigating {
		return
	}
	a.curFile, a.curPage = a.lb.CurrentIndex(), 0
	a.updatePreview()
}

func (a *app) goGlobal(g int) {
	f, p := a.locate(g)
	if f < 0 {
		return
	}
	a.curFile, a.curPage = f, p
	a.navigating = true
	a.lb.SetCurrentIndex(f)
	a.navigating = false
	a.updatePreview()
}

// step avanza o retrocede una página del resultado, saltando entre archivos.
func (a *app) step(d int) {
	if a.curFile < 0 {
		return
	}
	a.goGlobal(a.globalOf(a.curFile, a.curPage) + d)
}

// updatePreview actualiza textos, botones e imagen según la página actual.
func (a *app) updatePreview() {
	if a.cancelRender != nil {
		a.cancelRender()
		a.cancelRender = nil
	}
	if a.curFile >= len(a.model.paths) {
		a.curFile = len(a.model.paths) - 1
		a.curPage = 0
	}

	a.pvInfo.SetText("")
	setNav := func(prev, next bool) {
		a.btnFst.SetEnabled(prev)
		a.btnPrev.SetEnabled(prev)
		a.btnNext.SetEnabled(next)
		a.btnLst.SetEnabled(next)
	}
	blank := func(title, pos string) {
		a.pvTitle.SetText(title)
		a.pvPos.SetText(pos)
		setNav(false, false)
		a.setImage(nil)
	}

	switch {
	case a.visorErr != nil:
		blank("Vista previa no disponible", a.visorErr.Error())
		return
	case len(a.model.paths) == 0:
		blank("Vista previa", "Añade archivos para verlos aquí")
		return
	case a.curFile < 0:
		blank("Vista previa", "Selecciona un archivo de la lista")
		return
	}

	path := a.model.paths[a.curFile]
	a.pvTitle.SetText("Vista previa · " + filepath.Base(path))
	a.pvInfo.SetText(fmt.Sprintf("Archivo %d de %d", a.curFile+1, len(a.model.paths)))

	if e, bad := a.model.errs[path]; bad {
		blank(a.pvTitle.Text(), "(!) No se puede mostrar: "+e)
		return
	}
	n, counted := a.model.pages[path]
	if a.visor == nil || !counted {
		a.pvPos.SetText("Cargando vista previa…")
		setNav(false, false)
		return
	}
	if a.curPage >= n {
		a.curPage = n - 1
	}

	g := a.globalOf(a.curFile, a.curPage)
	pos := fmt.Sprintf("Pág. %d/%d del archivo", a.curPage+1, n)
	if a.allCounted() {
		pos += fmt.Sprintf("  ·  %d/%d del resultado", g+1, a.totalPages())
	}
	a.pvPos.SetText(pos)
	f, _ := a.locate(g + 1)
	setNav(g > 0, f >= 0)

	ctx, cancel := context.WithCancel(context.Background())
	a.cancelRender = cancel
	v, page, giro := a.visor, a.curPage, a.model.giro[path]
	go func() {
		pdf, err := a.conv.PDF(path, giro)
		var img *image.RGBA
		if err == nil {
			img, err = v.Dibujar(ctx, pdf, page, renderW, renderH)
		}
		a.mw.Synchronize(func() {
			if ctx.Err() != nil {
				return // el usuario ya cambió de página
			}
			if err != nil {
				a.pvPos.SetText("(!) No se pudo dibujar la página: " + err.Error())
				a.setImage(nil)
				return
			}
			// La página sobre la "mesa" gris azulada, con sombra suave.
			bmp, err := walk.NewBitmapFromImageForDPI(visor.Enmarcar(img, mesaRGBA, 48), 96)
			if err != nil {
				return
			}
			a.setImage(bmp)
		})
	}()
}

func (a *app) setImage(bmp *walk.Bitmap) {
	if bmp == nil {
		a.iv.SetImage(nil)
	} else {
		a.iv.SetImage(bmp)
	}
	if a.bitmap != nil {
		a.bitmap.Dispose()
	}
	a.bitmap = bmp
}

// ---------- Unir ----------

func (a *app) onMerge() {
	if len(a.model.paths) == 0 || (len(a.model.paths) == 1 && !conversor.EsImagen(a.model.paths[0]) && a.model.giro[a.model.paths[0]] == 0) {
		walk.MsgBox(a.mw, "Unir PDF", "Añade al menos dos archivos (o una imagen, o un PDF girado, para convertirlo).", walk.MsgBoxIconInformation)
		return
	}
	if bad := a.badCount(); bad > 0 {
		if walk.MsgBox(a.mw, "Unir PDF",
			fmt.Sprintf("%d archivo(s) de la lista no se pueden leer (marcados con (!)) y probablemente harán fallar la unión.\n\n¿Intentarlo de todas formas?", bad),
			walk.MsgBoxYesNo|walk.MsgBoxIconWarning) != walk.DlgCmdYes {
			return
		}
	}
	// Nombre propuesto: la (sub)carpeta común de los archivos, o "PDF combinados" si están sueltos.
	nom, dir := nombre.Propuesto(a.model.paths, nombre.CarpetasSistema())
	if dir == "" {
		dir = filepath.Dir(a.model.paths[0])
	}
	dlg := &walk.FileDialog{
		Title:          "Guardar PDF combinado",
		Filter:         "Archivos PDF (*.pdf)|*.pdf",
		FilePath:       nom + ".pdf",
		InitialDirPath: dir,
		Flags:          win.OFN_OVERWRITEPROMPT, // preguntar antes de reemplazar un archivo existente
	}
	if ok, err := dlg.ShowSave(a.mw); err != nil || !ok {
		return
	}
	out := dlg.FilePath
	if !strings.EqualFold(filepath.Ext(out), ".pdf") {
		out += ".pdf"
	}
	for _, p := range a.model.paths {
		if strings.EqualFold(filepath.Clean(p), filepath.Clean(out)) {
			walk.MsgBox(a.mw, "Error", "El archivo de salida no puede ser uno de los de entrada.", walk.MsgBoxIconError)
			return
		}
	}

	a.status.SetText("Uniendo...")
	a.btnUnir.SetText("Uniendo…")
	a.mw.SetEnabled(false)
	inputs := append([]string(nil), a.model.paths...)
	giros := make([]int, len(inputs))
	for i, p := range inputs {
		giros[i] = a.model.giro[p]
	}

	go func() {
		err := unir(a.conv, inputs, giros, out)
		a.mw.Synchronize(func() {
			a.mw.SetEnabled(true)
			a.btnUnir.SetText("Unir PDF")
			a.updateStatus()
			if err != nil {
				os.Remove(out)
				walk.MsgBox(a.mw, "Error", "No se pudo crear el PDF:\n\n"+err.Error(), walk.MsgBoxIconError)
				return
			}
			walk.MsgBox(a.mw, "Listo", "PDF creado correctamente:\n\n"+out, walk.MsgBoxIconInformation)
		})
	}()
}

// girar gira el archivo seleccionado (sentido horario; -90 = a la izquierda).
// El giro se aplica al convertir la imagen (o a todas las páginas del PDF).
func (a *app) girar(grados int) {
	i := a.lb.CurrentIndex()
	if i < 0 || i >= len(a.model.paths) {
		return
	}
	p := a.model.paths[i]
	a.model.giro[p] = ((a.model.giro[p]+grados)%360 + 360) % 360
	if r, ok := a.rectFila(i); ok {
		win.InvalidateRect(a.lb.Handle(), &r, false)
	}
	a.updatePreview()
}

// unir convierte las imágenes a PDF y aplica los giros (si aún no estaba
// hecho) y une todo en out.
func unir(conv *conversor.Cache, inputs []string, giros []int, out string) error {
	pdfs := make([]string, len(inputs))
	for i, p := range inputs {
		pdf, err := conv.PDF(p, giros[i])
		if err != nil {
			return fmt.Errorf("%s: %v", filepath.Base(p), err)
		}
		pdfs[i] = pdf
	}
	if len(pdfs) == 1 { // una sola imagen (o un PDF girado): basta con copiar su PDF
		data, err := os.ReadFile(pdfs[0])
		if err != nil {
			return err
		}
		return os.WriteFile(out, data, 0o644)
	}
	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	return api.MergeCreateFile(context.Background(), pdfs, out, false, conf)
}
