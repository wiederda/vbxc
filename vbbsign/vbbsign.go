// Package vbbsign signiert und prüft VBX-Programmdateien (.vbb).
//
// Es verwendet ausschließlich die vorhandene PQC-Signierungsinfrastruktur des
// VBX-Ökosystems: ML-DSA-65 nach FIPS 204 mit den Schlüsseldateien id_sig
// (privater Signaturschlüssel) und id_sig.pub (öffentlicher Schlüssel). Diese
// Dateien erzeugt "vbxc keygen" im festen Signaturverzeichnis (KeyDir); das
// Format entspricht pqc.SetupSignIdentity, sodass auch dort erzeugte Schlüssel
// weiterverwendet werden. VBXD sucht den öffentlichen Schlüssel ausschließlich
// über VBX_SIGN_DIR oder das Verzeichnis der VBXD-EXE (LocatePublicKey).
//
// Bestehende verschlüsselte PQC1-Schlüssel (id_sig als Container) lassen sich
// weiterhin laden; Passwortquelle ist VBX_SIGN_PASS oder id_sig.key.
//
// Signiert wird - wie bei pqc.SignFile - der SHA-256-Hash der Datei; die
// Signatur liegt Base64-kodiert in einer abgetrennten Datei neben der .vbb.
// Es entstehen keine neuen Schlüssel- oder Signaturformate, und es wird keine
// zusätzliche Kryptografie eingeführt: der private Schlüssel wird mit der
// vorhandenen circl-Version (identisch zum pqc-Plugin) verarbeitet.
package vbbsign

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cloudflare/circl/sign/mldsa/mldsa65"
	"golang.org/x/crypto/argon2"
)

const (
	// SignatureSuffix ist die Endung der abgetrennten Signaturdatei. Sie wird
	// an den vollständigen Programmpfad angehängt ("app.vbb" -> "app.vbb.sig").
	SignatureSuffix = ".sig"

	// Algorithmus der vorhandenen Signierungsinfrastruktur.
	Algorithm = "ML-DSA-65"

	// Dateinamen im Signaturschlüsselordner (pqc.SetupSignIdentity).
	PrivateKeyName   = "id_sig"
	PublicKeyName    = "id_sig.pub"
	PasswordFileName = "id_sig.key"

	// KeyDirEnv überschreibt das feste Signaturverzeichnis. Die Angabe ist für
	// Server gedacht, auf denen VBXD unter einem anderen Benutzerkonto läuft
	// als der Build (z. B. LocalSystem).
	KeyDirEnv = "VBX_SIGN_DIR"

	// PasswordEnv ist eine zusätzliche Passwortquelle für den Kompiliervorgang.
	// Sie hat Vorrang vor id_sig.key, damit das Passwort nicht in der
	// Prozessliste oder im Skript auftaucht.
	PasswordEnv = "VBX_SIGN_PASS"

	// Parameter des vorhandenen PQC1-Schlüsselcontainers. Sie müssen exakt zu
	// pqc.encryptAndSaveKey passen, sonst lassen sich bestehende Schlüssel
	// nicht lesen.
	keyStoreMagic = "PQC1"
	keyStoreAAD   = "PQC-KEYSTORE-v1"
	keyStoreSalt  = 16
	argonTime     = 3
	argonMemory   = 64 * 1024
	argonThreads  = 4
	argonKeyLen   = 32
)

// scheme ist die eine Signaturinstanz; sie ist nebenläufig nutzbar.
var scheme = mldsa65.Scheme()

// Fehlerfälle der Signaturprüfung. Die VBXD-Meldungen unterscheiden sie,
// damit ein fehlender, beschädigter oder fremder Schlüssel eindeutig
// erkennbar ist.
var ErrSignatureMissing = errorString("Signaturdatei fehlt")
var ErrSignatureCorrupt = errorString("Signaturinformationen beschädigt")
var ErrPublisherUntrusted = errorString("Herausgeber nicht vertrauenswürdig")
var ErrNoPublishers = errorString("keine vertrauenswürdigen Herausgeber konfiguriert")

type errorString string

func (e errorString) Error() string { return string(e) }

// Signer ist ein geladener privater Signaturschlüssel.
type Signer struct {
	// Path ist die gelesene Schlüsseldatei.
	Path string
	// Public enthält den öffentlichen Schlüssel im Format von id_sig.pub.
	Public []byte

	key *mldsa65.PrivateKey
}

// Publisher ist ein vertrauenswürdiger Herausgeber (öffentlicher Schlüssel).
type Publisher struct {
	// Name ist der Anzeigename aus Datei- oder Ordnername.
	Name string
	// Path ist die gelesene Schlüsseldatei.
	Path string
	// Fingerprint ist der SHA-256-Fingerabdruck des öffentlichen Schlüssels
	// (16 Hex-Zeichen). Er identifiziert den Herausgeber im Protokoll.
	Fingerprint string
	// Public enthält den öffentlichen Schlüssel im Format von id_sig.pub.
	Public []byte

	key *mldsa65.PublicKey
}

// SignaturePath liefert den Pfad der abgetrennten Signatur zu einer .vbb.
func SignaturePath(program string) string { return program + SignatureSuffix }

// PublicKeyLocation beschreibt, woher VBXD den öffentlichen Signaturschlüssel
// bezieht. Dir ist das Verzeichnis, Source die Herkunft für Meldungen
// ("VBX_SIGN_DIR" oder "EXE-Verzeichnis").
type PublicKeyLocation struct {
	Dir    string
	Source string
}

// LocatePublicKey ermittelt den Schlüsselordner für VBXD. Es gelten
// ausschließlich zwei Quellen:
//
//  1. VBX_SIGN_DIR, falls gesetzt.
//  2. Sonst das Verzeichnis der ausführbaren VBXD-Datei.
//
// Es gibt keinen benutzerabhängigen Rückfall und keinen weiteren Suchpfad.
// Ist VBX_SIGN_DIR gesetzt, aber ohne gültigen Schlüssel, wird nicht
// ersatzweise im EXE-Verzeichnis gesucht.
func LocatePublicKey() (PublicKeyLocation, error) {
	if v := strings.TrimSpace(os.Getenv(KeyDirEnv)); v != "" {
		abs, err := filepath.Abs(v)
		if err != nil {
			return PublicKeyLocation{}, fmt.Errorf("%s %q: %w", KeyDirEnv, v, err)
		}
		return PublicKeyLocation{Dir: abs, Source: KeyDirEnv}, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return PublicKeyLocation{}, fmt.Errorf("Verzeichnis der VBXD-EXE: %w", err)
	}
	// Bei symbolischen Verknüpfungen ist das Verzeichnis des tatsächlichen
	// Programms maßgeblich, nicht das Verzeichnis des Links.
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return PublicKeyLocation{Dir: filepath.Dir(exe), Source: "EXE-Verzeichnis"}, nil
}

// KeyDir liefert das feste Signaturverzeichnis der Build-Seite. Es enthält
// id_sig (privat) und id_sig.pub (öffentlich) und wird von vbxc für keygen und
// das Signieren verwendet. KeyDirEnv hat Vorrang; ohne Angabe wird das
// Benutzerverzeichnis unter .sign genutzt (Windows: %USERPROFILE%\.sign,
// Linux/macOS: ~/.sign). Das Verzeichnis wird von CreateIdentity bei Bedarf
// angelegt.
//
// VBXD verwendet dieses Verzeichnis nicht automatisch: Für die Prüfung gelten
// ausschließlich VBX_SIGN_DIR und das EXE-Verzeichnis (LocatePublicKey).
func KeyDir() (string, error) {
	if v := strings.TrimSpace(os.Getenv(KeyDirEnv)); v != "" {
		if abs, err := filepath.Abs(v); err == nil {
			return abs, nil
		}
		return v, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("Signaturverzeichnis: %w", err)
	}
	return filepath.Join(home, ".sign"), nil
}

// PublicKeyPath liefert den Pfad von id_sig.pub im Signaturverzeichnis.
func PublicKeyPath(dir string) string { return filepath.Join(dir, PublicKeyName) }

// CreateIdentity erzeugt ein neues ML-DSA-65-Schlüsselpaar im angegebenen
// Ordner und legt id_sig (privat) sowie id_sig.pub (öffentlich) im Format der
// vorhandenen PQC-Infrastruktur ab. Ein vorhandener privater Schlüssel wird
// nicht überschrieben.
func CreateIdentity(dir string) (*Signer, error) {
	keyDir := strings.TrimSpace(dir)
	if keyDir == "" {
		return nil, fmt.Errorf("kein Signaturverzeichnis angegeben")
	}
	if err := os.MkdirAll(keyDir, 0o700); err != nil {
		return nil, fmt.Errorf("Signaturverzeichnis %s: %w", keyDir, err)
	}
	privPath := filepath.Join(keyDir, PrivateKeyName)
	if _, err := os.Stat(privPath); err == nil {
		return nil, fmt.Errorf("Signieridentität existiert bereits: %s", privPath)
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("Signieridentität %s: %w", privPath, err)
	}

	pub, priv, err := mldsa65.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("Schlüsselerzeugung fehlgeschlagen: %w", err)
	}
	privBytes, err := priv.MarshalBinary()
	if err != nil {
		return nil, fmt.Errorf("privater Schlüssel: %w", err)
	}
	pubBytes, err := pub.MarshalBinary()
	if err != nil {
		return nil, fmt.Errorf("öffentlicher Schlüssel: %w", err)
	}

	// Der öffentliche Schlüssel wird zuerst geschrieben: Bricht der Vorgang
	// danach ab, existiert kein privater Schlüssel ohne passenden
	// öffentlichen Schlüssel.
	if err := writeFileAtomic(filepath.Join(keyDir, PublicKeyName), []byte(base64.StdEncoding.EncodeToString(pubBytes)), 0o644); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(privPath, []byte(base64.StdEncoding.EncodeToString(privBytes)), 0o600); err != nil {
		os.Remove(filepath.Join(keyDir, PublicKeyName))
		return nil, err
	}
	return &Signer{Path: privPath, Public: pubBytes, key: priv}, nil
}

// writeFileAtomic schreibt eine Datei über eine temporäre Datei im gleichen
// Ordner, damit keine halb geschriebenen Schlüssel entstehen.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp*")
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return fmt.Errorf("%s: %w", path, err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// Fingerprint liefert den SHA-256-Fingerabdruck des öffentlichen Schlüssels
// (16 Hex-Zeichen) zur Anzeige und Zuordnung.
func (s *Signer) Fingerprint() string {
	if s == nil {
		return ""
	}
	return fingerprint(s.Public)
}

// LoadSigner lädt einen privaten Signaturschlüssel. path darf ein
// Schlüsselordner (mit id_sig und id_sig.pub) oder die Datei id_sig selbst
// sein. Ist der Schlüssel als PQC1-Container gespeichert, wird das Passwort aus
// password, sonst aus VBX_SIGN_PASS oder id_sig.key gelesen.
func LoadSigner(path, password string) (*Signer, error) {
	keyPath := strings.TrimSpace(path)
	if keyPath == "" {
		return nil, fmt.Errorf("kein Signaturschlüssel angegeben")
	}
	if fi, err := os.Stat(keyPath); err == nil && fi.IsDir() {
		keyPath = filepath.Join(keyPath, PrivateKeyName)
	}
	raw, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("Signaturschlüssel %s: %w", keyPath, err)
	}

	dir := filepath.Dir(keyPath)
	text := raw
	if bytes.HasPrefix(raw, []byte(keyStoreMagic)) {
		pw, err := keyPassword(dir, password)
		if err != nil {
			return nil, err
		}
		plain, err := decryptKeyStore(raw, pw)
		if err != nil {
			return nil, fmt.Errorf("Signaturschlüssel %s: %w", keyPath, err)
		}
		text = plain
	}

	encoded := strings.TrimSpace(string(text))
	keyBytes, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("Signaturschlüssel %s: kein gültiges Base64", keyPath)
	}

	var key *mldsa65.PrivateKey
	switch len(keyBytes) {
	case scheme.PrivateKeySize():
		sk, err := scheme.UnmarshalBinaryPrivateKey(keyBytes)
		if err != nil {
			return nil, fmt.Errorf("Signaturschlüssel %s: %w", keyPath, err)
		}
		key = sk.(*mldsa65.PrivateKey)
	case scheme.SeedSize():
		_, sk := scheme.DeriveKey(keyBytes)
		key = sk.(*mldsa65.PrivateKey)
	default:
		return nil, fmt.Errorf("Signaturschlüssel %s: unerwartete Länge %d (erwartet %d oder %d Bytes)",
			keyPath, len(keyBytes), scheme.PrivateKeySize(), scheme.SeedSize())
	}

	pubBytes := key.Public().(*mldsa65.PublicKey).Bytes()

	// id_sig.pub wird, wenn vorhanden, nur zur Kontrolle gelesen: der
	// öffentliche Schlüssel ergibt sich immer aus dem privaten Schlüssel.
	if expected, err := readPublicKeyFile(dir); err != nil {
		return nil, err
	} else if expected != nil && !bytes.Equal(expected, pubBytes) {
		return nil, fmt.Errorf("Signaturschlüssel %s: %s passt nicht zum privaten Schlüssel", keyPath, PublicKeyName)
	}

	return &Signer{Path: keyPath, Public: pubBytes, key: key}, nil
}

// LoadPublisher lädt einen öffentlichen Schlüssel als vertrauenswürdigen
// Herausgeber. path darf ein Schlüsselordner (mit id_sig.pub) oder die Datei
// selbst sein.
func LoadPublisher(path string) (Publisher, error) {
	p := strings.TrimSpace(path)
	if p == "" {
		return Publisher{}, fmt.Errorf("leerer Eintrag in den vertrauenswürdigen Schlüsseln")
	}
	file := p
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		file = filepath.Join(p, PublicKeyName)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return Publisher{}, fmt.Errorf("Herausgeberschlüssel %s: %w", file, err)
	}
	encoded := strings.TrimSpace(string(raw))
	keyBytes, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return Publisher{}, fmt.Errorf("Herausgeberschlüssel %s: kein gültiges Base64", file)
	}
	if len(keyBytes) != scheme.PublicKeySize() {
		return Publisher{}, fmt.Errorf("Herausgeberschlüssel %s: unerwartete Länge %d (erwartet %d Bytes)",
			file, len(keyBytes), scheme.PublicKeySize())
	}
	key, err := scheme.UnmarshalBinaryPublicKey(keyBytes)
	if err != nil {
		return Publisher{}, fmt.Errorf("Herausgeberschlüssel %s: %w", file, err)
	}
	name := strings.TrimSuffix(filepath.Base(file), filepath.Ext(file))
	if filepath.Base(file) == PublicKeyName {
		name = filepath.Base(filepath.Dir(file))
	}
	return Publisher{
		Name:        name,
		Path:        file,
		Fingerprint: fingerprint(keyBytes),
		Public:      keyBytes,
		key:         key.(*mldsa65.PublicKey),
	}, nil
}

// LoadTrustedPublishers lädt alle Einträge der Vertrauensliste. Leere Listen
// sind ein Fehler: VBXD führt ohne Vertrauensanker kein Programm aus.
func LoadTrustedPublishers(entries []string) ([]Publisher, error) {
	if len(entries) == 0 {
		return nil, ErrNoPublishers
	}
	out := make([]Publisher, 0, len(entries))
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		p, err := LoadPublisher(entry)
		if err != nil {
			return nil, err
		}
		if seen[p.Fingerprint] {
			continue
		}
		seen[p.Fingerprint] = true
		out = append(out, p)
	}
	return out, nil
}

// SignData signiert die übergebenen Programmdaten (SHA-256, ML-DSA-65) und
// liefert die rohe Signatur.
func SignData(data []byte, signer *Signer) ([]byte, error) {
	if signer == nil || signer.key == nil {
		return nil, fmt.Errorf("kein Signaturschlüssel geladen")
	}
	digest := sha256.Sum256(data)
	return scheme.Sign(signer.key, digest[:], nil), nil
}

// EncodeSignature liefert die Base64-Darstellung einer Signatur inklusive
// abschließendem Zeilenumbruch.
func EncodeSignature(signature []byte) []byte {
	return []byte(base64.StdEncoding.EncodeToString(signature) + "\n")
}

// SignFile signiert eine vorhandene Datei und schreibt die abgetrennte
// Signatur daneben.
func SignFile(path string, signer *Signer) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	sig, err := SignData(data, signer)
	if err != nil {
		return err
	}
	return os.WriteFile(SignaturePath(path), EncodeSignature(sig), 0o644)
}

// VerifyFile prüft eine Programmdatei gegen ihre abgetrennte Signatur und die
// Liste vertrauenswürdiger Herausgeber. Liefert den passenden Herausgeber.
func VerifyFile(program string, publishers []Publisher) (Publisher, error) {
	data, err := os.ReadFile(program)
	if err != nil {
		return Publisher{}, err
	}
	return VerifyBytes(program, data, publishers)
}

// VerifyBytes prüft bereits gelesene Programmdaten gegen die Signaturdatei
// neben program. Der Aufrufer kann anschließend genau diese Bytes ausführen;
// dadurch gibt es zwischen Prüfung und Ausführung kein Zeitfenster für
// Änderungen an der Datei.
func VerifyBytes(program string, data []byte, publishers []Publisher) (Publisher, error) {
	if len(publishers) == 0 {
		return Publisher{}, ErrNoPublishers
	}
	sigPath := SignaturePath(program)
	raw, err := os.ReadFile(sigPath)
	if err != nil {
		if os.IsNotExist(err) {
			return Publisher{}, fmt.Errorf("%w: %s", ErrSignatureMissing, sigPath)
		}
		return Publisher{}, fmt.Errorf("Signaturdatei %s: %w", sigPath, err)
	}
	signature, err := DecodeSignature(raw)
	if err != nil {
		return Publisher{}, fmt.Errorf("%w: %s: %v", ErrSignatureCorrupt, sigPath, err)
	}

	digest := sha256.Sum256(data)
	for _, p := range publishers {
		if scheme.Verify(p.key, digest[:], signature, nil) {
			return p, nil
		}
	}
	return Publisher{}, fmt.Errorf("%w: keine Signatur der konfigurierten Herausgeber passt zu %s", ErrPublisherUntrusted, sigPath)
}

// DecodeSignature liest die Base64-Signatur aus einer Signaturdatei und prüft
// ihre Länge. Leerraum am Anfang und Ende wird ignoriert.
func DecodeSignature(raw []byte) ([]byte, error) {
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return nil, fmt.Errorf("leer")
	}
	signature, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return nil, fmt.Errorf("kein gültiges Base64")
	}
	if len(signature) != scheme.SignatureSize() {
		return nil, fmt.Errorf("unerwartete Länge %d (erwartet %d Bytes)", len(signature), scheme.SignatureSize())
	}
	return signature, nil
}

// fingerprint liefert 16 Hex-Zeichen des SHA-256 über den öffentlichen
// Schlüssel. Der Wert dient nur der Anzeige und Zuordnung.
func fingerprint(public []byte) string {
	sum := sha256.Sum256(public)
	return hex.EncodeToString(sum[:8])
}

// readPublicKeyFile liest id_sig.pub im Schlüsselordner, falls vorhanden.
func readPublicKeyFile(dir string) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(dir, PublicKeyName))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	keyBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		return nil, fmt.Errorf("%s: kein gültiges Base64", PublicKeyName)
	}
	if len(keyBytes) != scheme.PublicKeySize() {
		return nil, fmt.Errorf("%s: unerwartete Länge %d (erwartet %d Bytes)",
			PublicKeyName, len(keyBytes), scheme.PublicKeySize())
	}
	return keyBytes, nil
}

// keyPassword ermittelt das Passwort für einen verschlüsselten PQC1-Schlüssel:
// ausdrückliche Angabe, dann VBX_SIGN_PASS, dann id_sig.key im Schlüsselordner.
func keyPassword(dir, explicit string) (string, error) {
	if strings.TrimSpace(explicit) != "" {
		return explicit, nil
	}
	if v := strings.TrimSpace(os.Getenv(PasswordEnv)); v != "" {
		return v, nil
	}
	if raw, err := os.ReadFile(filepath.Join(dir, PasswordFileName)); err == nil {
		if v := strings.TrimSpace(string(raw)); v != "" {
			return v, nil
		}
	}
	return "", fmt.Errorf("Signaturschlüssel ist verschlüsselt: Passwort über %s oder %s erforderlich",
		PasswordEnv, PasswordFileName)
}

// decryptKeyStore öffnet einen PQC1-Container (AES-256-GCM, Argon2id) exakt
// wie pqc.decryptFile und liefert den enthaltenen Base64-Schlüssel.
func decryptKeyStore(blob []byte, password string) ([]byte, error) {
	if len(blob) < len(keyStoreMagic) || string(blob[:len(keyStoreMagic)]) != keyStoreMagic {
		return nil, fmt.Errorf("unbekanntes Dateiformat (kein %s-Header)", keyStoreMagic)
	}
	blob = blob[len(keyStoreMagic):]
	if len(blob) < keyStoreSalt {
		return nil, fmt.Errorf("Datei beschädigt: zu kurz für Salt")
	}
	salt := blob[:keyStoreSalt]
	blob = blob[keyStoreSalt:]

	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("Cipher-Initialisierung fehlgeschlagen: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("GCM-Initialisierung fehlgeschlagen: %w", err)
	}
	nonceSize := gcm.NonceSize()
	if len(blob) < nonceSize {
		return nil, fmt.Errorf("Datei beschädigt: zu kurz für Nonce")
	}
	plaintext, err := gcm.Open(nil, blob[:nonceSize], blob[nonceSize:], []byte(keyStoreAAD))
	if err != nil {
		return nil, fmt.Errorf("Passwort falsch oder Datei manipuliert")
	}
	return plaintext, nil
}
