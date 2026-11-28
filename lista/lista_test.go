package lista

import (
	"reflect"
	"testing"
)

func TestMover(t *testing.T) {
	casos := []struct {
		desde, hasta int
		want         []string
	}{
		{0, 3, []string{"b", "c", "d", "a", "e"}}, // bajar
		{4, 1, []string{"a", "e", "b", "c", "d"}}, // subir
		{0, 4, []string{"b", "c", "d", "e", "a"}}, // al final
		{4, 0, []string{"e", "a", "b", "c", "d"}}, // al principio
		{2, 3, []string{"a", "b", "d", "c", "e"}}, // vecino
		{2, 2, []string{"a", "b", "c", "d", "e"}}, // mismo sitio
		{-1, 2, []string{"a", "b", "c", "d", "e"}},
		{1, 9, []string{"a", "b", "c", "d", "e"}},
	}
	for _, c := range casos {
		got := Mover([]string{"a", "b", "c", "d", "e"}, c.desde, c.hasta)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("Mover(%d→%d) = %v, quería %v", c.desde, c.hasta, got, c.want)
		}
	}
}
