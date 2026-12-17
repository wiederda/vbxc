package vbbsign

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"golang.org/x/crypto/argon2"
)

// writePluginIdentity legt Schlüssel exakt im Format von
// pqc.SetupSignIdentity an: id_sig (Base64 oder PQC1), id_sig.pub und
// optional id_sig.key mit dem Passwort.
func writePluginIdentity(t *testing.T, dir string, encrypt bool) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	pub, priv, err := mldsa65.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	privBytes, err := priv.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	pubBytes, err := pub.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	privB64 := base64.StdEncoding.EncodeToString(privBytes)
	if err := os.WriteFile(filepath.Join(dir, PublicKeyName), []byte(base64.StdEncoding.EncodeToString(pubBytes)), 0o644); err != nil {
		t.Fatal(err)
	}
	if !encrypt {
		if err := os.WriteFile(filepath.Join(dir, PrivateKeyName), []byte(privB64), 0o600); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	const password = "Test-Passwort-123"
	blob := encryptKeyStore(t, privB64, password)
	if err := os.WriteFile(filepath.Join(dir, PrivateKeyName), blob, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, PasswordFileName), []byte(password), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// encryptKeyStore bildet pqc.encryptAndSaveKey nach (nur für Tests).
func encryptKeyStore(t *testing.T, privB64, password string) []byte {
	t.Helper()
	salt := make([]byte, keyStoreSalt)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		t.Fatal(err)
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		t.Fatal(err)
	}
	ciphertext := gcm.Seal(nil, nonce, []byte(privB64), []byte(keyStoreAAD))
	out := []byte(keyStoreMagic)
	out = append(out, salt...)
	out = append(out, nonce...)
	out = append(out, ciphertext...)
	return out
}

func TestSignAndVerifyWithPluginIdentity(t *testing.T) {
	dir := writePluginIdentity(t, t.TempDir(), false)
	signer, err := LoadSigner(dir, "")
	if err != nil {
		t.Fatalf("LoadSigner: %v", err)
	}
	if len(signer.Public) != scheme.PublicKeySize() {
		t.Fatalf("Public-Key-Länge %d", len(signer.Public))
	}

	program := filepath.Join(t.TempDir(), "app.vbb")
	data := []byte("VBXM-Testinhalt")
	if err := os.WriteFile(program, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SignFile(program, signer); err != nil {
		t.Fatalf("SignFile: %v", err)
	}

	raw, err := os.ReadFile(SignaturePath(program))
	if err != nil {
		t.Fatal(err)
	}
	sig, err := DecodeSignature(raw)
	if err != nil {
		t.Fatalf("DecodeSignature: %v", err)
	}
	if len(sig) != scheme.SignatureSize() {
		t.Fatalf("Signaturlänge %d, erwartet %d", len(sig), scheme.SignatureSize())
	}

	publishers, err := LoadTrustedPublishers([]string{dir})
	if err != nil {
		t.Fatalf("LoadTrustedPublishers: %v", err)
	}
	got, err := VerifyFile(program, publishers)
	if err != nil {
		t.Fatalf("VerifyFile: %v", err)
	}
	if got.Fingerprint == "" || got.Name == "" {
		t.Fatalf("Herausgeber unvollständig: %+v", got)
	}
}

func TestSignerFromEncryptedContainer(t *testing.T) {
	dir := writePluginIdentity(t, t.TempDir(), true)

	// Passwort aus id_sig.key.
	if _, err := LoadSigner(dir, ""); err != nil {
		t.Fatalf("LoadSigner mit id_sig.key: %v", err)
	}

	// Ausdrückliche Angabe hat Vorrang.
	if _, err := LoadSigner(dir, "Test-Passwort-123"); err != nil {
		t.Fatalf("LoadSigner mit Passwort: %v", err)
	}

	// Falsches Passwort wird abgelehnt.
	if _, err := LoadSigner(dir, "falsch"); err == nil {
		t.Fatal("falsches Passwort akzeptiert")
	}

	// Ohne Passwortquelle scheitert der Ladevorgang klar.
	if err := os.Remove(filepath.Join(dir, PasswordFileName)); err != nil {
		t.Fatal(err)
	}
	t.Setenv(PasswordEnv, "")
	if _, err := LoadSigner(dir, ""); err == nil || !strings.Contains(err.Error(), PasswordEnv) {
		t.Fatalf("Fehler ohne Passwort: %v", err)
	}

	// VBX_SIGN_PASS ist eine gültige Quelle.
	t.Setenv(PasswordEnv, "Test-Passwort-123")
	if _, err := LoadSigner(dir, ""); err != nil {
		t.Fatalf("LoadSigner mit %s: %v", PasswordEnv, err)
	}
}

func TestSignerFromSeed(t *testing.T) {
	dir := t.TempDir()
	_, priv, err := mldsa65.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	seed := priv.Seed()
	if err := os.WriteFile(filepath.Join(dir, PrivateKeyName), []byte(base64.StdEncoding.EncodeToString(seed)), 0o600); err != nil {
		t.Fatal(err)
	}
	signer, err := LoadSigner(dir, "")
	if err != nil {
		t.Fatalf("LoadSigner mit Seed: %v", err)
	}
	if !bytes.Equal(signer.Public, priv.Public().(*mldsa65.PublicKey).Bytes()) {
		t.Fatal("öffentlicher Schlüssel passt nicht zum Seed")
	}
}

func TestLoadSignerRejectsMismatchedPublicKey(t *testing.T) {
	dir := writePluginIdentity(t, t.TempDir(), false)
	// Fremden öffentlichen Schlüssel hinterlegen.
	otherDir := writePluginIdentity(t, t.TempDir(), false)
	other, err := os.ReadFile(filepath.Join(otherDir, PublicKeyName))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, PublicKeyName), other, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSigner(dir, ""); err == nil {
		t.Fatal("unpassender id_sig.pub wurde akzeptiert")
	}
}

func TestVerifyDetectsTampering(t *testing.T) {
	dir := writePluginIdentity(t, t.TempDir(), false)
	signer, err := LoadSigner(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	publishers, err := LoadTrustedPublishers([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(t.TempDir(), "app.vbb")
	if err := os.WriteFile(program, []byte("Original"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SignFile(program, signer); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyFile(program, publishers); err != nil {
		t.Fatalf("Original abgelehnt: %v", err)
	}
	if err := os.WriteFile(program, []byte("Manipuliert"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyFile(program, publishers); !errors.Is(err, ErrPublisherUntrusted) {
		t.Fatalf("Manipulation nicht erkannt: %v", err)
	}
}

func TestVerifyRejectsForeignPublisher(t *testing.T) {
	ownDir := writePluginIdentity(t, t.TempDir(), false)
	foreignDir := writePluginIdentity(t, t.TempDir(), false)
	foreignSigner, err := LoadSigner(foreignDir, "")
	if err != nil {
		t.Fatal(err)
	}
	trusted, err := LoadTrustedPublishers([]string{ownDir})
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(t.TempDir(), "app.vbb")
	if err := os.WriteFile(program, []byte("Inhalt"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SignFile(program, foreignSigner); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyFile(program, trusted); !errors.Is(err, ErrPublisherUntrusted) {
		t.Fatalf("fremder Herausgeber akzeptiert: %v", err)
	}

	// Mit dem passenden Herausgeber ist dieselbe Datei gültig.
	both, err := LoadTrustedPublishers([]string{ownDir, foreignDir})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyFile(program, both); err != nil {
		t.Fatalf("gelisteter Herausgeber abgelehnt: %v", err)
	}
}

func TestVerifyRejectsMissingAndCorruptSignature(t *testing.T) {
	dir := writePluginIdentity(t, t.TempDir(), false)
	publishers, err := LoadTrustedPublishers([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(t.TempDir(), "app.vbb")
	if err := os.WriteFile(program, []byte("Inhalt"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := VerifyFile(program, publishers); !errors.Is(err, ErrSignatureMissing) {
		t.Fatalf("fehlende Signatur: %v", err)
	}

	for name, content := range map[string]string{
		"kein-base64":   "!!!keine Signatur!!!",
		"leer":          "   \n",
		"falsche Länge": base64.StdEncoding.EncodeToString([]byte("kurz")),
	} {
		if err := os.WriteFile(SignaturePath(program), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := VerifyFile(program, publishers); !errors.Is(err, ErrSignatureCorrupt) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestLoadTrustedPublishers(t *testing.T) {
	if _, err := LoadTrustedPublishers(nil); !errors.Is(err, ErrNoPublishers) {
		t.Fatalf("leere Liste: %v", err)
	}
	dir := writePluginIdentity(t, t.TempDir(), false)
	// Datei direkt und Ordner ergeben denselben Herausgeber.
	fromDir, err := LoadTrustedPublishers([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	fromFile, err := LoadTrustedPublishers([]string{filepath.Join(dir, PublicKeyName)})
	if err != nil {
		t.Fatal(err)
	}
	if fromDir[0].Fingerprint != fromFile[0].Fingerprint {
		t.Fatalf("Fingerabdrücke unterscheiden sich: %s / %s", fromDir[0].Fingerprint, fromFile[0].Fingerprint)
	}
	// Doppelte Einträge werden zusammengefasst.
	both, err := LoadTrustedPublishers([]string{dir, filepath.Join(dir, PublicKeyName)})
	if err != nil {
		t.Fatal(err)
	}
	if len(both) != 1 {
		t.Fatalf("Doppelte Einträge nicht zusammengefasst: %d", len(both))
	}
	// Unbekannter Pfad ist ein Fehler.
	if _, err := LoadTrustedPublishers([]string{filepath.Join(dir, "fehlt.pub")}); err == nil {
		t.Fatal("fehlender Herausgeberschlüssel akzeptiert")
	}
}

func TestKeyDirEnv(t *testing.T) {
	custom := t.TempDir()
	t.Setenv(KeyDirEnv, custom)
	got, err := KeyDir()
	if err != nil {
		t.Fatalf("KeyDir: %v", err)
	}
	if got != custom {
		t.Fatalf("KeyDir = %q, erwartet %q", got, custom)
	}
}

// TestKeyDirDefaultUsesHomeSign prüft den Standardort der Build-Seite:
// ~/.sign (Windows: %USERPROFILE%\.sign), nicht AppData/Roaming oder
// ~/.config. CreateIdentity legt das Verzeichnis bei Bedarf an.
func TestKeyDirDefaultUsesHomeSign(t *testing.T) {
	home := t.TempDir()
	t.Setenv(KeyDirEnv, "")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	got, err := KeyDir()
	if err != nil {
		t.Fatalf("KeyDir: %v", err)
	}
	if want := filepath.Join(home, ".sign"); got != want {
		t.Fatalf("KeyDir = %q, erwartet %q", got, want)
	}

	// keygen legt das Verzeichnis automatisch an.
	signer, err := CreateIdentity(got)
	if err != nil {
		t.Fatalf("CreateIdentity: %v", err)
	}
	if _, err := os.Stat(got); err != nil {
		t.Fatalf("Signaturverzeichnis fehlt: %v", err)
	}
	for _, name := range []string{PrivateKeyName, PublicKeyName} {
		if _, err := os.Stat(filepath.Join(got, name)); err != nil {
			t.Fatalf("%s fehlt: %v", name, err)
		}
	}
	if signer == nil {
		t.Fatal("kein Signer")
	}
}

// TestLocatePublicKey prüft die beiden zulässigen Quellen für VBXD:
// VBX_SIGN_DIR hat Vorrang, sonst gilt ausschließlich das EXE-Verzeichnis.
func TestLocatePublicKey(t *testing.T) {
	custom := t.TempDir()
	t.Setenv(KeyDirEnv, custom)
	got, err := LocatePublicKey()
	if err != nil {
		t.Fatalf("LocatePublicKey: %v", err)
	}
	if got.Dir != custom || got.Source != KeyDirEnv {
		t.Fatalf("LocatePublicKey = %+v, erwartet Dir %q, Source %q", got, custom, KeyDirEnv)
	}

	t.Setenv(KeyDirEnv, "")
	got, err = LocatePublicKey()
	if err != nil {
		t.Fatalf("LocatePublicKey ohne %s: %v", KeyDirEnv, err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	if got.Dir != filepath.Dir(exe) || got.Source != "EXE-Verzeichnis" {
		t.Fatalf("LocatePublicKey = %+v, erwartet Dir %q, Source EXE-Verzeichnis", got, filepath.Dir(exe))
	}
}

func TestCreateIdentity(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sign")
	signer, err := CreateIdentity(dir)
	if err != nil {
		t.Fatalf("CreateIdentity: %v", err)
	}
	if signer.Fingerprint() == "" {
		t.Fatal("Fingerabdruck fehlt")
	}

	// Der private Schlüssel ist unverschlüsselt (kein PQC1-Container) und ohne
	// Passwort ladbar.
	rawPriv, err := os.ReadFile(filepath.Join(dir, PrivateKeyName))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.HasPrefix(rawPriv, []byte(keyStoreMagic)) {
		t.Fatal("privater Schlüssel wurde verschlüsselt abgelegt")
	}
	if _, err := os.Stat(filepath.Join(dir, PasswordFileName)); !os.IsNotExist(err) {
		t.Fatalf("Passwortdatei wurde angelegt: %v", err)
	}
	loaded, err := LoadSigner(dir, "")
	if err != nil {
		t.Fatalf("LoadSigner: %v", err)
	}
	if loaded.Fingerprint() != signer.Fingerprint() {
		t.Fatal("geladener Schlüssel passt nicht zur erzeugten Identität")
	}
	pub, err := LoadPublisher(dir)
	if err != nil {
		t.Fatalf("LoadPublisher: %v", err)
	}
	if pub.Fingerprint != signer.Fingerprint() {
		t.Fatal("öffentlicher Schlüssel passt nicht zum privaten")
	}

	// Eine vorhandene Identität wird nicht überschrieben.
	if _, err := CreateIdentity(dir); err == nil {
		t.Fatal("vorhandene Identität wurde überschrieben")
	}
	if again, err := os.ReadFile(filepath.Join(dir, PrivateKeyName)); err != nil || !bytes.Equal(again, rawPriv) {
		t.Fatalf("privater Schlüssel wurde verändert: %v", err)
	}
}
