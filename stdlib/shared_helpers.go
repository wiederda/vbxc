package stdlib

// Gemeinsame Helfer, die von mehreren Namensräumen benötigt werden.
//
// Diese Datei trägt absichtlich keine Build-Bedingung: Sie ist Teil des
// Kernbestands und wird in jedes Runtime-Profil eingebunden. Helfer, die nur
// zu einem Namensraum gehören, bleiben dagegen in dessen Datei.

import (
	"html"
	"strings"

	"vbxc/value"
)

// valToInterface wandelt einen VBX-Wert in den Go-Typ um, den JSON-, Export-,
// Web- und Datenbank-Namensräume erwarten.
func valToInterface(v value.Value) any {
	switch v.Kind {
	case value.KindNum:
		return v.Num
	case value.KindStr:
		return v.Str
	case value.KindBool:
		return v.Bool
	case value.KindArr:
		a := make([]any, len(v.Arr))
		for i, x := range v.Arr {
			a[i] = valToInterface(x)
		}
		return a
	case value.KindArr2D:
		a := make([][]any, len(v.Arr2D))
		for i, row := range v.Arr2D {
			a[i] = make([]any, len(row))
			for j, x := range row {
				a[i][j] = valToInterface(x)
			}
		}
		return a
	case value.KindObj:
		if v.Obj == nil {
			return nil
		}
		m := make(map[string]any, len(v.Obj.Fields))
		for k, x := range v.Obj.Fields {
			m[k] = valToInterface(x)
		}
		return m
	case value.KindMap:
		m := make(map[string]any, len(v.Map))
		for k, x := range v.Map {
			m[k] = valToInterface(x)
		}
		return m
	default:
		return nil
	}
}

// ValToInterface ist die exportierte Fassung von valToInterface für
// Namensraum-Pakete außerhalb von stdlib (derzeit VBXW/web).
func ValToInterface(v value.Value) any {
	return valToInterface(v)
}

// CustomHtmlEscape maskiert HTML und ersetzt zusätzlich deutsche Umlaute.
func CustomHtmlEscape(s string) string {
	// Erst die Standard-Zeichen escapen
	s = html.EscapeString(s)

	// Dann gezielt Umlaute ersetzen
	replacer := strings.NewReplacer(
		"ä", "&auml;", "ö", "&ouml;", "ü", "&uuml;",
		"Ä", "&Auml;", "Ö", "&Ouml;", "Ü", "&Uuml;",
		"ß", "&szlig;",
	)
	return replacer.Replace(s)
}
