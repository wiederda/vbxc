package stdlib

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	valpkg "vbxc/value"
)

// callDB ruft ein registriertes db.*-Builtin auf.
func callDB(t *testing.T, name string, args ...valpkg.Value) valpkg.Value {
	t.Helper()
	info, ok := Lookup("db." + name)
	if !ok {
		t.Fatalf("db.%s ist nicht registriert", name)
	}
	return info.Fn(args)
}

func arr(vals ...valpkg.Value) valpkg.Value {
	return valpkg.Value{Kind: valpkg.KindArr, Arr: vals}
}

func TestDBQuoteIdentEscaping(t *testing.T) {
	cases := []struct {
		driver string
		name   string
		want   string
	}{
		{"sqlite", "foo", "[foo]"},
		{"sqlite3", "foo]bar", "[foo]]bar]"},
		{"mssql", "foo]bar", "[foo]]bar]"},
		{"sqlserver", "foo]bar", "[foo]]bar]"},
		{"postgres", `foo"bar`, `"foo""bar"`},
		{"pg", `foo"bar`, `"foo""bar"`},
	}
	for _, c := range cases {
		if got := quoteIdent(c.driver, c.name); got != c.want {
			t.Errorf("quoteIdent(%q, %q) = %q, erwartet %q", c.driver, c.name, got, c.want)
		}
	}
}

func TestDBPlaceholderDialects(t *testing.T) {
	cases := []struct {
		driver string
		pos    int
		want   string
	}{
		{"sqlite", 1, "?"},
		{"mssql", 2, "@p2"},
		{"postgres", 3, "$3"},
	}
	for _, c := range cases {
		if got := placeholder(c.driver, c.pos); got != c.want {
			t.Errorf("placeholder(%q, %d) = %q, erwartet %q", c.driver, c.pos, got, c.want)
		}
	}
}

func TestDBBackupStatement(t *testing.T) {
	if _, err := backupStatement("mssql", "db; DROP TABLE x", `C:\tmp\x.bak`); err == nil {
		t.Fatal("ungültiger Datenbankname wurde akzeptiert")
	}

	stmt, err := backupStatement("mssql", "mydb", `C:\tmp\o'brien.bak`)
	if err != nil {
		t.Fatalf("backupStatement: %v", err)
	}
	if !strings.Contains(stmt, "[mydb]") {
		t.Errorf("Datenbankname fehlt im Statement: %s", stmt)
	}
	if strings.Contains(stmt, "o'brien") || !strings.Contains(stmt, "o''brien") {
		t.Errorf("Zielpfad wurde nicht korrekt escaped: %s", stmt)
	}

	if _, err := backupStatement("mssql", "mydb", `C:\tmp\x.bak`); err != nil {
		t.Fatalf("backupStatement: %v", err)
	}
}

func TestDBErrorValIsGeneric(t *testing.T) {
	raw := errors.New("connection string secret=abc; driver trace")
	v := dbErrorVal("db.Test", raw)
	if v.Kind != valpkg.KindError {
		t.Fatalf("dbErrorVal lieferte Kind %v, erwartet Error", v.Kind)
	}
	if strings.Contains(v.Str, "secret") || strings.Contains(v.Str, "trace") {
		t.Fatalf("dbErrorVal gibt interne Details weiter: %q", v.Str)
	}
	if !strings.Contains(v.Str, "Datenbankfehler") {
		t.Errorf("dbErrorVal ohne generische Kennzeichnung: %q", v.Str)
	}

	if text := dbErrorText("db.Test", raw); strings.Contains(text, "secret") {
		t.Fatalf("dbErrorText gibt interne Details weiter: %q", text)
	}
}

func TestDBQueryParamsBindingAndInjection(t *testing.T) {
	alias := "sec_test"
	path := filepath.Join(t.TempDir(), "security.db")

	if v := callDB(t, "Open", valpkg.StrVal("sqlite"), valpkg.StrVal(path), valpkg.StrVal(alias)); v.Kind == valpkg.KindError {
		t.Fatalf("db.Open: %s", v.Str)
	}
	defer callDB(t, "Close", valpkg.StrVal(alias))

	if v := callDB(t, "Exec", valpkg.StrVal(alias), valpkg.StrVal("CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT)")); v.Kind == valpkg.KindError {
		t.Fatalf("CREATE TABLE: %s", v.Str)
	}

	// Normale Eingabe und verschiedene Typen über gebundene Parameter.
	if v := callDB(t, "ExecParams",
		valpkg.StrVal(alias),
		valpkg.StrVal("INSERT INTO items (id, name) VALUES (?, ?)"),
		arr(valpkg.NumVal(1), valpkg.StrVal("normal")),
	); v.Kind == valpkg.KindError {
		t.Fatalf("INSERT normal: %s", v.Str)
	}

	// Leerer Parameter muss kontrolliert gebunden werden.
	if v := callDB(t, "ExecParams",
		valpkg.StrVal(alias),
		valpkg.StrVal("INSERT INTO items (id, name) VALUES (?, ?)"),
		arr(valpkg.NumVal(2), valpkg.StrVal("")),
	); v.Kind == valpkg.KindError {
		t.Fatalf("INSERT leerer Wert: %s", v.Str)
	}

	// SQL-Sonderzeichen dürfen die Struktur nicht verändern.
	special := "a'; DROP TABLE items; --"
	if v := callDB(t, "ExecParams",
		valpkg.StrVal(alias),
		valpkg.StrVal("INSERT INTO items (id, name) VALUES (?, ?)"),
		arr(valpkg.NumVal(3), valpkg.StrVal(special)),
	); v.Kind == valpkg.KindError {
		t.Fatalf("INSERT Sonderzeichen: %s", v.Str)
	}

	// Injection-Versuch: Kein Datensatz darf zurückkommen.
	injection := "x' OR '1'='1"
	rows := callDB(t, "QueryParams",
		valpkg.StrVal(alias),
		valpkg.StrVal("SELECT id, name FROM items WHERE name = ?"),
		arr(valpkg.StrVal(injection)),
	)
	if rows.Kind == valpkg.KindError {
		t.Fatalf("QueryParams Injection: %s", rows.Str)
	}
	if len(rows.Arr) != 0 {
		t.Fatalf("Injection lieferte %d Zeilen, erwartet 0", len(rows.Arr))
	}

	// Sonderzeichen-Wert muss exakt gefunden werden.
	rows = callDB(t, "QueryParams",
		valpkg.StrVal(alias),
		valpkg.StrVal("SELECT id, name FROM items WHERE name = ?"),
		arr(valpkg.StrVal(special)),
	)
	if rows.Kind == valpkg.KindError {
		t.Fatalf("QueryParams Sonderzeichen: %s", rows.Str)
	}
	if len(rows.Arr) != 1 {
		t.Fatalf("Sonderzeichen lieferte %d Zeilen, erwartet 1", len(rows.Arr))
	}

	// Tabelle muss weiterhin existieren (DROP wurde nicht ausgeführt).
	if v := callDB(t, "TableExists", valpkg.StrVal(alias), valpkg.StrVal("items")); v.Kind != valpkg.KindBool || !v.Bool {
		t.Fatal("Tabelle items existiert nach Injection-Versuch nicht mehr")
	}
}

func TestDBInvalidSQLReturnsControlledError(t *testing.T) {
	alias := "sec_invalid"
	path := filepath.Join(t.TempDir(), "invalid.db")

	if v := callDB(t, "Open", valpkg.StrVal("sqlite"), valpkg.StrVal(path), valpkg.StrVal(alias)); v.Kind == valpkg.KindError {
		t.Fatalf("db.Open: %s", v.Str)
	}
	defer callDB(t, "Close", valpkg.StrVal(alias))

	v := callDB(t, "Query", valpkg.StrVal(alias), valpkg.StrVal("SELECT * FROM does_not_exist"))
	if v.Kind != valpkg.KindError {
		t.Fatalf("ungültiges SQL lieferte Kind %v, erwartet Error", v.Kind)
	}
	if !strings.Contains(v.Str, "Datenbankfehler") {
		t.Errorf("ungültiges SQL liefert keine generische Meldung: %q", v.Str)
	}
	if strings.Contains(strings.ToLower(v.Str), "select") {
		t.Errorf("ungültiges SQL gibt SQL-Text weiter: %q", v.Str)
	}
}
