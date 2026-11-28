// Package lista contiene operaciones sobre el orden de los archivos.
package lista

// Mover devuelve s con el elemento de la posición desde colocado en la
// posición hasta; los demás conservan su orden relativo. Si alguna posición
// no es válida, devuelve s sin cambios.
func Mover(s []string, desde, hasta int) []string {
	if desde < 0 || desde >= len(s) || hasta < 0 || hasta >= len(s) || desde == hasta {
		return s
	}
	v := s[desde]
	if desde < hasta {
		copy(s[desde:hasta], s[desde+1:hasta+1])
	} else {
		copy(s[hasta+1:desde+1], s[hasta:desde])
	}
	s[hasta] = v
	return s
}
