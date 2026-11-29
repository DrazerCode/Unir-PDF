package visor

import (
	"context"
	"os"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
)

func init() {
	// Sin archivo de configuración de pdfcpu: cada llamada usa la configuración
	// por defecto en memoria, sin tocar el disco (y es seguro usarla desde
	// varias goroutines a la vez).
	api.DisableConfigDir()
}

// PaginasRapido cuenta las páginas leyendo solo el índice interno del PDF,
// sin PDFium. Es mucho más rápido con archivos grandes y se puede usar en
// paralelo. Si falla (PDF dañado, cifrado...), hay que recurrir a Visor.Paginas.
func PaginasRapido(path string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	conf := model.NewDefaultConfiguration()
	conf.ValidationMode = model.ValidationRelaxed
	return api.PageCount(context.Background(), f, conf)
}
