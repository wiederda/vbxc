//go:build !vbx_trim || vbxns_password

package stdlib

// Passwort-Hashing mit Argon2id. Die Implementierung verwendet ausschließlich
// die etablierte Bibliothek golang.org/x/crypto/argon2 und crypto/rand; es wird
// keine eigene Kryptografie entwickelt.

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"
	valpkg "vbxc/value"
)

const (
	passwordDefaultMemory      = 64 * 1024 // KiB (64 MiB)
	passwordDefaultIterations  = 3
	passwordDefaultParallelism = 4
	passwordSaltLength         = 16
	passwordKeyLength          = 32

	passwordMinMemory      = 8 * 1024
	passwordMaxMemory      = 1024 * 1024 // 1 GiB
	passwordMinIterations  = 1
	passwordMaxIterations  = 10
	passwordMinParallelism = 1
	passwordMaxParallelism = 64

	// Harte Obergrenzen für gespeicherte Hashes. Sie sind bewusst weiter als
	// die aktuellen Zielparameter, damit auch ältere oder künftig stärkere
	// Hashes geprüft werden können, ohne beliebig viel Rechenzeit zuzulassen.
	passwordStoredMaxMemory     = 1024 * 1024 // 1 GiB
	passwordStoredMaxIterations = 1000
	passwordStoredMaxParallel   = 255
	passwordStoredMinSaltLength = 8
	passwordStoredMaxSaltLength = 64
	passwordStoredMinHashLength = 16
	passwordStoredMaxHashLength = 64
)

type passwordParams struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
	saltLength  uint32
	keyLength   uint32
}

func passwordDefaultParams() passwordParams {
	return passwordParams{
		memory:      passwordDefaultMemory,
		iterations:  passwordDefaultIterations,
		parallelism: passwordDefaultParallelism,
		saltLength:  passwordSaltLength,
		keyLength:   passwordKeyLength,
	}
}

func init() {
	ns := "password."

	Register(ns+"Hash", "password", "password [, memoryKiB, iterations, parallelism]",
		"Erzeugt einen Argon2id-Passwort-Hash mit zufälligem Salt. Rückgabe: PHC-String.",
		func(args []valpkg.Value) valpkg.Value {
			if len(args) < 1 {
				return valpkg.ErrorVal("password.Hash(password [, memoryKiB, iterations, parallelism]) benötigt ein Passwort")
			}
			password := valpkg.ToString(args[0])
			params, err := passwordParamsFromArgs(args, 1)
			if err != nil {
				return valpkg.ErrorVal("password.Hash: " + err.Error())
			}
			encoded, err := passwordHash(password, params)
			if err != nil {
				return valpkg.ErrorVal("password.Hash: " + err.Error())
			}
			return valpkg.StrVal(encoded)
		})

	Register(ns+"Verify", "password", "password, encodedHash",
		"Prüft ein Passwort gegen einen gespeicherten Argon2id-Hash (zeitkonstanter Vergleich). Rückgabe: BoolVal.",
		func(args []valpkg.Value) valpkg.Value {
			if len(args) < 2 {
				return valpkg.ErrorVal("password.Verify(password, encodedHash) benötigt zwei Argumente")
			}
			password := valpkg.ToString(args[0])
			encoded := valpkg.ToString(args[1])
			ok, err := passwordVerify(password, encoded)
			if err != nil {
				return valpkg.ErrorVal("password.Verify: " + err.Error())
			}
			return valpkg.BoolVal(ok)
		})

	Register(ns+"NeedsRehash", "password", "encodedHash [, memoryKiB, iterations, parallelism]",
		"Prüft, ob ein gespeicherter Hash schwächere Parameter als die Zielparameter hat. Rückgabe: BoolVal.",
		func(args []valpkg.Value) valpkg.Value {
			if len(args) < 1 {
				return valpkg.ErrorVal("password.NeedsRehash(encodedHash [, memoryKiB, iterations, parallelism]) benötigt einen Hash")
			}
			encoded := valpkg.ToString(args[0])
			stored, _, _, err := parsePasswordHash(encoded)
			if err != nil {
				return valpkg.ErrorVal("password.NeedsRehash: " + err.Error())
			}
			target, err := passwordParamsFromArgs(args, 1)
			if err != nil {
				return valpkg.ErrorVal("password.NeedsRehash: " + err.Error())
			}
			needs := stored.memory < target.memory ||
				stored.iterations < target.iterations ||
				stored.parallelism < target.parallelism ||
				stored.saltLength < target.saltLength ||
				stored.keyLength < target.keyLength
			return valpkg.BoolVal(needs)
		})

	Register(ns+"Params", "password", "encodedHash",
		"Liest Verfahren, Version und Rechenparameter aus einem PHC-Hash. Rückgabe: Map.",
		func(args []valpkg.Value) valpkg.Value {
			if len(args) < 1 {
				return valpkg.ErrorVal("password.Params(encodedHash) benötigt einen Hash")
			}
			encoded := valpkg.ToString(args[0])
			params, salt, hash, err := parsePasswordHash(encoded)
			if err != nil {
				return valpkg.ErrorVal("password.Params: " + err.Error())
			}
			return valpkg.Value{Kind: valpkg.KindMap, Map: map[string]valpkg.Value{
				"algorithm":   valpkg.StrVal("argon2id"),
				"version":     valpkg.NumVal(float64(argon2.Version)),
				"memory":      valpkg.NumVal(float64(params.memory)),
				"iterations":  valpkg.NumVal(float64(params.iterations)),
				"parallelism": valpkg.NumVal(float64(params.parallelism)),
				"saltLength":  valpkg.NumVal(float64(len(salt))),
				"hashLength":  valpkg.NumVal(float64(len(hash))),
			}}
		})
}

func passwordParamsFromArgs(args []valpkg.Value, offset int) (passwordParams, error) {
	params := passwordDefaultParams()
	if len(args) > offset {
		memory, err := passwordArgUint(args[offset], "Speicherparameter", passwordMinMemory, passwordMaxMemory)
		if err != nil {
			return passwordParams{}, err
		}
		params.memory = memory
	}
	if len(args) > offset+1 {
		iterations, err := passwordArgUint(args[offset+1], "Iterationen", passwordMinIterations, passwordMaxIterations)
		if err != nil {
			return passwordParams{}, err
		}
		params.iterations = iterations
	}
	if len(args) > offset+2 {
		parallelism, err := passwordArgUint(args[offset+2], "Parallelität", passwordMinParallelism, passwordMaxParallelism)
		if err != nil {
			return passwordParams{}, err
		}
		params.parallelism = uint8(parallelism)
	}
	if err := passwordValidateParams(params); err != nil {
		return passwordParams{}, err
	}
	return params, nil
}

// passwordArgUint liest einen optionalen Zahlenparameter und prüft ihn, bevor
// eine Konvertierung in einen kleineren Typ erfolgt.
func passwordArgUint(v valpkg.Value, name string, min, max uint32) (uint32, error) {
	number := valpkg.ToNum(v)
	if number < float64(min) || number > float64(max) || number != float64(uint64(number)) {
		return 0, fmt.Errorf("%s muss eine ganze Zahl zwischen %d und %d sein", name, min, max)
	}
	return uint32(number), nil
}

func passwordValidateParams(params passwordParams) error {
	if params.memory < passwordMinMemory || params.memory > passwordMaxMemory {
		return fmt.Errorf("Speicherparameter muss zwischen %d und %d KiB liegen", passwordMinMemory, passwordMaxMemory)
	}
	if params.iterations < passwordMinIterations || params.iterations > passwordMaxIterations {
		return fmt.Errorf("Iterationen müssen zwischen %d und %d liegen", passwordMinIterations, passwordMaxIterations)
	}
	if params.parallelism < passwordMinParallelism || params.parallelism > passwordMaxParallelism {
		return fmt.Errorf("Parallelität muss zwischen %d und %d liegen", passwordMinParallelism, passwordMaxParallelism)
	}
	if params.memory < uint32(params.parallelism)*8 {
		return fmt.Errorf("Speicherparameter muss mindestens das Achtfache der Parallelität betragen")
	}
	return nil
}

// passwordValidateStoredParams prüft gespeicherte Parameter nur auf
// technische Gültigkeit. Schwächere Werte als die aktuellen Zielparameter
// bleiben gültig, damit alte Hashes weiterhin geprüft werden können.
func passwordValidateStoredParams(params passwordParams) error {
	if params.memory == 0 || params.memory > passwordStoredMaxMemory {
		return fmt.Errorf("ungültiger Speicherparameter")
	}
	if params.iterations == 0 || params.iterations > passwordStoredMaxIterations {
		return fmt.Errorf("ungültiger Iterationsparameter")
	}
	if params.parallelism == 0 || params.parallelism > passwordStoredMaxParallel {
		return fmt.Errorf("ungültiger Parallelitätsparameter")
	}
	if params.memory < uint32(params.parallelism)*8 {
		return fmt.Errorf("Speicherparameter passt nicht zur Parallelität")
	}
	if params.saltLength < passwordStoredMinSaltLength || params.saltLength > passwordStoredMaxSaltLength {
		return fmt.Errorf("ungültige Salt-Länge")
	}
	if params.keyLength < passwordStoredMinHashLength || params.keyLength > passwordStoredMaxHashLength {
		return fmt.Errorf("ungültige Hash-Länge")
	}
	return nil
}

// passwordHash erzeugt einen PHC-kodierten Argon2id-Hash mit zufälligem Salt.
// Fehlermeldungen enthalten niemals das Passwort.
func passwordHash(password string, params passwordParams) (string, error) {
	salt := make([]byte, params.saltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("Zufallserzeugung für Salt fehlgeschlagen")
	}

	pw := []byte(password)
	defer wipePasswordBytes(pw)

	key := argon2.IDKey(pw, salt, params.iterations, params.memory, params.parallelism, params.keyLength)
	defer wipePasswordBytes(key)

	return fmt.Sprintf(
		"$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		params.memory,
		params.iterations,
		params.parallelism,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// passwordVerify prüft ein Passwort zeitkonstant gegen einen gespeicherten
// Argon2id-Hash. Ein nicht passendes Passwort ist kein Fehler, sondern false.
func passwordVerify(password, encoded string) (bool, error) {
	params, salt, expected, err := parsePasswordHash(encoded)
	if err != nil {
		return false, err
	}

	pw := []byte(password)
	defer wipePasswordBytes(pw)

	actual := argon2.IDKey(pw, salt, params.iterations, params.memory, params.parallelism, params.keyLength)
	defer wipePasswordBytes(actual)

	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

// parsePasswordHash liest das PHC-Format "$argon2id$v=19$m=...,t=...,p=...$salt$hash".
func parsePasswordHash(encoded string) (passwordParams, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" {
		return passwordParams{}, nil, nil, fmt.Errorf("ungültiges Hash-Format")
	}
	if parts[1] != "argon2id" {
		return passwordParams{}, nil, nil, fmt.Errorf("nicht unterstütztes Hash-Verfahren")
	}

	versionText, ok := strings.CutPrefix(parts[2], "v=")
	if !ok {
		return passwordParams{}, nil, nil, fmt.Errorf("ungültige Versionsangabe")
	}
	version, err := strconv.Atoi(versionText)
	if err != nil {
		return passwordParams{}, nil, nil, fmt.Errorf("ungültige Versionsangabe")
	}
	if version != argon2.Version {
		return passwordParams{}, nil, nil, fmt.Errorf("nicht unterstützte Argon2-Version")
	}

	params := passwordParams{}
	seen := map[string]bool{}
	for _, item := range strings.Split(parts[3], ",") {
		pair := strings.SplitN(item, "=", 2)
		if len(pair) != 2 {
			return passwordParams{}, nil, nil, fmt.Errorf("ungültige Hashparameter")
		}
		if seen[pair[0]] {
			return passwordParams{}, nil, nil, fmt.Errorf("doppelter Hashparameter")
		}
		value, err := strconv.ParseUint(pair[1], 10, 32)
		if err != nil {
			return passwordParams{}, nil, nil, fmt.Errorf("ungültiger Hashparameter")
		}
		switch pair[0] {
		case "m":
			params.memory = uint32(value)
		case "t":
			params.iterations = uint32(value)
		case "p":
			if value > passwordStoredMaxParallel {
				return passwordParams{}, nil, nil, fmt.Errorf("ungültiger Hashparameter")
			}
			params.parallelism = uint8(value)
		default:
			return passwordParams{}, nil, nil, fmt.Errorf("unbekannter Hashparameter")
		}
		seen[pair[0]] = true
	}
	if !seen["m"] || !seen["t"] || !seen["p"] {
		return passwordParams{}, nil, nil, fmt.Errorf("unvollständige Hashparameter")
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return passwordParams{}, nil, nil, fmt.Errorf("ungültiges Salt")
	}
	hash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return passwordParams{}, nil, nil, fmt.Errorf("ungültiger Hash")
	}

	params.saltLength = uint32(len(salt))
	params.keyLength = uint32(len(hash))
	if err := passwordValidateStoredParams(params); err != nil {
		return passwordParams{}, nil, nil, err
	}
	return params, salt, hash, nil
}

func wipePasswordBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
