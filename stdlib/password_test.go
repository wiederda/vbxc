package stdlib

import (
	"bytes"
	"encoding/base64"
	"log/slog"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"
	valpkg "vbxc/value"
)

// callPassword ruft ein registriertes password.*-Builtin auf.
func callPassword(t *testing.T, name string, args ...valpkg.Value) valpkg.Value {
	t.Helper()
	info, ok := Lookup("password." + name)
	if !ok {
		t.Fatalf("password.%s ist nicht registriert", name)
	}
	return info.Fn(args)
}

func mustPasswordHash(t *testing.T, password string, memory, iterations, parallelism float64) string {
	t.Helper()
	v := callPassword(t, "Hash",
		valpkg.StrVal(password),
		valpkg.NumVal(memory),
		valpkg.NumVal(iterations),
		valpkg.NumVal(parallelism),
	)
	if v.Kind == valpkg.KindError {
		t.Fatalf("password.Hash: %s", v.Str)
	}
	if v.Kind != valpkg.KindStr {
		t.Fatalf("password.Hash lieferte Kind %v, erwartet String", v.Kind)
	}
	return v.Str
}

func TestPasswordHashAndVerify(t *testing.T) {
	password := "Korrektes-Pferd-Batterie-Klammere"

	encoded := mustPasswordHash(t, password, 8*1024, 1, 1)
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=8192,t=1,p=1$") {
		t.Fatalf("unerwartetes PHC-Format: %q", encoded)
	}
	if strings.Contains(encoded, password) {
		t.Fatal("Hash enthält das Passwort im Klartext")
	}

	ok := callPassword(t, "Verify", valpkg.StrVal(password), valpkg.StrVal(encoded))
	if ok.Kind != valpkg.KindBool || !ok.Bool {
		t.Fatalf("korrektes Passwort wurde nicht akzeptiert: %+v", ok)
	}

	bad := callPassword(t, "Verify", valpkg.StrVal(password+"x"), valpkg.StrVal(encoded))
	if bad.Kind != valpkg.KindBool || bad.Bool {
		t.Fatalf("falsches Passwort wurde akzeptiert: %+v", bad)
	}
}

func TestPasswordSaltIsRandomPerHash(t *testing.T) {
	password := "gleiches Passwort"
	first := mustPasswordHash(t, password, 8*1024, 1, 1)
	second := mustPasswordHash(t, password, 8*1024, 1, 1)

	if first == second {
		t.Fatal("zwei Hashes desselben Passworts sind identisch")
	}

	firstParts := strings.Split(first, "$")
	secondParts := strings.Split(second, "$")
	if firstParts[4] == secondParts[4] {
		t.Fatal("Salt wurde nicht individuell erzeugt")
	}
	if firstParts[5] == secondParts[5] {
		t.Fatal("Hash wurde nicht individuell erzeugt")
	}
}

func TestPasswordParamsAndNeedsRehash(t *testing.T) {
	// Bewusst schwache Parameter: Der Hash muss weiterhin prüfbar sein,
	// NeedsRehash muss die Aktualisierung anzeigen.
	encoded := mustPasswordHash(t, "alt", 8*1024, 1, 1)

	params := callPassword(t, "Params", valpkg.StrVal(encoded))
	if params.Kind != valpkg.KindMap {
		t.Fatalf("password.Params lieferte Kind %v, erwartet Map", params.Kind)
	}
	if got := valpkg.ToString(params.Map["algorithm"]); got != "argon2id" {
		t.Errorf("algorithm = %q, erwartet argon2id", got)
	}
	if got := valpkg.ToString(params.Map["memory"]); got != "8192" {
		t.Errorf("memory = %q, erwartet 8192", got)
	}
	if got := valpkg.ToString(params.Map["iterations"]); got != "1" {
		t.Errorf("iterations = %q, erwartet 1", got)
	}
	if got := valpkg.ToString(params.Map["parallelism"]); got != "1" {
		t.Errorf("parallelism = %q, erwartet 1", got)
	}

	needs := callPassword(t, "NeedsRehash", valpkg.StrVal(encoded))
	if needs.Kind != valpkg.KindBool || !needs.Bool {
		t.Fatalf("schwacher Hash wurde nicht als aktualisierungsbedürftig erkannt: %+v", needs)
	}

	stronger := mustPasswordHash(t, "alt", 16*1024, 2, 1)
	needs = callPassword(t, "NeedsRehash",
		valpkg.StrVal(stronger),
		valpkg.NumVal(16*1024),
		valpkg.NumVal(2),
		valpkg.NumVal(1),
	)
	if needs.Kind != valpkg.KindBool || needs.Bool {
		t.Fatalf("ausreichend starker Hash wurde als aktualisierungsbedürftig erkannt: %+v", needs)
	}
}

func TestPasswordEmptyPassword(t *testing.T) {
	encoded := mustPasswordHash(t, "", 8*1024, 1, 1)
	ok := callPassword(t, "Verify", valpkg.StrVal(""), valpkg.StrVal(encoded))
	if ok.Kind != valpkg.KindBool || !ok.Bool {
		t.Fatalf("leeres Passwort wurde nicht geprüft: %+v", ok)
	}
	bad := callPassword(t, "Verify", valpkg.StrVal("x"), valpkg.StrVal(encoded))
	if bad.Kind != valpkg.KindBool || bad.Bool {
		t.Fatalf("leeres Passwort akzeptierte fremden Wert: %+v", bad)
	}
}

func TestPasswordDefaultParams(t *testing.T) {
	encoded := callPassword(t, "Hash", valpkg.StrVal("standard"))
	if encoded.Kind == valpkg.KindError {
		t.Fatalf("password.Hash mit Standardparametern: %s", encoded.Str)
	}
	if !strings.HasPrefix(encoded.Str, "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Fatalf("unerwartete Standardparameter: %q", encoded.Str)
	}

	needs := callPassword(t, "NeedsRehash", valpkg.StrVal(encoded.Str))
	if needs.Kind != valpkg.KindBool || needs.Bool {
		t.Fatalf("Standardhash wurde als aktualisierungsbedürftig erkannt: %+v", needs)
	}
}

func TestPasswordVerifiesLegacyWeakHash(t *testing.T) {
	// Simuliert einen älteren Hash mit Parametern unterhalb der heutigen
	// Empfehlung. Die Verifikation darf nicht an der Politik scheitern.
	salt := []byte("0123456789abcdef")
	key := argon2.IDKey([]byte("legacy"), salt, 1, 8*1024, 1, 32)
	encoded := "$argon2id$v=19$m=8192,t=1,p=1$" +
		base64.RawStdEncoding.EncodeToString(salt) + "$" +
		base64.RawStdEncoding.EncodeToString(key)

	ok := callPassword(t, "Verify", valpkg.StrVal("legacy"), valpkg.StrVal(encoded))
	if ok.Kind != valpkg.KindBool || !ok.Bool {
		t.Fatalf("älterer Hash wurde nicht geprüft: %+v", ok)
	}
}

func TestPasswordInvalidInput(t *testing.T) {
	cases := []struct {
		name string
		args []valpkg.Value
	}{
		{"Hash ohne Argument", nil},
		{"Hash mit ungültigem Speicher", []valpkg.Value{valpkg.StrVal("pw"), valpkg.NumVal(0)}},
		{"Hash mit negativem Speicher", []valpkg.Value{valpkg.StrVal("pw"), valpkg.NumVal(-1)}},
		{"Hash mit gebrochenem Speicher", []valpkg.Value{valpkg.StrVal("pw"), valpkg.NumVal(8192.5)}},
		{"Hash mit zu vielen Iterationen", []valpkg.Value{valpkg.StrVal("pw"), valpkg.NumVal(8192), valpkg.NumVal(11)}},
		{"Hash mit ungültiger Parallelität", []valpkg.Value{valpkg.StrVal("pw"), valpkg.NumVal(8192), valpkg.NumVal(1), valpkg.NumVal(257)}},
		{"Verify ohne Hash", []valpkg.Value{valpkg.StrVal("pw")}},
		{"Verify mit leerem Hash", []valpkg.Value{valpkg.StrVal("pw"), valpkg.StrVal("")}},
		{"Verify mit falschem Verfahren", []valpkg.Value{valpkg.StrVal("pw"), valpkg.StrVal("$bcrypt$v=19$m=8192,t=1,p=1$c2FsdA$aGFzaA")}},
		{"Verify mit ungültiger Version", []valpkg.Value{valpkg.StrVal("pw"), valpkg.StrVal("$argon2id$v=18$m=8192,t=1,p=1$c2FsdA$aGFzaA")}},
		{"Verify mit doppeltem Parameter", []valpkg.Value{valpkg.StrVal("pw"), valpkg.StrVal("$argon2id$v=19$m=8192,t=1,p=1,m=8192$c2FsdA$aGFzaA")}},
		{"NeedsRehash ohne Hash", nil},
		{"Params ohne Hash", nil},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			name := strings.Fields(c.name)[0]
			v := callPassword(t, name, c.args...)
			if v.Kind != valpkg.KindError {
				t.Fatalf("ungültige Eingabe lieferte %+v, erwartet ErrorVal", v)
			}
			if strings.Contains(v.Str, "pw") {
				t.Errorf("Fehlermeldung enthält das Passwort: %q", v.Str)
			}
		})
	}
}

func TestPasswordIsNotLogged(t *testing.T) {
	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(previous)

	password := "streng-geheimes-log-passwort"
	encoded := mustPasswordHash(t, password, 8*1024, 1, 1)
	callPassword(t, "Verify", valpkg.StrVal(password+"falsch"), valpkg.StrVal(encoded))
	callPassword(t, "Verify", valpkg.StrVal(password), valpkg.StrVal("kein-gueltiger-hash"))

	if strings.Contains(buf.String(), password) {
		t.Fatalf("Passwort ist im Log aufgetaucht: %s", buf.String())
	}
}
